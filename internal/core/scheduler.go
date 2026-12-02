package core

import (
	"context"
	"fmt"
	"time"
)

// Watch rereads settings every tick and runs the unified periodic hosting cycle:
//  1. Personal Vault bidirectional sync (latest-wins / configured strategy)
//  2. External Git source check/update (when any git sources exist)
//  3. Auto-mount reconciliation for all enabled Agents
//
// Cancellation waits for any in-flight Git command so a desktop Quit never leaves a partial update.
func (m *Manager) Watch(ctx context.Context, notify func([]SyncResult, error)) {
	m.watch(ctx, 15*time.Second, notify)
}

func (m *Manager) watch(ctx context.Context, tick time.Duration, notify func([]SyncResult, error)) {
	timer := time.NewTicker(tick)
	defer timer.Stop()
	var last time.Time
	for {
		if ctx.Err() != nil {
			return
		}
		config, err := m.store.Read()
		if err == nil && (last.IsZero() || time.Since(last) >= time.Duration(config.Settings.IntervalMinutes)*time.Minute) {
			cycleStart := time.Now()
			interval := config.Settings.IntervalMinutes
			m.LogInfo("scheduler", fmt.Sprintf("开始定时托管同步检查（间隔 %d 分钟）", interval))

			var results []SyncResult
			var cycleErr error
			busy := false
			ranWork := false

			// 1. Personal Vault sync (unified hosting repository)
			if config.Vault != nil {
				ranWork = true
				if config.Vault.Strategy == "manual" {
					diffs, vErr := m.VaultStatus(ctx)
					if vErr != nil {
						cycleErr = vErr
						if ErrorCode(vErr) == "BUSY" {
							busy = true
						}
						m.LogError("scheduler.vault", fmt.Sprintf("Vault 状态检查失败 (%dms): %v", time.Since(cycleStart).Milliseconds(), vErr))
					} else {
						pending := 0
						for _, d := range diffs {
							if d.Status != "synced" {
								pending++
							}
						}
						m.LogInfo("scheduler.vault", fmt.Sprintf("Vault 状态检查完成（手动模式）：共 %d 项，待同步 %d 项", len(diffs), pending))
					}
				} else {
					summary, vErr := m.VaultSync(ctx, nil)
					if vErr != nil {
						cycleErr = vErr
						if ErrorCode(vErr) == "BUSY" {
							busy = true
						}
						m.LogError("scheduler.vault", fmt.Sprintf("Vault 定时同步失败 (%dms): %v", time.Since(cycleStart).Milliseconds(), vErr))
					} else {
						for _, name := range summary.Pushed {
							results = append(results, SyncResult{ID: "vault:" + name, Name: name, Status: "pushed"})
						}
						for _, name := range summary.Pulled {
							results = append(results, SyncResult{ID: "vault:" + name, Name: name, Status: "updated"})
						}
						for _, name := range summary.Deleted {
							results = append(results, SyncResult{ID: "vault:" + name, Name: name, Status: "deleted"})
						}
						for _, name := range summary.Conflicts {
							results = append(results, SyncResult{ID: "vault:" + name, Name: name, Status: "error", Error: "「" + name + "」存在双端冲突，请在托管同步页处理。"})
						}
					}
				}
			}

			// 2. External Git sources (if any)
			hasGit := false
			for _, source := range config.Sources {
				if source.Type == "git" {
					hasGit = true
					break
				}
			}
			if hasGit && ctx.Err() == nil {
				ranWork = true
				gitResults, syncErr := m.Sync(ctx, SyncOptions{Apply: true, Automatic: true})
				results = append(results, gitResults...)
				if syncErr != nil {
					if cycleErr == nil {
						cycleErr = syncErr
					}
					if ErrorCode(syncErr) == "BUSY" {
						busy = true
					}
					m.LogError("scheduler.git", fmt.Sprintf("外部 Git 源检查失败: %v", syncErr))
				} else {
					m.LogInfo("scheduler.git", fmt.Sprintf("外部 Git 源检查完成：处理 %d 项", len(gitResults)))
				}
			}

			// 3. Reconcile Agent auto-mounts (also covers local-only mode without remote Vault)
			if ctx.Err() == nil && config.Vault == nil {
				if mounted, mErr := m.ReconcileAutoMounts(); mErr != nil {
					m.LogWarn("scheduler.mount", fmt.Sprintf("Agent 自动挂载巡检失败: %v", mErr))
				} else if mounted > 0 {
					ranWork = true
					m.LogInfo("scheduler.mount", fmt.Sprintf("Agent 自动挂载巡检补齐 %d 个软链接", mounted))
				}
			}

			// 4. Report any skills dropped directly into ~/.fast-skills/skills not yet hosted
			if ctx.Err() == nil {
				if snap, sErr := m.Snapshot(); sErr == nil && len(snap.UnmanagedSkills) > 0 {
					names := make([]string, 0, len(snap.UnmanagedSkills))
					for _, sk := range snap.UnmanagedSkills {
						names = append(names, sk.Name)
					}
					m.LogInfo("scheduler.discover", fmt.Sprintf("检测到托管目录下有 %d 个未纳管技能 %v，可在技能库一键快速托管", len(names), names))
				}
			}

			if !busy {
				last = time.Now()
			}
			if ctx.Err() != nil {
				return
			}
			m.LogInfo("scheduler", fmt.Sprintf("本轮定时检查完成 (%dms)，下次将在 %d 分钟后运行", time.Since(cycleStart).Milliseconds(), interval))
			if notify != nil && (ranWork || len(results) > 0 || cycleErr != nil) {
				notify(results, cycleErr)
			}
		} else if err != nil && notify != nil {
			notify(nil, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
