package main

import (
	"fmt"

	"slices"

	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/overlay"
)

type StoreCmd struct {
	Add     StoreAddCmd     `cmd:"" help:"Append an existing context directory."`
	Remove  StoreRemoveCmd  `cmd:"" help:"Detach a store by number without deleting files."`
	List    StoreListCmd    `cmd:"" help:"Show store order and conflict policy."`
	Reorder StoreReorderCmd `cmd:"" help:"Specify all store numbers in the new order."`
	Policy  StorePolicyCmd  `cmd:"" help:"Set conflict handling: block or append."`
}
type StoreAddCmd struct {
	Path string `arg:"" type:"path"`
}
type StoreRemoveCmd struct {
	Number int `arg:""`
}
type StoreListCmd struct{}
type StoreReorderCmd struct {
	Numbers []int `arg:""`
}
type StorePolicyCmd struct {
	Policy string `arg:"" enum:"block,append"`
}

func (StoreListCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	fmt.Println("policy:", ctx.entry.Policy())
	for i, p := range ctx.entry.StorePaths() {
		label := ""
		if p == ctx.entry.Store {
			label = " (repository)"
		}
		fmt.Printf("%d  %s%s\n", i+1, p, label)
	}
	return nil
}

func (c StoreAddCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	path, err := overlay.Canonical(c.Path)
	if err != nil {
		return err
	}
	e := ctx.entry
	return mount.ConfigureStores(e.ID, e.StorePaths(), append(e.StorePaths(), path), e.Policy())
}

func (c StoreRemoveCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	e := ctx.entry
	if c.Number < 1 || c.Number > len(e.StorePaths()) {
		return fmt.Errorf("invalid store number %d", c.Number)
	}
	return mount.ConfigureStores(e.ID, e.StorePaths(), slices.Delete(e.StorePaths(), c.Number-1, c.Number), e.Policy())
}

func (c StoreReorderCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	e := ctx.entry
	paths := e.StorePaths()
	order := make([]string, 0, len(paths))
	for _, i := range c.Numbers {
		if i < 1 || i > len(paths) || paths[i-1] == "" {
			return fmt.Errorf("invalid or duplicate store number %d", i)
		}
		order = append(order, paths[i-1])
		paths[i-1] = ""
	}
	if len(order) != len(paths) {
		return fmt.Errorf("specify all %d stores", len(paths))
	}
	return mount.ConfigureStores(e.ID, e.StorePaths(), order, e.Policy())
}

func (c StorePolicyCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	e := ctx.entry
	return mount.ConfigureStores(e.ID, e.StorePaths(), e.StorePaths(), c.Policy)
}
