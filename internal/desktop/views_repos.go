package desktop

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) reposView(compact bool) {
	if compact {
		ui.DynamicOn(a.mobileShowDetail.Get, func(showDetail bool) {
			if showDetail {
				a.repoDetailPane(true)
			} else {
				a.repoListPane(true)
			}
		})
		return
	}

	ui.Split(
		a.repoListWidth,
		func() { a.repoListPane(false) },
		func() { a.repoDetailPane(false) },
	).
		Limits(ui.SplitLimits{
			FirstMin:  RepoListWidthMin,
			FirstMax:  RepoListWidthMax,
			SecondMin: RepoDetailWidthMin,
		}).
		Style(s.Width(s.Fill), s.Height(s.Fill))
}

func (a *App) repoListPane(compact bool) {
	pad := SpaceMD
	if compact {
		pad = SpaceLG
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(ColorBg),
		s.Padding(pad),
		s.Gap(SpaceMD),
	).Children(func() {
		// Compact header: search + "+ Add Repo" (drops redundant "Repositories" title).
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceSM)).Children(func() {
			ui.SearchField(a.repoSearch).
				Placeholder("Filter...").
				Label("Filter repositories").
				Style(
					s.Grow(1),
					s.FontSize(TypeSM),
					textInputFocusStyle,
				)

			ui.Button("+ Add Repo").
				Label("Add Repo").
				OnClick(func() {
					a.openAddRepoDialog()
				}).
				Style(secondaryButtonStyle, s.Padding(SpaceXS, SpaceSM), s.NoShrink(true))
		})

		// Master list or empty state.
		ui.Show(
			func() bool { return len(a.filteredRepos.Get()) > 0 },
			func() {
				ui.List(a.filteredRepos, func(r RepoSummary) string { return r.ID }, func(r RepoSummary, row ui.ListRow) {
					ui.Column().Style(s.Width(s.Fill), s.Gap(SpaceXS)).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceSM)).Children(func() {
							ui.Box().Style(
								s.Width(SpaceSM),
								s.Height(SpaceSM),
								s.Radius(RadiusPill),
								s.NoShrink(true),
								s.When(func() bool { return !row.Selected() && r.Mounted }, s.Background(ColorAccent)),
								s.When(func() bool { return !row.Selected() && !r.Mounted }, s.Background(ColorBorder)),
								s.When(row.Selected, s.Background(ColorSurface)),
							)
							ui.Text(r.Name).Style(
								s.FontSize(TypeSM),
								s.FontWeight(s.Semibold),
								s.MaxLines(1),
								s.Ellipsis("..."),
								s.Grow(1),
							)
							if len(r.Agents) > 0 {
								ui.Text(strings.Join(r.Agents, " · ")).Style(
									s.FontSize(TypeXS),
									s.FontWeight(s.Medium),
									s.When(func() bool { return !row.Selected() }, s.Opacity(OpacityMuted)),
									s.When(row.Selected, s.Opacity(OpacityHover)),
									s.NoShrink(true),
								)
							}
						})
						ui.Text(shortenPath(r.RealPath)).Style(
							s.Font("monospace"),
							s.FontSize(TypeXS),
							s.When(func() bool { return !row.Selected() }, s.Opacity(OpacityMuted)),
							s.When(row.Selected, s.Opacity(OpacityPressed)),
							s.MaxLines(1),
							s.Ellipsis("..."),
						)
					})
				}).Select(a.selectedRepoID).
					OnActivate(func(r RepoSummary) {
						a.selectedRepoID.Set(r.ID)
						if compact {
							a.mobileShowDetail.Set(true)
						}
					}).
					SelectionColor(ColorAccent).
					SelectionTextColor(ColorSurface).
					RowLabel(func(r RepoSummary) string { return r.Name }).
					RowStyle(s.Of(s.Padding(SpaceMD, SpaceMD), s.Radius(RadiusMD))).
					Label("Repositories").
					Style(s.Width(s.Fill), s.Grow(1))

				if compact {
					ui.Show(func() bool { return a.selectedRepoID.Get() != "" }, func() {
						ui.Button("Open Details").
							Label("Open repository details").
							OnClick(func() {
								a.mobileShowDetail.Set(true)
							}).
							Style(primaryButtonStyle, s.Width(s.Fill), s.Padding(SpaceSM, SpaceLG))
					})
				}
			},
			func() {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Grow(1),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Padding(SpaceXL),
				).Children(func() {
					ui.Text(func() string {
						if len(a.repos.Get()) == 0 {
							return "No repositories"
						}
						return "No matches"
					}).Style(mutedTextStyle)
				})
			},
		)
	})
}

func (a *App) repoDetailPane(compact bool) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(ColorBg),
	).Children(func() {
		ui.DynamicOn(a.selectedRepoID.Get, func(selID string) {
			if selID == "" {
				ui.Column().Style(
					s.Width(s.Fill),
					s.Height(s.Fill),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Padding(SpaceXL),
					s.Gap(SpaceMD),
				).Children(func() {
					ui.Text("No repository selected").Style(mutedTextStyle)
					if compact {
						ui.Button("<- Repos").
							Label("Back to repositories").
							OnClick(func() {
								a.mobileShowDetail.Set(false)
							}).
							Style(secondaryButtonStyle)
					}
				})
				return
			}
			a.selectedRepoDetail(selID, compact)
		})
	})
}

func (a *App) selectedRepoDetail(repoID string, compact bool) {
	c := ui.Current()

	repoLookup := func() (RepoSummary, bool) {
		return findRepoByID(a.repos.Get(), repoID)
	}
	isMounted := func() bool {
		r, ok := repoLookup()
		return ok && r.Mounted
	}

	hPad := SpaceXL
	if compact {
		hPad = SpaceLG
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		// Detail header bar.
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(SpaceLG, hPad, SpaceMD, hPad),
			s.Gap(SpaceSM),
		).Children(func() {
			if compact {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(SpaceSM)).Children(func() {
					ui.Button("<- Repos").
						Label("Back to repositories").
						OnClick(func() {
							a.mobileShowDetail.Set(false)
						}).
						Style(secondaryButtonStyle, s.FontSize(TypeXS), s.Padding(SpaceXS, SpaceSM), s.NoShrink(true))

					a.mountActionButton(c, repoID, isMounted)
				})
			}

			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(SpaceMD),
			).Children(func() {
				ui.Column().Style(s.Gap(SpaceXS), s.Grow(1)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Wrap(true)).Children(func() {
						ui.Text(func() string {
							if r, ok := repoLookup(); ok {
								return r.Name
							}
							return repoID
						}).Style(pageTitleStyle, s.MaxLines(1), s.Ellipsis("..."))

						ui.Show(
							isMounted,
							func() { statusPill("Mounted", true) },
							func() { statusPill("Unmounted", false) },
						)
					})
					ui.Text(func() string {
						if r, ok := repoLookup(); ok {
							return shortenPath(r.RealPath)
						}
						return ""
					}).Style(monoMutedStyle, s.MaxLines(1), s.Ellipsis("..."))
				})

				if !compact {
					a.mountActionButton(c, repoID, isMounted)
				}
			})
		})

		// Tabs strip.
		ui.Box().Style(s.Width(s.Fill), s.Padding(0, hPad)).Children(func() {
			ui.Tabs(a.repoTab, "Overview", "AGENTS.md", "Store", "Skills", "Settings").Label("Repository sections")
		})
		ui.Divider().Style(dividerStyle)

		// Tab panels area.
		ui.Box().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.TabPanels(a.repoTab,
				func() { a.repoOverviewTab(repoID, compact) },
				func() { a.repoGuidanceTab(compact) },
				func() { a.repoStoreTab(repoID, compact) },
				func() { a.repoSkillsTab(compact) },
				func() { a.repoSettingsTab(repoID) },
			)
		})
	})
}

func (a *App) mountActionButton(c *ui.Context, repoID string, isMounted func() bool) {
	// Persistent Mount / Unmount button so focus is never lost across mount flips.
	var mountBtn ui.Element
	mountBtn = ui.Button(func() string {
		mounted := isMounted()
		if a.mountBusy.Get() {
			if mounted {
				return "Unmounting..."
			}
			return "Mounting..."
		}
		if mounted {
			return "Unmount"
		}
		return "Mount"
	}).Label(func() string {
		if isMounted() {
			return "Unmount"
		}
		return "Mount"
	}).Disabled(a.mountBusy).
		OnClick(func() {
			wasFocused := mountBtn.Focused()
			r, ok := findRepoByID(a.repos.Peek(), repoID)
			currentlyMounted := ok && r.Mounted
			a.toggleMount(c, repoID, currentlyMounted, func() {
				if wasFocused {
					mountBtn.Focus(ui.FocusOptions{FocusVisible: true})
				}
			})
		}).
		Style(
			s.NoShrink(true),
			s.When(func() bool { return !isMounted() }, primaryButtonStyle),
			s.When(isMounted, secondaryButtonStyle),
		)
}

func (a *App) repoOverviewTab(repoID string, compact bool) {
	hPad := SpaceXL
	if compact {
		hPad = SpaceLG
	}

	ui.ScrollView().Focusable().FocusRingOffset(-2).Label("Repository overview").Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxWidth(ContentMaxWidth),
			s.Padding(SpaceLG, hPad),
			s.Gap(SpaceLG),
		).Children(func() {
			// Dynamic cards driven by the current RepoSummary for repoID.
			ui.DynamicOn(func() string {
				r, ok := findRepoByID(a.repos.Get(), repoID)
				if !ok {
					return ""
				}
				return fmt.Sprintf("%s|%v|%v|%v|%v|%v", r.ID, r.Mounted, r.HasCanonical, r.HasLegacyClaude, r.StoreExists, r.Agents)
			}, func(_ string) {
				r, ok := findRepoByID(a.repos.Peek(), repoID)
				if !ok {
					return
				}

				// Locations card.
				ui.Column().Style(cardStyle, s.Width(s.Fill)).Children(func() {
					ui.Text("Locations").Style(sectionTitleStyle)
					keyValueRow("Repository", shortenPath(r.RealPath), compact)
					keyValueRow("Store", shortenPath(r.Store), compact)
					keyValueRow("Mount", shortenPath(r.Mount), compact)
				})

				// Agents & Guidance status card.
				ui.Column().Style(cardStyle, s.Width(s.Fill)).Children(func() {
					ui.Text("Agents & Guidance").Style(sectionTitleStyle)

					keyPillsRow("Agents", compact, func() {
						if len(r.Agents) == 0 {
							neutralPill("none")
						} else {
							for _, ag := range r.Agents {
								neutralPill(ag)
							}
						}
					})

					keyPillsRow("Guidance", compact, func() {
						if r.HasCanonical {
							statusPill("AGENTS.md", true)
						} else {
							strongPill("AGENTS.md missing")
						}
						if r.HasLegacyClaude {
							strongPill("CLAUDE.md legacy")
						}
						if !r.StoreExists {
							strongPill("Store missing")
						}
					})
				})

				// FUSE projection mapping card.
				ui.Column().Style(cardStyle, s.Width(s.Fill)).Children(func() {
					ui.Text("Projections").Style(sectionTitleStyle)
					projectionRow("CLAUDE.md", "AGENTS.md", compact)
					projectionRow(".claude/skills", ".agents/skills", compact)
				})
			})
		})
	})
}

func (a *App) repoGuidanceTab(compact bool) {
	c := ui.Current()
	hPad := SpaceXL
	if compact {
		hPad = SpaceLG
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(SpaceLG, hPad),
		s.Gap(SpaceMD),
	).Children(func() {
		var editor ui.Element

		// Editor toolbar.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(SpaceSM),
			s.Wrap(true),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Grow(1)).Children(func() {
				ui.Show(a.guidanceDirty, func() {
					statusDot(true)
				})
				ui.Text(func() string {
					p := a.guidanceDoc.Get().Path
					if p == "" {
						return "AGENTS.md"
					}
					return shortenPath(p)
				}).Style(monoMutedStyle, s.MaxLines(1), s.Ellipsis("..."))

				ui.Show(func() bool { return a.guidanceDoc.Get().HasLegacyClaude }, func() {
					strongPill("Legacy CLAUDE.md")
				})
			})

			ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.NoShrink(true)).Children(func() {
				var revertBtn ui.Element
				revertBtn = ui.Button("Revert").
					Label("Revert").
					Disabled(func() bool { return !a.guidanceDirty.Get() }).
					OnClick(func() {
						wasFocused := revertBtn.Focused()
						a.guidanceDraft.Set(a.guidanceSaved.Peek())
						if wasFocused {
							c.Post(func() {
								editor.Focus(ui.FocusOptions{FocusVisible: true})
							})
						}
					}).
					Style(secondaryButtonStyle)

				var saveBtn ui.Element
				saveBtn = ui.PrimaryButton(func() string {
					if a.savingGuidance.Get() {
						return "Saving..."
					}
					return "Save"
				}).Label("Save").
					Disabled(func() bool {
						return !a.guidanceDirty.Get() || a.savingGuidance.Get()
					}).
					OnClick(func() {
						wasFocused := saveBtn.Focused()
						a.saveGuidance(c, func(saved bool) {
							if wasFocused {
								if saved {
									editor.Focus(ui.FocusOptions{FocusVisible: true})
								} else {
									saveBtn.Focus(ui.FocusOptions{FocusVisible: true})
								}
							}
						})
					}).
					Style(primaryButtonStyle)
			})
		})

		// Monospace AGENTS.md editor.
		editor = ui.TextArea(a.guidanceDraft).
			Placeholder("# AGENTS.md").
			OnSubmit(func() {
				a.saveGuidance(c, nil)
			}).
			Label("AGENTS.md editor").
			Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.Font("monospace"),
				s.FontSize(TypeSM),
				s.LineHeight(1.5),
				s.Background(ColorSurface),
				s.TextColor(ColorText),
				s.BorderWidth(BorderThin),
				s.BorderColor(ColorBorder),
				s.Radius(RadiusMD),
				textInputFocusStyle,
			)
	})
}

func (a *App) repoStoreTab(repoID string, compact bool) {
	hPad := SpaceXL
	if compact {
		hPad = SpaceLG
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MaxWidth(ContentMaxWidth),
		s.Padding(SpaceLG, hPad),
		s.Gap(SpaceMD),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(SpaceSM)).Children(func() {
			ui.Text(func() string {
				if r, ok := findRepoByID(a.repos.Get(), repoID); ok {
					if len(r.Stores) > 1 {
						return fmt.Sprintf("%d stores", len(r.Stores))
					}
					return shortenPath(r.Store)
				}
				return "Store"
			}).Style(monoMutedStyle, s.MaxLines(1), s.Ellipsis("..."), s.Grow(1))

			ui.Text(func() string {
				n := len(a.storeFiles.Get())
				if n == 1 {
					return "1 entry"
				}
				return fmt.Sprintf("%d entries", n)
			}).Style(mutedTextStyle, s.NoShrink(true))
		})

		ui.Show(
			func() bool { return len(a.storeFiles.Get()) > 0 },
			func() {
				ui.ScrollView().Focusable().FocusRingOffset(-2).Label("Store files").Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
					ui.Column().Style(cardStyle, s.Width(s.Fill), s.Padding(SpaceSM, SpaceLG), s.Gap(SpaceXS)).Children(func() {
						ui.For(a.storeFiles, func(e StoreEntry) string { return fmt.Sprintf("%d/%s/%s", e.StoreNumber, e.Source, e.RelPath) }, func(e StoreEntry) {
							ui.Row().Style(
								s.Width(s.Fill),
								s.Padding(SpaceSM, 0),
								s.Align(s.Center),
								s.Justify(s.SpaceBetween),
								s.Gap(SpaceMD),
							).Children(func() {
								ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Grow(1)).Children(func() {
									if e.IsDir {
										neutralPill("dir")
									}
									if r, ok := findRepoByID(a.repos.Peek(), repoID); ok && len(r.Stores) > 1 {
										neutralPill(fmt.Sprintf("#%d", e.StoreNumber))
									}
									ui.Text(e.RelPath).Style(monoTextStyle, s.MaxLines(1), s.Ellipsis("..."))
								})
								if !e.IsDir {
									ui.Text(formatBytes(e.Size)).Style(monoMutedStyle, s.NoShrink(true))
								}
							})
						})
					})
				})
			},
			func() {
				ui.Column().Style(
					cardStyle,
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Padding(SpaceXL),
				).Children(func() {
					ui.Text("Store is empty").Style(mutedTextStyle)
				})
			},
		)
	})
}

func (a *App) repoSkillsTab(compact bool) {
	c := ui.Current()
	hPad := SpaceXL
	if compact {
		hPad = SpaceLG
	}

	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MaxWidth(ContentMaxWidth),
			s.Padding(SpaceLG, hPad),
			s.Gap(SpaceLG),
		).Children(func() {
			ui.Show(
				func() bool { return len(a.repoSkills.Get()) > 0 },
				func() {
					ui.For(a.repoSkills, func(r AgentSkillsReport) string { return r.Agent }, func(r AgentSkillsReport) {
						a.agentSkillsCard(c, r, true, compact)
					})
				},
				func() {
					ui.Column().Style(cardStyle, s.Width(s.Fill), s.Align(s.Center), s.Padding(SpaceXL)).Children(func() {
						ui.Text("No skills").Style(mutedTextStyle)
					})
				},
			)
		})
	})
}

func keyValueRow(label, value string, compact bool) {
	if compact {
		ui.Column().Style(s.Width(s.Fill), s.Gap(SpaceXS)).Children(func() {
			ui.Text(label).Style(keyLabelStyle)
			ui.Text(value).Style(monoTextStyle, s.MaxLines(1), s.Ellipsis("..."))
		})
		return
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceMD)).Children(func() {
		ui.Text(label).Style(
			keyLabelStyle,
			s.Width(KeyLabelWidth),
			s.NoShrink(true),
		)
		ui.Text(value).Style(
			monoTextStyle,
			s.Grow(1),
			s.MaxLines(1),
			s.Ellipsis("..."),
		)
	})
}

func keyPillsRow(label string, compact bool, pills func()) {
	if compact {
		ui.Column().Style(s.Width(s.Fill), s.Gap(SpaceXS)).Children(func() {
			ui.Text(label).Style(keyLabelStyle)
			ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Wrap(true)).Children(pills)
		})
		return
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceMD)).Children(func() {
		ui.Text(label).Style(
			keyLabelStyle,
			s.Width(KeyLabelWidth),
			s.NoShrink(true),
		)
		ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Wrap(true), s.Grow(1)).Children(pills)
	})
}

func projectionRow(projected, target string, compact bool) {
	if compact {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceSM), s.Wrap(true)).Children(func() {
			ui.Text(projected).Style(monoTextStyle, s.NoShrink(true))
			ui.Text("->").Style(monoMutedStyle, s.NoShrink(true))
			ui.Text(target).Style(monoTextStyle)
		})
		return
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceMD)).Children(func() {
		ui.Text(projected).Style(
			monoTextStyle,
			s.Width(ProjectionKeyWidth),
			s.NoShrink(true),
		)
		ui.Text("->").Style(monoMutedStyle, s.NoShrink(true))
		ui.Text(target).Style(monoTextStyle, s.Grow(1))
	})
}
