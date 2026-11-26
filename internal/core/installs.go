package core

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func (m *Manager) plan(config Config, skillIDs, agentIDs []string) ([]Plan, error) {
	_, catalog := m.catalog(config)
	skillIDs, err := validateIDs(skillIDs, "技能")
	if err != nil {
		return nil, err
	}
	agentIDs, err = validateIDs(agentIDs, "Agent")
	if err != nil {
		return nil, err
	}
	managedPaths := map[string]Install{}
	for _, install := range config.Installs {
		parent, err := canonicalPath(filepath.Dir(install.Path))
		if err != nil {
			return nil, err
		}
		managedPaths[filepath.Join(parent, filepath.Base(install.Path))] = install
	}
	plans := []Plan{}
	destinations := map[string]bool{}
	for _, id := range skillIDs {
		skill, err := findByID(catalog, id, func(s Skill) string { return s.ID }, "技能")
		if err != nil {
			return nil, err
		}
		source, err := findByID(config.Sources, skill.SourceID, func(s Source) string { return s.ID }, "来源")
		if err != nil {
			return nil, err
		}
		realTarget, err := filepath.EvalSymlinks(skill.Path)
		if err != nil {
			return nil, err
		}
		if source.Type == "git" {
			boundary, err := filepath.EvalSymlinks(m.sourceRoot(source))
			if err != nil {
				return nil, err
			}
			if !inside(boundary, realTarget) {
				return nil, problem("UNSAFE_SKILL", "技能指向来源目录之外。")
			}
			if err = validateTree(realTarget, boundary); err != nil {
				return nil, err
			}
		}
		if err = safeName(skill.Name); err != nil {
			return nil, err
		}
		for _, agentID := range agentIDs {
			agent, err := findByID(config.Agents, agentID, func(a Agent) string { return a.ID }, "Agent")
			if err != nil {
				return nil, err
			}
			destination := filepath.Join(agent.Path, skill.Name)
			target := filepath.Clean(skill.Path)
			realAgent, err := canonicalPath(agent.Path)
			if err != nil {
				return nil, err
			}
			realDestination := filepath.Join(realAgent, skill.Name)
			if destinations[realDestination] {
				return nil, problem("NAME_COLLISION", "所选技能有同名项，或 Agent 安装目录相同，请分别安装。")
			}
			destinations[realDestination] = true
			managed, owned := managedPaths[realDestination]
			if owned && managed.Path != destination {
				return nil, problem("PATH_ALIAS_CONFLICT", "此路径已通过另一个目录别名被管理，无需重复安装。")
			}
			info, err := lstat(destination)
			if err != nil {
				return nil, err
			}
			parent, err := canonicalPath(filepath.Dir(target))
			if err != nil {
				return nil, err
			}
			action := "create"
			switch {
			case owned && managed.SkillID != skill.ID:
				action = "managed-conflict"
			case realDestination == filepath.Join(parent, filepath.Base(target)):
				action = "native"
			case info != nil:
				if info.IsDir() {
					real, err := filepath.EvalSymlinks(destination)
					if err != nil {
						return nil, err
					}
					if real == realTarget {
						action = "native"
					} else {
						action = "conflict"
					}
				} else if info.Mode()&os.ModeSymlink != 0 {
					link, err := linkTarget(destination)
					if err != nil {
						return nil, err
					}
					if link == target {
						action = "linked"
					} else {
						action = "conflict"
					}
				} else {
					action = "conflict"
				}
			}
			if action != "native" && (inside(realTarget, realDestination) || (info != nil && info.IsDir() && inside(realDestination, realTarget))) {
				return nil, problem("PATH_OVERLAP", "安装目录不能包含技能源目录，也不能位于技能源目录内。")
			}
			plans = append(plans, Plan{SkillID: skill.ID, SourceID: skill.SourceID, Name: skill.Name, AgentID: agent.ID, AgentName: agent.Name, Path: destination, Target: target, Action: action})
		}
	}
	return plans, nil
}

func (m *Manager) PreviewInstall(skillIDs, agentIDs []string) ([]Plan, error) {
	config, err := m.store.Read()
	if err != nil {
		return nil, err
	}
	return m.plan(config, skillIDs, agentIDs)
}

func (m *Manager) Install(skillIDs, agentIDs []string, adopt bool) ([]Plan, error) {
	var plans []Plan
	err := m.store.update(func(config *Config, tx *transaction) error {
		var err error
		plans, err = m.plan(*config, skillIDs, agentIDs)
		if err != nil {
			return err
		}
		conflicts := []Plan{}
		for _, plan := range plans {
			if plan.Action == "managed-conflict" || (plan.Action == "conflict" && !adopt) {
				conflicts = append(conflicts, plan)
			}
		}
		if len(conflicts) > 0 {
			return &Error{Code: "INSTALL_CONFLICT", Message: "安装存在同名冲突。请预览后选择备份并接管；其他受管技能不能覆盖。", Details: conflicts}
		}
		for _, plan := range plans {
			var backupID string
			if err = os.MkdirAll(filepath.Dir(plan.Path), 0o700); err != nil {
				return err
			}
			if plan.Action == "conflict" {
				backupID = rand.Text()
				backupPath := filepath.Join(filepath.Dir(plan.Path), ".fast-skills-backups", backupID, plan.Name)
				if err = os.MkdirAll(filepath.Dir(backupPath), 0o700); err != nil {
					return err
				}
				if err = os.Rename(plan.Path, backupPath); err != nil {
					return err
				}
				tx.undo(func() error { return os.Rename(backupPath, plan.Path) })
				config.Backups = append([]Backup{{ID: backupID, Path: backupPath, OriginalPath: plan.Path, AgentID: plan.AgentID, Name: plan.Name, CreatedAt: timestamp()}}, config.Backups...)
			}
			if plan.Action == "create" || plan.Action == "conflict" {
				if err = dirLink(plan.Target, plan.Path); err != nil {
					return err
				}
				tx.undo(func() error { return os.Remove(plan.Path) })
			}
			install := Install{ID: rand.Text(), SkillID: plan.SkillID, SourceID: plan.SourceID, Name: plan.Name, AgentID: plan.AgentID, Path: plan.Path, Target: plan.Target, Kind: "symlink", BackupID: backupID, InstalledAt: timestamp()}
			for _, previous := range config.Installs {
				if previous.Path == plan.Path {
					install.ID, install.InstalledAt = previous.ID, previous.InstalledAt
					if backupID == "" {
						install.BackupID = previous.BackupID
					}
				}
			}
			if plan.Action == "native" {
				install.Kind = "native"
			}
			config.Installs = slices.DeleteFunc(config.Installs, func(i Install) bool { return i.Path == plan.Path })
			config.Installs = append(config.Installs, install)
		}
		record(config, "skill.install", "完成技能安装，已有副本的备份可在操作记录页恢复。", map[string]any{"skills": skillIDs, "agents": agentIDs})
		return nil
	})
	if err != nil {
		m.LogError("install", fmt.Sprintf("install skills=[%s] agents=[%s] adopt=%v failed: %v", strings.Join(skillIDs, ","), strings.Join(agentIDs, ","), adopt, err))
	} else {
		m.LogInfo("install", fmt.Sprintf("installed %d plan(s) skills=[%s] agents=[%s] adopt=%v", len(plans), strings.Join(skillIDs, ","), strings.Join(agentIDs, ","), adopt))
	}
	return plans, err
}

func (m *Manager) Uninstall(ids []string) error {
	ids, err := validateIDs(ids, "安装项")
	if err != nil {
		return err
	}
	return m.store.update(func(config *Config, tx *transaction) error {
		installs := []Install{}
		for _, id := range ids {
			install, err := findByID(config.Installs, id, func(i Install) string { return i.ID }, "安装项")
			if err != nil {
				return err
			}
			status, err := installationStatus(install)
			if err != nil {
				return err
			}
			if status == "conflict" {
				return problem("LINK_CHANGED", "「"+install.Name+"」的路径已被外部修改，未删除任何文件。请检查："+install.Path)
			}
			install.Status = status
			installs = append(installs, install)
		}
		for _, install := range installs {
			if install.Status == "linked" || install.Status == "broken" {
				if err := os.Remove(install.Path); err != nil {
					return err
				}
				tx.undo(func() error { return dirLink(install.Target, install.Path) })
			}
			config.Installs = slices.DeleteFunc(config.Installs, func(i Install) bool { return i.ID == install.ID })
		}
		record(config, "skill.uninstall", "移除受管安装记录及其软链接，保留源文件。", map[string]any{"installs": ids})
		return nil
	})
}

func (m *Manager) RestoreBackup(id string) error {
	return m.store.update(func(config *Config, tx *transaction) error {
		backup, err := findByID(config.Backups, id, func(b Backup) string { return b.ID }, "备份")
		if err != nil {
			return err
		}
		info, err := lstat(backup.Path)
		if err != nil {
			return err
		}
		if info == nil {
			return problem("BACKUP_MISSING", "备份文件已不存在。")
		}
		info, err = lstat(backup.OriginalPath)
		if err != nil {
			return err
		}
		if info != nil {
			install, err := findByID(config.Installs, backup.OriginalPath, func(i Install) string { return i.Path }, "安装项")
			if err != nil {
				return problem("RESTORE_CONFLICT", "目标路径被其他文件占用，未覆盖。请先手动移开该文件。")
			}
			status, err := installationStatus(install)
			if err != nil {
				return err
			}
			if status != "linked" && status != "broken" {
				return problem("RESTORE_CONFLICT", "目标路径被其他文件占用，未覆盖。")
			}
			if err = os.Remove(backup.OriginalPath); err != nil {
				return err
			}
			tx.undo(func() error { return dirLink(install.Target, backup.OriginalPath) })
		}
		if err = os.Rename(backup.Path, backup.OriginalPath); err != nil {
			return err
		}
		tx.undo(func() error { return os.Rename(backup.OriginalPath, backup.Path) })
		config.Installs = slices.DeleteFunc(config.Installs, func(i Install) bool { return i.Path == backup.OriginalPath })
		config.Backups = slices.DeleteFunc(config.Backups, func(b Backup) bool { return b.ID == id })
		record(config, "backup.restore", "已恢复「"+backup.Name+"」的原副本。", map[string]any{"backupId": id})
		return nil
	})
}
