package desktop

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) doctorView(compact bool) {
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
		// Header bar.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(SpaceLG, hPad),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(SpaceMD),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Wrap(true)).Children(func() {
				ui.Text("Doctor").Style(pageTitleStyle)
				ui.Show(a.doctorLoaded, func() {
					ui.Show(
						func() bool { return a.doctorReport.Get().Healthy },
						func() { statusPill("Healthy", true) },
						func() { strongPill("Issues Found") },
					)
				})
			})

			var recheckBtn ui.Element
			recheckBtn = ui.PrimaryButton(func() string {
				if a.doctorLoading.Get() {
					return "Checking..."
				}
				return "Re-check"
			}).Label("Re-check").
				Disabled(a.doctorLoading).
				OnClick(func() {
					wasFocused := recheckBtn.Focused()
					a.runDoctor(c, func() {
						if wasFocused {
							recheckBtn.Focus(ui.FocusOptions{FocusVisible: true})
						}
					})
				}).
				Style(primaryButtonStyle, s.NoShrink(true))
		})
		ui.Divider().Style(dividerStyle)

		// Diagnostics body.
		ui.ScrollView().Focusable().FocusRingOffset(-2).Label("Doctor diagnostics").Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.MaxWidth(ContentMaxWidth),
				s.Padding(SpaceLG, hPad),
				s.Gap(SpaceLG),
			).Children(func() {
				ui.DynamicOn(func() string {
					if !a.doctorLoaded.Get() {
						return "loading"
					}
					r := a.doctorReport.Get()
					return fmt.Sprintf("%v|%v|%s|%d|%d|%d", r.Healthy, r.FuseOK, r.FuseError, len(r.Agents), len(r.Repos), len(r.SkillIssues))
				}, func(state string) {
					if state == "loading" {
						ui.Row().Style(cardStyle, s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceMD)).Children(func() {
							ui.Spinner()
							ui.Text("Running diagnostics...").Style(mutedTextStyle)
						})
						return
					}
					rep := a.doctorReport.Peek()
					a.doctorContent(rep, compact)
				})
			})
		})
	})
}

func (a *App) doctorContent(rep DoctorReport, compact bool) {
	// 1. System & Agent CLIs card.
	ui.Column().Style(cardStyle, s.Width(s.Fill), s.Gap(SpaceMD)).Children(func() {
		ui.Text("System & Agent CLIs").Style(sectionTitleStyle)

		// FUSE row.
		ui.Row().Style(
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Gap(SpaceSM),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Grow(1)).Children(func() {
				statusDot(rep.FuseOK)
				ui.Text("FUSE Mount Engine").Style(rowTitleStyle)
			})
			if rep.FuseOK {
				strongPill("Available")
			} else {
				strongPill("Unavailable")
			}
		})
		if !rep.FuseOK && rep.FuseError != "" {
			errorNotice(rep.FuseError)
		}

		if len(rep.Agents) > 0 {
			ui.Divider().Style(dividerStyle)
			for _, ag := range rep.Agents {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(SpaceSM),
				).Children(func() {
					ui.Column().Style(s.Gap(SpaceXS), s.Grow(1)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM)).Children(func() {
							statusDot(ag.Available)
							ui.Text(fmt.Sprintf("%s (%s)", ag.Kind, ag.Executable)).Style(rowTitleStyle)
						})
						if ag.Available && ag.Path != "" {
							ui.Text(ag.Path).Style(monoMutedStyle, s.MaxLines(1), s.Ellipsis("..."))
						}
					})
					if ag.Available {
						strongPill("Installed")
					} else {
						neutralPill("Not in PATH")
					}
				})
			}
		}
	})

	// 2. Per-repo health cards.
	ui.Column().Style(cardStyle, s.Width(s.Fill), s.Gap(SpaceMD)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(SpaceSM)).Children(func() {
			ui.Text("Repositories").Style(sectionTitleStyle)
			ui.Text(fmt.Sprintf("%d registered", len(rep.Repos))).Style(mutedTextStyle, s.NoShrink(true))
		})

		if len(rep.Repos) == 0 {
			ui.Text("No repositories").Style(mutedTextStyle)
		} else {
			for i, rh := range rep.Repos {
				if i > 0 {
					ui.Divider().Style(dividerStyle)
				}
				a.doctorRepoRow(rh, compact)
			}
		}
	})

	// 3. Skill issues card.
	ui.Column().Style(cardStyle, s.Width(s.Fill), s.Gap(SpaceSM)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(SpaceSM)).Children(func() {
			ui.Text("Skill Configuration").Style(sectionTitleStyle)
			if len(rep.SkillIssues) == 0 {
				statusPill("Clean", true)
			} else {
				strongPill(fmt.Sprintf("%d issues", len(rep.SkillIssues)))
			}
		})

		if len(rep.SkillIssues) > 0 {
			for _, issue := range rep.SkillIssues {
				ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM)).Children(func() {
					statusDot(true)
					ui.Text(issue).Style(bodyTextStyle)
				})
			}
		}
	})
}

func (a *App) doctorRepoRow(rh RepoHealth, compact bool) {
	badges := func() {
		for _, ag := range rh.Agents {
			neutralPill(ag)
		}
		if rh.Mounted {
			statusPill("Mounted", true)
		} else {
			neutralPill("Unmounted")
		}
		if rh.StoreExists {
			neutralPill("Store OK")
		} else {
			strongPill("Store Missing")
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(SpaceSM), s.Padding(SpaceXS, 0)).Children(func() {
		if compact {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceSM)).Children(func() {
				statusDot(rh.Healthy)
				ui.Text(rh.Name).Style(rowTitleStrongStyle, s.MaxLines(1), s.Ellipsis("..."))
			})
			ui.Text(shortenPath(rh.RealPath)).Style(monoMutedStyle, s.MaxLines(1), s.Ellipsis("..."))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(SpaceXS), s.Wrap(true)).Children(badges)
		} else {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(SpaceMD)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(SpaceSM), s.Grow(1)).Children(func() {
					statusDot(rh.Healthy)
					ui.Text(rh.Name).Style(rowTitleStrongStyle, s.MaxLines(1), s.Ellipsis("..."))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(SpaceXS), s.NoShrink(true)).Children(badges)
			})
			ui.Text(shortenPath(rh.RealPath)).Style(monoMutedStyle, s.MaxLines(1), s.Ellipsis("..."))
		}

		if rh.AgentsError != "" {
			errorNotice(rh.AgentsError)
		}
	})
}
