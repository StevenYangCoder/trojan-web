package web

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"trojan/core"
)

// localCore 只管理本地模式由当前管理端启动的内核进程。
var localCore *coreProcess

// coreChild 保存一次进程运行，关闭 done 后才能读取退出结果。
type coreChild struct {
	// cmd 是当前管理端创建的子进程。
	cmd *exec.Cmd
	// done 在 Wait 回收进程后关闭。
	done chan struct{}
	// err 是进程退出结果。
	err error
}

// coreProcess 串行化当前本地内核的启动、重启和回收。
type coreProcess struct {
	// mu 保护进程替换。
	mu sync.Mutex
	// binary 是内核可执行文件。
	binary string
	// config 是独立的配置文件路径。
	config string
	// address 是启动后应监听的回环地址。
	address string
	// child 是当前由本对象拥有的进程。
	child *coreChild
}

// Restart 先回收旧进程，再启动读取新配置的内核。
func (p *coreProcess) Restart(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd := exec.Command(p.binary, "-config", p.config)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动本地内核失败：%w", err)
	}
	child := &coreChild{cmd: cmd, done: make(chan struct{})}
	p.child = child
	go func() { child.err = cmd.Wait(); close(child.done) }()

	// 监听成功才报告应用完成，失败时回收刚创建的进程。
	ready, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-child.done:
			p.child = nil
			return fmt.Errorf("本地内核提前退出：%v", child.err)
		case <-ready.Done():
			p.stop()
			return fmt.Errorf("本地内核未就绪：%w", ready.Err())
		case <-ticker.C:
			conn, err := (&net.Dialer{Timeout: 100 * time.Millisecond}).DialContext(ready, "tcp", p.address)
			if err == nil {
				conn.Close()
				return nil
			}
		}
	}
}

// stop 在持锁状态下停止自己创建的进程，不触碰系统服务或其他程序。
func (p *coreProcess) stop() {
	if p.child == nil {
		return
	}
	child := p.child
	select {
	case <-child.done:
	default:
		child.cmd.Process.Signal(os.Interrupt)
		select {
		case <-child.done:
		case <-time.After(2 * time.Second):
			child.cmd.Process.Kill()
			<-child.done
		}
	}
	p.child = nil
}

// Close 回收本地内核，允许重复调用。
func (p *coreProcess) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stop()
}

// runLocal 只监听回环地址，并在管理端退出时回收本地内核。
func runLocal(handler http.Handler, host string, port int, ssl bool) error {
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("本地模式只允许监听回环 IP 地址")
	}
	cfg := core.GetConfig()
	if cfg == nil {
		return fmt.Errorf("无法读取本地内核配置")
	}
	coreIP := net.ParseIP(cfg.LocalAddr)
	if coreIP == nil || !coreIP.IsLoopback() {
		return fmt.Errorf("本地内核也必须监听回环地址")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := checkRoutingEngine(ctx); err != nil {
		return err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort(host, fmt.Sprint(port)))
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := localCore.Restart(ctx); err != nil {
		return err
	}
	defer localCore.Close()
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	done := make(chan error, 1)
	go func() {
		if ssl {
			done <- server.ServeTLS(listener, cfg.SSl.Cert, cfg.SSl.Key)
		} else {
			done <- server.Serve(listener)
		}
	}()
	fmt.Printf("本地设置页：http://%s/routing\n", listener.Addr())
	select {
	case err := <-done:
		if err != http.ErrServerClosed {
			return err
		}
	case <-ctx.Done():
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		return server.Shutdown(shutdown)
	}
	return nil
}
