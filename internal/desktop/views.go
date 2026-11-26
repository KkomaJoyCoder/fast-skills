package desktop

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"fastskills/internal/core"
	"github.com/egoist/mygo/ui"
)

func (a *app) view(c *ui.Context) {
	c.SetTheme(a.theme)
	ui.Row(c).Fill().Background(colBgApp).Children(func() {
		a.iconRail(c)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().RadialGradient(ui.RadialGradient{
			Center: ui.Point{X: 0.5, Y: -0.05},
			Radius: 520,
			Stops: []ui.GradientStop{
				{Color: ui.RGBA(171, 238, 104, 0.08), At: 0},
				{Color: ui.Transparent, At: 1},
			},
		}).Children(func() {
			a.topBar(c)
			if a.busy {
				ui.Progress(c.Key("top-progress"), a.workProgress).FillWidth().Height(2).TextColor(colAccent).Background(colBgSubtle).Label(a.working)
			}
			ui.Scroll(c.Key("main-scroll")).Grow(1).FillWidth().Padding(26, 34, 36, 34).Children(func() {
				ui.Column(c).FillWidth().MaxWidth(1060).AlignSelf(ui.Center).Gap(18).Children(func() {
					a.notice(c)
					ui.Column(c.Key("page-" + a.page)).FillWidth().Gap(18).Transition(ui.ElementTransition{
						Duration: 190 * time.Millisecond,
						Ease:     ui.EaseOut,
						Enter:    &ui.Motion{Opacity: 0, Y: 8},
					}).Children(func() {
						switch a.page {
						case "vault":
							a.vaultView(c)
						case "sources":
							a.sourcesView(c)
						case "agents":
							a.agentsView(c)
						case "history":
							a.historyView(c)
						case "settings":
							a.settingsView(c)
						default:
							a.skillsView(c)
						}
					})
				})
			})
		})
	})

	if a.modal {
		ui.DialogBase(c.Key("dialog"), &a.modal, func(backdrop, panel ui.Element) {
			backdrop.Background(colBackdrop).Transition(ui.ElementTransition{
				Duration: 160 * time.Millisecond,
				Ease:     ui.EaseOut,
				Enter:    &ui.Motion{Opacity: 0},
				Exit:     &ui.Motion{Opacity: 0},
			})
			switch a.dialog {
			case "detail", "install":
				backdrop.Justify(ui.Stretch).AlignItems(ui.End)
				panel.Width(540).MaxWidthPercent(92).FillHeight().AlignSelf(ui.End).Padding(24).Gap(16).Background(colBgElevated).BorderWidth(0, 0, 0, 1).BorderColor(colLineStrong).Shadow(-12, 0, 40, 0, ui.RGBA(0, 0, 0, 0.55)).Transition(ui.ElementTransition{
					Duration: 220 * time.Millisecond,
					Ease:     ui.EaseOut,
					Enter:    &ui.Motion{Opacity: 0, X: 36},
					Exit:     &ui.Motion{Opacity: 0, X: 24},
				})
			case "cmdk":
				backdrop.Justify(ui.Start).AlignItems(ui.Center).Padding(78, 20, 20, 20)
				panel.Width(560).MaxWidthPercent(92).MaxHeightPercent(76).AlignSelf(ui.Center).Padding(16).Gap(12).Radius(16).Background(colBgElevated).Border(1, colLineStrong).Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.65)).Transition(ui.ElementTransition{
					Duration: 170 * time.Millisecond,
					Ease:     ui.EaseOut,
					Enter:    &ui.Motion{Opacity: 0, Y: -12, Scale: 0.98},
					Exit:     &ui.Motion{Opacity: 0, Y: -8, Scale: 0.98},
				})
			case "vault-wizard", "vault-conflict", "discover":
				panel.Width(820).MaxWidthPercent(94).MaxHeightPercent(92).Padding(22).Gap(14).Radius(16).Background(colBgElevated).Border(1, colLineStrong).InsetShadow(0, 1, 0, 0, colInsetHighlight).Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.65)).Transition(ui.ElementTransition{
					Duration: 200 * time.Millisecond,
					Ease:     ui.EaseOut,
					Enter:    &ui.Motion{Opacity: 0, Y: 10, Scale: 0.98},
					Exit:     &ui.Motion{Opacity: 0, Y: 6, Scale: 0.98},
				})
			default:
				panel.Width(640).MaxWidthPercent(92).MaxHeightPercent(92).Padding(22).Gap(14).Radius(16).Background(colBgElevated).Border(1, colLineStrong).InsetShadow(0, 1, 0, 0, colInsetHighlight).Shadow(0, 24, 60, 0, ui.RGBA(0, 0, 0, 0.65)).Transition(ui.ElementTransition{
					Duration: 200 * time.Millisecond,
					Ease:     ui.EaseOut,
					Enter:    &ui.Motion{Opacity: 0, Y: 10, Scale: 0.98},
					Exit:     &ui.Motion{Opacity: 0, Y: 6, Scale: 0.98},
				})
			}
			a.dialogView(c)
		})
	}
}

func (a *app) iconRail(c *ui.Context) {
	updates := a.updatableCount()
	ui.Column(c).Width(62).FillHeight().Shrink(0).Padding(16, 0).Gap(8).Background(colBgSidebar).BorderWidth(0, 1, 0, 0).BorderColor(colLine).AlignItems(ui.Center).Children(func() {
		// Signature Cute Spellbook Brand Mark
		if appBadgeBitmap != nil {
			ui.Image(c, appBadgeBitmap).Size(36, 36).Radius(10).Clip().Border(1, colAccentBorder).Shadow(0, 0, 16, 0, ui.RGBA(171, 238, 104, 0.24))
		} else {
			ui.Row(c).Size(32, 32).Radius(9).Gradient(ui.Hex("#c6f78e"), ui.Hex("#8cd943"), 135).Center().Shadow(0, 0, 18, 0, ui.RGBA(171, 238, 104, 0.25)).Children(func() {
				ui.Icon(c, svgLink).Size(16, 16).TextColor(colAccentFg)
			})
		}
		ui.Box(c).Height(10)

		type navItem struct {
			id, label string
			svg       *ui.SVG
			dot       bool
		}
		pushN, pullN, conflictN := a.vaultPendingCounts()
		items := []navItem{
			{id: "skills", label: "技能库", svg: svgGrid},
			{id: "vault", label: "托管同步", svg: svgCloud, dot: pushN+pullN+conflictN > 0},
			{id: "sources", label: "来源跟踪", svg: svgBranch, dot: updates > 0},
			{id: "agents", label: "Agents", svg: svgCPU},
			{id: "history", label: "操作记录", svg: svgClock, dot: len(a.state.Backups) > 0},
			{id: "settings", label: "设置", svg: svgSliders},
		}
		for _, item := range items {
			active := a.page == item.id
			btn := ui.ButtonBase(c.Key(item.id)).Label(item.label).Tooltip(item.label).Size(40, 40).Radius(10).Center().Cursor(ui.CursorPointer)
			if active {
				btn.Background(colBgActive).InsetShadow(0, 1, 0, 0, colInsetHighlight)
			} else if btn.Hovered() {
				btn.Background(colBgHover)
			}
			btn.Children(func() {
				tint := colText3
				if active {
					tint = colAccent
				} else if btn.Hovered() {
					tint = colText1
				}
				ui.Icon(c, item.svg).Size(18, 18).TextColor(tint)
				if item.dot {
					ui.Box(c).Absolute().Top(7).Right(7).Size(6, 6).Radius(3).Background(colWarn)
				}
			})
			if btn.Clicked() {
				a.page = item.id
				if item.id == "history" {
					a.refreshLogs()
				}
			}
		}
	})
}

func (a *app) topBar(c *ui.Context) {
	ui.Row(c).Height(58).FillWidth().Shrink(0).Padding(0, 28).Gap(16).BorderWidth(0, 0, 1, 0).BorderColor(colLine).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Fast Skills").FontSize(14.5).Bold().TextColor(colText1).SingleLine()
			if a.state.Vault != nil {
				pushN, pullN, conflictN := a.vaultPendingCounts()
				vLabel := a.state.Vault.Owner + "/" + a.state.Vault.Repo
				fg, bg, bdr := colAccent, colAccentSoft, colAccentBorder
				if conflictN > 0 {
					vLabel += fmt.Sprintf(" · %d 冲突", conflictN)
					fg, bg, bdr = colDanger, colDangerSoft, colDangerBorder
				} else if pushN+pullN > 0 {
					vLabel += fmt.Sprintf(" · %d 待同步", pushN+pullN)
					fg, bg, bdr = colWarn, colWarnSoft, colWarnBorder
				}
				vb := ui.ButtonBase(c.Key("topbar-vault")).Label(vLabel).Height(26).Padding(0, 10).Radius(99).Background(bg).Border(1, bdr).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				vb.Children(func() {
					statusDot(c, fg, 6)
					ui.Text(c, vLabel).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
				})
				if vb.Clicked() {
					a.page = "vault"
				}
			} else {
				vb := ui.ButtonBase(c.Key("topbar-vault-setup")).Label("配置托管仓库").Height(26).Padding(0, 10).Radius(99).Background(colBgSubtle).Border(1, colLineStrong).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				if vb.Hovered() {
					vb.Background(colBgHover).BorderColor(colAccentBorder)
				}
				vb.Children(func() {
					ui.Icon(c, svgCloud).Size(12, 12).TextColor(colAccent)
					ui.Text(c, "配置托管仓库").FontSize(11).FontWeight(500).TextColor(colText2).SingleLine()
				})
				if vb.Clicked() {
					a.openVaultWizard()
				}
			}
		})

		ui.Spacer(c)

		// Raycast-style Command Palette Trigger (⌘K)
		cmdBtn := ui.ButtonBase(c.Key("cmd-trigger")).Label("打开命令面板").Width(340).MaxWidthPercent(42).Height(34).Padding(0, 12).Radius(10).Border(1, colLine).Gap(8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
		if cmdBtn.Hovered() {
			cmdBtn.Background(colBgHover).BorderColor(colLineStrong)
		} else {
			cmdBtn.Background(colBgSubtle)
		}
		cmdBtn.Children(func() {
			ui.Icon(c, svgSearch).Size(14, 14).TextColor(colText3)
			ui.Text(c, "搜索技能、切换视图或执行命令…").Grow(1).FontSize(12.5).TextColor(colText3).SingleLine()
			ui.Row(c).Padding(2, 6).Radius(5).Background(colBgSubtle).Border(1, colLine).Children(func() {
				ui.Text(c, "⌘K").FontSize(10.5).TextColor(colText3).SingleLine()
			})
		})
		if cmdBtn.Clicked() {
			a.openCmdK()
		}

		ui.Spacer(c)

		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ghostButton(c, "discover", "查找已有", svgRadar, a.busy || !a.loaded).Clicked() {
				a.openDiscover()
			}
			if limeButton(c, "add-skill", "添加技能", svgPlus, a.busy || !a.loaded).Clicked() {
				a.openAdd("")
			}
		})
	})
}

func (a *app) skillsView(c *ui.Context) {
	updates := a.updatableCount()
	a.heading(c, "技能库", "点亮右侧 Agent 胶囊快速连接，点击技能行查看 SKILL.md 与版本策略。", func() {
		// Compact Segmented Filter Pills
		ui.Row(c).Gap(3).Padding(3).Radius(9).Background(colBgSubtle).Border(1, colLine).AlignItems(ui.Center).Children(func() {
			tabs := []struct {
				value, label string
			}{
				{"全部技能", fmt.Sprintf("全部 %d", len(a.state.Skills))},
				{"有更新", fmt.Sprintf("有更新 %d", updates)},
				{"未安装", "未安装"},
			}
			for _, tab := range tabs {
				active := a.filter == tab.value
				b := ui.ButtonBase(c.Key("tab-"+tab.value)).Label(tab.label).Padding(4, 10).Radius(6).Cursor(ui.CursorPointer)
				if active {
					b.Background(colBgSurface).InsetShadow(0, 1, 0, 0, colInsetHighlight)
				} else if b.Hovered() {
					b.Background(colBgHover)
				}
				b.Children(func() {
					col := colText3
					if active {
						col = colText1
					}
					ui.Text(c, tab.label).FontSize(12).FontWeight(500).TextColor(col).SingleLine()
				})
				if b.Clicked() {
					a.filter = tab.value
				}
			}
		})
		if subtleButton(c, "refresh", "检查更新", svgRefresh, a.busy || !a.loaded).Clicked() {
			a.sync(nil, false)
		}
	})

	// Inline Search + Source Type Filter + Quiet Stats
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.TextInput(c.Key("skill-search"), &a.search).Label("搜索技能").Placeholder("过滤技能名称、说明或来源…").Width(320)
		ui.Select(c.Key("skill-filter"), &a.sourceFilter, []string{"全部来源", "Git 技能", "本地技能"}).Label("筛选来源").Width(124)
		ui.Spacer(c)
		ui.Text(c, fmt.Sprintf("%d 技能 · %d 受管连接 · %d Agent", len(a.state.Skills), len(a.state.Installs), len(a.state.Agents))).FontSize(12).TextColor(colText3).SingleLine()
	})

	skills := []core.Skill{}
	for _, skill := range a.state.Skills {
		installed := slices.ContainsFunc(a.state.Installs, func(i core.Install) bool { return i.SkillID == skill.ID })
		src := a.sourceFor(skill.SourceID)
		hasUpdate := src != nil && src.Type == "git" && src.Status == "update-available" && !src.Pinned
		if a.filter == "有更新" && !hasUpdate || a.filter == "未安装" && installed {
			continue
		}
		if a.sourceFilter == "本地技能" && skill.SourceType != "local" || a.sourceFilter == "Git 技能" && skill.SourceType != "git" {
			continue
		}
		if query := strings.ToLower(strings.TrimSpace(a.search)); query != "" && !strings.Contains(strings.ToLower(skill.Name+" "+skill.Description+" "+skill.SourceName), query) {
			continue
		}
		skills = append(skills, skill)
	}

	if len(skills) == 0 {
		if len(a.state.Skills) == 0 {
			a.empty(c, "技能从这里连接", "从本地目录或 Git 仓库中选择单个技能。Agent 目录中已有的其他技能不会自动加入管理。")
		} else {
			a.empty(c, "没有匹配的技能", "调整搜索词或筛选条件后重试。")
		}
		return
	}

	// Elevated Obsidian List Container (Linear / Raycast style)
	ui.Column(c).FillWidth().Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Clip().Children(func() {
		for idx, skill := range skills {
			src := a.sourceFor(skill.SourceID)
			canUpdate := src != nil && src.Type == "git" && src.Status == "update-available" && !src.Pinned
			row := ui.Row(c.Key("row-"+skill.ID)).FillWidth().Padding(13, 18).Gap(14).AlignItems(ui.Center)
			if idx < len(skills)-1 {
				row.BorderWidth(0, 0, 1, 0).BorderColor(colLine)
			}
			if row.Hovered() {
				row.Background(colBgHover)
			}
			row.Children(func() {
				skillIconBox(c, skill.Name, 36)

				// Clickable main skill block -> opens Detail Drawer (key: detail-<name> for E2E)
				mainBtn := ui.ButtonBase(c.Key("detail-" + skill.Name)).Label(skill.Name).Disabled(a.busy).Grow(1).MinWidth(0).Justify(ui.Start).Cursor(ui.CursorPointer)
				mainBtn.Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, skill.Name).FontSize(14).Bold().TextColor(colText1).SingleLine()
							ui.Text(c, skill.SourceName).FontSize(11.5).TextColor(colText3).SingleLine()
							if src != nil {
								sourceStatusPill(c, src.Status, src.Pinned)
							}
						})
						desc := skill.Description
						if desc == "" {
							desc = skill.Path
						}
						ui.Text(c, desc).FontSize(12.5).TextColor(colText3).SingleLine()
					})
				})
				if mainBtn.Clicked() {
					a.openDetail(skill)
				}

				// Right: Quick Update + Interactive Agent Pills + Install Action
				ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
					if canUpdate {
						if warnButton(c, "quick-update-"+skill.Name, "更新", svgUp, a.busy).Clicked() {
							a.sync([]string{src.ID}, true)
						}
					}
					rowAgents := []core.Agent{}
					for _, ag := range a.state.Agents {
						if ag.Detected || a.installFor(skill.ID, ag.ID) != nil {
							rowAgents = append(rowAgents, ag)
						}
					}
					if len(rowAgents) > 5 {
						rowAgents = rowAgents[:5]
					}
					for _, ag := range rowAgents {
						ins := a.installFor(skill.ID, ag.ID)
						chip := ui.ButtonBase(c.Key("pill-"+skill.ID+"-"+ag.ID)).Label(shortAgentName(ag.Name, ag.ID)).Disabled(a.busy).Height(26).Padding(0, 9).Radius(7).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						dotColor := colText3
						txtColor := colText3
						if ins != nil {
							if ins.Status == "broken" {
								chip.Background(colDangerSoft).Border(1, colDangerBorder)
								dotColor = colDanger
								txtColor = colDanger
							} else {
								chip.Background(colAccentSoft).Border(1, colAccentBorder)
								dotColor = colAccent
								txtColor = colAccent
							}
						} else {
							chip.Border(1, colLine)
							if chip.Hovered() {
								chip.Background(colBgHover).BorderColor(colLineStrong)
								txtColor = colText1
							}
						}
						chip.Children(func() {
							statusDot(c, dotColor, 5)
							ui.Text(c, shortAgentName(ag.Name, ag.ID)).FontSize(11.5).FontWeight(500).TextColor(txtColor).SingleLine()
						})
						if chip.Clicked() {
							if ins != nil {
								id, agName, skName := ins.ID, ag.Name, skill.Name
								a.ask("卸载技能", "确认从「"+agName+"」移除「"+skName+"」的受管连接？技能源文件保留。", func() {
									a.work("卸载技能", func() (any, error) { return nil, a.manager.Uninstall([]string{id}) }, func(any) { a.modal = false })
								})
							} else {
								a.openInstallWithAgent(skill.ID, ag.ID)
							}
						}
					}
					if subtleButton(c, "install-"+skill.Name, "安装", nil, a.busy).Clicked() {
						a.openInstall([]string{skill.ID})
					}
				})
			})
		}
	})
}

func (a *app) sourcesView(c *ui.Context) {
	updates := a.updatableCount()
	a.heading(c, "来源跟踪", "每个技能独立记录 Git 来源、分支、版本锁定和自动更新策略。", func() {
		if subtleButton(c, "check-all", "检查更新", svgRefresh, a.busy || !a.loaded).Clicked() {
			a.sync(nil, false)
		}
		label := "更新未锁定项"
		if updates > 0 {
			label = fmt.Sprintf("更新未锁定项 (%d)", updates)
		}
		if limeButton(c, "update-all", label, svgUp, a.busy || !a.loaded).Clicked() {
			a.sync(nil, true)
		}
	})
	if len(a.state.Sources) == 0 {
		a.empty(c, "还没有跟踪的技能", "先在技能库中添加一个本地或 Git 技能。")
		return
	}
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		for _, source := range a.state.Sources {
			ui.Column(c.Key(source.ID)).FillWidth().Padding(18, 20).Gap(12).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					skillIconBox(c, source.SkillName, 34)
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, source.Name).FontSize(15).Bold().TextColor(colText1).SingleLine()
							sourceStatusPill(c, source.Status, source.Pinned)
						})
						location := source.Path
						if source.Type == "git" {
							location = source.URL
						}
						ui.Text(c, location).FontSize(12).TextColor(colText3).SingleLine()
					})
					if dangerGhostButton(c, "remove-source-"+source.SkillName, "移除跟踪", a.busy).Clicked() {
						id := source.ID
						a.ask("移除跟踪", "移除「"+source.Name+"」的来源记录；源文件会保留。已有受管安装需先卸载。", func() {
							a.work("移除跟踪", func() (any, error) { return nil, a.manager.RemoveSource(id) }, func(any) { a.modal = false })
						})
					}
				})

				// Path & version strip
				ui.Row(c).FillWidth().Padding(10, 12).Radius(9).Background(colBgSubtle).Border(1, colLine).Gap(16).AlignItems(ui.Center).Children(func() {
					if source.SharedPath != "" {
						ui.Text(c, "托管位置  "+source.SharedPath).FontSize(12).TextColor(colText2).Grow(1).SingleLine()
					} else if source.Type == "local" && source.SkillPath != nil {
						ui.Text(c, "原地位置  "+filepath.Join(source.Path, filepath.FromSlash(*source.SkillPath))).FontSize(12).TextColor(colText2).Grow(1).SingleLine()
					}
					if source.Type == "git" {
						ui.Text(c, source.Branch+" · "+short(source.Revision)).FontSize(12).TextColor(colAccent).SingleLine()
					}
				})

				if source.Type == "git" {
					ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
						auto := source.AutoUpdate
						if ui.Checkbox(c.Key("auto-"+source.SkillName), &auto, "自动更新").Disabled(a.busy).Changed() {
							id, value := source.ID, auto
							a.work("保存更新策略", func() (any, error) { return a.manager.SetSource(id, &value, nil) }, nil)
						}
						pinned := source.Pinned
						if ui.Checkbox(c.Key("pin-"+source.SkillName), &pinned, "固定当前版本").Disabled(a.busy).Changed() {
							id, value := source.ID, pinned
							a.work("保存版本设置", func() (any, error) { return a.manager.SetSource(id, nil, &value) }, nil)
						}
						ui.Spacer(c)
						if source.CheckedAt != "" {
							ui.Text(c, "上次检查："+source.CheckedAt).FontSize(11.5).TextColor(colText3).SingleLine()
						}
						if subtleButton(c, "check-"+source.SkillName, "检查", nil, a.busy).Clicked() {
							a.sync([]string{source.ID}, false)
						}
						if source.Status == "update-available" && !source.Pinned {
							if warnButton(c, "update-"+source.SkillName, "更新", svgUp, a.busy).Clicked() {
								a.sync([]string{source.ID}, true)
							}
						} else if subtleButton(c, "update-"+source.SkillName, "更新", nil, a.busy || source.Pinned).Clicked() {
							a.sync([]string{source.ID}, true)
						}
					})
				} else {
					ui.Text(c, "本地技能：直接修改技能目录中的文件，所有已连接 Agent 即时生效。").FontSize(12).TextColor(colText3)
				}

				if source.Error != "" {
					ui.Row(c).Padding(9, 12).Radius(8).Background(colDangerSoft).Border(1, colDangerBorder).Gap(8).Children(func() {
						ui.Icon(c, svgAlert).Size(14, 14).TextColor(colDanger)
						ui.Text(c, source.Error).FontSize(12.5).TextColor(colDanger)
					})
				}
				for _, warning := range source.Warnings {
					ui.Row(c).Padding(9, 12).Radius(8).Background(colWarnSoft).Border(1, colWarnBorder).Gap(8).Children(func() {
						ui.Icon(c, svgAlert).Size(14, 14).TextColor(colWarn)
						ui.Text(c, warning).FontSize(12.5).TextColor(colWarn)
					})
				}
			})
		}
	})
}

func (a *app) agentsView(c *ui.Context) {
	a.heading(c, "Agents", "为每个 Agent 设置安装目录；目录中未由 Fast Skills 管理的技能继续由你自由管理。", func() {
		if limeButton(c, "add-agent", "添加 Agent", svgPlus, a.busy).Clicked() {
			a.agent = core.Agent{}
			a.dialog = "agent"
			a.modal = true
		}
	})
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		for _, agent := range a.state.Agents {
			ui.Column(c.Key(agent.ID)).FillWidth().Padding(18, 20).Gap(12).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Size(38, 38).Radius(10).Background(colBgElevated).Border(1, colLineStrong).Center().Shrink(0).Children(func() {
						ui.Text(c, agentMonogram(agent.Name, agent.ID)).FontSize(12).Bold().TextColor(colAccent)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, agent.Name).FontSize(15.5).Bold().TextColor(colText1)
							if agent.Detected {
								statusPill(c, "本机已检测到", svgCheck, colAccent, colAccentSoft)
							} else {
								statusPill(c, "本机未检测到", nil, colText3, colBgSubtle)
							}
							statusPill(c, countLabel(agent.InstallCount, "个受管安装"), nil, colText2, colBgSubtle)
						})
						ui.Text(c, agent.Path).FontSize(12).TextColor(colText3).SingleLine()
					})
					if subtleButton(c, "edit-agent-"+agent.ID, "编辑", nil, a.busy).Clicked() {
						a.agent = agent
						a.dialog = "agent"
						a.modal = true
					}
					if dangerGhostButton(c, "remove-agent-"+agent.ID, "移除", a.busy).Clicked() {
						id := agent.ID
						a.ask("移除 Agent", "移除「"+agent.Name+"」的目录配置，保留文件。有受管技能时需先卸载。", func() {
							a.work("移除 Agent", func() (any, error) { return nil, a.manager.RemoveAgent(id) }, func(any) { a.modal = false })
						})
					}
				})

				hasInstalls := false
				for _, install := range a.state.Installs {
					if install.AgentID != agent.ID {
						continue
					}
					hasInstalls = true
					ui.Row(c.Key(install.ID)).FillWidth().Padding(9, 12).Radius(9).Background(colBgSubtle).Border(1, colLine).Gap(10).AlignItems(ui.Center).Children(func() {
						dot := colAccent
						if install.Status == "broken" || install.Status == "conflict" {
							dot = colDanger
						}
						statusDot(c, dot, 6)
						ui.Text(c, install.Name).FontSize(13.5).Bold().TextColor(colText1)
						ui.Text(c, status(install.Status)).FontSize(12).TextColor(colText2)
						ui.Spacer(c)
						if dangerGhostButton(c, "uninstall-"+agent.ID+"-"+install.Name, "卸载", a.busy).Clicked() {
							id := install.ID
							a.ask("卸载技能", "移除这一项的受管软链接和安装记录，保留托管目录（~/.fast-skills/skills）中的技能源文件。", func() {
								a.work("卸载技能", func() (any, error) { return nil, a.manager.Uninstall([]string{id}) }, func(any) { a.modal = false })
							})
						}
					})
				}
				if !hasInstalls {
					ui.Text(c, "尚未安装受管技能。").FontSize(12).TextColor(colText3)
				}
			})
		}
	})
}

func (a *app) historyView(c *ui.Context) {
	if a.logPath == "" && a.manager != nil {
		a.refreshLogs()
	}
	a.heading(c, "操作记录与运行日志", "查看来源与安装变更、还原原副本，或排查网络同步与软链接运行日志。", nil)
	if len(a.state.Backups) > 0 {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			ui.Text(c, fmt.Sprintf("可恢复的副本 (%d)", len(a.state.Backups))).FontSize(13).Bold().TextColor(colWarn)
			for _, backup := range a.state.Backups {
				ui.Row(c.Key(backup.ID)).FillWidth().Padding(14, 18).Gap(12).Radius(12).Background(colBgSurface).Border(1, colWarnBorder).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, backup.Name).FontSize(14).Bold().TextColor(colText1)
							statusPill(c, backup.AgentID, nil, colWarn, colWarnSoft)
						})
						ui.Text(c, backup.OriginalPath).FontSize(12).TextColor(colText3).SingleLine()
					})
					if subtleButton(c, "restore-"+backup.Name, "恢复副本", nil, a.busy).Clicked() {
						id := backup.ID
						a.ask("恢复原副本", "恢复「"+backup.Name+"」接管前的文件，并移除对应安装记录。若目标已被外部修改则停止恢复。", func() {
							a.work("恢复副本", func() (any, error) { return nil, a.manager.RestoreBackup(id) }, func(any) { a.modal = false })
						})
					}
				})
			}
		})
	}

	// Persistent runtime & operation diagnostic logs
	ui.Column(c).FillWidth().Padding(18, 20).Gap(10).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "运行与诊断日志").FontSize(14.5).Bold().TextColor(colText1)
				logLoc := a.logPath
				if logLoc == "" {
					logLoc = filepath.Join(a.state.Root, "logs", "app.log")
				}
				ui.Text(c, logLoc+"（自动轮转、已脱敏，不含任何密码或 Token）").FontSize(11.5).TextColor(colText3).SingleLine()
			})
			ui.Row(c).Gap(6).Shrink(0).Children(func() {
				if subtleButton(c, "log-refresh", "刷新日志", svgRefresh, a.busy).Clicked() {
					a.refreshLogs()
					a.message = "已刷新最新运行日志。"
				}
				if subtleButton(c, "log-copy", "复制日志", svgCopy, a.logText == "").Clicked() {
					a.copyText(a.logText)
					a.message = "已复制运行日志到剪贴板。"
				}
				if subtleButton(c, "log-open-dir", "打开日志目录", svgFolder, a.busy).Clicked() {
					dir := filepath.Join(a.state.Root, "logs")
					if a.logPath != "" {
						dir = filepath.Dir(a.logPath)
					}
					a.openFolder(dir)
				}
				if dangerGhostButton(c, "log-clear", "清空日志", a.busy || a.logText == "").Clicked() {
					a.work("清空运行日志", func() (any, error) { return nil, a.manager.ClearLogs() }, func(any) {
						a.refreshLogs()
					})
				}
			})
		})
		displayLog := a.logText
		if displayLog == "" {
			displayLog = "暂无运行日志。执行同步、安装、扫描或连接测试后将自动记录在此。"
		}
		ui.TextArea(c.Key("runtime-log-viewer"), &displayLog).Label("运行与诊断日志").ReadOnly(true).Height(220)
	})

	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, "最近操作").FontSize(13).Bold().TextColor(colText3)
		if len(a.state.Events) == 0 {
			a.empty(c, "还没有操作记录", "你的来源添加、软链接安装、版本更新和副本恢复都会记录在这里。")
			return
		}
		ui.Column(c).FillWidth().Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
			for idx, event := range a.state.Events {
				row := ui.Row(c.Key(event.ID)).FillWidth().Padding(13, 18).Gap(12).AlignItems(ui.Center)
				if idx < len(a.state.Events)-1 {
					row.BorderWidth(0, 0, 1, 0).BorderColor(colLine)
				}
				row.Children(func() {
					statusDot(c, colAccent, 6)
					ui.Text(c, event.Message).Grow(1).FontSize(13).TextColor(colText1)
					ui.Text(c, event.Time).FontSize(11.5).TextColor(colText3).SingleLine()
				})
			}
		})
	})
}

func (a *app) settingsView(c *ui.Context) {
	a.heading(c, "设置", "配置后台托盘定时检查间隔，并查看桌面与 CLI 共用的本机数据目录。", nil)
	ui.Column(c).FillWidth().MaxWidth(720).Gap(14).Children(func() {
		ui.Column(c).FillWidth().Padding(20).Gap(16).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
			ui.Text(c, "后台运行与自动更新").FontSize(15).Bold().TextColor(colText1)
			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "自动检查间隔（分钟）").FontSize(13).FontWeight(500).TextColor(colText1)
				ui.TextInput(c.Key("interval"), &a.interval).Label("自动检查间隔（分钟）").Width(200)
				ui.Text(c, "范围 1–10080 分钟；固定版本与存在本地修改的技能始终保持不变。").FontSize(12).TextColor(colText3)
			})
			ui.Divider(c)
			ui.Column(c).Gap(6).Children(func() {
				ui.Checkbox(c.Key("keep-running"), &a.keepRunning, "关闭窗口后继续在系统托盘运行").Disabled(a.busy)
				if a.trayError != "" {
					ui.Text(c, a.trayError).FontSize(12).TextColor(colWarn)
				}
				ui.Text(c, "退出应用会停止后台检查。此设置不会注册开机启动。").FontSize(12).TextColor(colText3)
			})
			ui.Row(c).Children(func() {
				if limeButton(c, "save-settings", "保存设置", svgCheck, a.busy || !a.loaded).Clicked() {
					a.saveSettings()
				}
			})
		})

		ui.Column(c).FillWidth().Padding(20).Gap(12).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
			ui.Text(c, "CLI 与桌面共用数据目录").FontSize(15).Bold().TextColor(colText1)
			ui.Column(c).Padding(12, 14).Radius(9).Background(colBgSubtle).Border(1, colLine).Gap(4).Children(func() {
				ui.Text(c, "托管技能目录（所有 Agent 软链接目标）").FontSize(11.5).TextColor(colText3)
				ui.Text(c, a.state.SharedRoot).FontSize(12.5).TextColor(colText1)
			})
			ui.Column(c).Padding(12, 14).Radius(9).Background(colBgSubtle).Border(1, colLine).Gap(4).Children(func() {
				ui.Text(c, "管理数据目录").FontSize(11.5).TextColor(colText3)
				ui.Text(c, a.state.Root).FontSize(12.5).TextColor(colText1)
			})
			ui.Text(c, "CLI 与原生桌面通过同一操作系统文件锁协调读写。").FontSize(12).TextColor(colText3)
		})
	})
}
