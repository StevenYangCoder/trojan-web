package web

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
	"trojan/core"
)

// probeSOCKSFixture 构造真正执行握手、账号认证及 CONNECT 的本机 SOCKS5 代理。
func probeSOCKSFixture(t *testing.T, destination string, authenticated bool) (core.RoutingProxy, <-chan string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	requested := make(chan string, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		connection.SetDeadline(time.Now().Add(5 * time.Second))
		header := make([]byte, 2)
		if _, err = io.ReadFull(connection, header); err != nil {
			return
		}
		methods := make([]byte, int(header[1]))
		if _, err = io.ReadFull(connection, methods); err != nil {
			return
		}
		method := byte(0)
		if authenticated {
			method = 2
		}
		if _, err = connection.Write([]byte{5, method}); err != nil {
			return
		}
		if authenticated {
			if _, err = io.ReadFull(connection, header); err != nil {
				return
			}
			user := make([]byte, int(header[1]))
			if _, err = io.ReadFull(connection, user); err != nil {
				return
			}
			if _, err = io.ReadFull(connection, header[:1]); err != nil {
				return
			}
			password := make([]byte, int(header[0]))
			if _, err = io.ReadFull(connection, password); err != nil {
				return
			}
			if string(user) != "upstream" || string(password) != "private-test-password" {
				connection.Write([]byte{1, 1})
				return
			}
			connection.Write([]byte{1, 0})
		}
		request := make([]byte, 4)
		if _, err = io.ReadFull(connection, request); err != nil {
			return
		}
		var host string
		switch request[3] {
		case 1:
			address := make([]byte, 4)
			if _, err = io.ReadFull(connection, address); err != nil {
				return
			}
			host = net.IP(address).String()
		case 3:
			if _, err = io.ReadFull(connection, header[:1]); err != nil {
				return
			}
			address := make([]byte, int(header[0]))
			if _, err = io.ReadFull(connection, address); err != nil {
				return
			}
			host = string(address)
		case 4:
			address := make([]byte, 16)
			if _, err = io.ReadFull(connection, address); err != nil {
				return
			}
			host = net.IP(address).String()
		default:
			return
		}
		if _, err = io.ReadFull(connection, header); err != nil {
			return
		}
		requested <- net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(header))))
		upstream, err := net.DialTimeout("tcp", destination, time.Second)
		if err != nil {
			connection.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})
			return
		}
		defer upstream.Close()
		connection.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
		go io.Copy(upstream, connection)
		io.Copy(connection, upstream)
	}()
	port := listener.Addr().(*net.TCPAddr).Port
	node := core.RoutingProxy{Name: "draft", Type: "socks5", Server: "127.0.0.1", Port: port}
	if authenticated {
		node.Username = "upstream"
		node.Password = "private-test-password"
	}
	return node, requested
}

// TestProxyProbeUsesSOCKSAndTLS 验证真实 SOCKS5 握手与认证，远端 DNS 及 HTTPS 请求不携带用户标识。
func TestProxyProbeUsesSOCKSAndTLS(t *testing.T) {
	for _, authenticated := range []bool{false, true} {
		t.Run(strconv.FormatBool(authenticated), func(t *testing.T) {
			seen := make(chan http.Header, 1)
			target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { seen <- r.Header.Clone(); w.WriteHeader(204) }))
			defer target.Close()
			node, requested := probeSOCKSFixture(t, target.Listener.Addr().String(), authenticated)
			roots := x509.NewCertPool()
			roots.AddCert(target.Certificate())
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			result := probeRoutingProxy(ctx, node, "https://example.com/generate_204", &tls.Config{RootCAs: roots})
			if !result.OK {
				t.Fatalf("代理 HTTPS 测试失败：%+v", result)
			}
			if address := <-requested; address != "example.com:443" {
				t.Fatalf("目标未通过 SOCKS5 发送：%s", address)
			}
			headers := <-seen
			for _, key := range []string{"Authorization", "Proxy-Authorization", "Cookie", "X-User", "X-Forwarded-For"} {
				if headers.Get(key) != "" {
					t.Fatalf("泄露请求身份：%s", key)
				}
			}
		})
	}
}

// TestProxyProbeDoesNotTrustBadCertificates 验证代理可连接时仍执行 HTTPS 证书校验。
func TestProxyProbeDoesNotTrustBadCertificates(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer target.Close()
	node, _ := probeSOCKSFixture(t, target.Listener.Addr().String(), false)
	result := probeRoutingProxy(context.Background(), node, "https://example.com/generate_204", nil)
	if result.OK || result.Stage != "https" {
		t.Fatalf("未拒绝无信任证书：%+v", result)
	}
}

// TestProxyProbeRejectsCredentialsWithoutLeaks 验证认证失败不会回显上游密码。
func TestProxyProbeRejectsCredentialsWithoutLeaks(t *testing.T) {
	node, _ := probeSOCKSFixture(t, "127.0.0.1:1", true)
	node.Password = "do-not-expose-this-password"
	result := probeRoutingProxy(context.Background(), node, proxyProbeTarget, nil)
	data, _ := json.Marshal(result)
	if result.OK || result.Stage != "proxy" || strings.Contains(string(data), node.Password) {
		t.Fatalf("认证失败处理错误：%s", data)
	}
}

// TestProxyProbeDoesNotFollowRedirect 验证测试目标不会经重定向访问其他地址。
func TestProxyProbeDoesNotFollowRedirect(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://127.0.0.1/private")
		w.WriteHeader(302)
	}))
	defer target.Close()
	node, _ := probeSOCKSFixture(t, target.Listener.Addr().String(), false)
	roots := x509.NewCertPool()
	roots.AddCert(target.Certificate())
	result := probeRoutingProxy(context.Background(), node, "https://example.com/check", &tls.Config{RootCAs: roots})
	if result.OK || result.Stage != "http" || !strings.Contains(result.Message, "302") {
		t.Fatalf("不应跟随重定向：%+v", result)
	}
}

// TestProxyProbeRequestOwnership 验证草稿测试需要本人权限且不保存节点、不重启服务。
func TestProxyProbeRequestOwnership(t *testing.T) {
	router, h, restarts := routingFixture(t)
	original, err := os.ReadFile(h.store.Path)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	h.probeProxy = func(ctx context.Context, node core.RoutingProxy) proxyProbeResult {
		calls++
		return proxyProbeResult{OK: true, Stage: "complete", Target: proxyProbeTarget}
	}
	valid := `{"proxy":{"type":"socks5","server":"192.0.2.1","port":1080,"username":"upstream","password":"private-test-password"}}`
	for _, test := range []struct {
		// actor 是经过测试认证层确认的当前用户。
		actor string
		// query 是待测试的用户选择参数。
		query string
		// body 是未保存的代理参数。
		body string
		// code 是接口应返回的状态。
		code int
	}{{"alice", "", valid, 200}, {"bob", "?username=alice", valid, 403}, {"", "", valid, 401}, {"admin", "?username=alice", valid, 200}, {"alice", "", `{"proxy":{"type":"unknown","server":"192.0.2.1","port":1080}}`, 422}, {"alice", "", `{"proxy":{},"url":"http://127.0.0.1"}`, 400}} {
		response := routingRequestForTest(router, test.actor, "POST", "/trojan/user/routing/test-proxy"+test.query, test.body)
		if response.Code != test.code {
			t.Fatalf("状态错误：%d %s", response.Code, response.Body)
		}
		if strings.Contains(response.Body.String(), "private-test-password") {
			t.Fatal("响应泄露凭据")
		}
	}
	if calls != 2 || *restarts != 0 {
		t.Fatal("测试调用权限或重启行为错误")
	}
	current, err := os.ReadFile(h.store.Path)
	if err != nil || string(current) != string(original) {
		t.Fatal("测试保存了配置")
	}
}
