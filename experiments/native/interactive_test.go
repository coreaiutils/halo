//go:build nativeprobe && (darwin || linux) && cgo

package native

import (
	"bytes"
	"syscall"
	"testing"
	"time"
)

func TestInteractive(t *testing.T) {
	bin := buildHalo(t)
	c := record(t)
	c.register(t, bin, false)
	cmd := c.command(t, bin, "codex")
	cmd.Env = append(cmd.Env, "TERM=xterm-256color", "SHELL=/bin/bash")
	master, slave := terminal(t)
	defer master.Close()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	err := cmd.Start()
	slave.Close()
	must(t, err)
	defer func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); _ = cmd.Wait() }()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var startup bytes.Buffer
		sent := false
		buf := make([]byte, 8192)
		for {
			n, err := master.Read(buf)
			if err != nil {
				return
			}
			if bytes.Contains(buf[:n], []byte("\033[6n")) {
				master.WriteString("\033[1;1R")
			}
			if bytes.Contains(buf[:n], []byte("\033[c")) {
				master.WriteString("\033[?1;2c")
			}
			// Wait for the TUI's idle notification, which can span reads.
			// Send the prompt exactly as a bracketed paste followed by Enter.
			if !sent {
				startup.Write(buf[:n])
				if bytes.Contains(startup.Bytes(), []byte("state=idle:app=codex")) {
					sent = true
					master.WriteString("\033[200~TERMINAL_CANARY\033[201~\r")
				}
			}
		}
	}()
	for i := 0; i < 380; i++ {
		// A background request may include the guidance before the first prompt.
		if s := c.find("TERMINAL_CANARY"); s != "" {
			t.Log(markers(s))
			require(t, s, "PROJECT_CANARY", description)
			return
		}
		select {
		case <-done:
			t.Fatal("terminal closed before the first turn")
		case <-time.After(100 * time.Millisecond):
		}
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	<-done
	t.Fatal("no request containing the interactive prompt")
}
