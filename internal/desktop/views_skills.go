package desktop

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) skillsView(compact bool) {
	c := ui.Current()
	hPad := SpaceXL
	if compact {
		hPad = SpaceLG
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(ColorBg),
	).Children(func() {
		// Header.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(SpaceLG, hPad),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(SpaceMD),
		).Children(func() {
			ui.Text("Skills").Style(pageTitleStyle)
			var refreshBtn ui.Element
			refreshBtn = ui.Button(func() string {
				if a.skillsLoading.Get() {
					return "Refreshing..."
				}
				return "Refresh Skills"
			}).Label("Refresh Skills").
				Disabled(a.skillsLoading).
				OnClick(func() {
					wasFocused := refreshBtn.Focused()
					a.refreshSkills(c, func() {
						if wasFocused {
							refreshBtn.Focus(ui.FocusOptions{FocusVisible: true})
						}
					})
				}).
				Style(secondaryButtonStyle, s.NoShrink(true))
		})
		ui.Divider().Style(dividerStyle)

		// Agent skill cards.
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(ContentMaxWidth),
				s.Padding(SpaceLG, hPad),
				s.Gap(SpaceLG),
			).Children(func() {
				ui.Show(
					func() bool { return len(a.globalSkills.Get()) > 0 },
					func() {
						ui.For(a.globalSkills, func(r AgentSkillsReport) string { return r.Agent }, func(r AgentSkillsReport) {
							a.agentSkillsCard(c, r, false, compact)
						})
					},
					func() {
						ui.Column().Style(cardStyle, s.Width(s.Fill), s.Align(s.Center), s.Padding(SpaceXL)).Children(func() {
							ui.Text("No skills discovered").Style(mutedTextStyle)
						})
					},
				)
			})
		})
	})
}

func (a *App) refreshSkills(c *ui.Context, onDone func()) {
	if a.skillsLoading.Peek() {
		return
	}
	a.skillsLoading.Set(true)
	go func() {
		sk, err := a.svc.ListSkills("")
		c.Post(func() {
			a.skillsLoading.Set(false)
			if err != nil {
				c.AddToast(ui.Toast{Title: "Failed to load skills", Description: err.Error(), Type: "error"})
			} else {
				a.globalSkills.Set(sk)
			}
			if onDone != nil {
				c.Post(onDone)
			}
		})
	}()
}

func (a *App) agentSkillsCard(c *ui.Context, rep AgentSkillsReport, perRepo, compact bool) {
	agentTitle := strings.ToUpper(rep.Agent[:1]) + rep.Agent[1:]
	summary := fmt.Sprintf("%d installed · %d global", countInstalled(rep.Skills), len(rep.GlobalSkills))

	ui.Column().Style(cardStyle, s.Width(s.Fill), s.Gap(SpaceMD)).Children(func() {
		// Card header.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(SpaceSM),
			s.Wrap(true),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Wrap(true)).Children(func() {
				ui.Text(agentTitle).Style(sectionTitleStyle)
				ui.Text(summary).Style(mutedTextStyle)
				if perRepo && rep.HasRules && rep.RepoEvaluated && rep.HiddenCount > 0 {
					strongPill(fmt.Sprintf("%d hidden", rep.HiddenCount))
				}
			})
			if rep.HasRules {
				neutralPill("rules: " + rep.HideMode)
			}
		})

		if len(rep.Skills) == 0 {
			ui.Text("No skills").Style(mutedTextStyle)
			return
		}

		ui.Divider().Style(dividerStyle)

		ui.Column().Style(s.Width(s.Fill), s.Gap(SpaceSM)).Children(func() {
			for i, sk := range rep.Skills {
				if i > 0 {
					ui.Divider().Style(dividerStyle)
				}
				a.skillRow(c, rep.Agent, sk, perRepo, compact)
			}
		})
	})
}

func (a *App) skillRow(c *ui.Context, agentKind string, sk SkillItem, perRepo, compact bool) {
	onSig := ui.NewSignal(sk.Global)
	agentName := agentKind
	skillName := sk.Name

	renderSwitch := func() {
		skillKey := agentName + "\x00" + skillName
		var sw ui.Element
		sw = ui.Switch(onSig, "Global").
			Label(fmt.Sprintf("Global %s skill %s", agentName, skillName)).
			Disabled(!sk.Installed && !sk.Global).
			OnChange(func() {
				next := onSig.Peek()
				if sw.Focused() {
					a.pendingSkillFocus = skillKey
				}
				a.toggleGlobalSkill(c, agentName, skillName, next, onSig)
			}).
			Style(s.FontSize(TypeXS), s.NoShrink(true))
		if a.pendingSkillFocus == skillKey {
			a.pendingSkillFocus = ""
			sw.AutoFocus(ui.FocusOptions{FocusVisible: true})
		}
	}

	renderBadges := func() {
		if !sk.Installed {
			strongPill("Missing")
		} else if perRepo {
			if sk.Visible {
				statusPill("Visible", true)
			} else {
				neutralPill("Hidden")
			}
		}
		if sk.MatchedBy != "" {
			neutralPill("rule: " + sk.MatchedBy)
		}
	}

	if compact {
		ui.Column().Style(s.Width(s.Fill), s.Padding(SpaceXS, 0), s.Gap(SpaceXS)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(SpaceSM),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Wrap(true), s.Grow(1), s.MinWidth(0)).Children(func() {
					ui.Text(sk.Name).Style(rowTitleStyle)
					renderBadges()
				})
				renderSwitch()
			})
			if sk.Path != "" {
				ui.Text(shortenPath(sk.Path)).Style(monoMutedStyle, s.MaxLines(1), s.Ellipsis("..."))
			}
		})
		return
	}

	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(SpaceXS, 0),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(SpaceMD),
	).Children(func() {
		ui.Column().Style(s.Gap(SpaceXS), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Wrap(true)).Children(func() {
				ui.Text(sk.Name).Style(rowTitleStyle)
				renderBadges()
			})
			if sk.Path != "" {
				ui.Text(shortenPath(sk.Path)).Style(monoMutedStyle, s.MaxLines(1), s.Ellipsis("..."))
			}
		})

		renderSwitch()
	})
}

func countInstalled(items []SkillItem) int {
	n := 0
	for _, it := range items {
		if it.Installed {
			n++
		}
	}
	return n
}
