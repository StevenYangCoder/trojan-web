package web

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"trojan/core"
)

// TestCommitRoutingResolvesAndApplies 验证一次提交完成识别、保存与热更新，旧版本和越权请求不发起探测。
func TestCommitRoutingResolvesAndApplies(t *testing.T) {
	router, h, reloads := routingFixture(t)
	resolutions := 0
	h.resolveProxy = func(_ context.Context, node core.RoutingProxy) (core.RoutingProxy, error) {
		resolutions++
		node.Type = "http"
		node.UDP = false
		return node, nil
	}
	h.checkOutbounds = func(context.Context) error { return nil }
	valid := `{"proxies":[{"name":"exit","type":"auto","server":"proxy.example","port":44445,"udp":true}],"rules":["MATCH,exit"],"version":0}`
	response := routingRequestForTest(router, "alice", "POST", "/trojan/user/routing/commit", valid)
	if response.Code != 200 {
		t.Fatalf("保存即生效失败：%d %s", response.Code, response.Body)
	}
	var result routingReply
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Pending || result.Version != 1 || result.Policy.Proxies[0].Type != "http" || result.Policy.Proxies[0].UDP || *reloads != 1 {
		t.Fatalf("生效结果错误：%s", response.Body)
	}
	runtime, err := os.ReadFile(h.store.Path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(runtime), `"type": "auto"`) {
		t.Fatal("把 auto 写入内核运行配置")
	}
	response = routingRequestForTest(router, "alice", "POST", "/trojan/user/routing/commit", valid)
	if response.Code != 409 || resolutions != 1 || *reloads != 1 {
		t.Fatal("过期版本触发探测或覆盖配置")
	}
	response = routingRequestForTest(router, "bob", "POST", "/trojan/user/routing/commit?username=alice", valid)
	if response.Code != 403 || resolutions != 1 {
		t.Fatal("越权请求触发探测")
	}
}

// TestCommitFailureRestoresOriginal 验证热更新失败或识别失败均不留下已保存但未应用的配置。
func TestCommitFailureRestoresOriginal(t *testing.T) {
	router, h, _ := routingFixture(t)
	original, _ := os.ReadFile(h.store.Path)
	h.reload = func(context.Context, string) error { return errors.New("测试热更新失败") }
	valid := `{"proxies":[],"rules":["MATCH,REJECT"],"version":0}`
	response := routingRequestForTest(router, "alice", "POST", "/trojan/user/routing/commit", valid)
	if response.Code != 500 {
		t.Fatalf("未报告热更新失败：%d", response.Code)
	}
	after, _ := os.ReadFile(h.store.Path)
	if string(after) != string(original) {
		t.Fatal("热更新失败没有完整恢复原文件")
	}
	h.resolveProxy = func(context.Context, core.RoutingProxy) (core.RoutingProxy, error) {
		return core.RoutingProxy{}, errors.New("无法识别协议")
	}
	response = routingRequestForTest(router, "alice", "POST", "/trojan/user/routing/commit", `{"proxies":[{"name":"exit","type":"auto","server":"proxy.example","port":44445}],"rules":["MATCH,exit"],"version":0}`)
	if response.Code != 422 {
		t.Fatalf("未报告识别失败：%d", response.Code)
	}
	after, _ = os.ReadFile(h.store.Path)
	if string(after) != string(original) {
		t.Fatal("识别失败仍改写配置")
	}
}

// TestCommitPreservesOtherUserDraft 验证单次自动应用不把其他用户草稿加入运行配置。
func TestCommitPreservesOtherUserDraft(t *testing.T) {
	router, h, _ := routingFixture(t)
	bob, _ := h.findUser(context.Background(), "bob")
	if _, err := h.store.Save(bob, core.RoutingPolicy{Rules: []string{"MATCH,REJECT"}}, 0); err != nil {
		t.Fatal(err)
	}
	response := routingRequestForTest(router, "alice", "POST", "/trojan/user/routing/commit", `{"proxies":[],"rules":["MATCH,DIRECT"],"version":0}`)
	if response.Code != 200 {
		t.Fatal(response.Body)
	}
	snapshot, err := h.store.Get(bob)
	if err != nil || !snapshot.Pending || snapshot.Version != 1 {
		t.Fatal("其他用户草稿被改变")
	}
	data, _ := os.ReadFile(h.store.Path)
	var root struct {
		// UserRouting 是内核已经启用的用户策略。
		UserRouting map[string]json.RawMessage `json:"user_routing"`
	}
	if err = json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	if _, exists := root.UserRouting["web-user-2"]; exists {
		t.Fatal("顺带应用了其他用户草稿")
	}
}

// TestDetectHTTPWithoutPortGuessing 验证不依赖端口号，能在任意端口识别 HTTP CONNECT。
func TestDetectHTTPWithoutPortGuessing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Host != "www.gstatic.com:443" {
			w.WriteHeader(400)
			return
		}
		conn, rw, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		rw.Flush()
		io.Copy(io.Discard, conn)
	}))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := resolveRoutingProxy(ctx, core.RoutingProxy{Type: "auto", Server: "127.0.0.1", Port: port, UDP: true})
	if err != nil || result.Type != "http" || result.UDP {
		t.Fatalf("HTTP 自动识别失败：%+v %v", result, err)
	}
}

// TestDetectPrefersSOCKSOnSharedPort 验证同端口可兼容 HTTP 时仍首先选择真正可用的 SOCKS5。
func TestDetectPrefersSOCKSOnSharedPort(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	seen := make(chan byte, 4)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				conn.SetDeadline(time.Now().Add(2 * time.Second))
				r := bufio.NewReader(conn)
				first, err := r.ReadByte()
				if err != nil {
					return
				}
				seen <- first
				if first != 5 {
					conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
					return
				}
				methods, err := r.ReadByte()
				if err != nil {
					return
				}
				io.CopyN(io.Discard, r, int64(methods))
				conn.Write([]byte{5, 0})
				header := make([]byte, 4)
				if _, err = io.ReadFull(r, header); err != nil {
					return
				}
				if header[3] == 3 {
					size, _ := r.ReadByte()
					io.CopyN(io.Discard, r, int64(size)+2)
				} else {
					return
				}
				conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
			}()
		}
	}()
	result, err := resolveRoutingProxy(context.Background(), core.RoutingProxy{Type: "auto", Server: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port})
	if err != nil || result.Type != "socks5" {
		t.Fatalf("未优先 SOCKS5：%+v %v", result, err)
	}
	if first := <-seen; first != 5 {
		t.Fatal("没有优先探测 SOCKS5")
	}
	select {
	case <-seen:
		t.Fatal("成功后继续探测其他协议")
	default:
	}
}
