package core

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func (m *Manager) AddSource(ctx context.Context, input SourceInput) (Source, error) {
	if input.Type != "git" && input.Type != "local" {
		return Source{}, problem("INVALID_INPUT", "来源类型必须为 local 或 git。")
	}
	if len([]rune(strings.TrimSpace(input.Name))) > 100 {
		return Source{}, problem("INVALID_INPUT", "来源名称最多 100 字符。")
	}
	source := Source{ID: rand.Text(), Name: strings.TrimSpace(input.Name), Type: input.Type, AutoUpdate: input.Type == "git" && input.AutoUpdate, CreatedAt: timestamp()}
	err := m.store.update(func(config *Config, tx *transaction) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if source.Type == "local" {
			directory, err := expandPath(input.Path, m.store.Home)
			if err != nil {
				return err
			}
			source.Path, err = filepath.EvalSymlinks(directory)
			if err != nil {
				return fmt.Errorf("无法读取本地目录：%w", err)
			}
			info, err := os.Stat(source.Path)
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return problem("INVALID_INPUT", "本地来源必须是目录。")
			}
			realStore, err := canonicalPath(m.store.Root)
			if err != nil {
				return err
			}
			managedRoot, err := canonicalPath(m.managedSkillsRoot())
			if err != nil {
				return err
			}
			inManagedSkill := inside(managedRoot, source.Path) && source.Path != managedRoot
			if !inManagedSkill && (inside(source.Path, realStore) || inside(realStore, source.Path)) {
				return problem("PATH_OVERLAP", "本地来源不能与 Fast Skills 内部数据目录重叠。")
			}
			source.Status = "local"
		} else {
			var err error
			source.URL, err = NormalizeRemote(input.URL)
			if err != nil {
				return err
			}
			if input.Branch != "" {
				if err = validateBranch(ctx, input.Branch); err != nil {
					return err
				}
			}
			directory := filepath.Dir(m.repoRoot(source))
			if err = os.MkdirAll(directory, 0o700); err != nil {
				return err
			}
			tx.undo(func() error { return os.RemoveAll(directory) })
			args := []string{"clone", "--no-checkout", "--single-branch"}
			if input.Branch != "" {
				args = append(args, "--branch", input.Branch)
			}
			args = append(args, "--", source.URL, m.repoRoot(source))
			if _, err = git(ctx, "", args...); err != nil {
				return err
			}
			source.Branch, err = git(ctx, m.repoRoot(source), "symbolic-ref", "--short", "HEAD")
			if err != nil {
				return err
			}
			source.Revision, err = git(ctx, m.repoRoot(source), "rev-parse", "HEAD")
			if err != nil {
				return err
			}
			source.RemoteRevision = source.Revision
			checkout, err := m.prepareSnapshot(ctx, source, source.Revision)
			if err != nil {
				return err
			}
			if err = atomicLink(checkout, m.sourceRoot(source)); err != nil {
				return err
			}
			source.Status, source.CheckedAt = "up-to-date", timestamp()
		}
		catalog, err := ScanSkills(m.sourceRoot(source), source.Type == "local", 12)
		if err != nil {
			return err
		}
		selected, err := selectSkill(catalog.Skills, input.SkillPath)
		if err != nil {
			return err
		}
		for _, other := range config.Sources {
			if source.Type == "git" && other.Type == "git" && other.URL == source.URL && other.Branch == source.Branch && (other.SkillPath == nil || *other.SkillPath == selected.RelativePath) {
				return problem("SOURCE_EXISTS", "这个 Git 技能已经加入跟踪。")
			}
			if source.Type == "local" && other.Type == "local" {
				shared, _ := filepath.EvalSymlinks(other.SharedPath)
				selectedReal, _ := filepath.EvalSymlinks(selected.Path)
				if inside(other.Path, source.Path) || inside(source.Path, other.Path) || (shared != "" && shared == selectedReal) {
					if other.SkillPath == nil || (filepath.Join(other.Path, filepath.FromSlash(*other.SkillPath)) == selected.Path) || shared == selectedReal {
						return problem("SOURCE_EXISTS", "这个本地技能已经加入跟踪。")
					}
				}
			}
		}
		relative := selected.RelativePath
		source.SkillPath, source.SkillName = &relative, selected.Name
		if source.Type == "local" {
			source.OriginPath = selected.Path
		}
		if source.Name == "" {
			source.Name = selected.Name
		}
		if !input.InPlace {
			if err = m.publish(ctx, &source, selected, tx); err != nil {
				return err
			}
		}
		config.Sources = append(config.Sources, source)
		record(config, "source.add", "加入技能「"+selected.Name+"」，仅跟踪这一项。", map[string]any{"sourceId": source.ID})
		source.SkillCount, source.Warnings = 1, catalog.Warnings
		return nil
	})
	if err != nil {
		m.LogError("source", fmt.Sprintf("add source type=%s path=%s url=%s failed: %v", input.Type, input.Path, input.URL, err))
	} else {
		m.LogInfo("source", fmt.Sprintf("added skill=%s type=%s shared=%s", source.SkillName, source.Type, source.SharedPath))
	}
	return source, err
}

func (m *Manager) publish(ctx context.Context, source *Source, skill Skill, tx *transaction) error {
	sharedRoot, err := canonicalPath(m.managedSkillsRoot())
	if err != nil {
		return err
	}
	destination := filepath.Join(sharedRoot, skill.Name)
	origin := skill.Path
	if source.Type == "git" {
		origin = filepath.Join(m.sourceRoot(*source), filepath.FromSlash(*source.SkillPath))
	}
	info, err := lstat(destination)
	if err != nil {
		return err
	}
	if info != nil {
		real, a := filepath.EvalSymlinks(destination)
		selected, b := filepath.EvalSymlinks(skill.Path)
		if source.Type == "local" && a == nil && b == nil && real == selected {
			source.Storage, source.SharedPath = "existing", destination
			return nil
		}
		return problem("SHARED_SKILL_CONFLICT", "托管目录已有同名技能，未覆盖："+destination+"。可使用原地跟踪。")
	}
	if err = os.MkdirAll(sharedRoot, 0o700); err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(skill.Path)
	if err != nil {
		return err
	}
	boundary := real
	if source.Type == "git" {
		boundary, err = filepath.EvalSymlinks(m.sourceRoot(*source))
		if err != nil {
			return err
		}
	}
	if err = validateTree(real, boundary); err != nil {
		return err
	}
	if source.Type == "git" {
		if err = dirLink(origin, destination); err != nil {
			return err
		}
		tx.undo(func() error { return os.Remove(destination) })
		source.Storage, source.SharedTarget = "git-link", origin
	} else {
		if err = os.Mkdir(destination, 0o700); err != nil {
			return err
		}
		tx.undo(func() error { return os.RemoveAll(destination) })
		if err = copySkill(ctx, skill.Path, destination); err != nil {
			return err
		}
		source.Storage = "copy"
	}
	source.SharedPath = destination
	return nil
}

func (m *Manager) prepareSnapshot(ctx context.Context, source Source, revision string) (string, error) {
	directory := filepath.Join(m.store.Root, "sources", source.ID, "snapshots", revision)
	info, err := lstat(directory)
	if err != nil {
		return "", err
	}
	if info == nil {
		if err = os.MkdirAll(filepath.Dir(directory), 0o700); err != nil {
			return "", err
		}
		if _, err = git(ctx, m.repoRoot(source), "worktree", "add", "--detach", directory, revision); err != nil {
			return "", err
		}
	}
	dirty, err := git(ctx, directory, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return "", err
	}
	if dirty != "" {
		return "", problem("DIRTY_SOURCE", "目标版本快照包含本地修改，已保留原文件。")
	}
	return directory, nil
}

func (m *Manager) SetSource(id string, autoUpdate, pinned *bool) (Source, error) {
	var result Source
	if autoUpdate == nil && pinned == nil {
		return result, problem("INVALID_INPUT", "请选择自动更新或固定版本设置。")
	}
	err := m.store.update(func(config *Config, _ *transaction) error {
		index := slices.IndexFunc(config.Sources, func(s Source) bool { return s.ID == id })
		if index < 0 {
			return problem("NOT_FOUND", "来源不存在。")
		}
		source := &config.Sources[index]
		if source.Type != "git" {
			return problem("INVALID_INPUT", "本地技能直接使用托管目录中的文件，无需 Git 更新设置。")
		}
		if autoUpdate != nil {
			source.AutoUpdate = *autoUpdate
		}
		if pinned != nil {
			source.Pinned = *pinned
		}
		result = *source
		record(config, "source.settings", "更新「"+source.Name+"」的跟踪设置。", map[string]any{"sourceId": id})
		return nil
	})
	return result, err
}

func (m *Manager) RemoveSource(id string) error {
	return m.store.update(func(config *Config, _ *transaction) error {
		source, err := findByID(config.Sources, id, func(s Source) string { return s.ID }, "来源")
		if err != nil {
			return err
		}
		if slices.ContainsFunc(config.Installs, func(i Install) bool { return i.SourceID == id }) {
			return problem("SOURCE_IN_USE", "请先卸载该技能的受管安装，再移除跟踪。")
		}
		config.Sources = slices.DeleteFunc(config.Sources, func(s Source) bool { return s.ID == id })
		record(config, "source.remove", "移除「"+source.Name+"」的跟踪，保留源文件。", map[string]any{"sourceId": id})
		return nil
	})
}

func (m *Manager) Sync(ctx context.Context, options SyncOptions) ([]SyncResult, error) {
	results := []SyncResult{}
	err := m.store.update(func(config *Config, tx *transaction) error {
		if options.SourceIDs != nil {
			ids, err := validateIDs(options.SourceIDs, "来源")
			if err != nil {
				return err
			}
			for _, id := range ids {
				if _, err = findByID(config.Sources, id, func(s Source) string { return s.ID }, "来源"); err != nil {
					return err
				}
			}
		}
		for i := range config.Sources {
			source := &config.Sources[i]
			if source.Type != "git" || (options.SourceIDs != nil && !slices.Contains(options.SourceIDs, source.ID)) {
				continue
			}
			status, err := m.syncSource(ctx, config, source, options, tx)
			result := SyncResult{ID: source.ID, Name: source.Name, Status: status}
			if err != nil {
				source.Status, source.Error, source.CheckedAt = "error", err.Error(), timestamp()
				result.Status, result.Error, result.Code = "error", err.Error(), ErrorCode(err)
				record(config, "source.error", "「"+source.Name+"」更新失败："+err.Error(), map[string]any{"sourceId": source.ID, "code": result.Code})
			}
			results = append(results, result)
		}
		return nil
	})
	return results, err
}

func (m *Manager) syncSource(ctx context.Context, config *Config, source *Source, options SyncOptions, tx *transaction) (string, error) {
	repo := m.repoRoot(*source)
	if _, err := git(ctx, repo, "fetch", "--prune", "origin", "+refs/heads/"+source.Branch+":refs/remotes/origin/"+source.Branch); err != nil {
		return "", err
	}
	remote, err := git(ctx, repo, "rev-parse", "refs/remotes/origin/"+source.Branch)
	if err != nil {
		return "", err
	}
	source.RemoteRevision, source.CheckedAt, source.Error = remote, timestamp(), ""
	counts, err := git(ctx, repo, "rev-list", "--left-right", "--count", source.Revision+"..."+remote)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(counts)
	if len(fields) != 2 {
		return "", problem("GIT_ERROR", "无法读取 Git 版本差异。")
	}
	ahead, err := strconv.Atoi(fields[0])
	if err != nil {
		return "", err
	}
	behind, err := strconv.Atoi(fields[1])
	if err != nil {
		return "", err
	}
	switch {
	case ahead > 0 && behind > 0:
		source.Status = "diverged"
	case ahead > 0:
		source.Status = "ahead"
	case behind > 0:
		source.Status = "update-available"
	default:
		source.Status = "up-to-date"
	}
	if !(options.Apply && behind > 0 && ahead == 0 && !source.Pinned && (!options.Automatic || source.AutoUpdate)) {
		if behind > 0 && source.Pinned {
			return "pinned", nil
		}
		return source.Status, nil
	}
	if err = checkSharedLink(*source); err != nil {
		return "", err
	}
	active, err := filepath.EvalSymlinks(m.sourceRoot(*source))
	if err != nil {
		return "", err
	}
	dirty, err := git(ctx, active, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return "", err
	}
	if dirty != "" {
		return "", problem("DIRTY_SOURCE", "来源包含本地修改，请先提交或另存修改后再更新。")
	}
	next, err := m.prepareSnapshot(ctx, *source, remote)
	if err != nil {
		return "", err
	}
	realNext, err := filepath.EvalSymlinks(next)
	if err != nil {
		return "", err
	}
	tracked := []string{}
	if source.SkillPath != nil {
		tracked = append(tracked, *source.SkillPath)
	} else {
		for _, install := range config.Installs {
			if install.SourceID == source.ID {
				relative, err := filepath.Rel(m.sourceRoot(*source), install.Target)
				if err != nil {
					return "", err
				}
				tracked = append(tracked, relative)
			}
		}
	}
	for _, relative := range tracked {
		marker := filepath.Join(next, filepath.FromSlash(relative), "SKILL.md")
		info, err := lstat(marker)
		if err != nil {
			return "", err
		}
		if !inside(next, marker) || info == nil || !info.Mode().IsRegular() {
			return "", problem("INSTALLED_SKILL_REMOVED", "新版本删除或移动了所跟踪的技能，已保留当前版本。请先移除这项跟踪。")
		}
		real, err := filepath.EvalSymlinks(filepath.Dir(marker))
		if err != nil || !inside(realNext, real) {
			return "", problem("UNSAFE_SKILL", "新版本的技能指向来源目录之外，已保留当前版本。")
		}
		if err = validateTree(real, realNext); err != nil {
			return "", err
		}
		// Names are installation directory names; changing one requires an explicit re-install.
		catalog, err := ScanSkills(filepath.Dir(marker), false, 0)
		if err != nil {
			return "", err
		}
		if len(catalog.Skills) != 1 || (source.SkillName != "" && catalog.Skills[0].Name != source.SkillName) {
			return "", problem("SKILL_CHANGED", "新版本的技能元数据无效或名称已更改，已保留当前版本。")
		}
	}
	current := m.sourceRoot(*source)
	if err = atomicLink(next, current); err != nil {
		return "", err
	}
	tx.undo(func() error { return atomicLink(active, current) })
	previous := source.Revision
	source.Revision, source.Status, source.UpdatedAt = remote, "up-to-date", timestamp()
	record(config, "source.update", "「"+source.Name+"」已更新，所有软链接同步生效。", map[string]any{"sourceId": source.ID, "previousRevision": previous, "revision": remote})
	return "updated", nil
}
