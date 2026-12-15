package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	navRepos  = "repos"
	navSkills = "skills"
	navDoctor = "doctor"
)

// App holds reactive UI state and coordinates asynchronous calls to Service.
type App struct {
	svc *Service
	win *mygo.Window

	// Top-level navigation and appearance.
	sidebarWidth     *ui.Signal[float32]
	nav              *ui.Signal[string]
	themeIdx         *ui.Signal[int] // 0: System, 1: Light, 2: Dark
	busy             *ui.Signal[bool]
	mobileShowDetail *ui.Signal[bool]

	// Repositories state.
	repos          *ui.Signal[[]RepoSummary]
	repoSearch     *ui.Signal[string]
	filteredRepos  *ui.Memo[[]RepoSummary]
	selectedRepoID *ui.Signal[string]
	repoListWidth  *ui.Signal[float32]
	repoTab        *ui.Signal[int] // 0: Overview, 1: AGENTS.md, 2: Store, 3: Skills, 4: Settings

	// Selected repository detail state.
	guidanceDoc    *ui.Signal[GuidanceDoc]
	guidanceDraft  *ui.Signal[string]
	guidanceSaved  *ui.Signal[string]
	guidanceDirty  *ui.Memo[bool]
	savingGuidance *ui.Signal[bool]
	mountBusy      *ui.Signal[bool]
	storeFiles     *ui.Signal[[]StoreEntry]
	repoSkills     *ui.Signal[[]AgentSkillsReport]

	// Global skills and doctor state.
	globalSkills  *ui.Signal[[]AgentSkillsReport]
	skillsLoading *ui.Signal[bool]
	doctorReport  *ui.Signal[DoctorReport]
	doctorLoaded  *ui.Signal[bool]
	doctorLoading *ui.Signal[bool]

	// Add Repository dialog state.
	addRepoOpen  *ui.Signal[bool]
	addRepoPath  *ui.Signal[string]
	addRepoError *ui.Signal[string]
	addRepoBusy  *ui.Signal[bool]

	// pendingSkillFocus stores "agent\x00skill" when a focused skill ui.Switch
	// is toggled so focus is restored after ui.For remounts the agent card.
	pendingSkillFocus string

	// initialLoaded prevents duplicate startup loads when tests pre-populate
	// via LoadSync().
	initialLoaded bool
}

// NewApp constructs a Halo desktop UI state container backed by svc.
func NewApp(svc *Service) *App {
	if svc == nil {
		svc = NewService("")
	}
	a := &App{
		svc:              svc,
		sidebarWidth:     ui.NewSignal[float32](SidebarWidthDefault),
		nav:              ui.NewSignal(navRepos),
		themeIdx:         ui.NewSignal(0),
		busy:             ui.NewSignal(false),
		mobileShowDetail: ui.NewSignal(false),
		repos:            ui.NewSignalFunc[[]RepoSummary](nil, nil),
		repoSearch:       ui.NewSignal(""),
		selectedRepoID:   ui.NewSignal(""),
		repoListWidth:    ui.NewSignal[float32](RepoListWidthDefault),
		repoTab:          ui.NewSignal(0),
		guidanceDoc:      ui.NewSignal(GuidanceDoc{}),
		guidanceDraft:    ui.NewSignal(""),
		guidanceSaved:    ui.NewSignal(""),
		savingGuidance:   ui.NewSignal(false),
		mountBusy:        ui.NewSignal(false),
		storeFiles:       ui.NewSignalFunc[[]StoreEntry](nil, nil),
		repoSkills:       ui.NewSignalFunc[[]AgentSkillsReport](nil, nil),
		globalSkills:     ui.NewSignalFunc[[]AgentSkillsReport](nil, nil),
		skillsLoading:    ui.NewSignal(false),
		doctorReport:     ui.NewSignalFunc(DoctorReport{}, nil),
		doctorLoaded:     ui.NewSignal(false),
		doctorLoading:    ui.NewSignal(false),
		addRepoOpen:      ui.NewSignal(false),
		addRepoPath:      ui.NewSignal(""),
		addRepoError:     ui.NewSignal(""),
		addRepoBusy:      ui.NewSignal(false),
	}
	a.filteredRepos = ui.NewMemoFunc(func() []RepoSummary {
		all := a.repos.Get()
		q := strings.ToLower(strings.TrimSpace(a.repoSearch.Get()))
		if q == "" {
			return all
		}
		out := make([]RepoSummary, 0, len(all))
		for _, r := range all {
			if strings.Contains(strings.ToLower(r.Name), q) ||
				strings.Contains(strings.ToLower(r.RealPath), q) {
				out = append(out, r)
			}
		}
		return out
	}, nil)
	a.guidanceDirty = ui.NewMemo(func() bool {
		return a.guidanceDraft.Get() != a.guidanceSaved.Get()
	})
	return a
}

// Run launches the native Halo desktop window and blocks until it exits.
func Run(svc *Service) error {
	app := NewApp(svc)
	mygo.App.WhenReady(func() {
		app.win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Halo",
			Width:     1100,
			Height:    720,
			MinWidth:  390,
			MinHeight: 520,
			StateKey:  "main",
			Content:   ui.View(app.View),
		})
	})
	return mygo.App.Run()
}

// LoadSync synchronously populates repositories, selected repo details, global
// skills, and doctor diagnostics. Useful for deterministic headless tests and
// screenshot rendering before mounting View.
func (a *App) LoadSync() error {
	repos, err := a.svc.ListRepos()
	if err != nil {
		return err
	}
	a.repos.Set(repos)

	sel := a.selectedRepoID.Peek()
	if !hasRepoID(repos, sel) {
		if len(repos) > 0 {
			sel = repos[0].ID
		} else {
			sel = ""
		}
		a.selectedRepoID.Set(sel)
	}

	if sel != "" {
		if repo, ok := findRepoByID(repos, sel); ok {
			if doc, err := a.svc.ReadGuidance(sel); err == nil {
				a.guidanceDoc.Set(doc)
				a.guidanceDraft.Set(doc.Content)
				a.guidanceSaved.Set(doc.Content)
			}
			if files, err := a.svc.ListStoreFiles(sel); err == nil {
				a.storeFiles.Set(files)
			}
			if sk, err := a.svc.ListSkills(repo.RealPath); err == nil {
				a.repoSkills.Set(sk)
			}
		}
	}

	if sk, err := a.svc.ListSkills(""); err == nil {
		a.globalSkills.Set(sk)
	}
	if docRep, err := a.svc.Doctor(); err == nil {
		a.doctorReport.Set(docRep)
		a.doctorLoaded.Set(true)
	}
	a.initialLoaded = true
	return nil
}

// View builds the root native UI tree. It runs once on the main thread; all
// reactive updates flow through signals, memos, Watch, Show, For, and DynamicOn.
func (a *App) View() {
	c := ui.Current()
	isCompact := ui.NewMemo(func() bool {
		return c.Size().Get().Width < BreakpointCompact
	})

	// Apply manual theme overrides reactively when the theme segmented control changes.
	ui.Watch(a.themeIdx.Get, func(idx, _ int) {
		switch idx {
		case 1:
			c.SetTheme(ui.LightTheme())
		case 2:
			c.SetTheme(ui.DarkTheme())
		default:
			c.SetTheme(nil)
		}
	})

	// Reload per-repo details whenever the selected repository changes.
	ui.Watch(a.selectedRepoID.Get, func(id, prev string) {
		// A preloaded document already has its store listing. A second
		// asynchronous read could overwrite edits made during the initial frame.
		if id == "" || id == prev || (prev == "" && a.guidanceDoc.Peek().RepoID == id) {
			return
		}
		a.loadRepoDetails(c, id)
	})

	// Clear any pending skill switch focus restoration when switching views/tabs.
	ui.Watch(a.nav.Get, func(_, _ string) {
		a.pendingSkillFocus = ""
	})
	ui.Watch(a.repoTab.Get, func(_, _ int) {
		a.pendingSkillFocus = ""
	})

	// Keep the Add Repository dialog open while a submission is in flight.
	ui.Watch(a.addRepoOpen.Get, func(open, _ bool) {
		if !open && a.addRepoBusy.Peek() {
			a.addRepoOpen.Set(true)
		}
	})

	// Kick off initial background data load on mount unless already preloaded.
	if !a.initialLoaded {
		a.initialLoaded = true
		c.Post(func() {
			a.refreshAll(c, nil)
		})
	}

	ui.DynamicOn(isCompact.Get, func(compact bool) {
		if compact {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Height(s.Fill),
				s.Background(ColorBg),
			).Children(func() {
				a.compactHeaderView()
				a.compactNavBar()
				ui.Box().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					a.mainContentView(true)
				})
			})
			return
		}

		ui.Split(a.sidebarWidth, a.sidebarView, func() {
			a.mainContentView(false)
		}).
			Limits(ui.SplitLimits{
				FirstMin:  SidebarWidthMin,
				FirstMax:  SidebarWidthMax,
				SecondMin: RepoDetailWidthMin,
			}).
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(ColorBg))
	})

	a.addRepoDialog(c, isCompact)
}

func (a *App) sidebarView() {
	c := ui.Current()

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(ColorSurface),
	).Children(func() {
		// Brand header.
		ui.Row().Style(s.Padding(SpaceLG, SpaceLG, SpaceMD, SpaceLG), s.Align(s.Center), s.Gap(SpaceSM)).Children(func() {
			ui.Box().Style(
				s.Width(SpaceSM),
				s.Height(SpaceSM),
				s.Radius(RadiusPill),
				s.Background(ColorAccent),
				s.NoShrink(true),
			)
			ui.Text("Halo").Style(
				s.FontSize(TypeMD),
				s.FontWeight(s.Bold),
				s.TextColor(ColorText),
			)
		})

		// Primary navigation sidebar.
		ui.Sidebar(a.nav, func() {
			ui.SidebarItem(navRepos, nil, "Repositories").Children(func() {
				ui.Text(func() string {
					return fmt.Sprint(len(a.repos.Get()))
				}).Style(mutedTextStyle)
			})
			ui.SidebarItem(navSkills, nil, "Skills")
			ui.SidebarItem(navDoctor, nil, "Doctor")
		}).Label("Navigation").FocusRingOffset(-2).Style(s.Width(s.Fill), s.Grow(1), s.Background(ColorSurface))

		// Bottom controls: Theme segmented control & Refresh button.
		ui.Divider().Style(dividerStyle)
		ui.Column().Style(s.Padding(SpaceMD, SpaceLG, SpaceLG, SpaceLG), s.Gap(SpaceSM)).Children(func() {
			ui.Segmented(a.themeIdx, "System", "Light", "Dark").
				FillEqually().
				Label("Theme").
				Style(s.Width(s.Fill), s.FontSize(TypeXS))
			var refreshBtn ui.Element
			refreshBtn = ui.Button(func() string {
				if a.busy.Get() {
					return "Refreshing..."
				}
				return "Refresh"
			}).Label("Refresh").
				Disabled(a.busy).
				OnClick(func() {
					wasFocused := refreshBtn.Focused()
					a.refreshAll(c, func() {
						if wasFocused {
							refreshBtn.Focus(ui.FocusOptions{FocusVisible: true})
						}
					})
				}).
				Style(secondaryButtonStyle, s.Width(s.Fill))
		})
	})
}

func (a *App) compactHeaderView() {
	c := ui.Current()

	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(ColorSurface),
		s.Padding(SpaceSM, SpaceLG),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(SpaceSM),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.NoShrink(true)).Children(func() {
			ui.Box().Style(
				s.Width(SpaceSM),
				s.Height(SpaceSM),
				s.Radius(RadiusPill),
				s.Background(ColorAccent),
				s.NoShrink(true),
			)
			ui.Text("Halo").Style(
				s.FontSize(TypeMD),
				s.FontWeight(s.Bold),
				s.TextColor(ColorText),
			)
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.NoShrink(true)).Children(func() {
			ui.Segmented(a.themeIdx, "Auto", "Light", "Dark").
				Label("Theme").
				Style(s.FontSize(TypeXS))
			var refreshBtn ui.Element
			refreshBtn = ui.Button(func() string {
				if a.busy.Get() {
					return "..."
				}
				return "Refresh"
			}).Label("Refresh").
				Disabled(a.busy).
				OnClick(func() {
					wasFocused := refreshBtn.Focused()
					a.refreshAll(c, func() {
						if wasFocused {
							refreshBtn.Focus(ui.FocusOptions{FocusVisible: true})
						}
					})
				}).
				Style(secondaryButtonStyle, s.FontSize(TypeXS), s.Padding(SpaceXS, SpaceSM), s.NoShrink(true))
		})
	})
	ui.Divider().Style(dividerStyle)
}

func (a *App) compactNavBar() {
	navBtn := func(key, label string) {
		active := func() bool { return a.nav.Get() == key }
		ui.Button(label).
			Label(label).
			OnClick(func() {
				if key == navRepos && a.nav.Peek() == navRepos {
					a.mobileShowDetail.Set(false)
				}
				a.nav.Set(key)
			}).
			Style(
				s.Grow(1),
				s.FontSize(TypeXS),
				s.FontWeight(s.Semibold),
				s.Radius(RadiusSM),
				s.Padding(SpaceSM, SpaceSM),
				s.When(active, s.Of(
					s.Background(ColorAccent),
					s.TextColor(ColorSurface),
					s.BorderWidth(0),
				)),
				s.When(func() bool { return !active() }, s.Of(
					s.Background(ColorBg),
					s.TextColor(ColorText),
					s.BorderWidth(BorderThin),
					s.BorderColor(ColorBorder),
				)),
			)
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Background(ColorSurface),
		s.Padding(SpaceSM, SpaceLG),
		s.Gap(SpaceSM),
	).Children(func() {
		navBtn(navRepos, "Repositories")
		navBtn(navSkills, "Skills")
		navBtn(navDoctor, "Doctor")
	})
	ui.Divider().Style(dividerStyle)
}

func (a *App) mainContentView(compact bool) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(ColorBg),
	).Children(func() {
		ui.DynamicOn(a.nav.Get, func(section string) {
			switch section {
			case navSkills:
				a.skillsView(compact)
			case navDoctor:
				a.doctorView(compact)
			default:
				a.reposView(compact)
			}
		})
	})
}

// --- Async service operations (all blocking I/O runs in goroutines, updating signals via c.Post) ---

func (a *App) refreshAll(c *ui.Context, onDone func()) {
	if a.busy.Peek() {
		return
	}
	a.busy.Set(true)
	selID := a.selectedRepoID.Peek()
	go func() {
		repos, reposErr := a.svc.ListRepos()
		globalSkills, skillsErr := a.svc.ListSkills("")
		doctorRep, doctorErr := a.svc.Doctor()

		var (
			nextSel  string
			doc      GuidanceDoc
			docOK    bool
			files    []StoreEntry
			filesOK  bool
			repoSk   []AgentSkillsReport
			repoSkOK bool
		)
		if reposErr == nil {
			nextSel = selID
			if !hasRepoID(repos, nextSel) && len(repos) > 0 {
				nextSel = repos[0].ID
			}
			if nextSel != "" {
				if repo, ok := findRepoByID(repos, nextSel); ok {
					if d, err := a.svc.ReadGuidance(nextSel); err == nil {
						doc, docOK = d, true
					}
					if f, err := a.svc.ListStoreFiles(nextSel); err == nil {
						files, filesOK = f, true
					}
					if rs, err := a.svc.ListSkills(repo.RealPath); err == nil {
						repoSk, repoSkOK = rs, true
					}
				}
			}
		}

		c.Post(func() {
			a.busy.Set(false)
			if reposErr != nil {
				c.AddToast(ui.Toast{Title: "Failed to load repositories", Description: reposErr.Error(), Type: "error"})
			} else {
				a.repos.Set(repos)
				if a.selectedRepoID.Peek() != nextSel {
					a.selectedRepoID.Set(nextSel)
				}
				if nextSel != "" && a.selectedRepoID.Peek() == nextSel {
					if docOK {
						a.guidanceDoc.Set(doc)
						if !a.guidanceDirty.Get() {
							a.guidanceDraft.Set(doc.Content)
						}
						a.guidanceSaved.Set(doc.Content)
					}
					if filesOK {
						a.storeFiles.Set(files)
					}
					if repoSkOK {
						a.repoSkills.Set(repoSk)
					}
				}
			}
			if skillsErr == nil {
				a.globalSkills.Set(globalSkills)
			}
			if doctorErr == nil {
				a.doctorReport.Set(doctorRep)
				a.doctorLoaded.Set(true)
			}
			if onDone != nil {
				c.Post(onDone)
			}
		})
	}()
}

func (a *App) loadRepoDetails(c *ui.Context, repoID string) {
	repos := a.repos.Peek()
	repo, ok := findRepoByID(repos, repoID)
	repoPath := ""
	if ok {
		repoPath = repo.RealPath
	}

	go func() {
		doc, docErr := a.svc.ReadGuidance(repoID)
		files, filesErr := a.svc.ListStoreFiles(repoID)
		var repoSk []AgentSkillsReport
		var skErr error
		if repoPath != "" {
			repoSk, skErr = a.svc.ListSkills(repoPath)
		}

		c.Post(func() {
			if a.selectedRepoID.Peek() != repoID {
				return
			}
			if docErr != nil {
				c.AddToast(ui.Toast{Title: "Failed to read AGENTS.md", Description: docErr.Error(), Type: "error"})
			} else {
				a.guidanceDoc.Set(doc)
				a.guidanceDraft.Set(doc.Content)
				a.guidanceSaved.Set(doc.Content)
			}
			if filesErr == nil {
				a.storeFiles.Set(files)
			}
			if skErr == nil {
				a.repoSkills.Set(repoSk)
			}
		})
	}()
}

func (a *App) openAddRepoDialog() {
	a.addRepoPath.Set("")
	a.addRepoError.Set("")
	a.addRepoBusy.Set(false)
	a.addRepoOpen.Set(true)
}

func (a *App) addRepoDialog(c *ui.Context, isCompact *ui.Memo[bool]) {
	ui.Dialog(a.addRepoOpen, func(panel ui.Element) {
		panel.Style(
			s.When(isCompact.Get, s.Of(s.Width(DialogWidthCompact), s.Padding(SpaceLG))),
			s.When(func() bool { return !isCompact.Get() }, s.Of(s.Width(DialogWidthWide), s.Padding(SpaceXL))),
			s.Gap(SpaceMD),
			s.Radius(RadiusMD),
			s.Background(ColorSurface),
			s.BorderWidth(BorderThin),
			s.BorderColor(ColorBorder),
		)

		ui.Text("Add Repository").Style(pageTitleStyle)

		var pathInput ui.Element
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceSM)).Children(func() {
			pathInput = ui.TextInput(a.addRepoPath).
				Placeholder("/path/to/repo").
				OnChange(func() {
					if a.addRepoError.Peek() != "" {
						a.addRepoError.Set("")
					}
				}).
				OnSubmit(func() {
					a.submitAddRepo(c, func() {
						pathInput.Focus(ui.FocusOptions{FocusVisible: true})
					})
				}).
				Label("Repository path").
				AutoFocus(ui.FocusOptions{FocusVisible: true}).
				Disabled(a.addRepoBusy).
				Style(
					s.Grow(1),
					s.Font("monospace"),
					s.FontSize(TypeSM),
					s.TextColor(ColorText),
					s.Background(ColorBg),
					s.BorderWidth(BorderThin),
					s.BorderColor(ColorBorder),
					s.Radius(RadiusSM),
					textInputFocusStyle,
				)

			ui.Button("Browse...").
				Label("Browse for repository").
				Disabled(a.addRepoBusy).
				OnClick(func() {
					a.browseRepoFolder(c)
				}).
				Style(secondaryButtonStyle, s.NoShrink(true))
		})

		ui.Show(func() bool { return a.addRepoError.Get() != "" }, func() {
			ui.Box().Style(
				s.Width(s.Fill),
				s.Padding(SpaceSM, SpaceMD),
				s.Radius(RadiusSM),
				s.Background(ColorBg),
				s.BorderWidth(BorderThin),
				s.BorderColor(ColorBorder),
			).Children(func() {
				ui.Text(a.addRepoError).Style(
					s.FontSize(TypeXS),
					s.FontWeight(s.Semibold),
					s.TextColor(ColorText),
				)
			})
		})

		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(SpaceSM), s.Padding(SpaceXS, 0, 0, 0)).Children(func() {
			ui.Button("Cancel").
				Label("Cancel").
				Disabled(a.addRepoBusy).
				OnClick(func() {
					a.addRepoOpen.Set(false)
				}).
				Style(secondaryButtonStyle)

			ui.PrimaryButton(func() string {
				if a.addRepoBusy.Get() {
					return "Adding..."
				}
				return "Add Repository"
			}).Label("Add Repository").
				Disabled(func() bool {
					return a.addRepoBusy.Get() || strings.TrimSpace(a.addRepoPath.Get()) == ""
				}).
				OnClick(func() {
					a.submitAddRepo(c, func() {
						pathInput.Focus(ui.FocusOptions{FocusVisible: true})
					})
				}).
				Style(primaryButtonStyle)
		})
	})
}

func (a *App) browseRepoFolder(c *ui.Context) {
	win := a.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     "Select Repository",
			Directory: true,
		})
		if err != nil {
			c.Post(func() {
				a.addRepoError.Set(err.Error())
				c.AddToast(ui.Toast{Title: "Folder picker failed", Description: err.Error(), Type: "error"})
			})
			return
		}
		if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		c.Post(func() {
			a.addRepoPath.Set(paths[0])
			a.addRepoError.Set("")
		})
	}()
}

func (a *App) submitAddRepo(c *ui.Context, onError func()) {
	path := strings.TrimSpace(a.addRepoPath.Peek())
	if path == "" {
		a.addRepoError.Set("Please enter a repository path.")
		return
	}
	if a.addRepoBusy.Peek() {
		return
	}
	a.addRepoError.Set("")
	a.addRepoBusy.Set(true)
	go func() {
		summary, initErr := a.svc.InitRepo(path, "all")
		if initErr != nil {
			c.Post(func() {
				a.addRepoBusy.Set(false)
				a.addRepoError.Set(initErr.Error())
				c.AddToast(ui.Toast{Title: "Failed to add repository", Description: initErr.Error(), Type: "error"})
				if onError != nil {
					c.Post(onError)
				}
			})
			return
		}
		repos, listErr := a.svc.ListRepos()
		c.Post(func() {
			a.addRepoBusy.Set(false)
			a.addRepoOpen.Set(false)
			if listErr == nil {
				a.repos.Set(repos)
			}
			a.selectedRepoID.Set(summary.ID)
			c.Toast(fmt.Sprintf("Added %s", summary.Name))
			a.loadRepoDetails(c, summary.ID)
		})
	}()
}

func (a *App) toggleMount(c *ui.Context, repoID string, currentlyMounted bool, onDone func()) {
	if a.mountBusy.Peek() {
		return
	}
	a.mountBusy.Set(true)
	go func() {
		var err error
		if currentlyMounted {
			err = a.svc.UmountRepo(repoID)
		} else {
			err = a.svc.MountRepo(repoID)
		}
		repos, listErr := a.svc.ListRepos()
		c.Post(func() {
			a.mountBusy.Set(false)
			if err != nil {
				action := "Mount"
				if currentlyMounted {
					action = "Unmount"
				}
				c.AddToast(ui.Toast{Title: action + " failed", Description: err.Error(), Type: "error"})
			} else {
				if listErr == nil {
					a.repos.Set(repos)
				}
				if currentlyMounted {
					c.Toast("Repository unmounted")
				} else {
					c.Toast("Repository mounted")
				}
			}
			if onDone != nil {
				c.Post(onDone)
			}
		})
	}()
}

func (a *App) saveGuidance(c *ui.Context, onDone func(saved bool)) {
	repoID := a.selectedRepoID.Peek()
	if repoID == "" || a.savingGuidance.Peek() {
		return
	}
	draft := a.guidanceDraft.Peek()
	a.savingGuidance.Set(true)
	go func() {
		err := a.svc.SaveGuidance(repoID, draft)
		var files []StoreEntry
		var doc GuidanceDoc
		if err == nil {
			files, _ = a.svc.ListStoreFiles(repoID)
			doc, _ = a.svc.ReadGuidance(repoID)
		}
		c.Post(func() {
			a.savingGuidance.Set(false)
			if err != nil {
				c.AddToast(ui.Toast{Title: "Failed to save AGENTS.md", Description: err.Error(), Type: "error"})
				if onDone != nil {
					c.Post(func() { onDone(false) })
				}
				return
			}
			if a.selectedRepoID.Peek() == repoID {
				a.guidanceSaved.Set(draft)
				if doc.RepoID != "" {
					a.guidanceDoc.Set(doc)
				}
				if files != nil {
					a.storeFiles.Set(files)
				}
			}
			c.Toast("Saved AGENTS.md")
			if onDone != nil {
				c.Post(func() { onDone(true) })
			}
		})
	}()
}

func (a *App) toggleGlobalSkill(c *ui.Context, agentKind, skillName string, enabled bool, switchSig *ui.Signal[bool]) {
	selID := a.selectedRepoID.Peek()
	repos := a.repos.Peek()
	repoPath := ""
	if repo, ok := findRepoByID(repos, selID); ok {
		repoPath = repo.RealPath
	}

	go func() {
		err := a.svc.SetGlobalSkill(agentKind, skillName, enabled)
		if err != nil {
			c.Post(func() {
				a.pendingSkillFocus = ""
				switchSig.Set(!enabled)
				c.AddToast(ui.Toast{
					Title:       "Failed to update skill",
					Description: err.Error(),
					Type:        "error",
				})
			})
			return
		}
		globalSk, _ := a.svc.ListSkills("")
		var repoSk []AgentSkillsReport
		if repoPath != "" {
			repoSk, _ = a.svc.ListSkills(repoPath)
		}
		c.Post(func() {
			if globalSk != nil {
				a.globalSkills.Set(globalSk)
			}
			if repoPath != "" && repoSk != nil && a.selectedRepoID.Peek() == selID {
				a.repoSkills.Set(repoSk)
			}
			state := "removed from"
			if enabled {
				state = "added to"
			}
			c.Toast(fmt.Sprintf("%s %s %s global skills", skillName, state, agentKind))
		})
	}()
}

func (a *App) runDoctor(c *ui.Context, onDone func()) {
	if a.doctorLoading.Peek() {
		return
	}
	a.doctorLoading.Set(true)
	go func() {
		rep, err := a.svc.Doctor()
		c.Post(func() {
			a.doctorLoading.Set(false)
			if err != nil {
				c.AddToast(ui.Toast{Title: "Doctor check failed", Description: err.Error(), Type: "error"})
			} else {
				a.doctorReport.Set(rep)
				a.doctorLoaded.Set(true)
			}
			if onDone != nil {
				c.Post(onDone)
			}
		})
	}()
}

// --- Shared small UI helpers (strictly using the 5-color token system) ---

func statusDot(active bool) {
	color := ColorBorder
	if active {
		color = ColorAccent
	}
	ui.Box().Style(
		s.Width(SpaceSM),
		s.Height(SpaceSM),
		s.Radius(RadiusPill),
		s.Background(color),
		s.NoShrink(true),
	)
}

func neutralPill(text string) {
	ui.Box().Style(
		s.Background(ColorBg),
		s.BorderWidth(BorderThin),
		s.BorderColor(ColorBorder),
		s.Radius(RadiusPill),
		s.Padding(SpaceXS, SpaceSM),
		s.NoShrink(true),
	).Children(func() {
		ui.Text(text).Style(
			s.FontSize(TypeXS),
			s.FontWeight(s.Medium),
			s.TextColor(ColorText),
			s.Opacity(OpacityMuted),
		)
	})
}

func strongPill(text string) {
	ui.Box().Style(
		s.Background(ColorBg),
		s.BorderWidth(BorderThin),
		s.BorderColor(ColorBorder),
		s.Radius(RadiusPill),
		s.Padding(SpaceXS, SpaceSM),
		s.NoShrink(true),
	).Children(func() {
		ui.Text(text).Style(
			s.FontSize(TypeXS),
			s.FontWeight(s.Semibold),
			s.TextColor(ColorText),
		)
	})
}

func statusPill(text string, active bool) {
	ui.Row().Style(
		s.Background(ColorBg),
		s.BorderWidth(BorderThin),
		s.BorderColor(ColorBorder),
		s.Radius(RadiusPill),
		s.Padding(SpaceXS, SpaceSM),
		s.Align(s.Center),
		s.Gap(SpaceXS),
		s.NoShrink(true),
	).Children(func() {
		statusDot(active)
		txt := ui.Text(text)
		if active {
			txt.Style(
				s.FontSize(TypeXS),
				s.FontWeight(s.Semibold),
				s.TextColor(ColorText),
			)
		} else {
			txt.Style(
				s.FontSize(TypeXS),
				s.FontWeight(s.Medium),
				s.TextColor(ColorText),
				s.Opacity(OpacityMuted),
			)
		}
	})
}

func errorNotice(msg string) {
	ui.Box().Style(
		s.Width(s.Fill),
		s.Padding(SpaceSM, SpaceMD),
		s.Radius(RadiusSM),
		s.Background(ColorBg),
		s.BorderWidth(BorderThin),
		s.BorderColor(ColorBorder),
	).Children(func() {
		ui.Text(msg).Style(
			s.FontSize(TypeXS),
			s.FontWeight(s.Semibold),
			s.TextColor(ColorText),
		)
	})
}

func hasRepoID(repos []RepoSummary, id string) bool {
	if id == "" {
		return false
	}
	return slices.ContainsFunc(repos, func(r RepoSummary) bool { return r.ID == id })
}

func findRepoByID(repos []RepoSummary, id string) (RepoSummary, bool) {
	for _, r := range repos {
		if r.ID == id {
			return r, true
		}
	}
	return RepoSummary{}, false
}

func shortenPath(p string) string {
	if p == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		cleanHome := filepath.Clean(home)
		cleanP := filepath.Clean(p)
		if cleanP == cleanHome {
			return "~"
		}
		if strings.HasPrefix(cleanP, cleanHome+string(filepath.Separator)) {
			return "~" + strings.TrimPrefix(cleanP, cleanHome)
		}
	}
	return p
}

func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}
