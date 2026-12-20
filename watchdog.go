package main

import (
	"os/exec"
	"runtime"
	"sync"
	"time"
)

type IdleWatchdog struct {
	mu      sync.Mutex
	timeout time.Duration
	timer   *time.Timer
	onIdle  func()
}

func NewIdleWatchdog(timeout time.Duration, onIdle func()) *IdleWatchdog {
	w := &IdleWatchdog{
		timeout: timeout,
		onIdle:  onIdle,
	}
	w.timer = time.AfterFunc(timeout, onIdle)
	return w
}

func (w *IdleWatchdog) Touch() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.timer.Stop() {
		select {
		case <-w.timer.C:
		default:
		}
	}
	w.timer.Reset(w.timeout)
}

func (w *IdleWatchdog) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.timer.Stop()
}

func openBrowser(targetURL string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		cmd = exec.Command("xdg-open", targetURL)
	case "darwin":
		cmd = exec.Command("open", targetURL)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL)
	default:
		return nil
	}
	return cmd.Start()
}
