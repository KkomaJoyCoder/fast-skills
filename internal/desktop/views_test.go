package desktop

import (
	"strings"
	"testing"

	"fastskills/internal/core"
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
	return &app{loaded: true, page: "skills", filter: "全部技能", sourceFilter: "全部来源", detailTab: "md", selected: map[string]bool{}, tables: map[string]*ui.ListState{}, theme: theme(), state: core.State{Config: core.DefaultConfig("/tmp/test-home"), Root: "/tmp/state", SharedRoot: "/tmp/state/skills"}, interval: "60", keepRunning: true}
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
	for _, dialog := range []string{"add", "agent", "install", "detail", "discover", "confirm", "cmdk", "vault-wizard", "vault-conflict"} {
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
