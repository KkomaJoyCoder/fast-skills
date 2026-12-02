package desktop

import (
	"fmt"
	"path/filepath"
	"strings"

	"fastskills/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) dialogView(c *ui.Context) {
	switch a.dialog {
	case "add":
		a.addDialog(c)
	case "install":
		a.installDialog(c)
	case "agent":
		a.agentDialog(c)
	case "discover":
		a.discoverDialog(c)
	case "cmdk":
		a.cmdKDialog(c)
	case "vault-wizard":
		a.vaultWizardDialog(c)
	case "vault-conflict":
		a.vaultConflictDialog(c)
	case "detail":
		a.detailDrawer(c)
	case "delete-skill":
		a.deleteSkillDialog(c)
	case "confirm":
		ui.Text(c, a.confirmTitle).FontSize(19).Bold().TextColor(colText1)
		ui.Text(c, a.confirmText).FontSize(13.5).TextColor(colText2)
		a.notice(c)
		a.footer(c, "确认", false, func() {
			if a.confirmAction != nil {
				a.confirmAction()
			}
		})
	}
}

func (a *app) detailDrawer(c *ui.Context) {
	src := a.sourceFor(a.detail.SourceID)
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		skillIconBox(c, a.detail.Name, 40)
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, a.detail.Name).FontSize(20).Bold().TextColor(colText1).SingleLine()
				if src != nil {
					sourceStatusPill(c, src.Status, src.Pinned)
				}
			})
			ui.Text(c, a.detail.Path).FontSize(11.5).TextColor(colText3).SingleLine()
		})
		if ghostButton(c, "detail-x", "关闭", svgClose, false).Clicked() {
			a.modal = false
		}
	})

	if a.detail.Description != "" {
		ui.Text(c, a.detail.Description).FontSize(13).TextColor(colText2)
	}

	if a.detailTab == "" {
		a.detailTab = "md"
	}
	linkedCount := 0
	for _, ag := range a.state.Agents {
		if a.installFor(a.detail.ID, ag.ID) != nil {
			linkedCount++
		}
	}
	segmentedTabs(c, "detail-tabs", &a.detailTab, []tabOption{
		{id: "md", label: "SKILL.md 预览"},
		{id: "agents", label: "Agent 挂载", badge: fmt.Sprintf("%d", linkedCount)},
	})

	if a.detailTab == "agents" {
		ui.Scroll(c.Key("detail-agents-scroll")).Grow(1).FillWidth().Gap(8).Children(func() {
			for _, ag := range a.state.Agents {
				ins := a.installFor(a.detail.ID, ag.ID)
				if !ag.Detected && ins == nil {
					continue
				}
				ui.Row(c.Key("detail-ag-"+ag.ID)).FillWidth().Padding(10, 12).Radius(10).Background(colBgSubtle).Border(1, colLine).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
						ui.Text(c, ag.Name).FontSize(13).Bold().TextColor(colText1).SingleLine()
						ui.Text(c, ag.Path).FontSize(11).TextColor(colText3).SingleLine()
					})
					if ins != nil {
						if ins.Status == "broken" {
							statusPill(c, "链接失效", svgAlert, colDanger, colDangerSoft)
						} else {
							statusPill(c, "已挂载", svgCheck, colAccent, colAccentSoft)
						}
						if dangerGhostButton(c, "detail-uninst-"+ag.ID, "卸载", a.busy).Clicked() {
							id, agName, skName := ins.ID, ag.Name, a.detail.Name
							a.ask("卸载技能", "确认从「"+agName+"」移除「"+skName+"」的受管连接？技能源文件保留。", func() {
								a.work("卸载技能", func() (any, error) { return nil, a.manager.Uninstall([]string{id}) }, func(any) { a.modal = false })
							})
						}
					} else {
						statusPill(c, "未挂载", nil, colText3, colBgSurface)
						if subtleButton(c, "detail-inst-"+ag.ID, "挂载", nil, a.busy).Clicked() {
							a.openInstallWithAgent(a.detail.ID, ag.ID)
						}
					}
				})
			}
		})
	} else {
		ui.TextArea(c.Key("skill-content"), &a.content).Label("SKILL.md 内容").ReadOnly(true).Grow(1).MinHeight(240)
	}

	ui.Row(c).Gap(10).FillWidth().AlignItems(ui.Center).Children(func() {
		if dangerGhostButton(c, "detail-delete", "删除托管", a.busy).Clicked() {
			a.openDeleteSkill(a.detail.Name)
		}
		ui.Spacer(c)
		if subtleButton(c, "open-skill-folder", "打开技能目录", svgFolder, a.busy).Clicked() {
			a.openFolder(a.detail.Path)
		}
		if subtleButton(c, "detail-install", "管理 Agent 连接", svgLink, a.busy).Clicked() {
			a.openInstall([]string{a.detail.ID})
		}
		if limeButton(c, "detail-close", "完成", nil, false).Clicked() {
			a.modal = false
		}
	})
}

func (a *app) deleteSkillDialog(c *ui.Context) {
	name := a.deleteSkillName
	hasVault := a.state.Vault != nil

	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Size(36, 36).Radius(10).Background(colDangerSoft).Border(1, colDangerBorder).Center().Shrink(0).Children(func() {
			ui.Icon(c, svgAlert).Size(18, 18).TextColor(colDanger)
		})
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, "删除托管技能「"+name+"」").FontSize(18).Bold().TextColor(colText1)
			ui.Text(c, "此操作需要二次确认，请核对影响范围后勾选确认框。").FontSize(12).TextColor(colText2)
		})
	})

	ui.Column(c).FillWidth().Padding(14, 16).Gap(6).Radius(10).Background(colDangerSoft).Border(1, colDangerBorder).Children(func() {
		ui.Text(c, "• 卸载本机所有 Agent 目录中指向「"+name+"」的受管软链接").FontSize(12.5).TextColor(colText1)
		ui.Text(c, "• 先自动备份本机副本（可在「操作记录」页恢复），再移除本机托管目录").FontSize(12.5).TextColor(colText1)
		if hasVault {
			ui.Text(c, "• 同步从远端托管仓库删除该技能；其他设备下次同步时将自动备份后移除").FontSize(12.5).Bold().TextColor(colDanger)
		}
	})

	checkLabel := "我已确认删除本机托管技能「" + name + "」并卸载各 Agent 软链接（保留备份）"
	if hasVault {
		checkLabel = "我已确认删除「" + name + "」，并同步从远端托管仓库及其他设备移除（均保留备份）"
	}
	ui.Checkbox(c.Key("delete-skill-confirm"), &a.deleteConfirmChecked, checkLabel).Disabled(a.busy)

	a.notice(c)

	ui.Row(c).Gap(10).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		if subtleButton(c, "delete-cancel", "取消", nil, a.busy).Clicked() {
			a.modal = false
		}
		if dangerButton(c, "delete-confirm", "确认删除", svgAlert, a.busy || !a.deleteConfirmChecked).Clicked() {
			target := name
			syncRemote := hasVault
			a.work("删除托管技能", func() (any, error) {
				if err := a.manager.DeleteManagedSkill(a.ctx, target, syncRemote); err != nil {
					return nil, err
				}
				var diffs []core.VaultSkillDiff
				if syncRemote {
					diffs, _ = a.manager.VaultStatus(a.ctx)
				}
				return diffs, nil
			}, func(value any) {
				if diffs, ok := value.([]core.VaultSkillDiff); ok && diffs != nil {
					a.vaultDiffs = diffs
				}
				a.modal = false
				a.message = "已删除托管技能「" + target + "」（旧副本已备份）。"
			})
		}
	})
}

func (a *app) cmdKDialog(c *ui.Context) {
	ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, svgSearch).Size(16, 16).TextColor(colText3)
		ui.TextInput(c.Key("cmdk-input"), &a.cmdQuery).Label("命令搜索").Placeholder("搜索技能、切换页面或执行操作…").Grow(1)
		ui.Row(c).Padding(2, 6).Radius(5).Background(colBgSubtle).Border(1, colLine).Children(func() {
			ui.Text(c, "ESC").FontSize(10.5).TextColor(colText3)
		})
	})
	ui.Divider(c)
	q := strings.ToLower(strings.TrimSpace(a.cmdQuery))
	type cmdAction struct {
		key, title, hint string
		run              func()
	}
	actions := []cmdAction{
		{"cmd-add", "添加技能…", "动作", func() { a.openAdd("") }},
		{"cmd-vault-wiz", "配置个人托管仓库向导", "托管", func() { a.openVaultWizard() }},
		{"cmd-vault-sync", "前往：托管与多机同步", "页面", func() { a.page = "vault"; a.modal = false }},
		{"cmd-check", "检查全部来源更新", "同步", func() { a.modal = false; a.sync(nil, false) }},
		{"cmd-discover", "查找 Agent 目录中已有技能", "扫描", func() { a.openDiscover() }},
		{"cmd-nav-skills", "前往：技能库", "页面", func() { a.page = "skills"; a.modal = false }},
		{"cmd-nav-sources", "前往：来源跟踪", "页面", func() { a.page = "sources"; a.modal = false }},
		{"cmd-nav-agents", "前往：Agents", "页面", func() { a.page = "agents"; a.modal = false }},
		{"cmd-nav-history", "前往：操作记录", "页面", func() { a.page = "history"; a.modal = false }},
		{"cmd-nav-settings", "前往：设置", "页面", func() { a.page = "settings"; a.modal = false }},
	}
	for _, sk := range a.state.Skills {
		skill := sk
		actions = append(actions, cmdAction{
			key:   "cmd-sk-" + skill.ID,
			title: "打开技能：" + skill.Name,
			hint:  skill.SourceName,
			run:   func() { a.openDetail(skill) },
		})
	}
	ui.Scroll(c.Key("cmdk-list")).MaxHeight(340).Gap(4).Children(func() {
		matched := 0
		for _, act := range actions {
			if q != "" && !strings.Contains(strings.ToLower(act.title+" "+act.hint), q) {
				continue
			}
			matched++
			item := ui.ButtonBase(c.Key(act.key)).Label(act.title).FillWidth().Padding(9, 12).Radius(9).Justify(ui.SpaceBetween).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if item.Hovered() {
				item.Background(colBgHover)
			}
			item.Children(func() {
				ui.Text(c, act.title).FontSize(13).TextColor(colText1).SingleLine()
				statusPill(c, act.hint, nil, colText3, colBgSubtle)
			})
			if item.Clicked() {
				act.run()
			}
		}
		if matched == 0 {
			ui.Text(c, "没有匹配的命令或技能").Padding(16, 12).FontSize(13).TextColor(colText3)
		}
	})
}

func (a *app) addInput() core.SourceInput {
	kind := "local"
	if a.add.kind == "Git 仓库" {
		kind = "git"
	}
	input := core.SourceInput{Type: kind, Path: a.add.location, URL: a.add.location, Name: a.add.name, Branch: a.add.branch, InPlace: a.add.inPlace, AutoUpdate: a.add.auto}
	if a.add.scan != nil && a.add.selected != "" {
		selected := a.add.selected
		input.SkillPath = &selected
	}
	return input
}

func (a *app) addDialog(c *ui.Context) {
	// Live smart detection (URL / GitHub tree / npx skills / npm / Gitea / local)
	var liveParsed *core.ParsedInput
	if strings.TrimSpace(a.add.location) != "" {
		if p, err := core.ParseSmartInput(a.add.location); err == nil {
			liveParsed = &p
		}
	}

	ui.Column(c).Gap(3).Children(func() {
		ui.Text(c, "添加技能").FontSize(19).Bold().TextColor(colText1)
		ui.Text(c, "支持直接粘贴本地目录、GitHub/GitLab/Gitea 链接、npx/npm 命令或 SKILL.md 地址，自动识别解析。").FontSize(12.5).TextColor(colText2)
	})

	ui.Scroll(c.Key("add-form-scroll")).Shrink(1).Gap(10).Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "来源类型").Width(82).FontSize(13).TextColor(colText2)
			if ui.Select(c.Key("source-kind"), &a.add.kind, []string{"本地目录", "Git 仓库"}).Label("来源类型").Disabled(a.busy).Changed() {
				a.add.scan = nil
				a.add.selected = ""
				a.add.parsed = nil
			}
			if liveParsed != nil && liveParsed.Kind != "local" {
				statusPill(c, "已识别："+liveParsed.Label, svgSpark, colPurple, colPurpleSoft)
			}
		})
		label := "技能来源"
		if a.add.kind == "Git 仓库" {
			label = "Git 仓库 / 链接 / 命令"
		}
		ui.Text(c, label).FontSize(12.5).Bold().TextColor(colText1)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.TextInput(c.Key("source-location"), &a.add.location).Label(label).Placeholder("目录路径 / GitHub 链接 / npx skills add ... / npm i ...").Grow(1).Disabled(a.busy).Changed() {
				a.add.scan = nil
				a.add.selected = ""
				a.add.parsed = nil
				if p, err := core.ParseSmartInput(a.add.location); err == nil {
					if p.Kind == "git" || p.Kind == "github-tree" || p.Kind == "npx-skills" {
						a.add.kind = "Git 仓库"
						if p.Branch != "" && a.add.branch == "" {
							a.add.branch = p.Branch
						}
					}
				}
			}
			if a.add.kind == "本地目录" && subtleButton(c, "browse-source", "选择目录", svgFolder, a.busy).Clicked() {
				a.work("选择目录", func() (any, error) {
					paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "选择包含技能的目录", Directory: true, ShowHiddenFiles: true})
					if err != nil {
						return nil, err
					}
					if len(paths) > 0 {
						return paths[0], nil
					}
					return "", nil
				}, func(value any) {
					if value.(string) != "" {
						a.add.location = value.(string)
						a.add.scan = nil
						a.add.selected = ""
					}
				})
			}
		})
		if liveParsed != nil && liveParsed.Kind != "local" && liveParsed.Hint != "" {
			ui.Text(c, liveParsed.Hint).FontSize(11.5).TextColor(colText2)
		}
		if a.add.kind == "Git 仓库" {
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "分支（可选）").Width(96).FontSize(12.5).TextColor(colText2)
				if ui.TextInput(c.Key("source-branch"), &a.add.branch).Label("Git 分支").Placeholder("留空使用默认分支").Grow(1).Disabled(a.busy).Changed() {
					a.add.scan = nil
					a.add.selected = ""
				}
			})
		}
		ui.Row(c).Children(func() {
			if subtleButton(c, "inspect-source", "查找技能", svgSearch, a.busy || strings.TrimSpace(a.add.location) == "").Clicked() {
				loc, branch := a.add.location, a.add.branch
				useSmart := liveParsed != nil && liveParsed.Kind != "local" && liveParsed.Kind != "git"
				if useSmart {
					a.work("解析并查找技能", func() (any, error) {
						p, res, err := a.manager.InspectSmart(a.ctx, loc, branch)
						return struct {
							p core.ParsedInput
							r core.ScanResult
						}{p, res}, err
					}, func(value any) {
						out := value.(struct {
							p core.ParsedInput
							r core.ScanResult
						})
						a.add.parsed = &out.p
						a.add.scan = &out.r
						a.add.selected = ""
						if out.p.SkillPath != "" {
							a.add.selected = out.p.SkillPath
						} else if len(out.r.Skills) == 1 {
							a.add.selected = out.r.Skills[0].RelativePath
						}
						if len(out.r.Skills) == 0 {
							a.failure = "未在目标源中发现可用的 SKILL.md。"
						}
					})
				} else {
					input := a.addInput()
					a.work("查找技能", func() (any, error) { return a.manager.InspectSource(a.ctx, input) }, func(value any) {
						result := value.(core.ScanResult)
						a.add.scan = &result
						a.add.selected = ""
						if len(result.Skills) == 1 {
							a.add.selected = result.Skills[0].RelativePath
						}
						if len(result.Skills) == 0 {
							a.failure = "此目录没有可用的 SKILL.md，请选择具体的技能目录。"
						}
					})
				}
			}
		})
		if a.add.scan != nil && len(a.add.scan.Skills) > 0 {
			options := []string{}
			names := map[string]string{}
			for _, skill := range a.add.scan.Skills {
				options = append(options, skill.RelativePath)
				names[skill.RelativePath] = skill.Name
			}
			ui.Divider(c)
			ui.Text(c, fmt.Sprintf("找到 %d 个技能，选择其中一个", len(options))).FontSize(13).Bold().TextColor(colText1)
			ui.Select(c.Key("source-skill"), &a.add.selected, options).Label("选择单个技能").Placeholder("选择技能路径").Disabled(a.busy)
			if a.add.selected != "" {
				ui.Column(c).Padding(10, 12).Radius(9).Background(colBgSubtle).Border(1, colLine).Gap(3).Children(func() {
					ui.Text(c, "技能名称："+names[a.add.selected]).FontSize(12.5).Bold().TextColor(colAccent)
					if !a.add.inPlace {
						ui.Text(c, "托管位置："+filepath.Join(a.state.SharedRoot, names[a.add.selected])).FontSize(11.5).TextColor(colText2).SingleLine()
					}
				})
			}
			if len(a.add.scan.Warnings) > 0 {
				ui.Text(c, strings.Join(a.add.scan.Warnings, "\n")).FontSize(12).MaxHeight(60).TextColor(colWarn)
			}
			ui.Checkbox(c.Key("in-place"), &a.add.inPlace, "原地跟踪，不复制到托管目录").Disabled(a.busy)
			if a.add.kind == "Git 仓库" {
				ui.Checkbox(c.Key("source-auto"), &a.add.auto, "启用这个技能的自动更新").Disabled(a.busy)
			}
			if a.state.Vault != nil {
				ui.Checkbox(c.Key("enroll-vault"), &a.add.enrollVault, "立即同步至个人托管仓库（定时任务也会自动同步全部托管技能）").Disabled(a.busy)
			}
			ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "显示名称（可选）").Width(120).FontSize(12.5).TextColor(colText2)
				ui.TextInput(c.Key("source-name"), &a.add.name).Label("显示名称").Grow(1).Disabled(a.busy)
			})
		}
	})

	a.notice(c)
	a.footer(c, "添加所选技能", a.add.scan == nil || a.add.selected == "", func() {
		input := a.addInput()
		raw := a.add.location
		useSmart := a.add.parsed != nil && a.add.parsed.Kind != "local" && a.add.parsed.Kind != "git"
		enroll := a.state.Vault != nil && a.add.enrollVault
		a.work("添加技能", func() (any, error) {
			a.reportProgress("添加技能", "正在解析并拉取技能文件…", 0.30)
			var src core.Source
			var err error
			if useSmart {
				src, err = a.manager.AddSmart(a.ctx, raw, input)
			} else {
				src, err = a.manager.AddSource(a.ctx, input)
			}
			if err != nil {
				return nil, err
			}
			a.reportProgress("自动挂载 Agent", "正在为已启用的 Agent 创建软链接…", 0.62)
			_, _ = a.manager.ReconcileAutoMounts()
			if enroll && src.SkillName != "" {
				a.reportProgress("推送到个人托管仓库", "正在同步「"+src.SkillName+"」至远端仓库…", 0.82)
				_, _ = a.manager.EnrollSkillsToVault(a.ctx, []string{src.SkillName})
			}
			a.reportProgress("完成", "正在刷新技能库…", 0.95)
			return src, nil
		}, func(any) { a.modal = false; a.page = "skills" })
	})
}

func (a *app) installAgentIDs() []string {
	ids := []string{}
	for _, agent := range a.state.Agents {
		if a.install.agents[agent.ID] {
			ids = append(ids, agent.ID)
		}
	}
	return ids
}

func (a *app) installRemoveIDs() []string {
	ids := []string{}
	for _, ag := range a.state.Agents {
		if a.install.initialAgents[ag.ID] && !a.install.agents[ag.ID] {
			for _, sid := range a.install.skills {
				if ins := a.installFor(sid, ag.ID); ins != nil {
					ids = append(ids, ins.ID)
				}
			}
		}
	}
	return ids
}

func (a *app) installDialog(c *ui.Context) {
	visibleAgents := []core.Agent{}
	hiddenCount := 0
	detectedCount := 0
	for _, ag := range a.state.Agents {
		if ag.Detected {
			detectedCount++
		}
		mustShow := ag.Detected || a.install.agents[ag.ID] || a.install.initialAgents[ag.ID] || a.install.partialAgents[ag.ID] || a.install.showAllAgents
		if mustShow {
			visibleAgents = append(visibleAgents, ag)
		} else {
			hiddenCount++
		}
	}

	ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "安装到本机 Code Agent").FontSize(20).Bold().TextColor(colText1)
			ui.Text(c, fmt.Sprintf("已选 %d 个技能 · 扫描到 %d 个本机 Agent。已安装的已自动勾选，勾选新项即可安装或重新同步软链接。", len(a.install.skills), detectedCount)).FontSize(12).TextColor(colText2)
		})
		if ghostButton(c, "install-x", "关闭", svgClose, false).Clicked() {
			a.modal = false
		}
	})

	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "本机已检测到的 Code Agent").FontSize(12.5).Bold().TextColor(colText2)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if hiddenCount > 0 || a.install.showAllAgents {
				toggleLabel := fmt.Sprintf("显示未检测到的 Agent (%d)", hiddenCount)
				if a.install.showAllAgents {
					toggleLabel = "仅看本机已检测到"
				}
				if subtleButton(c, "install-toggle-all-agents", toggleLabel, nil, a.busy).Clicked() {
					a.install.showAllAgents = !a.install.showAllAgents
				}
			}
			if subtleButton(c, "install-rescan-agents", "重新扫描", svgRefresh, a.busy).Clicked() {
				a.work("扫描本机 Code Agent", func() (any, error) { return nil, nil }, func(any) {
					a.message = ""
					a.previewInstallAsync()
				})
			}
		})
	})

	ui.Scroll(c.Key("install-agents")).MaxHeight(240).Shrink(1).Gap(8).Children(func() {
		if len(visibleAgents) == 0 {
			ui.Text(c, "未检测到本机 Code Agent 目录，请点击上方「显示未检测到的 Agent」或在 Agents 页手动添加。").FontSize(12.5).TextColor(colText3)
		}
		for _, agent := range visibleAgents {
			checked := a.install.agents[agent.ID]
			wasInstalled := a.install.initialAgents[agent.ID]
			isPartial := a.install.partialAgents[agent.ID]
			card := ui.Row(c.Key("inst-ag-"+agent.ID)).FillWidth().Padding(10, 12).Radius(10).Gap(8).AlignItems(ui.Center)
			switch {
			case wasInstalled && !checked:
				card.Background(colDangerSoft).Border(1, colDangerBorder)
			case checked:
				card.Background(colAccentSoft).Border(1, colAccentBorder)
			default:
				card.Background(colBgSubtle).Border(1, colLine)
			}
			card.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						if ui.Checkbox(c.Key("target-"+agent.ID), &checked, agent.Name).Disabled(a.busy).Changed() {
							a.install.agents[agent.ID] = checked
							a.install.adopt = false
							a.previewInstallAsync()
						}
						switch {
						case wasInstalled && checked:
							statusPill(c, "已安装", svgCheck, colAccent, colBgSurface)
						case wasInstalled && !checked:
							statusPill(c, "将移除软链", svgAlert, colDanger, colBgSurface)
						case !wasInstalled && checked:
							statusPill(c, "将新建软链", svgLink, colBlue, colBlueSoft)
						case isPartial:
							statusPill(c, "部分已装", nil, colWarn, colWarnSoft)
						}
						if !agent.Detected {
							statusPill(c, "本机未检测到", nil, colText3, colBgSurface)
						}
					})
					ui.Text(c, agent.Path).FontSize(11).TextColor(colText3).SingleLine()
				})
			})
		}
	})

	checkedIDs := a.installAgentIDs()
	removeIDs := a.installRemoveIDs()
	addedCount := 0
	for _, aid := range checkedIDs {
		if !a.install.initialAgents[aid] {
			addedCount++
		}
	}

	conflict, blocked := false, false
	if len(a.install.plans) > 0 {
		ui.Text(c, "软链接变更预览").FontSize(12).Bold().TextColor(colText3)
		ui.Scroll(c.Key("install-preview")).Grow(1).MinHeight(90).MaxHeight(200).Gap(6).Children(func() {
			for _, plan := range a.install.plans {
				if plan.Action == "conflict" {
					conflict = true
				}
				if plan.Action == "managed-conflict" {
					blocked = true
				}
				card := ui.Column(c.Key("plan-"+plan.SkillID+"-"+plan.AgentID)).FillWidth().Padding(9, 12).Radius(9).Gap(3)
				switch plan.Action {
				case "conflict":
					card.Background(colWarnSoft).Border(1, colWarnBorder)
				case "managed-conflict":
					card.Background(colDangerSoft).Border(1, colDangerBorder)
				default:
					card.Background(colBgSubtle).Border(1, colLine)
				}
				card.Children(func() {
					ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
						ui.Text(c, plan.Name+" → "+plan.AgentName).FontSize(12.5).Bold().TextColor(colText1)
						if plan.Action == "conflict" {
							statusPill(c, "同名副本冲突", svgAlert, colWarn, colWarnSoft)
						} else if plan.Action == "managed-conflict" {
							statusPill(c, status(plan.Action), svgAlert, colDanger, colDangerSoft)
						} else {
							statusPill(c, status(plan.Action), svgCheck, colAccent, colAccentSoft)
						}
					})
					ui.Text(c, plan.Path+"  →  "+plan.Target).FontSize(11).TextColor(colText3).SingleLine()
				})
			}
		})
		if conflict {
			ui.Column(c).Padding(10, 12).Radius(10).Background(colWarnSoft).Border(1, colWarnBorder).Gap(6).Children(func() {
				ui.Text(c, "接管前会完整备份原有副本，可在「操作记录」随时恢复。").FontSize(12).TextColor(colWarn)
				ui.Checkbox(c.Key("adopt-conflicts"), &a.install.adopt, "备份已有副本并接管同名路径").Disabled(a.busy)
			})
		}
		if blocked {
			ui.Text(c, "目标已由另一个技能管理，请先卸载对应安装。").FontSize(12.5).TextColor(colDanger)
		}
	} else {
		ui.Spacer(c)
	}

	a.notice(c)
	submitLabel := "确认安装"
	switch {
	case addedCount > 0 && len(removeIDs) > 0:
		submitLabel = fmt.Sprintf("应用变更 (+%d / -%d)", addedCount, len(removeIDs))
	case addedCount > 0:
		submitLabel = fmt.Sprintf("确认安装 (+%d)", addedCount)
	case len(removeIDs) > 0 && len(checkedIDs) == 0:
		submitLabel = fmt.Sprintf("移除所选软链 (-%d)", len(removeIDs))
	case len(removeIDs) > 0:
		submitLabel = fmt.Sprintf("应用变更 (-%d)", len(removeIDs))
	case len(checkedIDs) > 0:
		submitLabel = "重新安装 / 校验软链"
	}
	canSubmit := (len(checkedIDs) > 0 || len(removeIDs) > 0) && !blocked && !(conflict && !a.install.adopt)
	a.footer(c, submitLabel, !canSubmit, func() {
		skills := append([]string(nil), a.install.skills...)
		agents := append([]string(nil), checkedIDs...)
		removes := append([]string(nil), removeIDs...)
		adopt := a.install.adopt
		a.work("同步 Agent 软链接", func() (any, error) {
			if len(removes) > 0 {
				a.reportProgress("移除取消勾选的软链接", fmt.Sprintf("正在移除 %d 条软链接…", len(removes)), 0.30)
				if err := a.manager.Uninstall(removes); err != nil {
					return nil, err
				}
			}
			if len(agents) > 0 {
				a.reportProgress("安装并校验软链接", fmt.Sprintf("正在向 %d 个 Code Agent 建立软链接…", len(agents)), 0.70)
				if _, err := a.manager.Install(skills, agents, adopt); err != nil {
					return nil, err
				}
			}
			a.reportProgress("完成", "正在刷新技能连接状态…", 0.95)
			return nil, nil
		}, func(any) { a.modal = false; a.selected = map[string]bool{} })
	})
}

func (a *app) agentDialog(c *ui.Context) {
	title := "添加 Agent"
	if a.agent.ID != "" {
		title = "编辑 Agent"
	}
	ui.Text(c, title).FontSize(20).Bold().TextColor(colText1)
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "Agent 名称").FontSize(12.5).Bold().TextColor(colText1)
		ui.TextInput(c.Key("agent-name"), &a.agent.Name).Label("Agent 名称").Disabled(a.busy)
	})
	ui.Column(c).Gap(6).Children(func() {
		ui.Text(c, "技能安装目录").FontSize(12.5).Bold().TextColor(colText1)
		ui.TextInput(c.Key("agent-path"), &a.agent.Path).Label("技能安装目录").Placeholder("例如 ~/.claude/skills").Disabled(a.busy)
		ui.Text(c, "这里只指定安装位置，不会自动管理目录内的其他技能。").FontSize(12).TextColor(colText3)
	})
	a.notice(c)
	a.footer(c, "保存 Agent", strings.TrimSpace(a.agent.Name) == "" || strings.TrimSpace(a.agent.Path) == "", func() {
		agent := a.agent
		a.work("保存 Agent", func() (any, error) { return a.manager.SaveAgent(agent) }, func(any) { a.modal = false })
	})
}

func (a *app) openDiscover() {
	a.discoverEnrollVault = a.state.Vault != nil
	a.work("扫描本机已有技能", func() (any, error) { return a.manager.ScanLocalSkillGroups() }, func(value any) {
		a.discoverPicker.setGroups(value.([]core.LocalSkillGroup), false)
		a.dialog = "discover"
		a.modal = true
		a.message = ""
	})
}

func (a *app) discoverDialog(c *ui.Context) {
	ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "扫描本机已有技能").FontSize(20).Bold().TextColor(colText1)
			ui.Text(c, "支持全选/取消全选与同名技能对比；导入后默认采用最新版本，并自动为各 Code Agent 建立统一软链接。").FontSize(12.5).TextColor(colText2)
		})
		if ghostButton(c, "discover-x", "关闭", svgClose, false).Clicked() {
			a.modal = false
		}
	})

	ui.Scroll(c.Key("discovered-skills")).Shrink(1).MaxHeight(420).Gap(10).Children(func() {
		a.renderSkillGroupPicker(c, &a.discoverPicker, "disc", a.busy, func() {
			a.work("重新扫描本机技能", func() (any, error) { return a.manager.ScanLocalSkillGroups() }, func(value any) {
				a.discoverPicker.setGroups(value.([]core.LocalSkillGroup), true)
				a.message = ""
			})
		})
	})

	if a.state.Vault != nil && a.discoverPicker.compareName == "" && len(a.discoverPicker.groups) > 0 {
		ui.Checkbox(c.Key("disc-enroll-vault"), &a.discoverEnrollVault, "导入后同时推送到我的个人托管仓库").Disabled(a.busy)
	}
	a.notice(c)

	selCount := a.discoverPicker.selectedCount()
	ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		if a.discoverPicker.compareName != "" {
			if subtleButton(c, "disc-back-footer", "← 返回扫描列表", nil, a.busy).Clicked() {
				a.discoverPicker.compareName = ""
			}
		} else {
			ui.Spacer(c)
		}
		ui.Row(c).Gap(8).Children(func() {
			if subtleButton(c, "discovery-close", "关闭", nil, a.busy).Clicked() {
				a.modal = false
			}
			if a.discoverPicker.compareName == "" {
				btnLabel := fmt.Sprintf("导入并统一软链 (%d)", selCount)
				if limeLoadingButton(c, "disc-adopt-btn", btnLabel, "正在导入并软链…", svgCheck, a.busy, selCount == 0).Clicked() {
					plans := a.discoverPicker.selectedPlans()
					pushVault := a.state.Vault != nil && a.discoverEnrollVault
					a.work("导入技能并建立软链接", func() (any, error) {
						if pushVault {
							a.reportProgress("导入并推送到托管仓库", fmt.Sprintf("正在采用最新版本、建立软链接并推送 %d 个技能…", len(plans)), 0.35)
							sum, err := a.manager.EnrollSkillPlansToVault(a.ctx, plans)
							a.reportProgress("同步完成", "正在刷新技能状态…", 0.92)
							return fmt.Sprintf("已导入并托管 %d 个技能（推送 %d 项），并已为同名 Agent 目录建立软链接。", len(plans), len(sum.Pushed)), err
						}
						a.reportProgress("导入技能并建立软链接", fmt.Sprintf("正在合并 %d 个技能并统一 Agent 软链接…", len(plans)), 0.45)
						names, linked, err := a.manager.AdoptLocalSkillPlans(a.ctx, plans)
						a.reportProgress("导入完成", "正在刷新技能库…", 0.92)
						return fmt.Sprintf("已导入 %d 个技能，并同步建立 %d 条 Agent 软链接。", len(names), linked), err
					}, func(v any) {
						a.modal = false
						a.message = v.(string)
					})
				}
			}
		})
	})
}
