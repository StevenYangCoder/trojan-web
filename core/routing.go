package core

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// RoutingProxy 表示与 Trojan-Go 用户路由兼容的落地节点。
type RoutingProxy struct {
	// Name 是当前用户规则引用的唯一名称。
	Name string `json:"name"`
	// Type 接受 socks5、http、https，auto 仅用于保存前自动识别。
	Type string `json:"type"`
	// Server 是上游代理的主机地址。
	Server string `json:"server"`
	// Port 是上游监听端口。
	Port int `json:"port"`
	// Username 是独立于 Trojan 用户的上游账号。
	Username string `json:"username"`
	// Password 是仅用于上游认证的密码。
	Password string `json:"password"`
	// UDP 声明上游支持 UDP ASSOCIATE。
	UDP bool `json:"udp"`
}

// RoutingPolicy 保存一个用户的出口和 Clash 风格有序规则。
type RoutingPolicy struct {
	// Proxies 只属于当前用户，不可引用其他用户节点。
	Proxies []RoutingProxy `json:"proxies"`
	// Rules 从上到下匹配，最后一条必须为 MATCH。
	Rules []string `json:"rules"`
}

// ValidateRouting 校验内核已支持的规则子集并规范化默认直连配置。
func ValidateRouting(policy RoutingPolicy) (RoutingPolicy, error) {
	if len(policy.Proxies) > 64 || len(policy.Rules) > 512 {
		return policy, fmt.Errorf("每个用户最多配置 64 个出口和 512 条规则")
	}
	names := map[string]bool{"DIRECT": true, "REJECT": true}
	for i, p := range policy.Proxies {
		if p.Name == "" || len(p.Name) > 80 || strings.TrimSpace(p.Name) != p.Name || strings.ContainsAny(p.Name, ",\r\n") || names[p.Name] {
			return policy, fmt.Errorf("出口 %d：名称为空、重复或使用了保留名称", i+1)
		}
		if (p.Type != "socks5" && p.Type != "http" && p.Type != "https" && p.Type != "auto") || p.Server == "" || len(p.Server) > 253 || strings.ContainsAny(p.Server, "/ \t\r\n") || p.Port < 1 || p.Port > 65535 {
			return policy, fmt.Errorf("出口 %d：请填写代理主机、有效端口和支持的协议", i+1)
		}
		if len(p.Username) > 255 || len(p.Password) > 255 || (p.Username == "" && p.Password != "") {
			return policy, fmt.Errorf("出口 %d：上游认证信息无效", i+1)
		}
		if p.Type == "http" || p.Type == "https" {
			policy.Proxies[i].UDP = false
		}
		names[p.Name] = true
	}
	if len(policy.Proxies) == 0 && len(policy.Rules) == 0 {
		policy.Rules = []string{"MATCH,DIRECT"}
	}
	if policy.Proxies == nil {
		policy.Proxies = []RoutingProxy{}
	}
	if len(policy.Rules) == 0 {
		return policy, fmt.Errorf("配置出口后，请添加以 MATCH 结尾的规则")
	}
	// 与内核一致，规则必须引用用户自己的出口或内置策略。
	for i, raw := range policy.Rules {
		if len(raw) > 1024 {
			return policy, fmt.Errorf("规则 %d：内容过长", i+1)
		}
		parts := strings.Split(raw, ",")
		for j := range parts {
			parts[j] = strings.TrimSpace(parts[j])
		}
		kind := parts[0]
		if kind == "MATCH" {
			if len(parts) != 2 || !names[parts[1]] || i != len(policy.Rules)-1 {
				return policy, fmt.Errorf("规则 %d：MATCH 必须放在最后并指定有效出口", i+1)
			}
		} else {
			if i == len(policy.Rules)-1 || len(parts) < 3 || len(parts) > 4 || parts[1] == "" || !names[parts[2]] {
				return policy, fmt.Errorf("规则 %d：参数或出口无效，最后一条必须为 MATCH", i+1)
			}
			if len(parts) == 4 && ((kind != "IP-CIDR" && kind != "IP-CIDR6") || parts[3] != "no-resolve") {
				return policy, fmt.Errorf("规则 %d：仅 IP 规则支持 no-resolve", i+1)
			}
			if err := validateRoutingMatcher(kind, parts[1]); err != nil {
				return policy, fmt.Errorf("规则 %d：%w", i+1, err)
			}
		}
		policy.Rules[i] = strings.Join(parts, ",")
	}
	return policy, nil
}

// validateRoutingMatcher 校验一条规则的匹配值，不执行网络解析。
func validateRoutingMatcher(kind, value string) error {
	switch kind {
	case "DOMAIN", "DOMAIN-SUFFIX", "DOMAIN-KEYWORD":
		if strings.TrimSuffix(value, ".") == "" {
			return fmt.Errorf("域名不能为空")
		}
	case "IP-CIDR", "IP-CIDR6":
		ip, _, err := net.ParseCIDR(value)
		if err != nil || (kind == "IP-CIDR") != (ip.To4() != nil) {
			return fmt.Errorf("网段或 IP 地址族不正确")
		}
	case "NETWORK":
		if strings.ToLower(value) != "tcp" && strings.ToLower(value) != "udp" {
			return fmt.Errorf("NETWORK 仅支持 tcp 或 udp")
		}
	case "DST-PORT":
		for _, item := range strings.Split(value, "/") {
			bounds := strings.Split(item, "-")
			if len(bounds) > 2 {
				return fmt.Errorf("端口范围无效")
			}
			first, err := strconv.Atoi(bounds[0])
			if err != nil || first < 1 || first > 65535 {
				return fmt.Errorf("端口必须介于 1 和 65535")
			}
			if len(bounds) == 2 {
				last, err := strconv.Atoi(bounds[1])
				if err != nil || last < first || last > 65535 {
					return fmt.Errorf("端口范围无效")
				}
			}
		}
	default:
		return fmt.Errorf("暂不支持规则类型 %s", kind)
	}
	return nil
}
