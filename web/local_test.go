package web

import (
	"context"
	"net/http"
	"os/exec"
	"testing"
	"time"
)

// TestLocalModeRejectsPublicListener 验证本地模式不能意外暴露到公网。
func TestLocalModeRejectsPublicListener(t *testing.T) {
	for _, host := range []string{"0.0.0.0", "::", "192.168.10.11"} {
		if err := runLocal(http.NotFoundHandler(), host, 0, false); err == nil {
			t.Fatalf("public listener accepted: %s", host)
		}
	}
}

// TestLocalCoreCancelledStart 验证已取消的启动不创建任何子进程。
func TestLocalCoreCancelledStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	process := &coreProcess{binary: "/does-not-exist"}
	if err := process.Restart(ctx); err != context.Canceled || process.child != nil {
		t.Fatalf("cancelled start created child: %v", err)
	}
}

// TestLocalCoreCloseReapsChild 验证关闭和重复关闭会回收自己创建的进程。
func TestLocalCoreCloseReapsChild(t *testing.T) {
	binary, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip("sleep is unavailable")
	}
	cmd := exec.Command(binary, "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	child := &coreChild{cmd: cmd, done: make(chan struct{})}
	go func() { child.err = cmd.Wait(); close(child.done) }()
	process := &coreProcess{child: child}
	defer process.Close()
	process.Close()
	process.Close()
	select {
	case <-child.done:
	case <-time.After(time.Second):
		t.Fatal("child was not reaped")
	}
}
