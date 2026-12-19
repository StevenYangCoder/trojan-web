package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// testRoutingStore 创建不依赖系统安装目录或数据库的配置存储。
func testRoutingStore(t *testing.T) RoutingStore {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	data := `{"run_type":"server","ssl":{"sni":"keep.example"},"custom":{"preserve":true},"user_routing":{"manual":{"hash":"` + strings.Repeat("c", 56) + `","rules":["MATCH,DIRECT"]}}}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return RoutingStore{Path: path}
}

// TestRoutingDraftIsolation 验证草稿、运行配置、用户隔离和并发版本互不混淆。
func TestRoutingDraftIsolation(t *testing.T) {
	store := testRoutingStore(t)
	alice := &User{ID: 1, Username: "alice", EncryptPass: strings.Repeat("a", 56)}
	bob := &User{ID: 2, Username: "bob", EncryptPass: strings.Repeat("b", 56)}
	policy := RoutingPolicy{Proxies: []RoutingProxy{{Name: "jp", Type: "socks5", Server: "192.0.2.1", Port: 1080, Password: "upstream-secret", Username: "upstream"}}, Rules: []string{"DOMAIN-SUFFIX,example.com,jp", "MATCH,DIRECT"}}
	first, err := store.Save(alice, policy, 0)
	if err != nil || first.Version != 1 || !first.Pending {
		t.Fatalf("save: %+v, %v", first, err)
	}
	if _, err := store.Save(alice, RoutingPolicy{}, 0); !errors.Is(err, ErrRoutingConflict) {
		t.Fatalf("stale version accepted: %v", err)
	}
	other, err := store.Get(bob)
	if err != nil || len(other.Policy.Proxies) != 0 || other.Policy.Rules[0] != "MATCH,DIRECT" || other.Version != 0 {
		t.Fatalf("bob saw another user's policy: %+v, %v", other, err)
	}
	if _, err := store.Save(bob, RoutingPolicy{}, 0); err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.Get(alice)
	if err != nil || snapshot.Policy.Proxies[0].Server != "192.0.2.1" {
		t.Fatalf("alice lost her policy: %v", err)
	}
	data, _ := json.Marshal(snapshot)
	if strings.Contains(string(data), alice.EncryptPass) || strings.Contains(string(data), `"hash"`) {
		t.Fatal("browser snapshot contains authenticated user hash")
	}
	root, state, err := store.read()
	if err != nil || strings.Contains(string(root["user_routing"]), "web-user-1") || state.Revision != 2 {
		t.Fatalf("draft changed running rules: %v", err)
	}
}

// TestRoutingApplyRefreshesIdentity 验证密码变更时使用最新哈希并保留其他配置。
func TestRoutingApplyRefreshesIdentity(t *testing.T) {
	store := testRoutingStore(t)
	alice := &User{ID: 1, Username: "alice", EncryptPass: strings.Repeat("a", 56)}
	if _, err := store.Save(alice, RoutingPolicy{}, 0); err != nil {
		t.Fatal(err)
	}
	alice.EncryptPass = strings.Repeat("d", 56)
	restarted := false
	err := store.Apply([]*User{alice}, func() error {
		restarted = true
		data, err := os.ReadFile(store.Path)
		if err != nil {
			return err
		}
		if !strings.Contains(string(data), alice.EncryptPass) || strings.Contains(string(data), strings.Repeat("a", 56)) {
			t.Error("runtime identity was not refreshed before restart")
		}
		return nil
	})
	if err != nil || !restarted {
		t.Fatalf("apply: %v", err)
	}
	snapshot, _ := store.Get(alice)
	if snapshot.Pending {
		t.Fatal("successful application stayed pending")
	}
	alice.EncryptPass = strings.Repeat("e", 56)
	changedIdentity, err := store.Get(alice)
	if err != nil || !changedIdentity.Pending {
		t.Fatal("password change did not require reapplication")
	}
	root, _, _ := store.read()
	var custom map[string]bool
	if json.Unmarshal(root["custom"], &custom) != nil || !custom["preserve"] || !strings.Contains(string(root["user_routing"]), "manual") {
		t.Fatal("application destroyed unrelated config")
	}
	if err := store.Apply(nil, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	root, _, _ = store.read()
	if strings.Contains(string(root["user_routing"]), "web-user-1") {
		t.Fatal("deleted user's runtime policy remained active")
	}
}

// TestDuplicateRoutingIdentities 验证重复密码不会让两个账号共享或覆盖路由。
func TestDuplicateRoutingIdentities(t *testing.T) {
	store := testRoutingStore(t)
	a, b := &User{ID: 1, EncryptPass: strings.Repeat("a", 56)}, &User{ID: 2, EncryptPass: strings.Repeat("a", 56)}
	if _, err := store.Save(a, RoutingPolicy{}, 0); err != nil {
		t.Fatal(err)
	}
	called := false
	if err := store.Apply([]*User{a, b}, func() error { called = true; return nil }); err == nil || called {
		t.Fatal("duplicate identities were applied")
	}
}

// TestRoutingFailedApplyRemainsPending 验证重启失败不会谎报已生效。
func TestRoutingFailedApplyRemainsPending(t *testing.T) {
	store := testRoutingStore(t)
	user := &User{ID: 1, EncryptPass: strings.Repeat("a", 56)}
	if _, err := store.Save(user, RoutingPolicy{}, 0); err != nil {
		t.Fatal(err)
	}
	if err := store.Apply([]*User{user}, func() error { return errors.New("service unavailable") }); err == nil {
		t.Fatal("restart failure ignored")
	}
	snapshot, err := store.Get(user)
	if err != nil || !snapshot.Pending {
		t.Fatalf("failed restart marked applied: %v", err)
	}
}

// TestConcurrentRoutingEdits 验证两个页面不能静默覆盖同一用户配置。
func TestConcurrentRoutingEdits(t *testing.T) {
	store := testRoutingStore(t)
	user := &User{ID: 1}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := store.Save(user, RoutingPolicy{}, 0)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	successes, conflicts := 0, 0
	for err := range results {
		if err == nil {
			successes++
		} else if errors.Is(err, ErrRoutingConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes=%d, conflicts=%d", successes, conflicts)
	}
}

// TestRoutingValidation 覆盖与内核约定的规则格式和默认行为。
func TestRoutingValidation(t *testing.T) {
	valid := []string{"DOMAIN,example.com,DIRECT", "DOMAIN-SUFFIX,example.com,DIRECT", "DOMAIN-KEYWORD,example,DIRECT", "IP-CIDR,192.0.2.0/24,DIRECT,no-resolve", "IP-CIDR6,2001:db8::/32,DIRECT", "DST-PORT,80/443/8000-8080,DIRECT", "NETWORK,udp,DIRECT", "MATCH,REJECT"}
	if _, err := ValidateRouting(RoutingPolicy{Rules: valid}); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"DOMAIN,example.com,another-users-exit", "GEOIP,CN,DIRECT", "IP-CIDR,2001:db8::/32,DIRECT", "DST-PORT,65536,DIRECT", "NETWORK,quic,DIRECT", "DOMAIN,example.com,DIRECT,no-resolve", "MATCH,DIRECT"} {
		if _, err := ValidateRouting(RoutingPolicy{Rules: []string{raw, "MATCH,DIRECT"}}); err == nil {
			t.Errorf("invalid rule accepted: %s", raw)
		}
	}
	policy, err := ValidateRouting(RoutingPolicy{})
	if err != nil || len(policy.Rules) != 1 || policy.Rules[0] != "MATCH,DIRECT" {
		t.Fatalf("missing outbound did not default to direct: %v", err)
	}
}

// TestHotApplyOnlySelectedUser 验证只应用目标用户，其他用户草稿和运行配置均保持不变。
func TestHotApplyOnlySelectedUser(t *testing.T) {
	store := testRoutingStore(t)
	alice := &User{ID: 1, Username: "alice", EncryptPass: strings.Repeat("a", 56)}
	bob := &User{ID: 2, Username: "bob", EncryptPass: strings.Repeat("b", 56)}
	if _, err := store.Save(alice, RoutingPolicy{Rules: []string{"MATCH,DIRECT"}}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(bob, RoutingPolicy{Rules: []string{"MATCH,REJECT"}}, 0); err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err := store.ApplyUser(alice, []*User{alice, bob}, func() error { calls++; return nil }); err != nil {
		t.Fatal(err)
	}
	root, _, err := store.read()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(root["user_routing"]), "web-user-2") || !strings.Contains(string(root["user_routing"]), "manual") {
		t.Fatal("热更新误应用其他草稿或删除了手工路由")
	}
	a, _ := store.Get(alice)
	b, _ := store.Get(bob)
	if a.Pending || !b.Pending || calls != 1 {
		t.Fatal("每用户应用状态错误")
	}
	before := string(root["user_routing"])
	if err = store.ApplyUser(bob, []*User{alice, bob}, func() error { return errors.New("unavailable") }); err == nil {
		t.Fatal("应报告热更新失败")
	}
	root, _, _ = store.read()
	if string(root["user_routing"]) != before {
		t.Fatal("失败未恢复原运行配置")
	}
	b, _ = store.Get(bob)
	if !b.Pending {
		t.Fatal("失败后丢失草稿待应用状态")
	}
}
