package core

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type Options struct{ Root, Home string }
type Manager struct{ store Store }

func New(options Options) (*Manager, error) {
	var err error
	if options.Home == "" {
		options.Home, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}
	if options.Home, err = filepath.Abs(options.Home); err != nil {
		return nil, err
	}
	if options.Root == "" {
		options.Root = filepath.Join(options.Home, ".fast-skills")
	}
	if options.Root, err = expandPath(options.Root, options.Home); err != nil {
		return nil, err
	}
	m := &Manager{store: Store{Root: options.Root, Home: options.Home, File: filepath.Join(options.Root, "config.json")}}
	m.migrateLegacySharedRoot()
	return m, nil
}

// migrateLegacySharedRoot seamlessly migrates installations whose managed skills were
// previously stored in ~/.agents/skills into the dedicated ~/.fast-skills/skills folder,
// converting all associated Code Agent directories (including Codex) to clean symlinks.
func (m *Manager) migrateLegacySharedRoot() {
	if _, err := os.Stat(m.store.File); err != nil {
		return
	}
	legacyRoot, err := canonicalPath(filepath.Join(m.store.Home, ".agents", "skills"))
	if err != nil {
		return
	}
	managedRoot, err := canonicalPath(m.managedSkillsRoot())
	if err != nil || managedRoot == legacyRoot {
		return
	}
	cfg, err := m.store.Read()
	if err != nil {
		return
	}
	needsMigration := false
	for _, src := range cfg.Sources {
		if src.SharedPath != "" && inside(legacyRoot, src.SharedPath) {
			needsMigration = true
			break
		}
	}
	if !needsMigration {
		return
	}

	_ = m.store.update(func(config *Config, _ *transaction) error {
		if err := os.MkdirAll(managedRoot, 0o755); err != nil {
			return err
		}
		movedBySource := map[string]string{} // sourceID -> new managed path
		legacyBySource := map[string]string{}
		for i := range config.Sources {
			src := &config.Sources[i]
			if src.SharedPath == "" || !inside(legacyRoot, src.SharedPath) {
				continue
			}
			oldPath := src.SharedPath
			name := src.SkillName
			if name == "" {
				name = filepath.Base(oldPath)
			}
			newPath := filepath.Join(managedRoot, name)
			info, lErr := lstat(oldPath)
			if lErr != nil || info == nil {
				continue
			}
			if _, statErr := os.Stat(newPath); os.IsNotExist(statErr) {
				if info.Mode()&os.ModeSymlink != 0 && src.Storage == "git-link" && src.SharedTarget != "" {
					if err := dirLink(src.SharedTarget, newPath); err != nil {
						return err
					}
				} else {
					realOld, rErr := filepath.EvalSymlinks(oldPath)
					if rErr != nil {
						continue
					}
					if err := replaceDirAtomic(realOld, newPath); err != nil {
						return err
					}
				}
			}
			src.SharedPath = newPath
			if src.Type == "local" && (src.Path == oldPath || inside(legacyRoot, src.Path)) {
				src.Path = newPath
				src.OriginPath = newPath
				src.Storage = "existing"
			}
			movedBySource[src.ID] = newPath
			legacyBySource[src.ID] = oldPath
		}

		// Track which legacy paths are actually installed on an agent (e.g. Codex)
		installedLegacy := map[string]bool{}
		for i := range config.Installs {
			ins := &config.Installs[i]
			newTarget, ok := movedBySource[ins.SourceID]
			if !ok {
				continue
			}
			oldTarget := legacyBySource[ins.SourceID]
			if ins.Path == oldTarget {
				installedLegacy[oldTarget] = true
				// Convert former native ~/.agents/skills/<name> directory into a clean symlink -> ~/.fast-skills/skills/<name>
				_ = os.RemoveAll(ins.Path)
				if err := dirLink(newTarget, ins.Path); err == nil {
					ins.Kind = "symlink"
					ins.Target = newTarget
				}
			} else if ins.Kind == "symlink" && ins.Target == oldTarget {
				if err := atomicLink(newTarget, ins.Path); err == nil {
					ins.Target = newTarget
				}
			}
		}

		// Remove leftover copies in ~/.agents/skills/<name> that were never installed to Codex
		for srcID, oldPath := range legacyBySource {
			if installedLegacy[oldPath] {
				continue
			}
			newPath := movedBySource[srcID]
			if _, err := os.Stat(filepath.Join(newPath, "SKILL.md")); err == nil {
				if info, lErr := lstat(oldPath); lErr == nil && info != nil {
					_ = os.RemoveAll(oldPath)
				}
			}
		}

		for i := range config.Agents {
			if config.Agents[i].ID == "codex" && config.Agents[i].Name == "Codex / 共享目录" {
				config.Agents[i].Name = "Codex (.agents)"
			}
		}
		record(config, "migrate.managed_root", "已将受管技能统一迁移至 ~/.fast-skills/skills，所有关联 Agent 已切换为软链接。", nil)
		return nil
	})
}

func FromEnvironment(root string) (*Manager, error) {
	if root == "" {
		root = os.Getenv("FAST_SKILLS_HOME")
	}
	return New(Options{Root: root, Home: os.Getenv("FAST_SKILLS_USER_HOME")})
}

func (m *Manager) sourceRoot(source Source) string {
	if source.Type == "local" {
		return source.Path
	}
	return filepath.Join(m.store.Root, "sources", source.ID, "current")
}
func (m *Manager) repoRoot(source Source) string {
	return filepath.Join(m.store.Root, "sources", source.ID, "repo")
}

func checkSharedLink(source Source) error {
	if source.Storage != "git-link" {
		return nil
	}
	target, err := linkTarget(source.SharedPath)
	if err != nil || target != source.SharedTarget {
		return problem("SHARED_LINK_CHANGED", "共享技能路径已被外部修改，请检查："+source.SharedPath)
	}
	return nil
}

func (m *Manager) sourceSkills(source Source) (ScanResult, error) {
	root := m.sourceRoot(source)
	if source.SkillPath == nil {
		return ScanSkills(root, source.Type == "local", 12)
	}
	if err := checkSharedLink(source); err != nil {
		return ScanResult{}, err
	}
	origin := filepath.Join(root, filepath.FromSlash(*source.SkillPath))
	if !inside(root, origin) {
		return ScanResult{}, problem("UNSAFE_SKILL", "技能路径超出来源目录。")
	}
	directory := origin
	if source.SharedPath != "" {
		directory = source.SharedPath
	}
	result, err := ScanSkills(directory, source.Type == "local", 0)
	for i := range result.Skills {
		result.Skills[i].RelativePath = *source.SkillPath
	}
	return result, err
}

func (m *Manager) catalog(config Config) ([]Source, []Skill) {
	sources, skills := []Source{}, []Skill{}
	for _, source := range config.Sources {
		result, err := m.sourceSkills(source)
		source.Available = err == nil
		source.Warnings = result.Warnings
		if err != nil {
			source.SkillCount = 0
			source.Error = "无法读取技能：" + err.Error()
		} else {
			source.SkillCount = len(result.Skills)
			for _, skill := range result.Skills {
				skill.ID = source.ID + ":" + skill.RelativePath
				skill.SourceID, skill.SourceName, skill.SourceType = source.ID, source.Name, source.Type
				skills = append(skills, skill)
			}
		}
		sources = append(sources, source)
	}
	return sources, skills
}

func installationStatus(install Install) (string, error) {
	info, err := lstat(install.Path)
	if err != nil {
		return "", err
	}
	if info == nil {
		return "missing", nil
	}
	if install.Kind == "native" {
		real, a := filepath.EvalSymlinks(install.Path)
		target, b := filepath.EvalSymlinks(install.Target)
		if a == nil && b == nil && (info.IsDir() || info.Mode()&os.ModeSymlink != 0) && real == target {
			return "native", nil
		}
		return "conflict", nil
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return "conflict", nil
	}
	target, err := linkTarget(install.Path)
	if err != nil {
		return "", err
	}
	if target != install.Target {
		return "conflict", nil
	}
	marker, err := os.Stat(filepath.Join(install.Path, "SKILL.md"))
	if os.IsNotExist(err) {
		return "broken", nil
	}
	if err != nil {
		return "", err
	}
	if marker.Mode().IsRegular() {
		return "linked", nil
	}
	return "broken", nil
}

func (m *Manager) managedSkillsRoot() string {
	return filepath.Join(m.store.Root, "skills")
}

func (m *Manager) Snapshot() (State, error) {
	config, err := m.store.Read()
	if err != nil {
		return State{}, err
	}
	sources, skills := m.catalog(config)
	config.Sources = sources
	for i := range config.Installs {
		config.Installs[i].Status, err = installationStatus(config.Installs[i])
		if err != nil {
			return State{}, err
		}
	}
	for i := range config.Agents {
		config.Agents[i].InstallCount = 0
		info, statErr := os.Stat(config.Agents[i].Path)
		config.Agents[i].Exists = statErr == nil && info.IsDir()
		for _, install := range config.Installs {
			if install.AgentID == config.Agents[i].ID {
				config.Agents[i].InstallCount++
			}
		}
		config.Agents[i].Detected = m.detectAgentInstalled(config.Agents[i])
	}
	unmanaged := m.scanUnmanagedManagedRootSkills(skills)
	return State{Config: config, Skills: skills, UnmanagedSkills: unmanaged, Root: m.store.Root, SharedRoot: m.managedSkillsRoot()}, nil
}

// scanUnmanagedManagedRootSkills scans ~/.fast-skills/skills for valid skill directories
// dropped directly by Code Agents or users that are not yet registered in config.Sources.
func (m *Manager) scanUnmanagedManagedRootSkills(registered []Skill) []Skill {
	root := m.managedSkillsRoot()
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return nil
	}
	res, err := ScanSkills(root, true, 3)
	if err != nil || len(res.Skills) == 0 {
		return nil
	}
	regPaths := map[string]bool{}
	regNames := map[string]bool{}
	for _, sk := range registered {
		regNames[sk.Name] = true
		if real, rErr := filepath.EvalSymlinks(sk.Path); rErr == nil {
			regPaths[real] = true
		}
		if canon, cErr := canonicalPath(sk.Path); cErr == nil {
			regPaths[canon] = true
		}
	}
	unmanaged := []Skill{}
	for _, sk := range res.Skills {
		if regNames[sk.Name] {
			continue
		}
		if real, rErr := filepath.EvalSymlinks(sk.Path); rErr == nil && regPaths[real] {
			continue
		}
		if canon, cErr := canonicalPath(sk.Path); cErr == nil && regPaths[canon] {
			continue
		}
		sk.SourceType = "unmanaged"
		unmanaged = append(unmanaged, sk)
	}
	sort.Slice(unmanaged, func(i, j int) bool { return unmanaged[i].Name < unmanaged[j].Name })
	return unmanaged
}

// QuickHostManagedSkills registers unmanaged skill directories found inside ~/.fast-skills/skills,
// auto-mounts them into all enabled Agents, and pushes them to the personal Vault if configured.
// If paths is empty, all currently unmanaged skills in ~/.fast-skills/skills are hosted.
func (m *Manager) QuickHostManagedSkills(ctx context.Context, paths []string) ([]string, int, VaultSyncSummary, error) {
	snap, err := m.Snapshot()
	if err != nil {
		return nil, 0, VaultSyncSummary{}, err
	}
	targets := paths
	if len(targets) == 0 {
		for _, sk := range snap.UnmanagedSkills {
			targets = append(targets, sk.Path)
		}
	}
	if len(targets) == 0 {
		return nil, 0, VaultSyncSummary{}, nil
	}

	adopted := []string{}
	for _, rawPath := range targets {
		p := strings.TrimSpace(rawPath)
		if p == "" {
			continue
		}
		src, addErr := m.AddSource(ctx, SourceInput{Type: "local", Path: p})
		if addErr != nil {
			if ErrorCode(addErr) == "SOURCE_EXISTS" {
				continue
			}
			return adopted, 0, VaultSyncSummary{}, addErr
		}
		if src.SkillName != "" {
			adopted = append(adopted, src.SkillName)
		}
	}

	mounted, mountErr := m.ReconcileAutoMounts()
	if mountErr != nil {
		m.LogWarn("quick-host", fmt.Sprintf("auto-mount after quick host failed: %v", mountErr))
	}

	var syncSummary VaultSyncSummary
	if snap.Vault != nil && len(adopted) > 0 {
		if sum, syncErr := m.VaultSync(ctx, adopted); syncErr != nil {
			m.LogWarn("quick-host", fmt.Sprintf("vault sync after quick host failed: %v", syncErr))
			return adopted, mounted, sum, syncErr
		} else {
			syncSummary = sum
			mounted += sum.Mounted
		}
	}

	m.LogInfo("quick-host", fmt.Sprintf("快速托管完成：纳管 %d 项 %v，自动挂载 %d 个 Agent 软链接，推送 %d 项",
		len(adopted), adopted, mounted, len(syncSummary.Pushed)))
	return adopted, mounted, syncSummary, nil
}

// detectAgentInstalled strictly verifies whether a Code Agent is actually installed
// on this machine (active installs, real CLI executable, or macOS .app bundle).
// Leftover directories like an orphan ~/.cursor/skills folder without Cursor installed
// are NOT treated as detected.
func (m *Manager) detectAgentInstalled(agent Agent) bool {
	if agent.InstallCount > 0 {
		return true
	}
	probeGlobal := isRealUserHome(m.store.Home)
	if spec, ok := knownSpecByID(agent.ID); ok {
		_, found := specDetectedOnHost(spec, m.store.Home, probeGlobal)
		return found
	}
	switch agent.ID {
	case "claude":
		return hasCLIInHome(m.store.Home, "claude", probeGlobal) || hasMacApp(m.store.Home, "Claude.app", probeGlobal)
	case "codex", "codex-legacy":
		return hasCLIInHome(m.store.Home, "codex", probeGlobal) || hasMacApp(m.store.Home, "Codex.app", probeGlobal)
	case "codex-plus":
		for _, f := range []string{"config.toml", "auth.json"} {
			if _, err := os.Stat(filepath.Join(m.store.Home, ".codex-plus", f)); err == nil {
				return true
			}
		}
		return false
	case "antigravity":
		return hasMacApp(m.store.Home, "Antigravity.app", probeGlobal)
	case "antigravity-cli":
		return hasCLIInHome(m.store.Home, "agy", probeGlobal)
	case "qoder":
		return hasMacApp(m.store.Home, "Qoder.app", probeGlobal) || hasCLIInHome(m.store.Home, "qoder", probeGlobal)
	}
	// User-added custom agents are always shown
	return true
}

func hasCLIInHome(home, bin string, probeGlobal bool) bool {
	if probeGlobal {
		if _, err := exec.LookPath(bin); err == nil {
			return true
		}
	}
	dirs := []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".local", "node", "bin"),
		filepath.Join(home, ".qoder", "entry"),
		filepath.Join(home, ".bun", "bin"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".cargo", "bin"),
		filepath.Join(home, "go", "bin"),
	}
	if matches, err := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin")); err == nil {
		dirs = append(dirs, matches...)
	}
	if probeGlobal {
		dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
	}
	for _, dir := range dirs {
		if info, err := os.Stat(filepath.Join(dir, bin)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func (m *Manager) ReadSkill(id string) (Skill, string, error) {
	state, err := m.Snapshot()
	if err != nil {
		return Skill{}, "", err
	}
	skill, err := findByID(state.Skills, id, func(s Skill) string { return s.ID }, "技能")
	if err != nil {
		return Skill{}, "", err
	}
	file, err := os.Open(filepath.Join(skill.Path, "SKILL.md"))
	if err != nil {
		return Skill{}, "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil {
		return Skill{}, "", err
	}
	if len(data) > 1<<20 {
		return Skill{}, "", problem("INVALID_SKILL", "SKILL.md 超过 1 MB。")
	}
	return skill, string(data), nil
}

func (m *Manager) InspectSource(ctx context.Context, input SourceInput) (ScanResult, error) {
	if input.Type == "local" {
		directory, err := expandPath(input.Path, m.store.Home)
		if err != nil {
			return ScanResult{}, err
		}
		return ScanSkills(directory, true, 12)
	}
	if input.Type != "git" {
		return ScanResult{}, problem("INVALID_INPUT", "来源类型必须为 local 或 git。")
	}
	remote, err := NormalizeRemote(input.URL)
	if err != nil {
		return ScanResult{}, err
	}
	if input.Branch != "" {
		if err = validateBranch(ctx, input.Branch); err != nil {
			return ScanResult{}, err
		}
	}
	tmp, err := os.MkdirTemp("", "fast-skills-inspect-*")
	if err != nil {
		return ScanResult{}, err
	}
	defer os.RemoveAll(tmp)
	repo := filepath.Join(tmp, "repo")
	args := []string{"clone", "--single-branch", "--depth", "1"}
	if input.Branch != "" {
		args = append(args, "--branch", input.Branch)
	}
	args = append(args, "--", remote, repo)
	if _, err = git(ctx, "", args...); err != nil {
		return ScanResult{}, err
	}
	result, err := ScanSkills(repo, false, 12)
	if err != nil {
		return result, err
	}
	result.Branch, err = git(ctx, repo, "symbolic-ref", "--short", "HEAD")
	return result, err
}
