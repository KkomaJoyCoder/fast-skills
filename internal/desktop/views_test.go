package desktop

import (
	"strings"
	"testing"
	"time"

	"fastskills/internal/core"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestPopulatedAddDialogFitsMinimumWindow(t *testing.T) {
	a := testApp()
	a.openAdd("https://github.com/example/skills.git")
	a.add.kind = "Git 仓库"
	a.add.scan = &core.ScanResult{Skills: []core.Skill{{Name: "alpha", RelativePath: "alpha"}}}
	a.add.selected = "alpha"
	a.state.SharedRoot = "/Users/" + strings.Repeat("long-directory/", 8) + ".fast-skills/skills"
	tt := ui.NewTester(a.view, 980, 655)
	button, ok := tt.Access("添加所选技能")
	if !ok || button.Bounds.H < 24 || button.Bounds.Y+button.Bounds.H > 655 {
		t.Fatalf("submit outside minimum window: %+v", button)
	}
}

func testApp() *app {
	return &app{
		loaded:          true,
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
		theme:           theme(),
		state:           core.State{Config: core.DefaultConfig("/tmp/test-home"), Root: "/tmp/state", SharedRoot: "/tmp/state/skills"},
		interval:        "60",
		keepRunning:     true,
		logLevelFilter:  "all",
		logSelected:     -1,
		logListState:    &ui.ListState{},
	}
}

func TestNativePagesAndDialogs(t *testing.T) {
	for _, page := range []string{"skills", "vault", "sources", "agents", "history", "settings"} {
		t.Run(page, func(t *testing.T) {
			a := testApp()
			a.page = page
			tt := ui.NewTester(a.view, 1240, 775)
			if len(tt.Texts()) == 0 {
				t.Fatal("empty page")
			}
		})
	}
	for _, dialog := range []string{"add", "agent", "install", "detail", "delete-skill", "discover", "confirm", "cmdk", "vault-wizard", "vault-conflict"} {
		t.Run(dialog, func(t *testing.T) {
			a := testApp()
			a.modal = true
			a.dialog = dialog
			a.add.kind = "本地目录"
			a.install = installForm{skills: []string{"one"}, agents: map[string]bool{}}
			a.confirmTitle = "确认"
			tt := ui.NewTester(a.view, 980, 655)
			tt.Key(0, ui.KeyEscape)
			if a.modal {
				t.Fatal("Escape did not dismiss modal")
			}
		})
	}
}

func TestSkillSelectionPopupInModal(t *testing.T) {
	a := testApp()
	a.openAdd("/tmp/catalog")
	a.add.scan = &core.ScanResult{Skills: []core.Skill{{Name: "alpha", RelativePath: "alpha"}, {Name: "peer", RelativePath: "peer"}}}
	tt := ui.NewTester(a.view, 1240, 775)
	if err := tt.Click("选择单个技能"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("alpha") {
		t.Fatalf("select did not open: %v", tt.Texts())
	}
	if err := tt.Click("alpha"); err != nil {
		t.Fatal(err)
	}
	if a.add.selected != "alpha" {
		t.Fatal("selection not persisted", a.add.selected)
	}
}

func TestDrawerAndCmdKAlignment(t *testing.T) {
	a := testApp()
	a.detail = core.Skill{ID: "k1", Name: "alpha", Path: "/tmp/alpha"}
	a.content = "# alpha"
	a.dialog = "detail"
	a.modal = true
	tt := ui.NewTester(a.view, 1240, 800)
	if closeBtn, ok := tt.Access("完成"); !ok || closeBtn.Bounds.X < 800 {
		t.Fatalf("detail drawer not right-aligned: ok=%v bounds=%+v", ok, closeBtn.Bounds)
	}

	a.openCmdK()
	tt = ui.NewTester(a.view, 1240, 800)
	if inp, ok := tt.Access("命令搜索"); !ok || inp.Bounds.X < 300 || inp.Bounds.X > 500 || inp.Bounds.Y > 180 {
		t.Fatalf("cmdk palette not top-centered: ok=%v bounds=%+v", ok, inp.Bounds)
	}
}

func TestSkillGroupPickerSelectAllAndCompare(t *testing.T) {
	a := testApp()
	a.dialog = "discover"
	a.modal = true
	a.discoverPicker.setGroups([]core.LocalSkillGroup{
		{
			Name:           "chrome-use",
			AgentIDs:       []string{"claude", "codex"},
			AgentNames:     []string{"Claude Code", "Codex / 共享目录"},
			DistinctCopies: 2,
			HasDiff:        true,
			LatestPath:     "/tmp/claude/chrome-use",
			Copies: []core.LocalSkillCopy{
				{AgentID: "claude", AgentName: "Claude Code", Path: "/tmp/claude/chrome-use", Hash: "aaaa1111", ModifiedAt: "2026-11-24 14:58:00", Content: "v2"},
				{AgentID: "codex", AgentName: "Codex / 共享目录", Path: "/tmp/codex/chrome-use", Hash: "bbbb2222", ModifiedAt: "2026-09-19 10:00:00", Content: "v1"},
			},
		},
		{
			Name:           "vue",
			AgentIDs:       []string{"codex"},
			AgentNames:     []string{"Codex / 共享目录"},
			DistinctCopies: 1,
			LatestPath:     "/tmp/codex/vue",
			Copies: []core.LocalSkillCopy{
				{AgentID: "codex", AgentName: "Codex / 共享目录", Path: "/tmp/codex/vue", Hash: "cccc3333", ModifiedAt: "2026-05-06 10:00:00", Content: "vue"},
			},
		},
	}, false)

	tt := ui.NewTester(a.view, 1240, 800)
	if a.discoverPicker.selectedCount() != 2 {
		t.Fatalf("expected 2 selected initially, got %d", a.discoverPicker.selectedCount())
	}
	if err := tt.Click("取消全选"); err != nil {
		t.Fatalf("click 取消全选: %v", err)
	}
	if a.discoverPicker.selectedCount() != 0 {
		t.Fatalf("expected 0 after 取消全选, got %d", a.discoverPicker.selectedCount())
	}
	if err := tt.Click("全选"); err != nil {
		t.Fatalf("click 全选: %v", err)
	}
	if a.discoverPicker.selectedCount() != 2 {
		t.Fatalf("expected 2 after 全选, got %d", a.discoverPicker.selectedCount())
	}
	if err := tt.Click("对比版本"); err != nil {
		t.Fatalf("click 对比版本: %v", err)
	}
	if a.discoverPicker.compareName != "chrome-use" {
		t.Fatalf("expected compareName=chrome-use, got %q", a.discoverPicker.compareName)
	}
	if !tt.HasText("采用版本 SKILL.md") && !tt.HasText("SKILL.md 内容对比") {
		t.Fatalf("expected comparison view rendered, texts=%v", tt.Texts())
	}
}

func TestInstallDialogDetectedAgentsAndPrecheckedReinstall(t *testing.T) {
	a := testApp()
	a.state.Agents = []core.Agent{
		{ID: "claude", Name: "Claude Code", Path: "/tmp/h/.claude/skills", Detected: true},
		{ID: "antigravity", Name: "Antigravity 客户端", Path: "/tmp/h/.gemini/config/skills", Detected: true},
		{ID: "qoder", Name: "Qoder", Path: "/tmp/h/.qoder/skills", Detected: false},
	}
	a.state.Installs = []core.Install{
		{ID: "ins-1", SkillID: "sk-1", Name: "chrome-use", AgentID: "claude", Path: "/tmp/h/.claude/skills/chrome-use", Target: "/tmp/s/skills/chrome-use", Kind: "symlink", Status: "linked"},
	}

	a.openInstall([]string{"sk-1"})
	if !a.install.agents["claude"] || !a.install.initialAgents["claude"] {
		t.Fatalf("expected already-installed agent claude pre-checked, got %+v", a.install)
	}
	if a.install.agents["antigravity"] {
		t.Fatalf("expected uninstalled agent antigravity unchecked initially")
	}

	tt := ui.NewTester(a.view, 1240, 800)
	if !tt.HasText("Claude Code") || !tt.HasText("Antigravity 客户端") {
		t.Fatalf("detected agents missing from install drawer: %v", tt.Texts())
	}
	if tt.HasText("Qoder") {
		t.Fatalf("undetected agent Qoder should be hidden by default: %v", tt.Texts())
	}
	if !tt.HasText("重新安装 / 校验软链") {
		t.Fatalf("expected reinstall CTA when only existing agents checked, texts=%v", tt.Texts())
	}

	// Selecting a new detected agent switches CTA to install (+1)
	if err := tt.Click("Antigravity 客户端"); err != nil {
		t.Fatalf("click Antigravity 客户端: %v", err)
	}
	if !a.install.agents["antigravity"] {
		t.Fatal("expected antigravity checked after click")
	}
	if !tt.HasText("确认安装 (+1)") {
		t.Fatalf("expected install (+1) CTA after checking new agent, texts=%v", tt.Texts())
	}
}

func TestDeleteSkillSecondaryConfirmCheckbox(t *testing.T) {
	a := testApp()
	a.state.Vault = &core.VaultConfig{Owner: "u", Repo: "skills", Strategy: "lww"}
	a.openDeleteSkill("mentor")

	tt := ui.NewTester(a.view, 1240, 800)
	btn, ok := tt.Access("确认删除")
	if !ok {
		t.Fatalf("missing confirm delete button, texts=%v", tt.Texts())
	}
	if !btn.Disabled {
		t.Fatal("expected 确认删除 button disabled before checkbox is checked")
	}

	if err := tt.Click("我已确认删除「mentor」，并同步从远端托管仓库及其他设备移除（均保留备份）"); err != nil {
		t.Fatalf("click delete confirm checkbox: %v", err)
	}
	if !a.deleteConfirmChecked {
		t.Fatal("expected deleteConfirmChecked=true after clicking checkbox")
	}
	btn, ok = tt.Access("确认删除")
	if !ok || btn.Disabled {
		t.Fatalf("expected 确认删除 enabled after checkbox checked: ok=%v disabled=%v", ok, btn.Disabled)
	}
}

func TestAgentsViewAutoMountToggle(t *testing.T) {
	a := testApp()
	a.page = "agents"
	a.state.Agents = []core.Agent{
		{ID: "claude", Name: "Claude Code", Path: "/tmp/h/.claude/skills", Detected: true, InstallCount: 1},
		{ID: "qoder", Name: "Qoder", Path: "/tmp/h/.qoder/skills", Detected: false},
	}
	a.state.Installs = []core.Install{
		{ID: "i1", SkillID: "s1", Name: "mentor", AgentID: "claude", Status: "linked"},
	}
	tt := ui.NewTester(a.view, 1240, 800)
	if !tt.HasText("自动挂载") {
		t.Fatalf("expected auto-mount badge for detected agent, texts=%v", tt.Texts())
	}
	// Undetected agent hidden in default "detected" tab, visible in "all" tab
	if tt.HasText("未自动挂载") {
		t.Fatalf("expected undetected agent hidden in detected tab, texts=%v", tt.Texts())
	}
	if err := tt.Click("全部 Agents"); err != nil {
		t.Fatalf("click 全部 Agents tab: %v", err)
	}
	if !tt.HasText("未自动挂载") {
		t.Fatalf("expected undetected agent visible in all tab, texts=%v", tt.Texts())
	}
	// Agent installs are collapsed by default and expand on click
	if tt.HasText("mentor") {
		t.Fatalf("expected installed skills collapsed by default")
	}
	if err := tt.Click("已挂载 1 项"); err != nil {
		t.Fatalf("click expand agent installs: %v", err)
	}
	if !tt.HasText("mentor") {
		t.Fatalf("expected installed skill visible after expanding agent card, texts=%v", tt.Texts())
	}
}

func TestSidebarCollapseAndExpand(t *testing.T) {
	a := testApp()
	tt := ui.NewTester(a.view, 1240, 800)
	if !a.sidebarExpanded || !tt.HasText("收起菜单") {
		t.Fatalf("expected sidebar expanded initially, expanded=%v texts=%v", a.sidebarExpanded, tt.Texts())
	}
	if err := tt.Click("收起菜单"); err != nil {
		t.Fatalf("click 收起菜单: %v", err)
	}
	if a.sidebarExpanded {
		t.Fatal("expected sidebar collapsed after clicking 收起菜单")
	}
	tt.Advance(260 * time.Millisecond)
	collapsedBtn, ok := tt.Access("展开菜单")
	if !ok {
		t.Fatalf("expected 展开菜单 toggle button when collapsed")
	}
	if collapsedBtn.Bounds.W > 50 {
		t.Fatalf("expected collapsed toggle width <= 50, got %+v", collapsedBtn.Bounds)
	}
	if err := tt.Click("展开菜单"); err != nil {
		t.Fatalf("click 展开菜单: %v", err)
	}
	if !a.sidebarExpanded {
		t.Fatal("expected sidebar expanded again")
	}
	tt.Advance(260 * time.Millisecond)
	expandedBtn, ok := tt.Access("收起菜单")
	if !ok || expandedBtn.Bounds.W < 150 {
		t.Fatalf("expected expanded toggle width >= 150, ok=%v bounds=%+v", ok, expandedBtn.Bounds)
	}
}

func TestTabbedViewsSwitchSections(t *testing.T) {
	// 1. History tabs: logs -> events -> backups
	a := testApp()
	a.page = "history"
	a.logText = "2026-12-01 [INFO] [scheduler] ok"
	a.state.Events = []core.Event{{ID: "e1", Message: "同步完成事件", Time: "2026-12-01"}}
	a.state.Backups = []core.Backup{{ID: "b1", Name: "alpha-backup", AgentID: "vault", OriginalPath: "/tmp/alpha"}}
	tt := ui.NewTester(a.view, 1240, 800)
	if !tt.HasText("运行与定时同步日志") || tt.HasText("同步完成事件") {
		t.Fatalf("expected logs tab active by default, texts=%v", tt.Texts())
	}
	if err := tt.Click("操作流水"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("同步完成事件") {
		t.Fatalf("expected events tab content, texts=%v", tt.Texts())
	}
	if err := tt.Click("备份恢复"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("alpha-backup") {
		t.Fatalf("expected backups tab content, texts=%v", tt.Texts())
	}

	// 2. Vault tabs: queue -> config
	a.page = "vault"
	a.state.Vault = &core.VaultConfig{Host: "git.local", Owner: "u", Repo: "skills", Branch: "main", Provider: "gitea", Strategy: "lww", MachineName: "Mac"}
	tt = ui.NewTester(a.view, 1240, 800)
	if tt.HasText("多机冲突与更新策略") {
		t.Fatal("expected strategy cards tucked into config tab")
	}
	if err := tt.Click("仓库与策略"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("多机冲突与更新策略") {
		t.Fatalf("expected strategy cards visible in config tab, texts=%v", tt.Texts())
	}

	// 3. Settings tabs: sync -> storage
	a.page = "settings"
	tt = ui.NewTester(a.view, 1240, 800)
	if tt.HasText("CLI 与桌面共用数据目录") {
		t.Fatal("expected storage cards tucked into storage tab")
	}
	if err := tt.Click("数据目录与存储"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("CLI 与桌面共用数据目录") {
		t.Fatalf("expected storage card visible in storage tab, texts=%v", tt.Texts())
	}
}

func TestConsoleLogViewerLevelsAndFiltering(t *testing.T) {
	a := testApp()
	a.page = "history"
	a.historyTab = "logs"
	a.logText = strings.Join([]string{
		"2026-12-01 17:48:36.600 [INFO ] [scheduler] 开始定时托管同步检查（间隔 5 分钟）",
		"2026-12-01 17:48:38.418 [WARN ] [vault.git] fetch attempt 1/3 retrying",
		"2026-12-01 17:48:38.679 [INFO ] [vault.sync] 同步完成 (2079ms): 推送=1 [mentor]",
		"2026-12-01 17:49:01.100 [ERROR] [scheduler.vault] Vault 定时同步失败: timeout",
	}, "\n")

	entries := parseLogEntries(a.logText)
	if len(entries) != 4 {
		t.Fatalf("expected 4 parsed entries, got %d", len(entries))
	}
	// Newest-first order: error -> ok -> warn -> info
	wantKinds := []string{"error", "ok", "warn", "info"}
	for i, wk := range wantKinds {
		if entries[i].Kind != wk {
			t.Fatalf("entry %d kind = %q, want %q (%+v)", i, entries[i].Kind, wk, entries[i])
		}
	}

	tt := ui.NewTester(a.view, 1240, 800)
	if !tt.HasText("ERROR") || !tt.HasText("WARN") || !tt.HasText("OK") || !tt.HasText("INFO") {
		t.Fatalf("expected all 4 colored level badges rendered, texts=%v", tt.Texts())
	}
	if err := tt.Click("错误"); err != nil {
		t.Fatalf("click 错误 filter: %v", err)
	}
	if a.logLevelFilter != "error" {
		t.Fatalf("expected logLevelFilter=error, got %q", a.logLevelFilter)
	}
	if !tt.HasText("Vault 定时同步失败: timeout") || tt.HasText("开始定时托管同步检查") {
		t.Fatalf("expected only error log visible under error filter, texts=%v", tt.Texts())
	}
}

func TestSkillsViewShowsUnmanagedBannerForQuickHost(t *testing.T) {
	a := testApp()
	a.page = "skills"
	a.state.UnmanagedSkills = []core.Skill{
		{Name: "constraint", Description: "项目级约束管理", Path: "/tmp/state/skills/constraint"},
	}
	tt := ui.NewTester(a.view, 1240, 800)
	if !tt.HasText("发现放入托管目录的新技能 (1)") || !tt.HasText("constraint") {
		t.Fatalf("expected unmanaged skill banner with constraint, texts=%v", tt.Texts())
	}
	if _, ok := tt.Access("快速托管"); !ok {
		t.Fatalf("expected 快速托管 button rendered, texts=%v", tt.Texts())
	}
}

func TestSettingsAboutUpdateTabAndTopbarPill(t *testing.T) {
	a := testApp()
	a.appUpdate = &mygo.Update{Version: "0.3.1", Notes: "- 性能优化"}
	tt := ui.NewTester(a.view, 1240, 800)
	if !tt.HasText("新版本 v0.3.1") {
		t.Fatalf("expected topbar update pill when appUpdate is set, texts=%v", tt.Texts())
	}
	if err := tt.Click("新版本 v0.3.1"); err != nil {
		t.Fatalf("click topbar update pill: %v", err)
	}
	if a.page != "settings" || a.settingsTab != "about" {
		t.Fatalf("expected navigation to settings/about, got page=%q tab=%q", a.page, a.settingsTab)
	}
	if !tt.HasText("立即下载并重启更新") || !tt.HasText("- 性能优化") {
		t.Fatalf("expected update install button and release notes in about tab, texts=%v", tt.Texts())
	}
}
