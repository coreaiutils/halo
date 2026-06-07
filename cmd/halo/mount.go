package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/alexrios/halo/internal/mount"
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
	if err := mount.EngineAvailable(); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(ctx.home, "log"), 0o755); err != nil {
		return err
	}
	logFile, err := os.Create(filepath.Join(ctx.home, "log", ctx.entry.ID+".log"))
	if err != nil {
		return err
	}
	defer logFile.Close()
	c := exec.Command(exe, "__serve", ctx.entry.ID)
	c.Stdout, c.Stderr = logFile, logFile
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // detach from this session
	if err := c.Start(); err != nil {
		return err
	}
	_ = c.Process.Release()
	fmt.Printf("mounted (detached): %s\n", ctx.entry.Mount)
	return nil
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
	server, err := mount.Mount(entry.RealPath, entry.Store, entry.Mount)
	if err != nil {
		return err
	}
	server.Wait() // block until unmounted
	return nil
}
