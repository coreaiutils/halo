package desktop

import (
	"fmt"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/overlay"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) repoSettingsTab(id string) {
	c := ui.Current()
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(func() string {
			r, _ := findRepoByID(a.repos.Get(), id)
			return fmt.Sprintf("%t/%s/%s", r.Mounted, r.Policy, strings.Join(r.Stores, "\x00"))
		}, func(_ string) {
			r, ok := findRepoByID(a.repos.Peek(), id)
			if !ok {
				return
			}
			failure := ui.NewSignal("")
			report := func(err error) { c.Post(func() { failure.Set(err.Error()) }) }
			save := func(paths []string, policy string) {
				go func() {
					if err := mount.ConfigureStores(id, r.Stores, paths, policy); err != nil {
						report(err)
						return
					}
					c.Post(func() { failure.Set(""); a.refreshAll(c, nil) })
				}()
			}
			ui.Column().Style(s.Width(s.Fill), s.Padding(SpaceLG), s.Gap(SpaceMD)).Children(func() {
				ui.Text("Conflict policy").Style(sectionTitleStyle)
				ui.Row().Style(s.Gap(SpaceSM)).Children(func() {
					for _, policy := range []string{overlay.Block, overlay.Append} {
						label := "Block"
						if policy == overlay.Append {
							label = "Append Markdown"
						}
						ui.Button(label).Disabled(func() bool { return r.Mounted || r.Policy == policy }).OnClick(func() { save(r.Stores, policy) }).Style(secondaryButtonStyle, s.When(func() bool { return r.Policy == policy }, primaryButtonStyle))
					}
				})
				ui.Text("Stores in reading order").Style(sectionTitleStyle)
				if r.Mounted {
					ui.Text("Unmount to change settings.").Style(mutedTextStyle)
				}
				if len(r.Stores) > 1 {
					ui.Text("Read-only overlay. Open a store to edit its files.").Style(mutedTextStyle)
				}
				ui.Show(func() bool { return failure.Get() != "" }, func() { ui.Text(failure.Get).Style(s.Width(s.Fill), s.FontSize(TypeSM)) })
				for i, path := range r.Stores {
					ui.Column().Style(cardStyle, s.Width(s.Fill), s.Padding(SpaceMD), s.Gap(SpaceSM)).Children(func() {
						ui.Text(fmt.Sprintf("%d. %s", i+1, shortenPath(path))).Style(monoTextStyle, s.Width(s.Fill))
						ui.Row().Style(s.Gap(SpaceSM)).Children(func() {
							ui.Button("Open").OnClick(func() {
								go func() {
									tool := "xdg-open"
									if runtime.GOOS == "darwin" {
										tool = "open"
									}
									if err := exec.Command(tool, path).Run(); err != nil {
										report(err)
									}
								}()
							}).Style(secondaryButtonStyle)
							move := func(j int) {
								paths := slices.Clone(r.Stores)
								paths[i], paths[j] = paths[j], paths[i]
								save(paths, r.Policy)
							}
							ui.Button("Up").Disabled(func() bool { return r.Mounted || i == 0 }).OnClick(func() { move(i - 1) }).Style(secondaryButtonStyle)
							ui.Button("Down").Disabled(func() bool { return r.Mounted || i == len(r.Stores)-1 }).OnClick(func() { move(i + 1) }).Style(secondaryButtonStyle)
							if path != r.Store {
								ui.Button("Remove").Disabled(func() bool { return r.Mounted }).OnClick(func() { save(slices.Delete(slices.Clone(r.Stores), i, i+1), r.Policy) }).Style(secondaryButtonStyle)
							}
						})
					})
				}
				ui.Button("Add Store").Disabled(func() bool { return r.Mounted }).OnClick(func() {
					go func() {
						paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "Select Context Store", Directory: true})
						if err != nil {
							report(err)
							return
						}
						if len(paths) == 0 {
							return
						}
						path, err := overlay.Canonical(paths[0])
						if err != nil {
							report(err)
							return
						}
						save(append(slices.Clone(r.Stores), path), r.Policy)
					}()
				}).Style(primaryButtonStyle)
			})
		})
	})
}
