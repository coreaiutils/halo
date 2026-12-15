package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
)

// MountCmd mounts the union and leaves it running detached from this session.
type MountCmd struct{}

func (MountCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	if mount.Mounted(ctx.entry.Mount) {
		fmt.Printf("already mounted: %s\n", ctx.entry.Mount)
		return nil
	}
	if _, err := overlay.Build(ctx.entry); err != nil {
		return err
	}
	if err := mount.EngineAvailable(); err != nil {
		return err
	}
	if _, _, _, err := entrySurface(ctx.entry); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(ctx.home, "log"), 0o755); err != nil {
		return err
	}
	logPath := filepath.Join(ctx.home, "log", ctx.entry.ID+".log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()
	// Readiness pipe: the child inherits the write end as fd 3 and signals on it
	// once the mount is actually up (or failed). This is a real handshake rather
	// than a timed poll, so slow FUSE startup can't be mistaken for failure.
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	defer pr.Close()
	c := exec.Command(exe, "__serve", ctx.entry.ID)
	c.Stdout, c.Stderr = logFile, logFile
	c.ExtraFiles = []*os.File{pw}                      // becomes fd 3 in the child
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // detach from this session
	if err := c.Start(); err != nil {
		pw.Close()
		return err
	}
	// Drop the parent's write end so our read sees EOF if the child dies without
	// signaling. The child keeps its own inherited copy.
	pw.Close()
	_ = c.Process.Release()

	// Generous backstop only: a wedged child must not hang the CLI forever. The
	// signal below, not this deadline, is the primary success/fail decision.
	_ = pr.SetReadDeadline(time.Now().Add(30 * time.Second))
	buf := make([]byte, 256)
	n, _ := pr.Read(buf)
	line := strings.TrimSpace(string(buf[:n]))
	if strings.HasPrefix(line, "ok") {
		fmt.Printf("mounted (detached): %s\n", ctx.entry.Mount)
		return nil
	}
	// No "ok" signal (explicit error, EOF, or 30s timeout). Consult the kernel
	// before declaring failure: a slow child may have mounted just after we gave
	// up, and the mount is what the user actually cares about.
	if mount.Mounted(ctx.entry.Mount) {
		fmt.Printf("mounted (detached): %s\n", ctx.entry.Mount)
		return nil
	}
	if msg, ok := strings.CutPrefix(line, "err:"); ok {
		return fmt.Errorf("mount failed: %s; see %s", strings.TrimSpace(msg), logPath)
	}
	return fmt.Errorf("mount did not come up; see %s", logPath)
}

// UmountCmd tears down the current repo's mount.
type UmountCmd struct{}

func (UmountCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	if !mount.Mounted(ctx.entry.Mount) {
		fmt.Printf("not mounted: %s\n", ctx.entry.Mount)
		return nil
	}
	if err := mount.Umount(ctx.entry.Mount); err != nil {
		return err
	}
	fmt.Printf("unmounted: %s\n", ctx.entry.Mount)
	return nil
}

// ServeCmd is the hidden blocking server backing a detached `halo mount`.
type ServeCmd struct {
	ID string `arg:"" help:"repo id to serve."`
}

func (c *ServeCmd) Run() error {
	reg, err := registry.Load()
	if err != nil {
		return err
	}
	entry, ok := reg.Entries[c.ID]
	if !ok {
		return fmt.Errorf("unknown id %q", c.ID)
	}
	// fd 3 is the readiness pipe handed down by MountCmd. When __serve is run
	// manually it's an invalid fd; signal() then writes to a dead handle, which
	// we deliberately ignore so manual use stays harmless.
	ready := os.NewFile(3, "ready")
	signal := func(msg string) {
		if ready == nil {
			return
		}
		_, _ = ready.WriteString(msg)
		ready.Close() // never leave fd 3 open: the parent's read must complete
		ready = nil
	}
	managed, mountProjs, _, err := entrySurface(entry)
	if err != nil {
		signal(fmt.Sprintf("err: %v\n", err))
		return err
	}
	server, err := mount.Mount(entry, managed, mountProjs)
	if err != nil {
		signal(fmt.Sprintf("err: %v\n", err))
		return err
	}
	signal("ok\n")
	server.Wait() // block until unmounted
	return nil
}
