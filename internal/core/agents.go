package core

import (
	"crypto/rand"
	"fmt"
	"os"
	"slices"
	"strings"
)

func (m *Manager) SaveAgent(input Agent) (Agent, error) {
	input = Agent{ID: input.ID, Name: strings.TrimSpace(input.Name), Path: input.Path, AutoMount: input.AutoMount}
	if len([]rune(input.Name)) == 0 || len([]rune(input.Name)) > 100 {
		return Agent{}, problem("INVALID_INPUT", "请输入 Agent 名称（最多 100 字符）。")
	}
	path, err := expandPath(input.Path, m.store.Home)
	if err != nil {
		return Agent{}, err
	}
	input.Path, err = canonicalPath(path)
	if err != nil {
		return Agent{}, err
	}
	realStore, err := canonicalPath(m.store.Root)
	if err != nil {
		return Agent{}, err
	}
	if inside(input.Path, realStore) || inside(realStore, input.Path) {
		return Agent{}, problem("PATH_OVERLAP", "Agent 目录不能与 Fast Skills 数据目录重叠。")
	}
	err = m.store.update(func(config *Config, _ *transaction) error {
		for _, agent := range config.Agents {
			other, err := canonicalPath(agent.Path)
			if err != nil {
				return err
			}
			if agent.ID != input.ID && other == input.Path {
				return problem("AGENT_EXISTS", "该安装目录已用于另一个 Agent。")
			}
		}
		if input.ID != "" {
			existing, err := findByID(config.Agents, input.ID, func(a Agent) string { return a.ID }, "Agent")
			if err != nil {
				return err
			}
			if existing.Path != input.Path && slices.ContainsFunc(config.Installs, func(i Install) bool { return i.AgentID == input.ID }) {
				return problem("AGENT_IN_USE", "修改安装路径前，请先卸载此 Agent 的受管技能。")
			}
			if input.AutoMount == nil {
				input.AutoMount = existing.AutoMount
			}
		} else {
			input.ID = rand.Text()
			if input.AutoMount == nil {
				v := true
				input.AutoMount = &v
			}
		}
		config.Agents = slices.DeleteFunc(config.Agents, func(a Agent) bool { return a.ID == input.ID })
		config.Agents = append(config.Agents, input)
		record(config, "agent.save", "保存 Agent「"+input.Name+"」的安装目录。", map[string]any{"agentId": input.ID})
		return nil
	})
	return input, err
}

func (m *Manager) RemoveAgent(id string) error {
	return m.store.update(func(config *Config, _ *transaction) error {
		agent, err := findByID(config.Agents, id, func(a Agent) string { return a.ID }, "Agent")
		if err != nil {
			return err
		}
		if slices.ContainsFunc(config.Installs, func(i Install) bool { return i.AgentID == id }) {
			return problem("AGENT_IN_USE", "请先卸载此 Agent 的受管技能。")
		}
		config.Agents = slices.DeleteFunc(config.Agents, func(a Agent) bool { return a.ID == id })
		if !slices.Contains(config.DismissedAgents, id) {
			config.DismissedAgents = append(config.DismissedAgents, id)
		}
		if canon, cErr := canonicalPath(agent.Path); cErr == nil && canon != "" && !slices.Contains(config.DismissedAgents, canon) {
			config.DismissedAgents = append(config.DismissedAgents, canon)
		}
		record(config, "agent.remove", "移除 Agent「"+agent.Name+"」的配置，保留文件。", nil)
		return nil
	})
}

// ScanLocalAgents actively probes the local machine for known Coding Agents (Kiro, Cursor,
// Trae, Windsurf, Copilot, Factory, Gemini CLI, OpenCode, Cline, Roo, Goose, etc.) and any
// ~/.<tool>/skills or ~/.config/<tool>/skills directories, persisting newly discovered agents
// with AutoMount=false so the user can review and opt in safely.
func (m *Manager) ScanLocalAgents() ([]Agent, error) {
	var newlyAdded []Agent
	err := m.store.update(func(config *Config, _ *transaction) error {
		beforeIDs := map[string]bool{}
		for _, ag := range config.Agents {
			beforeIDs[ag.ID] = true
		}
		// Read() inside update already called mergeBuiltInAgents; persist any newly merged agents
		// and also re-check explicitly in case a tool was installed right before clicking scan.
		mergeBuiltInAgents(config, m.store.Home, m.store.Root)
		// Also compare against persisted file on disk to report truly new discoveries
		for _, ag := range config.Agents {
			if !beforeIDs[ag.ID] {
				newlyAdded = append(newlyAdded, ag)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	snap, err := m.Snapshot()
	if err != nil {
		return nil, err
	}
	detected := []Agent{}
	for _, ag := range snap.Agents {
		if ag.Detected {
			detected = append(detected, ag)
		}
	}
	m.LogInfo("agent", fmt.Sprintf("扫描本机 Agent 完成：共检测到 %d 个 Agent（新增持久化 %d 个）", len(detected), len(newlyAdded)))
	return detected, nil
}

func (m *Manager) Discover() ([]Discovery, error) {
	config, err := m.store.Read()
	if err != nil {
		return nil, err
	}
	results := []Discovery{}
	for _, agent := range config.Agents {
		catalog, err := ScanSkills(agent.Path, true, 12)
		result := Discovery{AgentID: agent.ID, AgentName: agent.Name, Path: agent.Path, Skills: []Skill{}, Warnings: []string{}, Exists: err == nil}
		if err == nil {
			result.Skills, result.Warnings, result.Count = catalog.Skills, catalog.Warnings, len(catalog.Skills)
		} else if !os.IsNotExist(err) {
			result.Warnings = append(result.Warnings, err.Error())
		}
		results = append(results, result)
	}
	return results, nil
}

func (m *Manager) SetSettings(settings Settings) (Settings, error) {
	if settings.IntervalMinutes < 1 || settings.IntervalMinutes > 10080 {
		return Settings{}, problem("INVALID_INPUT", "检查间隔必须为 1 至 10080 分钟的整数。")
	}
	err := m.store.update(func(config *Config, _ *transaction) error {
		config.Settings = settings
		record(config, "settings.save", "已保存后台运行和自动检查设置。", map[string]any{"intervalMinutes": settings.IntervalMinutes, "keepRunning": settings.KeepRunning})
		return nil
	})
	return settings, err
}

// SetAgentAutoMount enables or disables automatic mounting of managed skills for an Agent.
// When enabled, it immediately reconciles symlinks for all currently managed skills.
func (m *Manager) SetAgentAutoMount(id string, enabled bool) (Agent, int, error) {
	var updated Agent
	err := m.store.update(func(config *Config, _ *transaction) error {
		idx := slices.IndexFunc(config.Agents, func(a Agent) bool { return a.ID == id })
		if idx < 0 {
			return problem("NOT_FOUND", "Agent 不存在。")
		}
		v := enabled
		config.Agents[idx].AutoMount = &v
		updated = config.Agents[idx]
		stateText := "关闭"
		if enabled {
			stateText = "开启"
		}
		record(config, "agent.automount", fmt.Sprintf("已为 Agent「%s」%s自动挂载托管技能。", updated.Name, stateText), map[string]any{"agentId": id, "autoMount": enabled})
		return nil
	})
	if err != nil {
		return Agent{}, 0, err
	}
	m.LogInfo("agent", fmt.Sprintf("set autoMount=%v for agent=%s (%s)", enabled, updated.ID, updated.Name))
	if !enabled {
		return updated, 0, nil
	}
	mounted, mountErr := m.ReconcileAutoMounts()
	return updated, mounted, mountErr
}

// ReconcileAutoMounts ensures every managed skill is symlinked into every Agent
// that has auto-mount enabled (defaulting to all detected local Agents).
// Existing non-managed directories are safely backed up before being replaced with symlinks,
// and broken/missing links are automatically repaired.
func (m *Manager) ReconcileAutoMounts() (int, error) {
	snap, err := m.Snapshot()
	if err != nil {
		return 0, err
	}
	if len(snap.Skills) == 0 {
		return 0, nil
	}
	enabledAgents := []Agent{}
	for _, ag := range snap.Agents {
		if ag.AutoMountEnabled() {
			enabledAgents = append(enabledAgents, ag)
		}
	}
	if len(enabledAgents) == 0 {
		return 0, nil
	}

	installByKey := map[string]Install{}
	for _, ins := range snap.Installs {
		installByKey[ins.SkillID+"\x00"+ins.AgentID] = ins
	}

	mounted := 0
	for _, sk := range snap.Skills {
		needAgents := []string{}
		for _, ag := range enabledAgents {
			ins, ok := installByKey[sk.ID+"\x00"+ag.ID]
			if ok && (ins.Status == "linked" || ins.Status == "native") {
				continue
			}
			if ok && ins.Status == "broken" {
				// Clean broken symlink so Install can recreate it cleanly
				if info, lErr := lstat(ins.Path); lErr == nil && info != nil && info.Mode()&os.ModeSymlink != 0 {
					_ = os.Remove(ins.Path)
				}
			}
			needAgents = append(needAgents, ag.ID)
		}
		if len(needAgents) == 0 {
			continue
		}
		previews, pErr := m.PreviewInstall([]string{sk.ID}, needAgents)
		if pErr != nil {
			m.LogWarn("mount", fmt.Sprintf("preview auto-mount skill=%s failed: %v", sk.Name, pErr))
			continue
		}
		installable := []string{}
		for _, pr := range previews {
			if pr.Action == "managed-conflict" {
				m.LogWarn("mount", fmt.Sprintf("skip auto-mount skill=%s agent=%s: managed-conflict at %s", sk.Name, pr.AgentID, pr.Path))
				continue
			}
			installable = append(installable, pr.AgentID)
		}
		if len(installable) == 0 {
			continue
		}
		plans, iErr := m.Install([]string{sk.ID}, installable, true)
		if iErr != nil {
			m.LogWarn("mount", fmt.Sprintf("auto-mount skill=%s agents=%v failed: %v", sk.Name, installable, iErr))
			continue
		}
		mounted += len(plans)
	}
	if mounted > 0 {
		m.LogInfo("mount", fmt.Sprintf("自动挂载/修复 %d 个 Agent 技能软链接", mounted))
	}
	return mounted, nil
}
