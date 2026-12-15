package main

import (
	"github.com/alexrios/halo/internal/desktop"
)

// UICmd launches the native Halo desktop application.
type UICmd struct{}

// Run starts the native desktop UI window.
func (c *UICmd) Run() error {
	return desktop.Run(desktop.NewService(""))
}
