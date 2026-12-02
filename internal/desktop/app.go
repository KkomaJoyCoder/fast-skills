package desktop

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fastskills/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type app struct {
	manager                                         *core.Manager
	win                                             *mygo.Window
	tray                                            *mygo.Tray
	ctx                                             context.Context
	cancel                                          context.CancelFunc
	workers                                         sync.WaitGroup
	closing                                         atomic.Bool
	state                                           core.State
	loaded, busy                                    bool
	page, search, filter, message, failure, working string
	workingDetail                                   string
	workProgress                                    float64
	sourceFilter                                    string
	cmdQuery                                        string
	detailTab                                       string
	sidebarExpanded                                 bool
	vaultTab                                        string
	agentsTab                                       string
	historyTab                                      string
	settingsTab                                     string
	expandedAgents                                  map[string]bool
	selected                                        map[string]bool
	tables                                          map[string]*ui.ListState
	theme                                           *ui.Theme
	modal                                           bool
	dialog                                          string
	add                                             addForm
	install                                         installForm
	agent                                           core.Agent
	discovery                                       []core.Discovery
	discoverPicker                                  skillGroupPicker
	discoverEnrollVault                             bool
	detail                                          core.Skill
	content                                         string
	confirmTitle, confirmText                       string
	confirmAction                                   func()
	deleteSkillName                                 string
	deleteConfirmChecked                            bool
	interval                                        string
	keepRunning                                     bool
	trayError                                       string
	vaultDiffs                                      []core.VaultSkillDiff
	vaultConflict                                   core.VaultSkillDiff
	wizard                                          vaultWizard
	logText                                         string
	logPath                                         string
	logLevelFilter                                  string
	logSearch                                       string
	logSelected                                     int
	logListState                                    *ui.ListState
	appUpdate                                       *mygo.Update
	updateChecking                                  bool
	updateStatus                                    string
}

type addForm struct {
	kind, location, branch, name, selected string
	auto, inPlace, enrollVault             bool
	scan                                   *core.ScanResult
	parsed                                 *core.ParsedInput
}
type installForm struct {
	skills        []string
	agents        map[string]bool
	initialAgents map[string]bool
	partialAgents map[string]bool
	showAllAgents bool
	plans         []core.Plan
	adopt         bool
}

func Run() error {
	manager, err := core.FromEnvironment("")
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &app{
		manager:         manager,
		ctx:             ctx,
		cancel:          cancel,
		page:            "skills",
		filter:          "全部技能",
		sourceFilter:    "全部来源",
		detailTab:       "md",
		sidebarExpanded: true,
		vaultTab:        "queue",
		agentsTab:       "detected",
		historyTab:      "logs",
		settingsTab:     "sync",
		expandedAgents:  map[string]bool{},
		selected:        map[string]bool{},
		tables:          map[string]*ui.ListState{},
		interval:        "60",
		keepRunning:     true,
		logLevelFilter:  "all",
		logSelected:     -1,
		logListState:    &ui.ListState{},
		theme:           theme(),
	}
	defer func() { cancel(); a.workers.Wait() }()
	mygo.App.SetName("Fast Skills")
	mygo.Theme.SetSource(mygo.ThemeDark)
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.OnSecondInstance(func([]string, string) { a.show() })
	mygo.App.OnActivate(func(bool) { a.show() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.manager.LogInfo("desktop", "Fast Skills 正在退出")
		a.closing.Store(true)
		cancel()
	})
	mygo.App.OnWindowAllClosed(func() {
		if !a.closing.Load() {
			mygo.App.Quit()
		}
	})
	mygo.App.WhenReady(func() {
		a.manager.LogInfo("desktop", "Fast Skills 桌面端启动完成")
		a.ready()
	})
	return mygo.App.Run()
}

func (a *app) ready() {
	a.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           "Fast Skills",
		Width:           1240,
		Height:          800,
		MinWidth:        980,
		MinHeight:       680,
		BackgroundColor: "#090a0d",
		Content:         ui.View(a.view),
	})
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Fast Skills", Submenu: []*mygo.MenuItem{
			{Label: "显示管理窗口", Accelerator: "CmdOrCtrl+Shift+O", Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
			{Label: "命令面板", Accelerator: "CmdOrCtrl+K", Click: func(*mygo.MenuItem, *mygo.Window) { a.openCmdK(); a.show() }},
			{Label: "检查应用更新…", Click: func(*mygo.MenuItem, *mygo.Window) {
				a.show()
				a.page = "settings"
				a.settingsTab = "about"
				a.checkAppUpdate(false)
			}},
			mygo.Separator(),
			{Label: "退出 Fast Skills", Role: mygo.RoleQuit},
		}},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "添加技能", Accelerator: "CmdOrCtrl+N", Click: func(*mygo.MenuItem, *mygo.Window) {
				if !a.busy {
					a.openAdd("")
					a.show()
				}
			}},
			{Label: "刷新", Accelerator: "CmdOrCtrl+R", Click: func(*mygo.MenuItem, *mygo.Window) { a.refresh() }},
			mygo.Separator(),
			{Label: "关闭窗口", Accelerator: "CmdOrCtrl+W", Click: func(*mygo.MenuItem, *mygo.Window) { a.win.Close() }},
		}},
		{Role: mygo.RoleEditMenu},
	})
	mygo.App.SetMenu(menu)
	trayMenu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示 Fast Skills", Click: func(*mygo.MenuItem, *mygo.Window) { a.show() }},
		{Label: "立即同步", Click: func(*mygo.MenuItem, *mygo.Window) { a.syncUnified() }},
		{Label: "检查应用更新…", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.show()
			a.page = "settings"
			a.settingsTab = "about"
			a.checkAppUpdate(false)
		}},
		mygo.Separator(),
		{Label: "退出 Fast Skills", Role: mygo.RoleQuit},
	})
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{Icon: trayIcon(), IconIsTemplate: runtime.GOOS == "darwin", ToolTip: "Fast Skills · 技能管理", Menu: trayMenu})
	if err != nil {
		a.trayError = "系统托盘不可用，关闭窗口将退出。"
		log.Printf("tray unavailable: %v", err)
	}
	a.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.closing.Load() && a.loaded && a.state.Settings.KeepRunning && a.tray != nil {
			e.PreventDefault()
			a.win.Hide()
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	a.refresh()
	// Silent startup check for new GitHub Releases (non-blocking)
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		select {
		case <-time.After(4 * time.Second):
			a.checkAppUpdate(true)
		case <-a.ctx.Done():
		}
	}()
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		a.manager.Watch(a.ctx, func(results []core.SyncResult, err error) {
			if a.closing.Load() {
				return
			}
			state, snapshotErr := a.manager.Snapshot()
			if snapshotErr != nil && err == nil {
				err = snapshotErr
			}
			var logText, logPath string
			if lt, lp, lErr := a.manager.ReadLogs(300); lErr == nil {
				logText, logPath = lt, lp
			}
			a.win.Update(func() {
				if a.closing.Load() {
					return
				}
				if snapshotErr == nil {
					a.state = state
				}
				if logPath != "" {
					a.logText, a.logPath = logText, logPath
				}
				if err != nil && core.ErrorCode(err) != "BUSY" {
					a.failure = "后台同步：" + err.Error()
				}
				pushed, pulled, deleted := 0, 0, 0
				for _, r := range results {
					switch r.Status {
					case "error":
						a.failure = r.Error
					case "pushed":
						pushed++
					case "updated":
						pulled++
					case "deleted":
						deleted++
					}
				}
				if pushed+pulled+deleted > 0 {
					a.message = fmt.Sprintf("后台同步完成：推送 %d 项，拉取 %d 项，移除 %d 项。", pushed, pulled, deleted)
				}
			})
		})
	}()
}

func (a *app) show() {
	if a.win != nil {
		a.win.Show()
		a.win.Focus()
	}
}

// reportProgress safely pushes live stage text and progress (0..1, or -1 for indeterminate)
// from a background worker goroutine onto the UI thread.
func (a *app) reportProgress(stage, detail string, progress float64) {
	if a.win == nil || a.closing.Load() {
		return
	}
	a.win.Update(func() {
		if a.closing.Load() || !a.busy {
			return
		}
		if stage != "" {
			a.working = stage
		}
		a.workingDetail = detail
		a.workProgress = progress
	})
}

// Views and callbacks run on the UI thread. File/Git work runs off it and
// publishes immutable results with Window.Update; GUI and CLI use the same lock.
func (a *app) work(label string, operation func() (any, error), done func(any)) {
	if a.busy || a.closing.Load() {
		return
	}
	a.busy = true
	a.working = label
	a.workingDetail = ""
	a.workProgress = -1
	a.failure = ""
	a.message = ""
	a.workers.Add(1)
	start := time.Now()
	a.manager.LogInfo("desktop.work", "开始："+label)
	go func() {
		defer a.workers.Done()
		result, err := operation()
		state, snapshotErr := a.manager.Snapshot()
		if err == nil {
			err = snapshotErr
		}
		if err != nil {
			a.manager.LogError("desktop.work", fmt.Sprintf("失败：%s (%dms) err=%v", label, time.Since(start).Milliseconds(), err))
		} else {
			a.manager.LogInfo("desktop.work", fmt.Sprintf("完成：%s (%dms)", label, time.Since(start).Milliseconds()))
		}
		if a.closing.Load() {
			return
		}
		a.win.Update(func() {
			if a.closing.Load() {
				return
			}
			a.busy = false
			a.working = ""
			a.workingDetail = ""
			a.workProgress = 0
			if snapshotErr == nil {
				a.state = state
				a.loaded = true
			}
			if err != nil {
				a.failure = err.Error()
				return
			}
			a.message = label + "完成。"
			if done != nil {
				done(result)
			}
		})
	}()
}

func (a *app) refreshLogs() {
	if a.manager == nil {
		return
	}
	text, path, err := a.manager.ReadLogs(300)
	if err == nil {
		a.logText = text
		a.logPath = path
	}
}

func (a *app) copyText(text string) {
	mygo.Clipboard.WriteText(text)
}

func (a *app) refresh() {
	a.work("读取技能", func() (any, error) { return nil, nil }, func(any) {
		a.interval = strconv.Itoa(a.state.Settings.IntervalMinutes)
		a.keepRunning = a.state.Settings.KeepRunning
	})
}

func (a *app) sync(ids []string, apply bool) {
	label := "检查更新"
	if apply {
		label = "更新技能"
	}
	a.work(label, func() (any, error) { return a.manager.Sync(a.ctx, core.SyncOptions{SourceIDs: ids, Apply: apply}) }, func(value any) {
		for _, r := range value.([]core.SyncResult) {
			if r.Status == "error" {
				a.failure = "「" + r.Name + "」：" + r.Error
			}
		}
	})
}

func (a *app) syncUnified() {
	if a.state.Vault != nil {
		a.syncVault(nil)
		return
	}
	a.work("同步托管技能与 Agent 挂载", func() (any, error) {
		a.reportProgress("同步托管技能", "正在巡检并补齐已启用 Agent 的软链接…", 0.45)
		mounted, err := a.manager.ReconcileAutoMounts()
		if err != nil {
			return nil, err
		}
		var gitResults []core.SyncResult
		for _, s := range a.state.Sources {
			if s.Type == "git" {
				gitResults, err = a.manager.Sync(a.ctx, core.SyncOptions{Apply: true})
				break
			}
		}
		return struct {
			mounted int
			git     []core.SyncResult
		}{mounted, gitResults}, err
	}, func(value any) {
		res := value.(struct {
			mounted int
			git     []core.SyncResult
		})
		for _, r := range res.git {
			if r.Status == "error" {
				a.failure = "「" + r.Name + "」：" + r.Error
			}
		}
		if res.mounted > 0 {
			a.message = fmt.Sprintf("同步完成，已自动挂载 %d 个 Agent 软链接。", res.mounted)
		} else {
			a.message = "全部托管技能与已启用 Agent 软链接已是最新。"
		}
	})
}

func (a *app) openDeleteSkill(name string) {
	a.deleteSkillName = name
	a.deleteConfirmChecked = false
	a.dialog = "delete-skill"
	a.modal = true
	a.failure = ""
}

func (a *app) quickHostSkills(paths []string) {
	a.work("快速托管技能", func() (any, error) {
		a.reportProgress("快速托管技能", "正在登记技能、自动挂载至已启用 Agent 并同步仓库…", 0.45)
		adopted, mounted, sum, err := a.manager.QuickHostManagedSkills(a.ctx, paths)
		return struct {
			adopted []string
			mounted int
			sum     core.VaultSyncSummary
		}{adopted, mounted, sum}, err
	}, func(value any) {
		res := value.(struct {
			adopted []string
			mounted int
			sum     core.VaultSyncSummary
		})
		msg := fmt.Sprintf("已快速托管 %d 个技能（%s），自动挂载 %d 个 Agent 软链", len(res.adopted), strings.Join(res.adopted, "、"), res.mounted)
		if len(res.sum.Pushed) > 0 {
			msg += fmt.Sprintf("，并推送 %d 项至托管仓库", len(res.sum.Pushed))
		}
		a.message = msg + "。"
	})
}

func (a *app) ask(title, text string, action func()) {
	a.dialog = "confirm"
	a.modal = true
	a.confirmTitle = title
	a.confirmText = text
	a.confirmAction = action
}

func (a *app) openAdd(path string) {
	a.add = addForm{kind: "本地目录", location: path, enrollVault: a.state.Vault != nil}
	a.dialog = "add"
	a.modal = true
	a.failure = ""
}

func (a *app) openInstall(ids []string) {
	agents := map[string]bool{}
	initial := map[string]bool{}
	partial := map[string]bool{}
	for _, ag := range a.state.Agents {
		cnt := 0
		for _, sid := range ids {
			if a.installFor(sid, ag.ID) != nil {
				cnt++
			}
		}
		if len(ids) > 0 && cnt == len(ids) {
			agents[ag.ID] = true
			initial[ag.ID] = true
		} else if cnt > 0 {
			partial[ag.ID] = true
		}
	}
	a.install = installForm{
		skills:        ids,
		agents:        agents,
		initialAgents: initial,
		partialAgents: partial,
	}
	a.dialog = "install"
	a.modal = true
	a.failure = ""
	a.previewInstallAsync()
}

func (a *app) openInstallWithAgent(skillID, agentID string) {
	a.openInstall([]string{skillID})
	a.install.agents[agentID] = true
	a.previewInstallAsync()
}

func (a *app) previewInstallAsync() {
	if a.manager == nil {
		return
	}
	ids := a.installAgentIDs()
	if len(ids) == 0 || len(a.install.skills) == 0 {
		a.install.plans = nil
		return
	}
	skills := append([]string(nil), a.install.skills...)
	a.work("预览软链接路径", func() (any, error) { return a.manager.PreviewInstall(skills, ids) }, func(value any) {
		a.install.plans = value.([]core.Plan)
		a.message = ""
	})
}

func (a *app) openDetail(skill core.Skill) {
	id := skill.ID
	a.work("读取技能内容", func() (any, error) { _, content, err := a.manager.ReadSkill(id); return content, err }, func(value any) {
		a.detail = skill
		a.content = value.(string)
		a.detailTab = "md"
		a.dialog = "detail"
		a.modal = true
	})
}

func (a *app) openCmdK() {
	a.cmdQuery = ""
	a.dialog = "cmdk"
	a.modal = true
}

func (a *app) openFolder(path string) {
	a.work("打开目录", func() (any, error) { return nil, mygo.Shell.OpenPath(path) }, nil)
}

func (a *app) saveSettings() {
	minutes, err := strconv.Atoi(a.interval)
	if err != nil {
		a.failure = "检查间隔必须为整数分钟。"
		return
	}
	settings := core.Settings{IntervalMinutes: minutes, KeepRunning: a.keepRunning}
	a.work("保存设置", func() (any, error) { return a.manager.SetSettings(settings) }, nil)
}

func (a *app) sourceFor(id string) *core.Source {
	for i := range a.state.Sources {
		if a.state.Sources[i].ID == id {
			return &a.state.Sources[i]
		}
	}
	return nil
}

func (a *app) installFor(skillID, agentID string) *core.Install {
	for i := range a.state.Installs {
		if a.state.Installs[i].SkillID == skillID && a.state.Installs[i].AgentID == agentID {
			return &a.state.Installs[i]
		}
	}
	return nil
}

func (a *app) updatableCount() int {
	n := 0
	for _, s := range a.state.Sources {
		if s.Type == "git" && s.Status == "update-available" && !s.Pinned {
			n++
		}
	}
	return n
}

func short(value string) string {
	if len(value) > 8 {
		return value[:8]
	}
	if value == "" {
		return "—"
	}
	return value
}

func status(value string) string {
	if label, ok := map[string]string{
		"local":            "本地技能",
		"up-to-date":       "已是最新",
		"update-available": "有更新",
		"updated":          "已更新",
		"diverged":         "历史已分叉",
		"ahead":            "本地领先",
		"error":            "更新失败",
		"pinned":           "固定版本",
		"native":           "原生目录可用",
		"linked":           "已链接",
		"broken":           "链接失效",
		"missing":          "路径缺失",
		"conflict":         "路径被修改",
		"create":           "新建软链接",
		"managed-conflict": "已被其他技能管理",
	}[value]; ok {
		return label
	}
	return value
}

func (a *app) notice(c *ui.Context) {
	bannerAnim := ui.ElementTransition{
		Duration: 180 * time.Millisecond,
		Ease:     ui.EaseOut,
		Enter:    &ui.Motion{Opacity: 0, Y: -6, Collapse: true},
		Exit:     &ui.Motion{Opacity: 0, Y: -4, Collapse: true},
	}
	if a.busy {
		ui.Column(c.Key("busy-card")).FillWidth().Gap(8).Padding(11, 14).Radius(10).Background(colAccentSoft).Border(1, colAccentBorder).Transition(bannerAnim).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(15, 15).TextColor(colAccent).Label(a.working)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, a.working+"…").Key("busy-status").Role(ui.RoleStatus).FontSize(13).Bold().TextColor(colAccent).SingleLine()
					if a.workingDetail != "" {
						ui.Text(c, a.workingDetail).FontSize(11.5).TextColor(colText2).SingleLine()
					}
				})
				if a.workProgress > 0 && a.workProgress <= 1 {
					statusPill(c, fmt.Sprintf("%d%%", int(a.workProgress*100)), nil, colAccent, colBgSurface)
				} else {
					statusPill(c, "处理中", nil, colAccent, colBgSurface)
				}
			})
			ui.Progress(c.Key("busy-progress"), a.workProgress).FillWidth().Height(4).Radius(2).TextColor(colAccent).Background(colBgSubtle).Label(a.working)
		})
	}
	if a.failure != "" {
		ui.Row(c.Key("err-card")).FillWidth().Gap(12).Padding(10, 14).Background(colDangerSoft).Border(1, colDangerBorder).Radius(10).AlignItems(ui.Center).Transition(bannerAnim).Children(func() {
			ui.Icon(c, svgAlert).Size(15, 15).TextColor(colDanger)
			ui.Text(c, a.failure).Key("error-status").Role(ui.RoleAlert).Grow(1).FontSize(13).TextColor(colDanger)
			if dangerGhostButton(c, "dismiss-error", "关闭提示", false).Clicked() {
				a.failure = ""
			}
		})
	} else if a.message != "" && !a.busy {
		ui.Row(c.Key("ok-card")).FillWidth().Gap(8).Padding(9, 14).Background(colAccentSoft).Border(1, colAccentBorder).Radius(10).AlignItems(ui.Center).Transition(bannerAnim).Children(func() {
			ui.Icon(c, svgCheck).Size(14, 14).TextColor(colAccent)
			ui.Text(c, a.message).Key("success-status").Role(ui.RoleStatus).FontSize(12.5).TextColor(colAccent)
		})
	}
}

func (a *app) heading(c *ui.Context, title, description string, actions func()) {
	ui.Row(c).Gap(20).AlignItems(ui.End).Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, title).FontSize(24).Bold().TextColor(colText1)
			ui.Text(c, description).FontSize(13).TextColor(colText2)
		})
		if actions != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(actions)
		}
	})
}

func (a *app) empty(c *ui.Context, title, description string) {
	ui.Column(c).FillWidth().Padding(54, 24).Radius(14).Background(colBgSurface).Border(1, colLine).Center().Gap(10).Children(func() {
		ui.Row(c).Size(44, 44).Radius(11).Background(colBgSubtle).Border(1, colLine).Center().Children(func() {
			ui.Icon(c, svgGrid).Size(20, 20).TextColor(colText3)
		})
		ui.Text(c, title).FontSize(16).Bold().TextColor(colText1)
		ui.Text(c, description).MaxWidth(520).FontSize(13).TextColor(colText2).TextAlign(ui.Center)
		if a.page == "skills" {
			if len(a.state.Skills) == 0 && limeButton(c, "empty-add", "添加第一个技能", svgPlus, a.busy || !a.loaded).Clicked() {
				a.openAdd("")
			}
			if len(a.state.Skills) > 0 && subtleButton(c, "clear-filters", "清除筛选", nil, false).Clicked() {
				a.search = ""
				a.filter = "全部技能"
				a.sourceFilter = "全部来源"
			}
		}
	})
}

func (a *app) footer(c *ui.Context, primary string, disabled bool, action func()) {
	ui.Row(c).Gap(10).Justify(ui.End).AlignItems(ui.Center).Children(func() {
		if subtleButton(c, "dialog-cancel", "取消", nil, a.busy).Clicked() {
			a.modal = false
		}
		if primary != "" && limeLoadingButton(c, "dialog-submit", primary, "处理中…", nil, a.busy, disabled).Clicked() {
			action()
		}
	})
}

func countLabel(n int, unit string) string { return fmt.Sprintf("%d %s", n, unit) }
