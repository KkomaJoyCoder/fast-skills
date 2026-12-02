package desktop

import (
	"fmt"
	"strings"
	"time"

	"fastskills/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type skillGroupPicker struct {
	groups       []core.LocalSkillGroup
	picked       map[string]bool
	primaryPaths map[string]string
	compareName  string
	compareOther int
}

func (p *skillGroupPicker) setGroups(groups []core.LocalSkillGroup, keepSelection bool) {
	p.groups = groups
	if p.picked == nil || !keepSelection {
		p.picked = map[string]bool{}
	}
	if p.primaryPaths == nil || !keepSelection {
		p.primaryPaths = map[string]string{}
	}
	validNames := map[string]bool{}
	for _, g := range groups {
		validNames[g.Name] = true
		if !keepSelection {
			p.picked[g.Name] = true
		}
		if _, ok := p.primaryPaths[g.Name]; !ok || !keepSelection {
			p.primaryPaths[g.Name] = g.LatestPath
		}
	}
	if p.compareName != "" && !validNames[p.compareName] {
		p.compareName = ""
	}
}

func (p *skillGroupPicker) selectedCount() int {
	n := 0
	for _, g := range p.groups {
		if p.picked[g.Name] {
			n++
		}
	}
	return n
}

func (p *skillGroupPicker) selectAll(v bool) {
	if p.picked == nil {
		p.picked = map[string]bool{}
	}
	for _, g := range p.groups {
		p.picked[g.Name] = v
	}
}

func (p *skillGroupPicker) selectedPlans() []core.EnrollSkillPlan {
	plans := []core.EnrollSkillPlan{}
	for _, g := range p.groups {
		if !p.picked[g.Name] {
			continue
		}
		primary := p.primaryPaths[g.Name]
		if primary == "" {
			primary = g.LatestPath
		}
		plans = append(plans, core.EnrollSkillPlan{
			Name:        g.Name,
			PrimaryPath: primary,
			AgentIDs:    append([]string(nil), g.AgentIDs...),
		})
	}
	return plans
}

func countLineDiffs(a, b string) int {
	la := strings.Split(strings.ReplaceAll(a, "\r\n", "\n"), "\n")
	lb := strings.Split(strings.ReplaceAll(b, "\r\n", "\n"), "\n")
	maxLen := max(len(la), len(lb))
	diffs := 0
	for i := 0; i < maxLen; i++ {
		var sa, sb string
		if i < len(la) {
			sa = la[i]
		}
		if i < len(lb) {
			sb = lb[i]
		}
		if sa != sb {
			diffs++
		}
	}
	return diffs
}

type vaultWizard struct {
	step            int
	provider        string // github | gitlab | gitea | custom
	host            string
	sshPort         string
	sshKeyChoice    string // "" = auto (ssh-agent / ~/.ssh/config)
	sshStatus       *core.SSHStatus
	tokenInput      string
	tokenAccount    string
	generatedPubKey string
	repoMode        string // select | create | manual
	repos           []core.RemoteRepo
	selectedRepo    string
	selectedClone   string
	selectedBranch  string
	manualRemote    string
	newRepoName     string
	newRepoDesc     string
	newRepoPrivate  bool
	picker          skillGroupPicker
}

func (a *app) openVaultWizard() {
	w := vaultWizard{
		step:           1,
		provider:       "github",
		host:           "github.com",
		sshPort:        "22",
		sshKeyChoice:   "自动（ssh-agent / ~/.ssh/config）",
		repoMode:       "select",
		newRepoName:    "my-agent-skills",
		newRepoDesc:    "我的个人跨机器 AI Agent 技能托管仓库",
		newRepoPrivate: true,
		selectedBranch: "main",
	}
	if a.state.Vault != nil {
		w.provider = a.state.Vault.Provider
		w.host = a.state.Vault.Host
		if a.state.Vault.SSHPort != "" {
			w.sshPort = a.state.Vault.SSHPort
		}
		if a.state.Vault.SSHKeyPath != "" {
			w.sshKeyChoice = a.state.Vault.SSHKeyPath
		}
		w.tokenAccount = a.state.Vault.TokenUser
		w.manualRemote = a.state.Vault.RemoteURL
		w.selectedRepo = a.state.Vault.Owner + "/" + a.state.Vault.Repo
		w.selectedClone = a.state.Vault.RemoteURL
		w.selectedBranch = a.state.Vault.Branch
	}
	a.wizard = w
	a.dialog = "vault-wizard"
	a.modal = true
	a.failure = ""
	a.testWizardSSH()
}

func (a *app) testWizardSSH() {
	prov := a.wizard.provider
	host := a.wizard.host
	port := strings.TrimSpace(a.wizard.sshPort)
	keyChoice := a.wizard.sshKeyChoice
	if keyChoice == "" || strings.HasPrefix(keyChoice, "自动") {
		keyChoice = ""
	}
	if host == "" {
		host = "github.com"
	}
	a.work("检测连接", func() (any, error) {
		return a.manager.TestHostConnection(a.ctx, prov, host, port, keyChoice), nil
	}, func(value any) {
		st := value.(core.SSHStatus)
		a.wizard.sshStatus = &st
		// Clear generic "检测连接完成。" banner so only the real diagnostic card speaks.
		a.message = ""
		if st.HTTPSCredOK && !st.SSHOK && a.wizard.manualRemote == "" {
			rawHost := strings.TrimRight(strings.TrimSpace(host), "/")
			scheme := "https://"
			if strings.HasPrefix(rawHost, "http://") {
				scheme = "http://"
			}
			clean := strings.TrimPrefix(strings.TrimPrefix(rawHost, "https://"), "http://")
			user := st.HTTPSUser
			if user == "" {
				user = "your-user"
			}
			a.wizard.manualRemote = fmt.Sprintf("%s%s/%s/my-agent-skills.git", scheme, clean, user)
			a.wizard.selectedClone = a.wizard.manualRemote
			a.wizard.selectedRepo = user + "/my-agent-skills"
		}
	})
}

func (a *app) goWizardStep2() {
	a.failure = ""
	a.wizard.step = 2
	hasAPI := a.wizard.provider != "custom" && (a.manager.LoadVaultToken(a.wizard.host) != "" || (a.wizard.sshStatus != nil && a.wizard.sshStatus.HTTPSCredOK))
	if hasAPI {
		a.wizard.repoMode = "select"
		if len(a.wizard.repos) == 0 {
			prov, host := a.wizard.provider, a.wizard.host
			a.work("拉取仓库列表", func() (any, error) { return a.manager.ListVaultRepos(a.ctx, prov, host) }, func(v any) {
				a.wizard.repos = v.([]core.RemoteRepo)
				a.message = ""
			})
		}
	} else {
		a.wizard.repoMode = "manual"
	}
}

func (a *app) goWizardStep3() {
	a.failure = ""
	a.wizard.step = 3
	a.scanWizardLocalSkills()
}

func (a *app) scanWizardLocalSkills() {
	a.work("扫描本机技能", func() (any, error) {
		return a.manager.ScanLocalSkillGroups()
	}, func(v any) {
		groups := v.([]core.LocalSkillGroup)
		keep := len(a.wizard.picker.groups) > 0
		a.wizard.picker.setGroups(groups, keep)
		a.message = ""
	})
}

func (a *app) renderSkillGroupPicker(c *ui.Context, p *skillGroupPicker, prefix string, busy bool, onRescan func()) {
	if p.compareName != "" {
		var grp *core.LocalSkillGroup
		for i := range p.groups {
			if p.groups[i].Name == p.compareName {
				grp = &p.groups[i]
				break
			}
		}
		if grp == nil {
			p.compareName = ""
		} else {
			chosenPath := p.primaryPaths[grp.Name]
			if chosenPath == "" {
				chosenPath = grp.LatestPath
			}
			chosenIdx := 0
			for i, cp := range grp.Copies {
				if cp.Path == chosenPath {
					chosenIdx = i
					break
				}
			}
			otherIdx := p.compareOther
			if otherIdx < 0 || otherIdx >= len(grp.Copies) || otherIdx == chosenIdx {
				otherIdx = 0
				if chosenIdx == 0 && len(grp.Copies) > 1 {
					otherIdx = 1
				}
			}

			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if subtleButton(c, prefix+"-cmp-back", "← 返回列表", nil, busy).Clicked() {
						p.compareName = ""
					}
					ui.Text(c, "同名技能对比："+grp.Name).FontSize(14.5).Bold().TextColor(colText1)
					if grp.HasDiff {
						statusPill(c, "存在版本差异", svgAlert, colWarn, colWarnSoft)
					} else {
						statusPill(c, "内容完全一致", svgCheck, colAccent, colAccentSoft)
					}
				})
				ui.Text(c, fmt.Sprintf("共 %d 个 Agent 拥有此技能", len(grp.Copies))).FontSize(12).TextColor(colText3)
			})

			ui.Text(c, "选择要作为基准的版本（默认最新）。完成托管后，将写入 ~/.fast-skills/skills 托管目录并推送到仓库，所有关联 Agent 目录会先自动备份，再替换为指向托管目录的软链接。").FontSize(12).TextColor(colText2)

			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for idx, cp := range grp.Copies {
					copyItem := cp
					isChosen := idx == chosenIdx
					card := ui.Row(c.Key(fmt.Sprintf("%s-cmp-card-%d", prefix, idx))).FillWidth().Padding(10, 12).Radius(9).Gap(10).AlignItems(ui.Center)
					if isChosen {
						card.Background(colAccentSoft).Border(1, colAccentBorder)
					} else {
						card.Background(colBgSubtle).Border(1, colLine)
					}
					card.Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, copyItem.AgentName).FontSize(13).Bold().TextColor(colText1)
								if idx == 0 {
									statusPill(c, "最新", svgSpark, colAccent, colAccentSoft)
								}
								if isChosen {
									statusPill(c, "当前采用", svgCheck, colAccent, colAccentSoft)
								}
								if copyItem.IsSymlink {
									statusPill(c, "软链接", svgLink, colText2, colBgSubtle)
								} else {
									statusPill(c, "独立目录", nil, colText2, colBgSubtle)
								}
								if copyItem.ModifiedAt != "" {
									ui.Text(c, "修改："+copyItem.ModifiedAt).FontSize(11).TextColor(colText2)
								}
								if copyItem.Hash != "" {
									ui.Text(c, "哈希："+short(copyItem.Hash)).FontSize(11).TextColor(colText3)
								}
							})
							ui.Text(c, copyItem.Path).FontSize(11).TextColor(colText3).SingleLine()
						})
						ui.Row(c).Gap(6).Shrink(0).Children(func() {
							if !isChosen && len(grp.Copies) > 2 {
								if subtleButton(c, fmt.Sprintf("%s-cmp-view-%d", prefix, idx), "右侧对比", nil, busy).Clicked() {
									p.compareOther = idx
								}
							}
							if !isChosen {
								if limeButton(c, fmt.Sprintf("%s-cmp-use-%d", prefix, idx), "采用此版本", svgCheck, busy).Clicked() {
									p.primaryPaths[grp.Name] = copyItem.Path
									p.picked[grp.Name] = true
								}
							}
						})
					})
				}
			})

			if len(grp.Copies) >= 2 {
				left := grp.Copies[chosenIdx]
				right := grp.Copies[otherIdx]
				diffLines := countLineDiffs(left.Content, right.Content)
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "SKILL.md 内容对比").FontSize(12.5).Bold().TextColor(colText2)
					if left.Hash == right.Hash && left.Hash != "" {
						statusPill(c, "两份目录内容完全一致（可直接合并软链）", svgCheck, colAccent, colAccentSoft)
					} else if diffLines > 0 {
						statusPill(c, fmt.Sprintf("SKILL.md 有 %d 行差异", diffLines), svgAlert, colWarn, colWarnSoft)
					} else {
						statusPill(c, "SKILL.md 相同，目录内其他文件有差异", svgAlert, colWarn, colWarnSoft)
					}
				})
				leftTxt := left.Content
				rightTxt := right.Content
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Text(c, fmt.Sprintf("采用版本：%s（%s）", left.AgentName, left.ModifiedAt)).FontSize(11.5).Bold().TextColor(colAccent).SingleLine()
						ui.TextArea(c.Key(prefix+"-cmp-left"), &leftTxt).Label("采用版本 SKILL.md").ReadOnly(true).Height(190)
					})
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Text(c, fmt.Sprintf("对比版本：%s（%s）", right.AgentName, right.ModifiedAt)).FontSize(11.5).Bold().TextColor(colWarn).SingleLine()
						ui.TextArea(c.Key(prefix+"-cmp-right"), &rightTxt).Label("对比版本 SKILL.md").ReadOnly(true).Height(190)
					})
				})
			}
			return
		}
	}

	total := len(p.groups)
	sel := p.selectedCount()
	diffGroups := 0
	for _, g := range p.groups {
		if g.HasDiff {
			diffGroups++
		}
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		statusPill(c, fmt.Sprintf("已选 %d / %d 项", sel, total), nil, colAccent, colAccentSoft)
		if subtleButton(c, prefix+"-select-all", "全选", svgCheck, busy || total == 0 || sel == total).Clicked() {
			p.selectAll(true)
		}
		if subtleButton(c, prefix+"-deselect-all", "取消全选", svgClose, busy || sel == 0).Clicked() {
			p.selectAll(false)
		}
		if diffGroups > 0 {
			statusPill(c, fmt.Sprintf("%d 项同名有差异 · 默认用最新版", diffGroups), svgAlert, colWarn, colWarnSoft)
		}
		ui.Spacer(c)
		if onRescan != nil && subtleButton(c, prefix+"-rescan", "重新扫描本机", svgRefresh, busy).Clicked() {
			onRescan()
		}
	})

	if total == 0 {
		ui.Text(c, "未在各 Agent 目录中发现本机技能，可直接完成后随时通过「添加技能」导入。").FontSize(12.5).TextColor(colText2)
		return
	}

	for idx, g := range p.groups {
		grp := g
		checked := p.picked[grp.Name]
		chosenPath := p.primaryPaths[grp.Name]
		if chosenPath == "" {
			chosenPath = grp.LatestPath
		}
		chosen := grp.Copies[0]
		for _, cp := range grp.Copies {
			if cp.Path == chosenPath {
				chosen = cp
				break
			}
		}

		row := ui.Column(c.Key(fmt.Sprintf("%s-grp-%d-%s", prefix, idx, grp.Name))).FillWidth().Padding(10, 12).Radius(9).Gap(5)
		if checked {
			row.Background(colBgSubtle).Border(1, colLineStrong)
		} else {
			row.Background(colBgSubtle).Border(1, colLine)
		}
		row.Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Checkbox(c.Key(fmt.Sprintf("%s-pick-%d-%s", prefix, idx, grp.Name)), &checked, grp.Name).Disabled(busy).Changed() {
					p.picked[grp.Name] = checked
				}
				for _, agName := range grp.AgentNames {
					statusPill(c, agName, nil, colText2, colBgElevated)
				}
				switch {
				case grp.HasDiff:
					statusPill(c, "版本不同 · 默认最新", svgAlert, colWarn, colWarnSoft)
				case grp.AllSameHash:
					statusPill(c, "内容一致 · 自动软链", svgLink, colBlue, colBlueSoft)
				case len(grp.Copies) > 1:
					statusPill(c, "已软链共享", svgCheck, colAccent, colAccentSoft)
				}
				ui.Spacer(c)
				if len(grp.Copies) > 1 {
					btnTxt := "对比查看"
					if grp.HasDiff {
						btnTxt = "对比版本"
					}
					if subtleButton(c, fmt.Sprintf("%s-cmp-%d-%s", prefix, idx, grp.Name), btnTxt, svgSearch, busy).Clicked() {
						p.compareName = grp.Name
						p.compareOther = 0
					}
				}
			})
			meta := fmt.Sprintf("采用：%s", chosen.AgentName)
			if chosen.ModifiedAt != "" {
				meta += "（" + chosen.ModifiedAt + "）"
			}
			meta += "  ·  " + chosen.Path
			if grp.DistinctCopies > 1 {
				meta += "  →  托管后统一软链至其余 Agent"
			}
			ui.Text(c, meta).FontSize(11).TextColor(colText3).SingleLine()
		})
	}
}

func (a *app) refreshVaultStatus() {
	if a.state.Vault == nil {
		return
	}
	a.work("检查托管仓库同步状态", func() (any, error) {
		return a.manager.VaultStatus(a.ctx)
	}, func(value any) {
		a.vaultDiffs = value.([]core.VaultSkillDiff)
	})
}

func (a *app) syncVault(only []string) {
	if a.state.Vault == nil {
		return
	}
	a.work("多机技能同步", func() (any, error) {
		a.reportProgress("多机技能同步", "1/2 正在拉取远端仓库并比对多机哈希…", 0.30)
		summary, err := a.manager.VaultSync(a.ctx, only)
		if err != nil {
			return nil, err
		}
		a.reportProgress("多机技能同步", "2/2 正在刷新多机同步队列…", 0.85)
		diffs, _ := a.manager.VaultStatus(a.ctx)
		return struct {
			s core.VaultSyncSummary
			d []core.VaultSkillDiff
		}{summary, diffs}, nil
	}, func(value any) {
		res := value.(struct {
			s core.VaultSyncSummary
			d []core.VaultSkillDiff
		})
		a.vaultDiffs = res.d
		msg := fmt.Sprintf("同步完成：推送 %d 项，拉取 %d 项", len(res.s.Pushed), len(res.s.Pulled))
		if len(res.s.Deleted) > 0 {
			msg += fmt.Sprintf("，移除 %d 项", len(res.s.Deleted))
		}
		if len(res.s.Conflicts) > 0 {
			msg += fmt.Sprintf("，冲突 %d 项", len(res.s.Conflicts))
		}
		if res.s.Mounted > 0 {
			msg += fmt.Sprintf("，自动挂载 %d 个 Agent 软链", res.s.Mounted)
		}
		a.message = msg + "。"
	})
}

func (a *app) vaultPendingCounts() (push, pull, conflict int) {
	for _, d := range a.vaultDiffs {
		switch d.Status {
		case "push":
			push++
		case "pull", "delete-local":
			pull++
		case "conflict":
			conflict++
		}
	}
	return
}

func vaultStatusPill(c *ui.Context, st string) {
	switch st {
	case "synced":
		statusPill(c, "已同步", svgCheck, colAccent, colAccentSoft)
	case "push":
		statusPill(c, "本机较新 · 待推送", svgUp, colBlue, colBlueSoft)
	case "pull":
		statusPill(c, "远端较新 · 待拉取", svgDown, colWarn, colWarnSoft)
	case "delete-local":
		statusPill(c, "远端已删 · 待清理", svgAlert, colDanger, colDangerSoft)
	case "conflict":
		statusPill(c, "双端冲突", svgAlert, colDanger, colDangerSoft)
	default:
		statusPill(c, "待同步", svgCloud, colText2, colBgSubtle)
	}
}

func (a *app) vaultView(c *ui.Context) {
	if a.state.Vault == nil {
		a.heading(c, "托管与多机同步", "配置你自己的 GitHub / GitLab / Gitea 私有仓库，实现多台机器之间的技能双向同步。", nil)
		ui.Column(c).FillWidth().Padding(44, 32).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Center().Gap(14).Children(func() {
			ui.Row(c).Size(52, 52).Radius(14).Background(colAccentSoft).Border(1, colAccentBorder).Center().Children(func() {
				ui.Icon(c, svgCloud).Size(24, 24).TextColor(colAccent)
			})
			ui.Text(c, "绑定你的个人技能托管仓库").FontSize(18).Bold().TextColor(colText1)
			ui.Text(c, "自动测试本机 SSH 配置（或添加 Access Token 到系统钥匙串），选择已有仓库或直接在应用内创建私有仓库，再扫描本机技能勾选托管。").MaxWidth(560).FontSize(13).TextColor(colText2).TextAlign(ui.Center)
			if limeButton(c, "start-vault-wizard", "开始配置托管仓库", svgCloud, a.busy || !a.loaded).Clicked() {
				a.openVaultWizard()
			}
		})
		return
	}

	v := a.state.Vault
	if a.vaultTab == "" {
		a.vaultTab = "queue"
	}
	pushN, pullN, conflictN := a.vaultPendingCounts()
	a.heading(c, "托管与多机同步", fmt.Sprintf("每 %d 分钟自动同步：比较文件真实修改时间，最新上传、最旧备份后下载，并自动挂载到已启用 Agent。", a.state.Settings.IntervalMinutes), func() {
		if subtleButton(c, "vault-check", "检查状态", svgRefresh, a.busy).Clicked() {
			a.refreshVaultStatus()
		}
		syncLabel := "立即同步"
		if pushN+pullN > 0 {
			syncLabel = fmt.Sprintf("一键同步 (%d)", pushN+pullN)
		}
		if limeLoadingButton(c, "vault-sync-all", syncLabel, "正在同步…", svgUp, a.busy, false).Clicked() {
			a.syncVault(nil)
		}
	})

	// Compact Repo Summary Strip + Tabs
	ui.Row(c).FillWidth().Padding(11, 16).Radius(12).Background(colBgSurface).Border(1, colLine).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, svgCloud).Size(16, 16).TextColor(colAccent)
		ui.Text(c, v.Host+"/"+v.Owner+"/"+v.Repo).FontSize(13.5).Bold().TextColor(colText1).SingleLine()
		statusPill(c, v.Branch, nil, colText2, colBgSubtle)
		last := v.LastSyncAt
		if last == "" {
			last = "尚未同步"
		}
		ui.Text(c, "上次同步："+last).Grow(1).MinWidth(0).FontSize(11.5).TextColor(colText3).SingleLine()
		if conflictN > 0 {
			statusPill(c, fmt.Sprintf("%d 项冲突", conflictN), svgAlert, colDanger, colDangerSoft)
		} else if pushN+pullN > 0 {
			statusPill(c, fmt.Sprintf("%d 项待同步", pushN+pullN), svgRefresh, colWarn, colWarnSoft)
		} else if len(a.vaultDiffs) > 0 {
			statusPill(c, "已同步", svgCheck, colAccent, colAccentSoft)
		}
	})

	queueBadge := ""
	if len(a.vaultDiffs) > 0 {
		queueBadge = fmt.Sprintf("%d", len(a.vaultDiffs))
	}
	segmentedTabs(c, "vault-tabs", &a.vaultTab, []tabOption{
		{id: "queue", label: "同步队列", badge: queueBadge, warn: pushN+pullN+conflictN > 0},
		{id: "config", label: "仓库与策略"},
	})

	ui.Column(c.Key("vault-panel-" + a.vaultTab)).FillWidth().Gap(12).Transition(ui.ElementTransition{
		Duration: 150 * time.Millisecond,
		Ease:     ui.EaseOut,
		Enter:    &ui.Motion{Opacity: 0, Y: 5},
	}).Children(func() {
		if a.vaultTab == "config" {
			ui.Column(c).FillWidth().Padding(18, 20).Gap(14).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Size(40, 40).Radius(10).Background(colAccentSoft).Border(1, colAccentBorder).Center().Shrink(0).Children(func() {
						ui.Icon(c, svgCloud).Size(20, 20).TextColor(colAccent)
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, v.Host+"/"+v.Owner+"/"+v.Repo).FontSize(15).Bold().TextColor(colText1).SingleLine()
							statusPill(c, strings.ToUpper(v.Provider), nil, colAccent, colAccentSoft)
							authLabel := "SSH 认证"
							if v.AuthMethod == "token" {
								authLabel = "Token 钥匙串认证"
							} else if v.AuthMethod == "https-credential" {
								authLabel = "本机 Git HTTPS 凭据"
							}
							statusPill(c, authLabel, svgKey, colText2, colBgSubtle)
						})
						ui.Text(c, fmt.Sprintf("分支 %s  ·  本机设备：%s", v.Branch, v.MachineName)).FontSize(12).TextColor(colText3).SingleLine()
					})
					if subtleButton(c, "vault-reconfigure", "重新配置仓库", svgKey, a.busy).Clicked() {
						a.openVaultWizard()
					}
				})

				ui.Divider(c)

				ui.Text(c, "多机冲突与更新策略").FontSize(12.5).Bold().TextColor(colText3)
				ui.Row(c).FillWidth().Gap(10).Children(func() {
					strategies := []struct{ id, title, desc string }{
						{"lww", "最新修改优先（推荐）", "按文件真实修改时间自动双向同步：最新上传、最旧备份后下载最新，并自动挂载至已启用 Agent。"},
						{"safe", "冲突暂停确认模式", "单端修改自动推/拉；双端并发修改暂停覆盖并弹窗对比，旧版本自动备份。"},
						{"manual", "仅手动同步模式", "后台定时仅检测差异，每次推拉均由你手动点击执行。"},
					}
					for _, st := range strategies {
						active := v.Strategy == st.id
						card := ui.ButtonBase(c.Key("strat-"+st.id)).Label(st.title).Disabled(a.busy).Grow(1).Padding(12, 14).Radius(10).Justify(ui.Start).Cursor(ui.CursorPointer)
						if active {
							card.Background(colAccentSoft).Border(1, colAccentBorder)
						} else {
							card.Background(colBgSubtle).Border(1, colLine)
							if card.Hovered() {
								card.Background(colBgHover).BorderColor(colLineStrong)
							}
						}
						card.Children(func() {
							ui.Column(c).Grow(1).Gap(4).Children(func() {
								titleCol := colText1
								if active {
									titleCol = colAccent
								}
								ui.Text(c, st.title).FontSize(13).Bold().TextColor(titleCol)
								ui.Text(c, st.desc).FontSize(11.5).TextColor(colText2)
							})
						})
						if card.Clicked() && !active {
							id := st.id
							a.work("保存同步策略", func() (any, error) { return nil, a.manager.SetVaultStrategy(id) }, nil)
						}
					}
				})
			})
			return
		}

		// Queue tab
		if len(a.vaultDiffs) == 0 {
			ui.Column(c).FillWidth().Padding(40, 24).Radius(14).Background(colBgSurface).Border(1, colLine).Center().Gap(10).Children(func() {
				ui.Text(c, "尚未获取远端对比队列").FontSize(14.5).Bold().TextColor(colText1)
				ui.Text(c, "点击下方按钮拉取远端差异，或直接点右上角「立即同步」。").FontSize(12.5).TextColor(colText3)
				if subtleButton(c, "vault-check-empty", "立即检查同步状态", svgRefresh, a.busy).Clicked() {
					a.refreshVaultStatus()
				}
			})
			return
		}
		ui.Column(c).FillWidth().Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Clip().Children(func() {
			for idx, d := range a.vaultDiffs {
				diff := d
				row := ui.Row(c.Key("vdiff-"+diff.Name)).FillWidth().Padding(13, 18).Gap(14).AlignItems(ui.Center)
				if idx < len(a.vaultDiffs)-1 {
					row.BorderWidth(0, 0, 1, 0).BorderColor(colLine)
				}
				if row.Hovered() {
					row.Background(colBgHover)
				}
				row.Children(func() {
					skillIconBox(c, diff.Name, 34)
					ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, diff.Name).FontSize(14).Bold().TextColor(colText1).SingleLine()
							vaultStatusPill(c, diff.Status)
							if diff.Status != "local-only" {
								ui.Text(c, fmt.Sprintf("本地 %s / 远端 %s", short(diff.LocalHash), short(diff.RemoteHash))).FontSize(11).TextColor(colText3).SingleLine()
							}
						})
						sub := diff.Description
						if diff.RemoteMachine != "" && (diff.Status == "pull" || diff.Status == "conflict") {
							sub = fmt.Sprintf("远端修改来自 %s（%s）", diff.RemoteMachine, diff.RemoteTime)
						}
						if sub == "" {
							sub = "~/.fast-skills/skills/" + diff.Name
						}
						ui.Text(c, sub).FontSize(12).TextColor(colText3).SingleLine()
					})
					ui.Row(c).Gap(6).Shrink(0).AlignItems(ui.Center).Children(func() {
						switch diff.Status {
						case "conflict":
							if dangerButton(c, "resolve-"+diff.Name, "对比解决", svgAlert, a.busy).Clicked() {
								a.vaultConflict = diff
								a.dialog = "vault-conflict"
								a.modal = true
							}
						case "push":
							if blueButton(c, "push-"+diff.Name, "推送到仓库", svgUp, a.busy).Clicked() {
								a.syncVault([]string{diff.Name})
							}
						case "pull":
							if warnButton(c, "pull-"+diff.Name, "拉取更新", svgDown, a.busy).Clicked() {
								a.syncVault([]string{diff.Name})
							}
						case "delete-local":
							if dangerButton(c, "apply-del-"+diff.Name, "清理本机", svgAlert, a.busy).Clicked() {
								a.syncVault([]string{diff.Name})
							}
						default:
							ui.Text(c, "最新").FontSize(12).TextColor(colText3)
						}
						if diff.Status != "delete-local" && diff.LocalHash != "" {
							if dangerGhostButton(c, "vault-del-"+diff.Name, "删除", a.busy).Clicked() {
								a.openDeleteSkill(diff.Name)
							}
						}
					})
				})
			}
		})
	})
}

func (a *app) vaultWizardDialog(c *ui.Context) {
	w := &a.wizard
	ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Text(c, "配置个人托管仓库").FontSize(20).Bold().TextColor(colText1)
			ui.Text(c, "Step 1 测试本机 SSH / 凭据 → Step 2 选择或新建仓库 → Step 3 扫描本机技能勾选托管").FontSize(12).TextColor(colText2)
		})
		if ghostButton(c, "wiz-close-x", "关闭", svgClose, false).Clicked() {
			a.modal = false
		}
	})

	// Stepper Bar
	ui.Row(c).FillWidth().Gap(8).Children(func() {
		steps := []struct {
			num   int
			title string
		}{{1, "1. 平台与 SSH 检测"}, {2, "2. 选择或新建仓库"}, {3, "3. 扫描并勾选技能"}}
		for _, s := range steps {
			active := w.step == s.num
			b := ui.ButtonBase(c.Key(fmt.Sprintf("wiz-step-%d", s.num))).Label(s.title).Grow(1).Padding(9, 12).Radius(9).Cursor(ui.CursorPointer)
			if active {
				b.Background(colAccentSoft).Border(1, colAccentBorder)
			} else {
				b.Background(colBgSubtle).Border(1, colLine)
			}
			b.Children(func() {
				col := colText2
				if active {
					col = colAccent
				}
				ui.Text(c, s.title).FontSize(12.5).Bold().TextColor(col)
			})
			if b.Clicked() {
				if s.num == 1 {
					w.step = 1
				} else if s.num == 2 {
					a.goWizardStep2()
				} else if s.num == 3 {
					remote := strings.TrimSpace(w.selectedClone)
					if remote == "" {
						remote = strings.TrimSpace(w.manualRemote)
					}
					if remote != "" {
						w.selectedClone = remote
						a.goWizardStep3()
					} else {
						a.failure = "请先在 Step 2 选择或填写一个托管仓库地址。"
					}
				}
			}
		}
	})

	ui.Scroll(c.Key("wiz-body")).Shrink(1).MaxHeight(420).Gap(14).Children(func() {
		ui.Column(c.Key(fmt.Sprintf("wiz-s-%d-%s", w.step, w.picker.compareName))).FillWidth().Gap(14).Transition(ui.ElementTransition{
			Duration: 180 * time.Millisecond,
			Ease:     ui.EaseOut,
			Enter:    &ui.Motion{Opacity: 0, Y: 6},
		}).Children(func() {
			switch w.step {
			case 1:
				ui.Text(c, "选择托管平台").FontSize(12.5).Bold().TextColor(colText1)
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					provs := []struct{ id, label, defHost string }{
						{"github", "GitHub", "github.com"},
						{"gitlab", "GitLab", "gitlab.com"},
						{"gitea", "Gitea / Forgejo", "git.example.com"},
						{"custom", "通用 Git", "git.example.com"},
					}
					for _, p := range provs {
						sel := w.provider == p.id
						b := ui.ButtonBase(c.Key("prov-"+p.id)).Label(p.label).Grow(1).Padding(10, 10).Radius(9).Cursor(ui.CursorPointer)
						if sel {
							b.Background(colAccentSoft).Border(1, colAccentBorder)
						} else {
							b.Background(colBgSubtle).Border(1, colLine)
						}
						b.Children(func() {
							col := colText1
							if sel {
								col = colAccent
							}
							ui.Text(c, p.label).FontSize(12.5).Bold().TextColor(col)
						})
						if b.Clicked() {
							w.provider = p.id
							w.host = p.defHost
							w.sshStatus = nil
							w.repos = nil
							w.selectedRepo = ""
							w.selectedClone = ""
							w.manualRemote = ""
							w.tokenAccount = ""
						}
					}
				})

				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "服务地址").Width(64).FontSize(12.5).TextColor(colText2)
					ui.TextInput(c.Key("wiz-host"), &w.host).Label("托管平台域名").Placeholder("github.com 或 git.example.com").Grow(1).Disabled(a.busy)
					ui.Text(c, "SSH端口").FontSize(12).TextColor(colText2)
					ui.TextInput(c.Key("wiz-ssh-port"), &w.sshPort).Label("SSH 端口").Placeholder("22").Width(68).Disabled(a.busy)
					if subtleButton(c, "wiz-test-ssh", "检测连接", svgRefresh, a.busy).Clicked() {
						a.testWizardSSH()
					}
				})

				if w.sshStatus != nil && len(w.sshStatus.AvailableKeys) > 0 {
					keyOpts := append([]string{"自动（ssh-agent / ~/.ssh/config）"}, w.sshStatus.AvailableKeys...)
					ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "SSH 密钥").Width(64).FontSize(12.5).TextColor(colText2)
						ui.Select(c.Key("wiz-ssh-key"), &w.sshKeyChoice, keyOpts).Label("SSH 私钥").Grow(1).Disabled(a.busy)
					})
				}

				if w.sshStatus != nil {
					if w.sshStatus.OK {
						ui.Column(c).FillWidth().Padding(12, 14).Radius(10).Background(colAccentSoft).Border(1, colAccentBorder).Gap(5).Children(func() {
							var title string
							switch {
							case w.sshStatus.SSHOK:
								title = "本机 SSH 测试通过"
								if w.sshStatus.Account != "" {
									title += "（账号：" + w.sshStatus.Account + "）"
								}
							case w.sshStatus.HTTPSCredOK:
								title = "本机 Git HTTPS 凭据已就绪（账号：" + w.sshStatus.HTTPSUser + "）"
							default:
								title = "已检测到已保存的 Access Token"
							}
							if w.sshStatus.PlatformInfo != "" {
								title += "  ·  " + w.sshStatus.PlatformInfo
							}
							ui.Text(c, title).FontSize(13).Bold().TextColor(colAccent)
							ui.Text(c, w.sshStatus.Detail).FontSize(12).TextColor(colText1)
							if w.sshStatus.SSHOK && w.sshStatus.Fingerprint != "" {
								ui.Text(c, "密钥："+w.sshStatus.KeyPath+"  ·  "+w.sshStatus.Fingerprint).FontSize(11.5).TextColor(colText2).SingleLine()
							}
							if !w.sshStatus.SSHOK && w.sshStatus.RawSSHOutput != "" {
								ui.Text(c, "SSH 探测返回："+w.sshStatus.RawSSHOutput+"（可直接使用 HTTPS 同步，或改用自定义 SSH 端口 / 添加公钥）").FontSize(11).TextColor(colText2).SingleLine()
							}
							if w.sshStatus.HTTPSCredOK {
								ui.Text(c, "已复用本机 Git 凭据：下一步可直接列出你的仓库、在页内一键新建私有仓库，或绑定时自动为你建仓（无需额外 Token）。").FontSize(11.5).TextColor(colText2)
							} else {
								ui.Text(c, "提示：如需在下一步「自动列出仓库」或「页内直接新建仓库」，可在下方可选补充 Access Token。").FontSize(11.5).TextColor(colText2)
							}
						})
					} else {
						ui.Column(c).FillWidth().Padding(12, 14).Radius(10).Background(colWarnSoft).Border(1, colWarnBorder).Gap(8).Children(func() {
							header := "连接检测未通过：" + w.sshStatus.Detail
							if w.sshStatus.PlatformInfo != "" {
								header = w.sshStatus.PlatformInfo + " 已连通，但认证未通过：" + w.sshStatus.Detail
							}
							ui.Text(c, header).FontSize(12.5).Bold().TextColor(colWarn)
							if w.sshStatus.RawSSHOutput != "" {
								ui.Text(c, "SSH 返回："+w.sshStatus.RawSSHOutput).FontSize(11).TextColor(colText2).SingleLine()
							}
							ui.Row(c).Gap(8).Children(func() {
								if subtleButton(c, "wiz-gen-ssh", "一键生成 ed25519 密钥", svgKey, a.busy).Clicked() {
									a.work("生成 SSH 密钥", func() (any, error) {
										_, pub, err := a.manager.GenerateSSHKey(a.ctx)
										return pub, err
									}, func(v any) { w.generatedPubKey = v.(string) })
								}
								if w.generatedPubKey != "" && subtleButton(c, "wiz-copy-pub", "复制公钥", svgCopy, false).Clicked() {
									mygo.Clipboard.WriteText(w.generatedPubKey)
									a.message = "已复制公钥，粘贴到平台 SSH Keys 后点击「检测连接」。"
								}
							})
							if w.generatedPubKey != "" {
								ui.Text(c, w.generatedPubKey).FontSize(11).TextColor(colText1)
							}
						})
					}
				}

				ui.Divider(c)
				ui.Text(c, "Access Token 凭据（用于拉取仓库列表、页内建仓，或替代 SSH 推拉；存入系统钥匙串）").FontSize(12).Bold().TextColor(colText2)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c.Key("wiz-token"), &w.tokenInput).Label("Access Token").Placeholder("粘贴 GitHub / GitLab / Gitea Token").Grow(1).Disabled(a.busy)
					if limeButton(c, "wiz-verify-token", "验证并保存", svgKey, a.busy || strings.TrimSpace(w.tokenInput) == "").Clicked() {
						prov, host, tok := w.provider, w.host, w.tokenInput
						a.work("验证凭据", func() (any, error) {
							acc, err := a.manager.VerifyAndSaveToken(a.ctx, prov, host, tok)
							if err != nil {
								return nil, err
							}
							repos, _ := a.manager.ListVaultRepos(a.ctx, prov, host)
							return struct {
								acc   string
								repos []core.RemoteRepo
							}{acc, repos}, nil
						}, func(v any) {
							res := v.(struct {
								acc   string
								repos []core.RemoteRepo
							})
							w.tokenAccount = res.acc
							w.repos = res.repos
							w.tokenInput = ""
							if w.sshStatus == nil {
								w.sshStatus = &core.SSHStatus{Host: w.host}
							}
							w.sshStatus.OK = true
							w.sshStatus.Account = res.acc
							w.sshStatus.Detail = "Access Token 已验证并加密存入系统钥匙串，可直接列出仓库、新建私有仓库及 HTTPS 同步。"
						})
					}
				})
				if w.tokenAccount != "" {
					ui.Text(c, "凭据已加密保存，已识别账号："+w.tokenAccount).FontSize(12).TextColor(colAccent)
				}

			case 2:
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					modes := []struct{ id, label string }{{"select", "选择已有仓库"}, {"create", "+ 页面直接新建仓库"}, {"manual", "手动填写仓库地址"}}
					for _, m := range modes {
						active := w.repoMode == m.id
						b := ui.ButtonBase(c.Key("rmode-"+m.id)).Label(m.label).Padding(6, 12).Radius(8).Cursor(ui.CursorPointer)
						if active {
							b.Background(colAccentSoft).Border(1, colAccentBorder)
						} else {
							b.Background(colBgSubtle).Border(1, colLine)
						}
						b.Children(func() {
							col := colText2
							if active {
								col = colAccent
							}
							ui.Text(c, m.label).FontSize(12).Bold().TextColor(col)
						})
						if b.Clicked() {
							w.repoMode = m.id
						}
					}
					ui.Spacer(c)
					if w.repoMode == "select" && subtleButton(c, "wiz-fetch-repos", "拉取仓库列表", svgRefresh, a.busy).Clicked() {
						prov, host := w.provider, w.host
						a.work("拉取仓库列表", func() (any, error) { return a.manager.ListVaultRepos(a.ctx, prov, host) }, func(v any) {
							w.repos = v.([]core.RemoteRepo)
						})
					}
				})

				switch w.repoMode {
				case "select":
					if len(w.repos) == 0 {
						ui.Text(c, "暂无已拉取的仓库。请先在 Step 1 验证 Access Token 后点「拉取仓库列表」，或切到「手动填写仓库地址」直接填 SSH 仓库。").FontSize(12.5).TextColor(colText2)
					}
					for _, r := range w.repos {
						repo := r
						sel := w.selectedRepo == repo.FullName
						card := ui.ButtonBase(c.Key("repo-"+repo.FullName)).Label(repo.FullName).FillWidth().Padding(11, 14).Radius(10).Justify(ui.SpaceBetween).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if sel {
							card.Background(colAccentSoft).Border(1, colAccentBorder)
						} else {
							card.Background(colBgSubtle).Border(1, colLine)
						}
						card.Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
								ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Text(c, repo.FullName).FontSize(13).Bold().TextColor(colText1).SingleLine()
									if repo.Private {
										statusPill(c, "私有", svgLock, colText2, colBgSubtle)
									}
								})
								if repo.Description != "" {
									ui.Text(c, repo.Description).FontSize(11.5).TextColor(colText3).SingleLine()
								}
							})
							if sel {
								statusPill(c, "已选", svgCheck, colAccent, colAccentSoft)
							}
						})
						if card.Clicked() {
							w.selectedRepo = repo.FullName
							if w.sshStatus != nil && w.sshStatus.SSHOK && repo.SSHURL != "" {
								w.selectedClone = repo.SSHURL
							} else {
								w.selectedClone = repo.CloneURL
							}
							if repo.DefaultBranch != "" {
								w.selectedBranch = repo.DefaultBranch
							}
						}
					}

				case "create":
					ui.Column(c).Gap(10).Children(func() {
						ui.Text(c, "新仓库名称").FontSize(12.5).Bold().TextColor(colText1)
						ui.TextInput(c.Key("new-repo-name"), &w.newRepoName).Label("新仓库名称").Placeholder("my-agent-skills").Disabled(a.busy)
						ui.Text(c, "仓库说明（可选）").FontSize(12.5).Bold().TextColor(colText1)
						ui.TextInput(c.Key("new-repo-desc"), &w.newRepoDesc).Label("仓库说明").Disabled(a.busy)
						ui.Checkbox(c.Key("new-repo-private"), &w.newRepoPrivate, "设为私有仓库（Private，推荐）").Disabled(a.busy)
						ui.Row(c).Children(func() {
							if limeLoadingButton(c, "wiz-create-repo", "在平台创建仓库", "正在创建仓库…", svgPlus, a.busy, strings.TrimSpace(w.newRepoName) == "").Clicked() {
								in := core.CreateRepoInput{Provider: w.provider, Host: w.host, Name: w.newRepoName, Description: w.newRepoDesc, Private: w.newRepoPrivate}
								a.work("创建托管仓库", func() (any, error) { return a.manager.CreateVaultRepo(a.ctx, in) }, func(v any) {
									created := v.(core.RemoteRepo)
									w.repos = append([]core.RemoteRepo{created}, w.repos...)
									w.selectedRepo = created.FullName
									if w.sshStatus != nil && w.sshStatus.SSHOK && created.SSHURL != "" {
										w.selectedClone = created.SSHURL
									} else {
										w.selectedClone = created.CloneURL
									}
									w.selectedBranch = created.DefaultBranch
									w.repoMode = "select"
								})
							}
						})
					})

				case "manual":
					ui.Column(c).Gap(8).Children(func() {
						ui.Text(c, "托管仓库地址（SSH 或 HTTPS，支持任意 Git 仓库）").FontSize(12.5).Bold().TextColor(colText1)
						if ui.TextInput(c.Key("wiz-manual-remote"), &w.manualRemote).Label("托管仓库地址").Placeholder("git@github.com:user/my-agent-skills.git 或 https://...").Disabled(a.busy).Changed() {
							w.selectedClone = strings.TrimSpace(w.manualRemote)
							w.selectedRepo = w.selectedClone
						}
						ui.Text(c, "默认分支").FontSize(12.5).Bold().TextColor(colText1)
						ui.TextInput(c.Key("wiz-manual-branch"), &w.selectedBranch).Label("默认分支").Width(180).Disabled(a.busy)
					})
				}

			case 3:
				a.renderSkillGroupPicker(c, &w.picker, "wiz", a.busy, a.scanWizardLocalSkills)
			}
		})
	})

	a.notice(c)
	ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		if w.step > 1 {
			if subtleButton(c, "wiz-prev", "← 上一步", nil, a.busy).Clicked() {
				w.picker.compareName = ""
				w.step--
			}
		} else {
			ui.Spacer(c)
		}
		ui.Row(c).Gap(8).Children(func() {
			if subtleButton(c, "wiz-cancel", "取消", nil, a.busy).Clicked() {
				a.modal = false
			}
			if w.step == 1 {
				if limeButton(c, "wiz-next-1", "下一步：选仓库 →", nil, a.busy).Clicked() {
					a.goWizardStep2()
				}
			} else if w.step == 2 {
				remote := strings.TrimSpace(w.selectedClone)
				if remote == "" {
					remote = strings.TrimSpace(w.manualRemote)
				}
				if limeButton(c, "wiz-next-2", "下一步：扫描本机技能 →", nil, a.busy || remote == "").Clicked() {
					w.selectedClone = remote
					a.goWizardStep3()
				}
			} else {
				remote := strings.TrimSpace(w.selectedClone)
				plans := w.picker.selectedPlans()
				finishLabel := "完成绑定并同步"
				if len(plans) > 0 {
					finishLabel = fmt.Sprintf("完成绑定并同步 (%d)", len(plans))
				}
				if limeLoadingButton(c, "wiz-finish", finishLabel, "正在绑定并同步…", svgCheck, a.busy, remote == "").Clicked() {
					auth := "ssh"
					if strings.HasPrefix(remote, "http") {
						if a.manager.LoadVaultToken(w.host) != "" {
							auth = "token"
						} else {
							auth = "https-credential"
						}
					}
					sshKey := w.sshKeyChoice
					if strings.HasPrefix(sshKey, "自动") {
						sshKey = ""
					}
					cfg := core.VaultConfig{
						Provider:   w.provider,
						Host:       w.host,
						RemoteURL:  remote,
						Branch:     w.selectedBranch,
						AuthMethod: auth,
						TokenUser:  w.tokenAccount,
						SSHKeyPath: sshKey,
						SSHPort:    strings.TrimSpace(w.sshPort),
						Strategy:   "safe",
					}
					a.work("绑定托管仓库并首次同步", func() (any, error) {
						a.reportProgress("连接托管仓库", "1/3 正在校验远端仓库地址与分支…", 0.20)
						if _, err := a.manager.ConfigureVault(a.ctx, cfg); err != nil {
							return nil, err
						}
						if len(plans) > 0 {
							a.reportProgress("合并技能并推送仓库", fmt.Sprintf("2/3 正在将 %d 个技能写入 ~/.fast-skills/skills、建立 Agent 软链接并推送…", len(plans)), 0.55)
							if _, err := a.manager.EnrollSkillPlansToVault(a.ctx, plans); err != nil {
								return nil, err
							}
						}
						a.reportProgress("刷新同步状态", "3/3 正在核对多机同步队列…", 0.90)
						return a.manager.VaultStatus(a.ctx)
					}, func(v any) {
						a.vaultDiffs = v.([]core.VaultSkillDiff)
						a.modal = false
						a.page = "vault"
					})
				}
			}
		})
	})
}

func (a *app) vaultConflictDialog(c *ui.Context) {
	d := a.vaultConflict
	ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Gap(3).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				statusPill(c, "双端并发冲突", svgAlert, colDanger, colDangerSoft)
				ui.Text(c, d.Name).FontSize(19).Bold().TextColor(colText1)
			})
			ui.Text(c, "两台机器基于同一版本各自做了修改。无论选择哪一方，被替换版本都会先自动备份，可在「操作记录」还原。").FontSize(12).TextColor(colText2)
		})
		if ghostButton(c, "conf-x", "关闭", svgClose, false).Clicked() {
			a.modal = false
		}
	})

	localCopy := d.LocalContent
	remoteCopy := d.RemoteContent
	ui.Row(c).FillWidth().Gap(12).Children(func() {
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			ui.Text(c, fmt.Sprintf("本机版本（%s）", short(d.LocalHash))).FontSize(12.5).Bold().TextColor(colBlue)
			ui.TextArea(c.Key("conf-local"), &localCopy).Label("本机 SKILL.md").ReadOnly(true).Height(260)
		})
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			ui.Text(c, fmt.Sprintf("远端版本（%s · %s）", short(d.RemoteHash), d.RemoteMachine)).FontSize(12.5).Bold().TextColor(colWarn)
			ui.TextArea(c.Key("conf-remote"), &remoteCopy).Label("远端 SKILL.md").ReadOnly(true).Height(260)
		})
	})

	a.notice(c)
	ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
		if subtleButton(c, "conf-both", "保留两份（另存本机副本）", nil, a.busy).Clicked() {
			name := d.Name
			a.work("解决冲突", func() (any, error) {
				if err := a.manager.ResolveVaultConflict(a.ctx, name, "both"); err != nil {
					return nil, err
				}
				return a.manager.VaultStatus(a.ctx)
			}, func(v any) { a.vaultDiffs = v.([]core.VaultSkillDiff); a.modal = false })
		}
		ui.Row(c).Gap(8).Children(func() {
			if warnButton(c, "conf-remote-btn", "采用远端（备份本机）", svgDown, a.busy).Clicked() {
				name := d.Name
				a.work("解决冲突", func() (any, error) {
					if err := a.manager.ResolveVaultConflict(a.ctx, name, "remote"); err != nil {
						return nil, err
					}
					return a.manager.VaultStatus(a.ctx)
				}, func(v any) { a.vaultDiffs = v.([]core.VaultSkillDiff); a.modal = false })
			}
			if limeButton(c, "conf-local-btn", "保留本机并推送", svgUp, a.busy).Clicked() {
				name := d.Name
				a.work("解决冲突", func() (any, error) {
					if err := a.manager.ResolveVaultConflict(a.ctx, name, "local"); err != nil {
						return nil, err
					}
					return a.manager.VaultStatus(a.ctx)
				}, func(v any) { a.vaultDiffs = v.([]core.VaultSkillDiff); a.modal = false })
			}
		})
	})
}
