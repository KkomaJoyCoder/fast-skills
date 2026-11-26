package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseSmartInput(t *testing.T) {
	cases := []struct {
		raw       string
		wantKind  string
		wantRepo  string
		wantBr    string
		wantSkill string
		wantPkg   string
	}{
		{
			raw:       "npx skills add vercel-labs/agent-skills --skill react-best-practices",
			wantKind:  "npx-skills",
			wantRepo:  "https://github.com/vercel-labs/agent-skills.git",
			wantSkill: "react-best-practices",
		},
		{
			raw:       "https://github.com/anthropics/skills/tree/main/skills/frontend-design",
			wantKind:  "github-tree",
			wantRepo:  "https://github.com/anthropics/skills.git",
			wantBr:    "main",
			wantSkill: "skills/frontend-design",
		},
		{
			raw:       "https://git.mycorp.com/ai/prompts/src/branch/dev/skills/sql-audit",
			wantKind:  "github-tree",
			wantRepo:  "https://git.mycorp.com/ai/prompts.git",
			wantBr:    "dev",
			wantSkill: "skills/sql-audit",
		},
		{
			raw:      "npm i -g @team/skill-sql-audit",
			wantKind: "npm",
			wantPkg:  "@team/skill-sql-audit",
		},
		{
			raw:      "https://raw.githubusercontent.com/org/repo/main/my-skill/SKILL.md",
			wantKind: "raw-url",
		},
		{
			raw:      "owner/repo",
			wantKind: "git",
			wantRepo: "https://github.com/owner/repo.git",
		},
		{
			raw:      "~/workspace/my-skills/api-design",
			wantKind: "local",
		},
	}

	for _, tc := range cases {
		got, err := ParseSmartInput(tc.raw)
		if err != nil {
			t.Fatalf("ParseSmartInput(%q) unexpected error: %v", tc.raw, err)
		}
		if got.Kind != tc.wantKind {
			t.Fatalf("ParseSmartInput(%q) kind = %q, want %q", tc.raw, got.Kind, tc.wantKind)
		}
		if tc.wantRepo != "" && got.RepoURL != tc.wantRepo {
			t.Fatalf("ParseSmartInput(%q) repo = %q, want %q", tc.raw, got.RepoURL, tc.wantRepo)
		}
		if tc.wantBr != "" && got.Branch != tc.wantBr {
			t.Fatalf("ParseSmartInput(%q) branch = %q, want %q", tc.raw, got.Branch, tc.wantBr)
		}
		if tc.wantSkill != "" && got.SkillPath != tc.wantSkill {
			t.Fatalf("ParseSmartInput(%q) skillPath = %q, want %q", tc.raw, got.SkillPath, tc.wantSkill)
		}
		if tc.wantPkg != "" && got.PackageName != tc.wantPkg {
			t.Fatalf("ParseSmartInput(%q) pkg = %q, want %q", tc.raw, got.PackageName, tc.wantPkg)
		}
	}
}

func TestVaultMultiMachineSyncAndConflict(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	// Create a bare Git repo acting as the user's personal hosting repository (GitHub/Gitea/GitLab)
	bareRepo := filepath.Join(tmp, "personal-vault.git")
	if out, err := exec.Command("git", "init", "--bare", "-b", "main", bareRepo).CombinedOutput(); err != nil {
		t.Fatalf("git init bare failed: %v %s", err, out)
	}

	// Machine A (MacBook Pro) and Machine B (Mac Studio) with isolated state & home
	homeA := filepath.Join(tmp, "home-a")
	rootA := filepath.Join(tmp, "state-a")
	homeB := filepath.Join(tmp, "home-b")
	rootB := filepath.Join(tmp, "state-b")
	_ = os.MkdirAll(homeA, 0o755)
	_ = os.MkdirAll(homeB, 0o755)

	mgrA, err := New(Options{Root: rootA, Home: homeA})
	if err != nil {
		t.Fatal(err)
	}
	mgrB, err := New(Options{Root: rootB, Home: homeB})
	if err != nil {
		t.Fatal(err)
	}

	// Machine A creates a local skill and binds the personal vault
	localSkill := filepath.Join(homeA, "my-skills", "code-review")
	_ = os.MkdirAll(localSkill, 0o755)
	_ = os.WriteFile(filepath.Join(localSkill, "SKILL.md"), []byte("---\nname: code-review\ndescription: v1 from A\n---\nv1\n"), 0o644)

	if _, err := mgrA.ConfigureVault(ctx, VaultConfig{
		Provider: "custom", Host: "local", Owner: "tanyy", Repo: "my-skills",
		RemoteURL: bareRepo, Branch: "main", AuthMethod: "ssh", Strategy: "safe", MachineName: "MacBook-A",
	}); err != nil {
		t.Fatalf("Machine A ConfigureVault: %v", err)
	}
	sumA, err := mgrA.EnrollSkillsToVault(ctx, []string{localSkill})
	if err != nil {
		t.Fatalf("Machine A EnrollSkillsToVault: %v", err)
	}
	if len(sumA.Pushed) != 1 || sumA.Pushed[0] != "code-review" {
		t.Fatalf("expected pushed [code-review], got %+v", sumA)
	}

	// Machine B configures the same vault and pulls automatically
	if _, err := mgrB.ConfigureVault(ctx, VaultConfig{
		Provider: "custom", Host: "local", Owner: "tanyy", Repo: "my-skills",
		RemoteURL: bareRepo, Branch: "main", AuthMethod: "ssh", Strategy: "safe", MachineName: "MacStudio-B",
	}); err != nil {
		t.Fatalf("Machine B ConfigureVault: %v", err)
	}
	diffsB, err := mgrB.VaultStatus(ctx)
	if err != nil {
		t.Fatalf("Machine B VaultStatus: %v", err)
	}
	if len(diffsB) != 1 || diffsB[0].Status != "pull" {
		t.Fatalf("expected Machine B to see pull, got %+v", diffsB)
	}
	sumB, err := mgrB.VaultSync(ctx, nil)
	if err != nil {
		t.Fatalf("Machine B VaultSync: %v", err)
	}
	if len(sumB.Pulled) != 1 || sumB.Pulled[0] != "code-review" {
		t.Fatalf("expected Machine B pulled [code-review], got %+v", sumB)
	}
	bSkillFile := filepath.Join(rootB, "skills", "code-review", "SKILL.md")
	dataB, err := os.ReadFile(bSkillFile)
	if err != nil || !strings.Contains(string(dataB), "v1 from A") {
		t.Fatalf("Machine B did not receive skill content: %v %q", err, string(dataB))
	}

	// Concurrent edit on BOTH machines -> conflict detection + safe pause + resolution with backup!
	aSkillFile := filepath.Join(rootA, "skills", "code-review", "SKILL.md")
	_ = os.WriteFile(aSkillFile, []byte("---\nname: code-review\ndescription: v2 from A\n---\nedit A\n"), 0o644)
	_ = os.WriteFile(bSkillFile, []byte("---\nname: code-review\ndescription: v2 from B\n---\nedit B\n"), 0o644)

	if _, err := mgrA.VaultSync(ctx, nil); err != nil {
		t.Fatalf("Machine A push v2: %v", err)
	}
	diffsB, err = mgrB.VaultStatus(ctx)
	if err != nil {
		t.Fatalf("Machine B conflict VaultStatus: %v", err)
	}
	if len(diffsB) != 1 || diffsB[0].Status != "conflict" {
		t.Fatalf("expected conflict on Machine B, got %+v", diffsB)
	}
	if !strings.Contains(diffsB[0].LocalContent, "edit B") || !strings.Contains(diffsB[0].RemoteContent, "edit A") {
		t.Fatalf("expected both local and remote content in diff: %+v", diffsB[0])
	}
	// Under safe strategy, VaultSync must pause conflict without overwriting B
	sumB, err = mgrB.VaultSync(ctx, nil)
	if err != nil || len(sumB.Conflicts) != 1 {
		t.Fatalf("safe sync should pause conflict: err=%v sum=%+v", err, sumB)
	}
	// Resolving in favor of remote updates B and records a restorable backup
	if err := mgrB.ResolveVaultConflict(ctx, "code-review", "remote"); err != nil {
		t.Fatalf("ResolveVaultConflict: %v", err)
	}
	dataB, _ = os.ReadFile(bSkillFile)
	if !strings.Contains(string(dataB), "edit A") {
		t.Fatalf("expected Machine B updated to edit A, got %q", string(dataB))
	}
	stB, _ := mgrB.Snapshot()
	if len(stB.Backups) == 0 {
		t.Fatal("expected automatic backup before overwriting local conflict")
	}
}

func TestVaultEdgeCases(t *testing.T) {
	ctx := context.Background()

	// 1. parseHostURL & apiBaseURL preserve http:// scheme and sub-paths
	if s, h, p := parseHostURL("http://192.168.1.10:3000/gitea/", "gitea"); s != "http" || h != "192.168.1.10:3000" || p != "/gitea" {
		t.Fatalf("parseHostURL LAN subpath got (%q, %q, %q)", s, h, p)
	}
	if base := apiBaseURL("gitea", "http://192.168.1.10:3000/gitea"); base != "http://192.168.1.10:3000/gitea/api/v1" {
		t.Fatalf("apiBaseURL gitea subpath got %q", base)
	}
	if base := apiBaseURL("github", "github.com"); base != "https://api.github.com" {
		t.Fatalf("apiBaseURL github got %q", base)
	}
	if base := apiBaseURL("gitlab", "git.corp.local:8443/team"); base != "https://git.corp.local:8443/team/api/v4" {
		t.Fatalf("apiBaseURL gitlab subpath got %q", base)
	}

	// 2. extractAPIError surfaces JSON message/error fields
	if msg := extractAPIError([]byte(`{"message":"Repository already exists"}`), 422); !strings.Contains(msg, "Repository already exists") {
		t.Fatalf("extractAPIError message = %q", msg)
	}
	if msg := extractAPIError([]byte(`{"error":"invalid_token"}`), 401); !strings.Contains(msg, "invalid_token") {
		t.Fatalf("extractAPIError error = %q", msg)
	}

	// 3. ConfigureVault rejects unreachable/nonexistent remote instead of silently initializing empty local repo
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	root := filepath.Join(tmp, "state")
	_ = os.MkdirAll(home, 0o755)
	mgr, err := New(Options{Root: root, Home: home})
	if err != nil {
		t.Fatal(err)
	}
	badRepo := filepath.Join(tmp, "does-not-exist.git")
	if _, err := mgr.ConfigureVault(ctx, VaultConfig{
		Provider: "custom", Host: "local", RemoteURL: badRepo, Branch: "main", AuthMethod: "ssh", Strategy: "safe",
	}); err == nil {
		t.Fatal("expected ConfigureVault to fail on unreachable/nonexistent remote, got nil")
	}

	// 4. ConfigureVault auto-detects default branch ("master") when configured with "main"
	masterBare := filepath.Join(tmp, "master-vault.git")
	if out, err := exec.Command("git", "init", "--bare", "-b", "master", masterBare).CombinedOutput(); err != nil {
		t.Fatalf("git init bare master: %v %s", err, out)
	}
	seedDir := filepath.Join(tmp, "seed")
	if out, err := exec.Command("git", "clone", masterBare, seedDir).CombinedOutput(); err != nil {
		t.Fatalf("git clone seed: %v %s", err, out)
	}
	_ = os.WriteFile(filepath.Join(seedDir, "README.md"), []byte("# seed\n"), 0o644)
	for _, args := range [][]string{
		{"-C", seedDir, "config", "user.name", "Test"},
		{"-C", seedDir, "config", "user.email", "test@local"},
		{"-C", seedDir, "checkout", "-B", "master"},
		{"-C", seedDir, "add", "."},
		{"-C", seedDir, "commit", "-m", "init"},
		{"-C", seedDir, "push", "-u", "origin", "master"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	saved, err := mgr.ConfigureVault(ctx, VaultConfig{
		Provider: "custom", Host: "local", RemoteURL: masterBare, Branch: "main", AuthMethod: "ssh", Strategy: "safe",
	})
	if err != nil {
		t.Fatalf("ConfigureVault master repo failed: %v", err)
	}
	if saved.Branch != "master" {
		t.Fatalf("expected auto-detected branch 'master', got %q", saved.Branch)
	}
}

func TestAntigravityAgentsAndSameNameSkillMerge(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	root := filepath.Join(tmp, "state")
	_ = os.MkdirAll(home, 0o755)

	mgr, err := New(Options{Root: root, Home: home})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Default agents include Antigravity Desktop Client and Antigravity CLI (agy)
	snap, err := mgr.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	foundAgy, foundAgyCLI := false, false
	for _, ag := range snap.Agents {
		if ag.ID == "antigravity" && strings.HasSuffix(ag.Path, filepath.Join(".gemini", "config", "skills")) {
			foundAgy = true
		}
		if ag.ID == "antigravity-cli" && strings.HasSuffix(ag.Path, filepath.Join(".gemini", "antigravity-cli", "skills")) {
			foundAgyCLI = true
		}
	}
	if !foundAgy || !foundAgyCLI {
		t.Fatalf("expected antigravity & antigravity-cli agents, got %+v", snap.Agents)
	}

	// 2. Same-name skill across Codex (~/.agents/skills, older), Claude (~/.claude/skills, NEWER), and Antigravity CLI (older)
	codexDir := filepath.Join(home, ".agents", "skills", "chrome-use")
	claudeDir := filepath.Join(home, ".claude", "skills", "chrome-use")
	agyCLIDir := filepath.Join(home, ".gemini", "antigravity-cli", "skills", "chrome-use")
	for _, d := range []string{codexDir, claudeDir, agyCLIDir} {
		_ = os.MkdirAll(d, 0o755)
	}
	older := time.Now().Add(-2 * time.Hour)
	newer := time.Now().Add(-2 * time.Minute)
	_ = os.WriteFile(filepath.Join(codexDir, "SKILL.md"), []byte("---\nname: chrome-use\ndescription: old codex\n---\nv1 old\n"), 0o644)
	_ = os.WriteFile(filepath.Join(claudeDir, "SKILL.md"), []byte("---\nname: chrome-use\ndescription: new claude\n---\nv2 latest\n"), 0o644)
	_ = os.WriteFile(filepath.Join(agyCLIDir, "SKILL.md"), []byte("---\nname: chrome-use\ndescription: old agy\n---\nv1 old\n"), 0o644)
	_ = os.Chtimes(filepath.Join(codexDir, "SKILL.md"), older, older)
	_ = os.Chtimes(filepath.Join(agyCLIDir, "SKILL.md"), older, older)
	_ = os.Chtimes(filepath.Join(claudeDir, "SKILL.md"), newer, newer)

	groups, err := mgr.ScanLocalSkillGroups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Name != "chrome-use" {
		t.Fatalf("expected 1 grouped skill chrome-use, got %+v", groups)
	}
	g := groups[0]
	if !g.HasDiff || g.DistinctCopies != 3 {
		t.Fatalf("expected HasDiff=true DistinctCopies=3, got %+v", g)
	}
	if g.LatestPath != claudeDir {
		t.Fatalf("expected newest copy to be Claude (%s), got %s", claudeDir, g.LatestPath)
	}

	// 3. Adopt using latest copy -> canonical ~/.fast-skills/skills/chrome-use gets v2 latest,
	//    and ALL 3 Code Agents (codex, claude, antigravity-cli) become symlinks pointing to it!
	names, linked, err := mgr.AdoptLocalSkillPlans(ctx, []EnrollSkillPlan{{
		Name:        g.Name,
		PrimaryPath: g.LatestPath,
		AgentIDs:    g.AgentIDs,
	}})
	if err != nil {
		t.Fatalf("AdoptLocalSkillPlans: %v", err)
	}
	if len(names) != 1 || linked < 3 {
		t.Fatalf("unexpected adopt result names=%v linked=%d", names, linked)
	}
	managedDir := filepath.Join(root, "skills", "chrome-use")
	canonicalData, err := os.ReadFile(filepath.Join(managedDir, "SKILL.md"))
	if err != nil || !strings.Contains(string(canonicalData), "v2 latest") {
		t.Fatalf("canonical managed dir did not adopt latest version: %v %q", err, string(canonicalData))
	}
	canonReal, _ := filepath.EvalSymlinks(managedDir)
	for _, agentCopy := range []string{codexDir, claudeDir, agyCLIDir} {
		info, err := os.Lstat(agentCopy)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("expected %s to become a symlink, got err=%v mode=%v", agentCopy, err, info)
		}
		resolved, err := filepath.EvalSymlinks(agentCopy)
		if err != nil || resolved != canonReal {
			t.Fatalf("expected symlink %s -> %s, got %s (%v)", agentCopy, canonReal, resolved, err)
		}
	}
	// Backups should be recorded for replaced copies
	snap2, _ := mgr.Snapshot()
	if len(snap2.Backups) == 0 {
		t.Fatal("expected backups to be recorded before unifying duplicate copies")
	}
}

func TestRuntimeLoggerAndRedaction(t *testing.T) {
	tmp := t.TempDir()
	mgr, err := New(Options{Root: filepath.Join(tmp, "state"), Home: filepath.Join(tmp, "home")})
	if err != nil {
		t.Fatal(err)
	}
	mgr.LogInfo("vault.api", "Authorization: Basic dXNlcjpzZWNyZXQ= https://alice:superpass@git.example.com/repo.git")
	mgr.LogError("vault.git", "PRIVATE-TOKEN: glpat-123456 failed")

	text, path, err := mgr.ReadLogs(50)
	if err != nil {
		t.Fatalf("ReadLogs: %v", err)
	}
	if !strings.HasSuffix(path, filepath.Join("logs", "app.log")) {
		t.Fatalf("unexpected log path: %s", path)
	}
	for _, secret := range []string{"dXNlcjpzZWNyZXQ=", "superpass", "glpat-123456"} {
		if strings.Contains(text, secret) {
			t.Fatalf("secret %q leaked into app.log: %s", secret, text)
		}
	}
	if !strings.Contains(text, "[REDACTED]") || !strings.Contains(text, "[ERROR]") {
		t.Fatalf("expected redacted structured logs, got: %s", text)
	}
	if err := mgr.ClearLogs(); err != nil {
		t.Fatalf("ClearLogs: %v", err)
	}
	after, _, _ := mgr.ReadLogs(50)
	if strings.Contains(after, "vault.git") || !strings.Contains(after, "日志已清空") {
		t.Fatalf("unexpected log content after clear: %s", after)
	}
}
