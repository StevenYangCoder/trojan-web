package cmd

import (
	"fmt"
	"github.com/spf13/cobra"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

// fallbackHandler 只返回固定页面，不读取磁盘、配置、账号或管理接口。
func fallbackHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	fmt.Fprint(w, "<!doctype html><html><head><title>Welcome</title></head><body><h1>Welcome</h1></body></html>\n")
}

// notifyFallbackReady 在监听成功后通知 systemd，保证内核启动时回落目标已经可用。
func notifyFallbackReady() error {
	socket := os.Getenv("NOTIFY_SOCKET")
	if socket == "" {
		return nil
	}
	connection, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: socket, Net: "unixgram"})
	if err != nil {
		return fmt.Errorf("连接 systemd 就绪通知失败：%w", err)
	}
	defer connection.Close()
	if _, err = connection.Write([]byte("READY=1")); err != nil {
		return fmt.Errorf("发送 systemd 就绪通知失败：%w", err)
	}
	return nil
}

// newFallbackCommand 创建只监听本机的回落 HTTP 服务，与管理端路由完全隔离。
func newFallbackCommand() *cobra.Command {
	var host string
	var port int
	command := &cobra.Command{Use: "fallback", Short: "启动仅本机可访问的固定 HTTP 回落页面", Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, args []string) error {
			ip := net.ParseIP(host)
			if ip == nil || !ip.IsLoopback() || port < 1 || port > 65535 {
				return fmt.Errorf("回落页面只能监听有效的本机回环 IP 和端口")
			}
			listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
			if err != nil {
				return err
			}
			defer listener.Close()
			if err = notifyFallbackReady(); err != nil {
				return err
			}
			server := &http.Server{Handler: http.HandlerFunc(fallbackHandler), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
			return server.Serve(listener)
		},
	}
	command.Flags().StringVar(&host, "host", "127.0.0.1", "仅允许本机回环 IP")
	command.Flags().IntVar(&port, "port", 18080, "回落页面端口")
	return command
}

// init 注册回落页面服务入口。
func init() { rootCmd.AddCommand(newFallbackCommand()) }
