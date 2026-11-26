package core

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestOSLockReleasedAfterCrash(t *testing.T) {
	if root := os.Getenv("FAST_SKILLS_TEST_LOCK_ROOT"); root != "" {
		store := Store{Root: root}
		release, err := store.lock()
		must(t, err)
		defer release()
		fmt.Println("lock-ready")
		time.Sleep(time.Hour)
		return
	}
	m, _ := fixture(t)
	_, err := m.SetSettings(Settings{IntervalMinutes: 5, KeepRunning: true})
	must(t, err)
	child := exec.Command(os.Args[0], "-test.run=^TestOSLockReleasedAfterCrash$")
	child.Env = append(os.Environ(), "FAST_SKILLS_TEST_LOCK_ROOT="+m.store.Root)
	stdout, err := child.StdoutPipe()
	must(t, err)
	must(t, child.Start())
	defer func() {
		if child.ProcessState == nil {
			child.Process.Kill()
			child.Wait()
		}
	}()
	ready := make(chan bool, 1)
	go func() { scanner := bufio.NewScanner(stdout); ready <- scanner.Scan() && scanner.Text() == "lock-ready" }()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("child could not acquire lock")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("child did not acquire lock")
	}
	_, err = m.SetSettings(Settings{IntervalMinutes: 6})
	code(t, err, "BUSY")
	must(t, child.Process.Kill())
	child.Wait()
	_, err = m.SetSettings(Settings{IntervalMinutes: 7})
	must(t, err)
	if snapshot(t, m).Settings.IntervalMinutes != 7 {
		t.Fatal("OS lock did not recover after process exit")
	}
}

func TestLockNeverFollowsExternalLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Symlink fixture requires Windows Developer Mode.")
	}
	m, root := fixture(t)
	must(t, os.MkdirAll(m.store.Root, 0o700))
	outside := filepath.Join(root, "outside")
	write(t, outside, "preserve")
	must(t, os.Symlink(outside, filepath.Join(m.store.Root, ".lock")))
	if _, err := m.SetSettings(Settings{IntervalMinutes: 5}); err == nil {
		t.Fatal("symlink lock accepted")
	}
	if read(t, outside) != "preserve" {
		t.Fatal("lock followed symlink")
	}
}

func fixture(t *testing.T) (*Manager, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	home := filepath.Join(root, "home")
	must(t, os.MkdirAll(home, 0o700))
	m, err := New(Options{Root: filepath.Join(root, "state"), Home: home})
	must(t, err)
	return m, root
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func code(t *testing.T, err error, expected string) {
	t.Helper()
	if err == nil || ErrorCode(err) != expected {
		t.Fatalf("expected %s, got %v (%s)", expected, err, ErrorCode(err))
	}
}
func write(t *testing.T, file, content string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(file), 0o700))
	must(t, os.WriteFile(file, []byte(content), 0o600))
}
func skillFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	file := filepath.Join(dir, name, "SKILL.md")
	write(t, file, "---\nname: "+name+"\ndescription: A skill\n---\n"+body)
	return filepath.Dir(file)
}
func read(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(file)
	must(t, err)
	return string(data)
}
func snapshot(t *testing.T, m *Manager) State {
	t.Helper()
	state, err := m.Snapshot()
	must(t, err)
	return state
}
func local(t *testing.T, m *Manager, dir string, inPlace bool) Source {
	t.Helper()
	source, err := m.AddSource(context.Background(), SourceInput{Type: "local", Path: dir, InPlace: inPlace})
	must(t, err)
	return source
}
func onlySkill(t *testing.T, m *Manager) Skill {
	t.Helper()
	state := snapshot(t, m)
	if len(state.Skills) != 1 {
		t.Fatalf("wanted one skill: %+v", state)
	}
	return state.Skills[0]
}
func absent(t *testing.T, file string) {
	t.Helper()
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Fatalf("expected absent %s, got %v", file, err)
	}
}

func TestMetadata(t *testing.T) {
	for _, test := range []struct {
		name, input, wantName, description string
		valid                              bool
	}{
		{"quoted", "---\nname: 'test-skill' # comment\ndescription: 'a # literal'\n---", "test-skill", "a # literal", true},
		{"block", "\ufeff---\r\nname: test-skill\r\ndescription: |\r\n  line 1\r\n  line 2\r\n---", "test-skill", "line 1\nline 2", true},
		{"fallback", "# just markdown", "fallback", "", true},
		{"traversal", "---\nname: ../bad\n---", "", "", false},
		{"duplicate", "---\nname: a\nname: b\n---", "", "", false},
		{"alias", "---\nname: &a test\ndescription: *a\n---", "", "", false},
		{"number", "---\nname: 55\n---", "", "", false},
		{"unclosed", "---\nname: a", "", "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			name, description, err := metadata(test.input, "fallback")
			if test.valid {
				must(t, err)
				if name != test.wantName || description != test.description {
					t.Fatalf("%q %q", name, description)
				}
			} else if err == nil {
				t.Fatal("invalid metadata accepted")
			}
		})
	}
}

func TestScanner(t *testing.T) {
	_, root := fixture(t)
	skillFile(t, filepath.Join(root, "catalog/.curated"), "curated", "curated")
	skillFile(t, filepath.Join(root, "catalog/nested"), "nested", "nested")
	for _, ignored := range []string{".system", "node_modules", ".fast-skills-backups"} {
		skillFile(t, filepath.Join(root, "catalog", ignored), "ignored", "")
	}
	write(t, filepath.Join(root, "catalog/bad/SKILL.md"), "---\nname: ../bad\n---")
	must(t, os.Symlink(filepath.Join(root, "catalog"), filepath.Join(root, "catalog/loop")))
	must(t, os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "catalog/broken")))
	result, err := ScanSkills(filepath.Join(root, "catalog"), true, 12)
	must(t, err)
	if len(result.Skills) != 2 || len(result.Warnings) != 2 {
		t.Fatalf("unexpected catalog: %+v", result)
	}
	deep, err := ScanSkills(filepath.Join(root, "catalog"), true, 0)
	must(t, err)
	if len(deep.Skills) != 0 || len(deep.Warnings) == 0 {
		t.Fatal("depth not enforced")
	}
}

func TestSingleSkillSelectionAndDiscovery(t *testing.T) {
	m, root := fixture(t)
	collection := filepath.Join(root, "collection")
	skillFile(t, collection, "first", "first")
	skillFile(t, collection, "second", "second")
	result, err := m.InspectSource(context.Background(), SourceInput{Type: "local", Path: collection})
	must(t, err)
	if len(result.Skills) != 2 {
		t.Fatal(result)
	}
	absent(t, m.store.Root)
	_, err = m.AddSource(context.Background(), SourceInput{Type: "local", Path: collection})
	code(t, err, "SKILL_SELECTION_REQUIRED")
	if len(snapshot(t, m).Sources) != 0 {
		t.Fatal("selection failure registered source")
	}
	for _, name := range []string{"first", "second"} {
		selected := name
		_, err = m.AddSource(context.Background(), SourceInput{Type: "local", Path: collection, SkillPath: &selected})
		must(t, err)
	}
	state := snapshot(t, m)
	if len(state.Skills) != 2 || len(state.Sources) != 2 || len(state.Installs) != 0 {
		t.Fatal(state)
	}
	_, err = m.AddSource(context.Background(), SourceInput{Type: "local", Path: filepath.Join(collection, "first")})
	code(t, err, "SOURCE_EXISTS")
	// Managed skills live in ~/.fast-skills/skills and must not leak into Codex before install
	discovered, err := m.Discover()
	must(t, err)
	codexIdx := slices.IndexFunc(discovered, func(d Discovery) bool { return d.AgentID == "codex" })
	if codexIdx < 0 || discovered[codexIdx].Count != 0 {
		t.Fatal(discovered)
	}
	// Installing both skills to Codex creates symlinks there and Discover finds them
	_, err = m.Install([]string{state.Skills[0].ID, state.Skills[1].ID}, []string{"codex"}, false)
	must(t, err)
	discovered, err = m.Discover()
	must(t, err)
	if discovered[codexIdx].Count != 2 {
		t.Fatal(discovered)
	}
	if len(snapshot(t, m).Sources) != 2 {
		t.Fatal("discovery changed ownership")
	}
}

func TestLocalStorageAndInstallLifecycle(t *testing.T) {
	for _, inPlace := range []bool{false, true} {
		t.Run(map[bool]string{false: "shared", true: "in-place"}[inPlace], func(t *testing.T) {
			m, root := fixture(t)
			directory := skillFile(t, root, "alpha", "v1")
			write(t, filepath.Join(directory, "scripts/run.sh"), "#!/bin/sh\nexit 0\n")
			must(t, os.Chmod(filepath.Join(directory, "scripts/run.sh"), 0o755))
			source := local(t, m, directory, inPlace)
			skill := onlySkill(t, m)
			if !inPlace && skill.Path != filepath.Join(m.store.Root, "skills/alpha") {
				t.Fatal(skill)
			}
			if mode, err := os.Stat(filepath.Join(skill.Path, "scripts/run.sh")); err != nil || mode.Mode().Perm() != 0o755 {
				t.Fatalf("script permissions: %v %v", mode, err)
			}
			plans, err := m.Install([]string{skill.ID}, []string{"claude", "qoder", "codex"}, false)
			must(t, err)
			if len(plans) != 3 {
				t.Fatal(plans)
			}
			state := snapshot(t, m)
			if len(state.Installs) != 3 {
				t.Fatal(state)
			}
			before := state.Installs[0]
			_, err = m.Install([]string{skill.ID}, []string{"claude"}, false)
			must(t, err)
			state = snapshot(t, m)
			if len(state.Installs) != 3 {
				t.Fatal("idempotency failed")
			}
			current, err := findByID(state.Installs, before.ID, func(i Install) string { return i.ID }, "install")
			must(t, err)
			if current.InstalledAt != before.InstalledAt {
				t.Fatal("install identity changed")
			}
			write(t, filepath.Join(skill.Path, "SKILL.md"), "live edit")
			if read(t, filepath.Join(m.store.Home, ".claude/skills/alpha/SKILL.md")) != "live edit" {
				t.Fatal("links not live")
			}
			if !inPlace && !strings.Contains(read(t, filepath.Join(directory, "SKILL.md")), "v1") {
				t.Fatal("original source modified")
			}
			_, err = m.SaveAgent(Agent{ID: "claude", Name: "Claude", Path: filepath.Join(root, "elsewhere")})
			code(t, err, "AGENT_IN_USE")
			code(t, m.RemoveSource(source.ID), "SOURCE_IN_USE")
			code(t, m.RemoveAgent("claude"), "AGENT_IN_USE")
			ids := []string{}
			for _, install := range state.Installs {
				ids = append(ids, install.ID)
			}
			must(t, m.Uninstall(ids))
			must(t, m.RemoveSource(source.ID))
			if read(t, filepath.Join(skill.Path, "SKILL.md")) != "live edit" {
				t.Fatal("source removed")
			}
			absent(t, filepath.Join(m.store.Home, ".claude/skills/alpha"))
		})
	}
}

func TestExistingSharedSkillDoesNotAdoptPeers(t *testing.T) {
	m, _ := fixture(t)
	shared := filepath.Join(m.store.Root, "skills")
	dir := skillFile(t, shared, "mine", "mine")
	skillFile(t, shared, "peer", "peer")
	source := local(t, m, dir, false)
	if source.Storage != "existing" || len(snapshot(t, m).Skills) != 1 {
		t.Fatal(source)
	}
	plan, err := m.Install([]string{onlySkill(t, m).ID}, []string{"codex"}, false)
	must(t, err)
	if plan[0].Action != "create" {
		t.Fatal(plan)
	}
	must(t, m.Uninstall([]string{snapshot(t, m).Installs[0].ID}))
	if read(t, filepath.Join(dir, "SKILL.md")) == "" {
		t.Fatal("managed skill deleted")
	}
	if read(t, filepath.Join(shared, "peer/SKILL.md")) == "" {
		t.Fatal("peer deleted")
	}
}

func TestAgentEditingDoesNotPersistDerivedCounts(t *testing.T) {
	m, root := fixture(t)
	local(t, m, skillFile(t, root, "alpha", "source"), true)
	_, err := m.Install([]string{onlySkill(t, m).ID}, []string{"claude"}, false)
	must(t, err)
	agent := snapshot(t, m).Agents[0]
	agent.Name = "Renamed"
	agent.InstallCount = 50
	_, err = m.SaveAgent(agent)
	must(t, err)
	for _, current := range snapshot(t, m).Agents {
		if current.ID == agent.ID && current.InstallCount != 1 {
			t.Fatalf("derived count persisted: %+v", current)
		}
	}
}

func TestConflictBackupAndRestore(t *testing.T) {
	m, root := fixture(t)
	local(t, m, skillFile(t, root, "alpha", "source"), false)
	skill := onlySkill(t, m)
	original := skillFile(t, filepath.Join(m.store.Home, ".qoder/skills"), "alpha", "original")
	_, err := m.Install([]string{skill.ID}, []string{"claude", "qoder"}, false)
	code(t, err, "INSTALL_CONFLICT")
	absent(t, filepath.Join(m.store.Home, ".claude/skills/alpha"))
	_, err = m.Install([]string{skill.ID}, []string{"claude", "qoder"}, true)
	must(t, err)
	state := snapshot(t, m)
	if len(state.Backups) != 1 {
		t.Fatal(state)
	}
	backup := state.Backups[0]
	if !strings.Contains(read(t, filepath.Join(backup.Path, "SKILL.md")), "original") {
		t.Fatal("lost original")
	}
	must(t, m.RestoreBackup(backup.ID))
	if !strings.Contains(read(t, filepath.Join(original, "SKILL.md")), "original") {
		t.Fatal("restore failed")
	}
	if len(snapshot(t, m).Installs) != 1 || len(snapshot(t, m).Backups) != 0 {
		t.Fatal("restore records wrong")
	}
}

func TestFailureRollsBackBatch(t *testing.T) {
	m, root := fixture(t)
	local(t, m, skillFile(t, root, "alpha", "source"), false)
	write(t, filepath.Join(m.store.Home, ".qoder"), "file blocks directory")
	_, err := m.Install([]string{onlySkill(t, m).ID}, []string{"claude", "qoder"}, false)
	if err == nil {
		t.Fatal("expected failure")
	}
	absent(t, filepath.Join(m.store.Home, ".claude/skills/alpha"))
	if len(snapshot(t, m).Installs) != 0 {
		t.Fatal("partial batch persisted")
	}
}

func TestAtomicCommitFailureRollsBackFiles(t *testing.T) {
	m, root := fixture(t)
	original := filepath.Join(root, "original")
	backup := filepath.Join(root, "backup")
	link := filepath.Join(root, "new-link")
	write(t, original, "keep")
	err := m.store.update(func(config *Config, tx *transaction) error {
		must(t, os.Rename(original, backup))
		tx.undo(func() error { return os.Rename(backup, original) })
		must(t, os.Symlink(backup, link))
		tx.undo(func() error { return os.Remove(link) })
		// A directory at the commit destination makes the atomic rename fail.
		must(t, os.Mkdir(m.store.File, 0o700))
		return nil
	})
	if err == nil {
		t.Fatal("expected commit failure")
	}
	absent(t, link)
	if read(t, original) != "keep" {
		t.Fatal("rollback lost data")
	}
}

func TestChangedInstallNeverDeleted(t *testing.T) {
	for _, replacement := range []string{"directory", "link", "missing", "broken"} {
		t.Run(replacement, func(t *testing.T) {
			m, root := fixture(t)
			source := local(t, m, skillFile(t, root, "alpha", "source"), true)
			_, err := m.Install([]string{onlySkill(t, m).ID}, []string{"claude"}, false)
			must(t, err)
			install := snapshot(t, m).Installs[0]
			if replacement == "broken" {
				must(t, os.Rename(source.Path, source.Path+"-moved"))
			} else {
				must(t, os.Remove(install.Path))
				if replacement == "directory" {
					write(t, filepath.Join(install.Path, "keep"), "keep")
				} else if replacement == "link" {
					must(t, os.Symlink(root, install.Path))
				}
			}
			err = m.Uninstall([]string{install.ID})
			if replacement == "directory" || replacement == "link" {
				code(t, err, "LINK_CHANGED")
				if _, err := os.Lstat(install.Path); err != nil {
					t.Fatal("replacement removed")
				}
			} else {
				must(t, err)
				absent(t, install.Path)
			}
		})
	}
}

func TestSharedConflictAndUnsafeLocalResources(t *testing.T) {
	for _, scenario := range []string{"conflict", "external-link", "loop"} {
		t.Run(scenario, func(t *testing.T) {
			m, root := fixture(t)
			dir := skillFile(t, root, "alpha", "source")
			switch scenario {
			case "conflict":
				skillFile(t, filepath.Join(m.store.Root, "skills"), "alpha", "existing")
			case "external-link":
				write(t, filepath.Join(root, "outside"), "secret")
				must(t, os.Symlink(filepath.Join(root, "outside"), filepath.Join(dir, "escape")))
			case "loop":
				must(t, os.Symlink(dir, filepath.Join(dir, "loop")))
			}
			_, err := m.AddSource(context.Background(), SourceInput{Type: "local", Path: dir})
			if scenario == "conflict" {
				code(t, err, "SHARED_SKILL_CONFLICT")
				if !strings.Contains(read(t, filepath.Join(m.store.Root, "skills/alpha/SKILL.md")), "existing") {
					t.Fatal("overwritten")
				}
			} else {
				code(t, err, "UNSAFE_SKILL")
				absent(t, filepath.Join(m.store.Root, "skills/alpha"))
			}
			if len(snapshot(t, m).Sources) != 0 {
				t.Fatal("failed add persisted")
			}
		})
	}
}

func TestAliasesAndInputBoundaries(t *testing.T) {
	m, root := fixture(t)
	local(t, m, skillFile(t, root, "alpha", "source"), true)
	skill := onlySkill(t, m)
	_, err := m.SaveAgent(Agent{Name: "overlap", Path: root})
	code(t, err, "PATH_OVERLAP")
	for _, value := range []string{"../escape", "/absolute", "a\\b", ""} {
		_, err := selectSkill([]Skill{{Name: "alpha", RelativePath: "."}}, &value)
		code(t, err, "UNSAFE_SKILL")
	}
	_, err = m.Install([]string{skill.ID}, nil, false)
	code(t, err, "INVALID_INPUT")
	_, err = m.Install([]string{"missing"}, []string{"claude"}, false)
	code(t, err, "NOT_FOUND")
	_, err = m.SetSettings(Settings{IntervalMinutes: 0})
	code(t, err, "INVALID_INPUT")
	_, err = m.Install([]string{skill.ID}, []string{"claude"}, false)
	must(t, err)
	alias := filepath.Join(root, "alias")
	must(t, os.Symlink(filepath.Join(m.store.Home, ".claude/skills"), alias))
	_, err = m.SaveAgent(Agent{Name: "alias", Path: alias})
	code(t, err, "AGENT_EXISTS")
	// Existing configs can contain aliases: ownership checks still prevent them.
	must(t, m.store.update(func(c *Config, _ *transaction) error {
		c.Agents = append(c.Agents, Agent{ID: "alias", Name: "Alias", Path: alias})
		return nil
	}))
	_, err = m.Install([]string{skill.ID}, []string{"alias"}, false)
	code(t, err, "PATH_ALIAS_CONFLICT")
}

func TestConfigV1LockAndCorruption(t *testing.T) {
	m, root := fixture(t)
	dir := skillFile(t, root, "alpha", "v1")
	cfg := DefaultConfig(m.store.Home)
	cfg.Sources = append(cfg.Sources, Source{ID: "old", Name: "Legacy", Type: "local", Path: dir, Status: "local"})
	encoded, err := json.Marshal(cfg)
	must(t, err)
	encoded = []byte(strings.ReplaceAll(string(encoded), `,"keepRunning":true`, ""))
	write(t, m.store.File, string(encoded))
	state := snapshot(t, m)
	if !state.Settings.KeepRunning || len(state.Skills) != 1 || state.Skills[0].ID != "old:." {
		t.Fatal(state)
	}
	unlock, err := m.store.lock()
	must(t, err)
	_, err = m.SetSettings(Settings{IntervalMinutes: 5})
	code(t, err, "BUSY")
	must(t, unlock())
	write(t, m.store.File, "{broken")
	_, err = m.Snapshot()
	code(t, err, "INVALID_CONFIG")
	_, err = m.SetSettings(Settings{IntervalMinutes: 5})
	code(t, err, "INVALID_CONFIG")
	if read(t, m.store.File) != "{broken" {
		t.Fatal("corrupt config overwritten")
	}
}

func TestRemoteValidation(t *testing.T) {
	for _, remote := range []string{"owner/repo", "https://github.com/a/b.git", "git@github.com:a/b.git", "ssh://git@github.com/a/b.git", filepath.Join(t.TempDir(), "repo")} {
		if _, err := NormalizeRemote(remote); err != nil {
			t.Fatal(remote, err)
		}
	}
	for _, remote := range []string{"--upload-pack=evil", "https://token@github.com/a/b", "https://github.com/a/b?token=secret", "https://github.com/a/b/tree/main/skill", "file:///tmp/repo", "a\nurl"} {
		if _, err := NormalizeRemote(remote); err == nil {
			t.Fatal("accepted", remote)
		}
	}
}

func TestConcurrentManagersDoNotLoseWrites(t *testing.T) {
	m, root := fixture(t)
	other, err := New(Options{Root: m.store.Root, Home: m.store.Home})
	must(t, err)
	const count = 8
	done := make(chan error, count)
	for i := 0; i < count; i++ {
		go func() {
			manager := m
			if i%2 == 1 {
				manager = other
			}
			var err error
			for attempt := 0; attempt < 200; attempt++ {
				_, err = manager.SaveAgent(Agent{Name: "Concurrent", Path: filepath.Join(root, "agent-"+string(rune('a'+i)))})
				if err == nil || ErrorCode(err) != "BUSY" {
					break
				}
				time.Sleep(time.Millisecond)
			}
			done <- err
		}()
	}
	for i := 0; i < count; i++ {
		must(t, <-done)
	}
	if len(snapshot(t, m).Agents) != len(DefaultAgents(m.store.Home))+count {
		t.Fatal("lost a concurrent write")
	}
}

func TestGitCommandCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("The cancellation fixture uses a POSIX shell.")
	}
	_, root := fixture(t)
	binary := filepath.Join(root, "git")
	write(t, binary, "#!/bin/sh\nexec /bin/sleep 30\n")
	must(t, os.Chmod(binary, 0o755))
	t.Setenv("PATH", root)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := git(ctx, "", "fetch")
	code(t, err, "GIT_ERROR")
	if time.Since(started) > 2*time.Second {
		t.Fatal("Git cancellation did not stop the process")
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	flags := []string{"-C", dir}
	flags = append(flags, args...)
	cmd := exec.Command("git", flags...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_COUNT=0", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@localhost", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@localhost")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}
func repository(t *testing.T, root string) string {
	t.Helper()
	repo := filepath.Join(root, "remote")
	must(t, os.MkdirAll(repo, 0o700))
	runGit(t, repo, "init", "-b", "main")
	skillFile(t, repo, "alpha", "v1")
	skillFile(t, repo, "beta", "v1")
	commit(t, repo)
	return repo
}
func commit(t *testing.T, repo string) string {
	t.Helper()
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-m", "change")
	return runGit(t, repo, "rev-parse", "HEAD")
}
func gitSource(t *testing.T, m *Manager, repo, name string, auto bool) Source {
	t.Helper()
	s, err := m.AddSource(context.Background(), SourceInput{Type: "git", URL: repo, Branch: "main", SkillPath: &name, AutoUpdate: auto})
	must(t, err)
	return s
}
func syncOne(t *testing.T, m *Manager, id string, apply, automatic bool) SyncResult {
	t.Helper()
	results, err := m.Sync(context.Background(), SyncOptions{SourceIDs: []string{id}, Apply: apply, Automatic: automatic})
	must(t, err)
	if len(results) != 1 {
		t.Fatal(results)
	}
	return results[0]
}

func TestGitIndependentPoliciesAndLiveLinks(t *testing.T) {
	m, root := fixture(t)
	repo := repository(t, root)
	a := gitSource(t, m, repo, "alpha", true)
	b := gitSource(t, m, repo, "beta", false)
	state := snapshot(t, m)
	if len(state.Sources) != 2 || len(state.Skills) != 2 {
		t.Fatal(state)
	}
	for _, skill := range state.Skills {
		_, err := m.Install([]string{skill.ID}, []string{"claude", "qoder", "codex"}, false)
		must(t, err)
	}
	skillFile(t, repo, "alpha", "v2")
	skillFile(t, repo, "beta", "v2")
	revision := commit(t, repo)
	if got := syncOne(t, m, a.ID, false, false); got.Status != "update-available" {
		t.Fatal(got)
	}
	results, err := m.Sync(context.Background(), SyncOptions{Apply: true, Automatic: true})
	must(t, err)
	if results[0].Status != "updated" || results[1].Status != "update-available" {
		t.Fatal(results)
	}
	for _, agent := range []string{".claude", ".qoder", ".agents"} {
		if !strings.Contains(read(t, filepath.Join(m.store.Home, agent, "skills/alpha/SKILL.md")), "v2") {
			t.Fatal("alpha not updated")
		}
		if !strings.Contains(read(t, filepath.Join(m.store.Home, agent, "skills/beta/SKILL.md")), "v1") {
			t.Fatal("beta auto updated without opt in")
		}
	}
	pin := true
	_, err = m.SetSource(b.ID, nil, &pin)
	must(t, err)
	if got := syncOne(t, m, b.ID, true, false); got.Status != "pinned" {
		t.Fatal(got)
	}
	pin = false
	_, err = m.SetSource(b.ID, nil, &pin)
	must(t, err)
	if got := syncOne(t, m, b.ID, true, false); got.Status != "updated" {
		t.Fatal(got)
	}
	for _, source := range snapshot(t, m).Sources {
		if source.Revision != revision {
			t.Fatal(source)
		}
	}
}

func TestGitProtection(t *testing.T) {
	for _, scenario := range []string{"deleted-uninstalled", "dirty", "external-resource", "parent-symlink", "nested-external-link", "renamed", "shared-link-changed", "diverged", "offline"} {
		t.Run(scenario, func(t *testing.T) {
			m, root := fixture(t)
			repo := repository(t, root)
			source := gitSource(t, m, repo, "alpha", true)
			previous := source.Revision
			marker := filepath.Join(source.SharedPath, "SKILL.md")
			if scenario != "deleted-uninstalled" {
				_, err := m.Install([]string{snapshot(t, m).Skills[0].ID}, []string{"claude"}, false)
				must(t, err)
			}
			expected := ""
			switch scenario {
			case "deleted-uninstalled":
				must(t, os.RemoveAll(filepath.Join(repo, "alpha")))
				expected = "INSTALLED_SKILL_REMOVED"
			case "dirty":
				write(t, marker, "local edits")
				skillFile(t, repo, "alpha", "v2")
				expected = "DIRTY_SOURCE"
			case "external-resource":
				write(t, filepath.Join(root, "outside"), "outside")
				must(t, os.Symlink(filepath.Join(root, "outside"), filepath.Join(repo, "alpha/escape")))
				expected = "UNSAFE_SKILL"
			case "parent-symlink":
				must(t, os.RemoveAll(filepath.Join(repo, "alpha")))
				outside := skillFile(t, root, "outside", "outside")
				must(t, os.Symlink(outside, filepath.Join(repo, "alpha")))
				expected = "UNSAFE_SKILL"
			case "nested-external-link":
				write(t, filepath.Join(root, "outside"), "outside")
				must(t, os.MkdirAll(filepath.Join(repo, "resources"), 0o700))
				must(t, os.Symlink(filepath.Join(root, "outside"), filepath.Join(repo, "resources/escape")))
				must(t, os.Symlink("../resources", filepath.Join(repo, "alpha/resources")))
				expected = "UNSAFE_SKILL"
			case "renamed":
				write(t, filepath.Join(repo, "alpha/SKILL.md"), "---\nname: changed\n---\nv2")
				expected = "SKILL_CHANGED"
			case "shared-link-changed":
				must(t, os.Remove(source.SharedPath))
				write(t, filepath.Join(source.SharedPath, "SKILL.md"), "replacement")
				skillFile(t, repo, "alpha", "v2")
				expected = "SHARED_LINK_CHANGED"
			case "diverged":
				runGit(t, repo, "checkout", "--orphan", "rewritten")
				runGit(t, repo, "rm", "-rf", ".")
				skillFile(t, repo, "alpha", "rewrite")
				commit(t, repo)
				runGit(t, repo, "branch", "-f", "main", "HEAD")
			case "offline":
				must(t, os.Rename(repo, repo+"-gone"))
				expected = "GIT_ERROR"
			}
			if scenario != "diverged" && scenario != "offline" {
				commit(t, repo)
			}
			result := syncOne(t, m, source.ID, true, false)
			if scenario == "diverged" {
				if result.Status != "diverged" {
					t.Fatal(result)
				}
			} else if result.Code != expected || result.Status != "error" {
				t.Fatalf("wanted %s, got %+v", expected, result)
			}
			state := snapshot(t, m)
			if state.Sources[0].Revision != previous {
				t.Fatal("unsafe version applied")
			}
			content := read(t, marker)
			if scenario == "dirty" {
				if content != "local edits" {
					t.Fatal(content)
				}
			} else if scenario == "shared-link-changed" {
				if content != "replacement" {
					t.Fatal(content)
				}
			} else if !strings.Contains(content, "v1") {
				t.Fatal("lost usable version", content)
			}
		})
	}
}

func TestWatcherStopsAndHonorsPolicy(t *testing.T) {
	m, root := fixture(t)
	repo := repository(t, root)
	source := gitSource(t, m, repo, "alpha", false)
	skillFile(t, repo, "alpha", "v2")
	commit(t, repo)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	observed := make(chan []SyncResult, 1)
	go func() {
		defer close(done)
		m.watch(ctx, 10*time.Millisecond, func(results []SyncResult, err error) {
			if err != nil {
				t.Error(err)
			}
			select {
			case observed <- results:
			default:
			}
		})
	}()
	select {
	case results := <-observed:
		if len(results) != 1 || results[0].Status != "update-available" {
			t.Error(results)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("watcher never checked")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("watcher did not stop")
	}
	if snapshot(t, m).Sources[0].Revision != source.Revision {
		t.Fatal("watcher ignored opt in")
	}
}
