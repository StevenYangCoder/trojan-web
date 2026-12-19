package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

// serverConfigMu 保护管理端所有服务端配置读改写操作。
var serverConfigMu sync.Mutex

// ErrRoutingConflict 表示当前用户配置已被其他页面更新。
var ErrRoutingConflict = errors.New("配置已更新，请重新加载后再保存")

// RoutingStore 读写服务端配置中的路由草稿和运行快照。
type RoutingStore struct {
	// Path 是服务端配置路径，为空时使用安装路径。
	Path string
}

// routingEntry 保存稳定用户 ID 对应的草稿和并发版本。
type routingEntry struct {
	// Policy 是不会向客户端暴露认证哈希的可编辑配置。
	Policy RoutingPolicy `json:"policy"`
	// Version 只在该用户保存时递增。
	Version uint64 `json:"version"`
	// AppliedVersion 仅在当前用户的运行策略确认更新后推进。
	AppliedVersion uint64 `json:"applied_version"`
}

// routingState 保存各用户草稿以及兼容旧配置的全局应用状态。
type routingState struct {
	// Entries 使用数据库用户 ID 索引，避免用户名变更造成归属变化。
	Entries map[string]routingEntry `json:"entries"`
	// Revision 每次草稿保存后递增。
	Revision uint64 `json:"revision"`
	// AppliedRevision 兼容旧版全局应用版本，热更新由每个用户的 AppliedVersion 记录。
	AppliedRevision uint64 `json:"applied_revision"`
}

// RoutingSnapshot 是提供给当前用户的设置及状态。
type RoutingSnapshot struct {
	// Policy 仅包含当前用户可编辑的设置。
	Policy RoutingPolicy `json:"policy"`
	// Version 用于防止覆盖同一用户的并发编辑。
	Version uint64 `json:"version"`
	// Pending 表示当前用户草稿尚未成功应用。
	Pending bool `json:"pending"`
}

// path 返回实际服务端配置路径。
func (s RoutingStore) path() string {
	if s.Path != "" {
		return s.Path
	}
	return configPath
}

// read 读取整个配置并保留与用户路由无关的原始字段。
func (s RoutingStore) read() (map[string]json.RawMessage, routingState, error) {
	var root map[string]json.RawMessage
	state := routingState{Entries: make(map[string]routingEntry)}
	data, err := os.ReadFile(s.path())
	if err != nil {
		return nil, state, fmt.Errorf("读取服务端配置失败：%w", err)
	}
	if err := json.Unmarshal(data, &root); err != nil || root == nil {
		return nil, state, fmt.Errorf("服务端配置不是有效 JSON 对象")
	}
	if raw := root["web_user_routing"]; len(raw) != 0 {
		if err := json.Unmarshal(raw, &state); err != nil {
			return nil, state, fmt.Errorf("读取路由草稿失败：%w", err)
		}
	}
	if state.Entries == nil {
		state.Entries = make(map[string]routingEntry)
	}
	return root, state, nil
}

// Get 只返回指定用户的草稿，尚无草稿时读取当前运行配置或默认直连。
func (s RoutingStore) Get(user *User) (RoutingSnapshot, error) {
	serverConfigMu.Lock()
	defer serverConfigMu.Unlock()
	root, state, err := s.read()
	if err != nil {
		return RoutingSnapshot{}, err
	}
	entry, exists := state.Entries[strconv.FormatUint(uint64(user.ID), 10)]
	var active map[string]json.RawMessage
	if raw := root["user_routing"]; len(raw) != 0 {
		if err := json.Unmarshal(raw, &active); err != nil {
			return RoutingSnapshot{}, fmt.Errorf("运行中的用户路由格式无效")
		}
	}
	if !exists {
		for _, raw := range active {
			if routingIdentity(raw) == user.EncryptPass {
				if err := json.Unmarshal(raw, &entry.Policy); err != nil {
					return RoutingSnapshot{}, err
				}
				break
			}
		}
	}
	policy, err := ValidateRouting(entry.Policy)
	// 只比较本人草稿及当前运行策略，其他用户待应用草稿不影响本人的状态。
	managed := active["web-user-"+strconv.FormatUint(uint64(user.ID), 10)]
	pending := false
	if exists {
		var current RoutingPolicy
		if json.Unmarshal(managed, &current) != nil {
			pending = true
		} else {
			var currentErr error
			current, currentErr = ValidateRouting(current)
			desired, _ := json.Marshal(policy)
			running, _ := json.Marshal(current)
			pending = currentErr != nil || entry.AppliedVersion != entry.Version || string(desired) != string(running) || routingIdentity(managed) != user.EncryptPass
		}
	}
	return RoutingSnapshot{Policy: policy, Version: entry.Version, Pending: pending}, err
}

// Save 校验当前用户版本并原子保存草稿，不重启服务或修改运行路由。
func (s RoutingStore) Save(user *User, policy RoutingPolicy, version uint64) (RoutingSnapshot, error) {
	policy, err := ValidateRouting(policy)
	if err != nil {
		return RoutingSnapshot{}, err
	}
	serverConfigMu.Lock()
	defer serverConfigMu.Unlock()
	root, state, err := s.read()
	if err != nil {
		return RoutingSnapshot{}, err
	}
	id := strconv.FormatUint(uint64(user.ID), 10)
	entry := state.Entries[id]
	if entry.Version != version {
		return RoutingSnapshot{}, ErrRoutingConflict
	}
	entry = routingEntry{Policy: policy, Version: version + 1, AppliedVersion: entry.AppliedVersion}
	state.Entries[id] = entry
	state.Revision++
	root["web_user_routing"], err = json.Marshal(state)
	if err == nil {
		err = s.write(root)
	}
	return RoutingSnapshot{Policy: policy, Version: entry.Version, Pending: true}, err
}

// Apply 根据当前数据库身份生成运行配置，成功重启后才标记已应用。
func (s RoutingStore) Apply(users []*User, restart func() error) error {
	serverConfigMu.Lock()
	defer serverConfigMu.Unlock()
	root, state, err := s.read()
	if err != nil {
		return err
	}
	var active map[string]json.RawMessage
	if raw := root["user_routing"]; len(raw) != 0 {
		if err := json.Unmarshal(raw, &active); err != nil {
			return fmt.Errorf("运行中的用户路由格式无效")
		}
	}
	if active == nil {
		active = make(map[string]json.RawMessage)
	}
	// 清理管理端旧快照，已删除用户不会继续占用认证身份。
	for key := range active {
		if strings.HasPrefix(key, "web-user-") {
			delete(active, key)
		}
	}
	seenIdentities := make(map[string]uint)
	for _, user := range users {
		if previous, exists := seenIdentities[user.EncryptPass]; exists {
			return fmt.Errorf("用户 %d 和 %d 使用相同认证身份，无法隔离路由", previous, user.ID)
		}
		seenIdentities[user.EncryptPass] = user.ID
		id := strconv.FormatUint(uint64(user.ID), 10)
		entry, exists := state.Entries[id]
		if !exists {
			continue
		}
		policy, err := ValidateRouting(entry.Policy)
		if err != nil {
			return fmt.Errorf("用户 %d 的路由无效：%w", user.ID, err)
		}
		decoded, err := hex.DecodeString(user.EncryptPass)
		if err != nil || len(decoded) != 28 {
			return fmt.Errorf("用户 %d 的认证身份无效", user.ID)
		}
		// 身份只能来自数据库，页面请求不能提交或更改认证哈希。
		for key, raw := range active {
			if routingIdentity(raw) == user.EncryptPass {
				delete(active, key)
			}
		}
		out := struct {
			// RoutingPolicy 是内核支持的出口及规则字段。
			RoutingPolicy
			// Hash 使用服务端查询到的当前认证哈希。
			Hash string `json:"hash"`
		}{RoutingPolicy: policy, Hash: user.EncryptPass}
		active["web-user-"+id], err = json.Marshal(out)
		if err != nil {
			return err
		}
	}
	root["user_routing"], err = json.Marshal(active)
	if err != nil {
		return err
	}
	if err := s.write(root); err != nil {
		return err
	}
	if err := restart(); err != nil {
		return fmt.Errorf("配置已写入，但服务重启失败，仍有待应用变更：%w", err)
	}
	state.AppliedRevision = state.Revision
	for id, entry := range state.Entries {
		entry.AppliedVersion = entry.Version
		state.Entries[id] = entry
	}
	root["web_user_routing"], err = json.Marshal(state)
	if err != nil {
		return err
	}
	return s.write(root)
}

// routingIdentity 仅在服务端解析已有配置的认证绑定，不返回给浏览器。
func routingIdentity(raw json.RawMessage) string {
	var identity struct {
		// Hash 是已有配置的哈希绑定。
		Hash string `json:"hash"`
		// Password 兼容已有配置的密码绑定。
		Password string `json:"password"`
	}
	if json.Unmarshal(raw, &identity) != nil {
		return ""
	}
	if identity.Hash != "" {
		return strings.ToLower(identity.Hash)
	}
	if identity.Password != "" {
		hash := sha256.Sum224([]byte(identity.Password))
		return fmt.Sprintf("%x", hash)
	}
	return ""
}

// write 将修改后的完整配置编码并通过同目录重命名提交。
func (s RoutingStore) write(root map[string]json.RawMessage) error {
	data, err := json.MarshalIndent(root, "", "    ")
	if err != nil {
		return err
	}
	return writeServerConfig(data, s.path())
}

// writeServerConfig 保持原文件权限并原子替换，避免中途写入留下损坏配置。
func writeServerConfig(data []byte, path string) error {
	if !json.Valid(data) {
		return fmt.Errorf("配置不是有效 JSON")
	}
	mode := os.FileMode(0600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".trojan-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := file.Chmod(mode); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// ApplyUser 仅将一个用户草稿写入运行配置，其他用户草稿保持未应用；失败恢复原运行配置。
func (s RoutingStore) ApplyUser(user *User, users []*User, reload func() error) error {
	serverConfigMu.Lock()
	defer serverConfigMu.Unlock()
	root, state, err := s.read()
	if err != nil {
		return err
	}
	id := strconv.FormatUint(uint64(user.ID), 10)
	entry, exists := state.Entries[id]
	if !exists {
		return fmt.Errorf("当前用户没有待应用草稿，请先保存设置")
	}
	for _, other := range users {
		if other.ID != user.ID && other.EncryptPass == user.EncryptPass {
			return fmt.Errorf("当前用户与其他账号使用相同代理密码，无法安全隔离路由")
		}
	}
	decoded, err := hex.DecodeString(user.EncryptPass)
	if err != nil || len(decoded) != 28 {
		return fmt.Errorf("用户认证身份无效")
	}
	policy, err := ValidateRouting(entry.Policy)
	if err != nil {
		return err
	}
	previous, hadPrevious := root["user_routing"]
	active := map[string]json.RawMessage{}
	if len(previous) > 0 {
		if err = json.Unmarshal(previous, &active); err != nil {
			return fmt.Errorf("运行路由配置无效")
		}
	}
	if active == nil {
		active = make(map[string]json.RawMessage)
	}
	for key, raw := range active {
		if key == "web-user-"+id || routingIdentity(raw) == user.EncryptPass {
			delete(active, key)
		}
	}
	value := struct {
		// RoutingPolicy 是当前用户已校验的草稿。
		RoutingPolicy
		// Hash 只能由服务端从数据库取得。
		Hash string `json:"hash"`
	}{RoutingPolicy: policy, Hash: user.EncryptPass}
	active["web-user-"+id], err = json.Marshal(value)
	if err != nil {
		return err
	}
	root["user_routing"], err = json.Marshal(active)
	if err != nil {
		return err
	}
	if err = s.write(root); err != nil {
		return err
	}
	if err = reload(); err != nil {
		if hadPrevious {
			root["user_routing"] = previous
		} else {
			delete(root, "user_routing")
		}
		if restoreErr := s.write(root); restoreErr != nil {
			return fmt.Errorf("热更新失败且恢复配置失败，请检查服务端配置")
		}
		// 若应答在内核切换后丢失，再发一次请求使内核与恢复文件重新一致。
		reload()
		return fmt.Errorf("热更新未成功确认，原运行配置已恢复，草稿仍保留：%w", err)
	}
	entry.AppliedVersion = entry.Version
	state.Entries[id] = entry
	root["web_user_routing"], err = json.Marshal(state)
	if err != nil {
		return err
	}
	return s.write(root)
}

// SaveAndApply 在同一配置锁下保存并热更新当前用户，失败恢复整个原文件和内核策略。
func (s RoutingStore) SaveAndApply(user *User, users []*User, policy RoutingPolicy, version uint64, reload func() error) (RoutingSnapshot, error) {
	policy, err := ValidateRouting(policy)
	if err != nil {
		return RoutingSnapshot{}, err
	}
	for _, node := range policy.Proxies {
		if node.Type == "auto" {
			return RoutingSnapshot{}, fmt.Errorf("请先完成代理协议识别")
		}
	}
	serverConfigMu.Lock()
	defer serverConfigMu.Unlock()
	original, err := os.ReadFile(s.path())
	if err != nil {
		return RoutingSnapshot{}, err
	}
	root, state, err := s.read()
	if err != nil {
		return RoutingSnapshot{}, err
	}
	id := strconv.FormatUint(uint64(user.ID), 10)
	if state.Entries[id].Version != version {
		return RoutingSnapshot{}, ErrRoutingConflict
	}
	for _, other := range users {
		if other.ID != user.ID && other.EncryptPass == user.EncryptPass {
			return RoutingSnapshot{}, fmt.Errorf("当前用户与其他账号使用相同代理密码，无法隔离路由")
		}
	}
	hash, err := hex.DecodeString(user.EncryptPass)
	if err != nil || len(hash) != 28 {
		return RoutingSnapshot{}, fmt.Errorf("用户认证身份无效")
	}
	active := make(map[string]json.RawMessage)
	if raw := root["user_routing"]; len(raw) > 0 {
		if err = json.Unmarshal(raw, &active); err != nil {
			return RoutingSnapshot{}, fmt.Errorf("运行配置格式无效")
		}
	}
	if active == nil {
		active = make(map[string]json.RawMessage)
	}
	for key, raw := range active {
		if key == "web-user-"+id || routingIdentity(raw) == user.EncryptPass {
			delete(active, key)
		}
	}
	value := struct {
		// RoutingPolicy 是当前用户已经识别协议并校验的配置。
		RoutingPolicy
		// Hash 仅来自服务端数据库，不返回浏览器或上游目标。
		Hash string `json:"hash"`
	}{RoutingPolicy: policy, Hash: user.EncryptPass}
	active["web-user-"+id], err = json.Marshal(value)
	if err != nil {
		return RoutingSnapshot{}, err
	}
	root["user_routing"], err = json.Marshal(active)
	if err != nil {
		return RoutingSnapshot{}, err
	}
	state.Entries[id] = routingEntry{Policy: policy, Version: version + 1, AppliedVersion: version + 1}
	state.Revision++
	root["web_user_routing"], err = json.Marshal(state)
	if err != nil {
		return RoutingSnapshot{}, err
	}
	if err = s.write(root); err != nil {
		return RoutingSnapshot{}, fmt.Errorf("保存失败，配置未生效")
	}
	if err = reload(); err != nil {
		if restoreErr := writeServerConfig(original, s.path()); restoreErr != nil {
			return RoutingSnapshot{}, fmt.Errorf("热更新失败且恢复配置失败，请检查服务器配置")
		}
		// 应答丢失时尽力恢复内核与文件一致，不回退到服务重启。
		reload()
		return RoutingSnapshot{}, fmt.Errorf("热更新失败，原配置已恢复：%w", err)
	}
	return RoutingSnapshot{Policy: policy, Version: version + 1, Pending: false}, nil
}
