package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const fallbackAppVersion = "0.3.1"

func (a *app) currentVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return fallbackAppVersion
}

func (a *app) checkAppUpdate(silent bool) {
	if a.closing.Load() || a.updateChecking {
		return
	}
	if !mygo.Updater.Enabled() {
		if !silent {
			a.updateStatus = "当前为开发/未签名构建，无法执行自动更新（请使用打包后的 Fast Skills.app）。"
			a.message = a.updateStatus
		}
		return
	}
	a.updateChecking = true
	if !silent {
		a.updateStatus = "正在从 GitHub Releases 检查更新…"
		a.failure = ""
	}
	if a.manager != nil {
		a.manager.LogInfo("updater", fmt.Sprintf("开始检查应用更新（当前版本 v%s，静默=%v）", a.currentVersion(), silent))
	}
	a.workers.Add(1)
	go func() {
		defer a.workers.Done()
		up, err := mygo.Updater.Check(a.ctx)
		if a.closing.Load() {
			return
		}
		if a.manager != nil {
			switch {
			case err != nil:
				a.manager.LogWarn("updater", fmt.Sprintf("检查应用更新失败：%v", err))
			case up != nil:
				a.manager.LogInfo("updater", fmt.Sprintf("发现新版本 v%s（构建日期 %s）", up.Version, up.Date.Format("2006-01-02")))
			default:
				a.manager.LogInfo("updater", fmt.Sprintf("应用已是最新版本 v%s", a.currentVersion()))
			}
		}
		a.win.Update(func() {
			if a.closing.Load() {
				return
			}
			a.updateChecking = false
			if err != nil {
				if !silent {
					a.updateStatus = "检查更新失败：" + err.Error()
					a.failure = a.updateStatus
				}
				return
			}
			a.appUpdate = up
			if up != nil {
				a.updateStatus = fmt.Sprintf("发现新版本 v%s，可一键下载并重启更新。", up.Version)
				if !silent {
					a.page = "settings"
					a.settingsTab = "about"
					a.message = a.updateStatus
				}
			} else {
				a.updateStatus = fmt.Sprintf("当前已是最新版本（v%s）。", a.currentVersion())
				if !silent {
					a.message = a.updateStatus
				}
			}
		})
	}()
}

func (a *app) installAppUpdate() {
	up := a.appUpdate
	if up == nil || a.busy || a.closing.Load() {
		return
	}
	version := up.Version
	a.work("更新至 Fast Skills v"+version, func() (any, error) {
		if a.manager != nil {
			a.manager.LogInfo("updater", fmt.Sprintf("开始下载并校验 Fast Skills v%s", version))
		}
		a.reportProgress("下载 Fast Skills v"+version, "正在从 GitHub Releases 下载并校验签名…", 0.05)
		err := up.Install(a.ctx, func(downloaded, total int64) {
			if total > 0 {
				pct := float64(downloaded) / float64(total)
				if pct > 0.98 {
					pct = 0.98
				}
				detail := fmt.Sprintf("已下载 %.1f MB / %.1f MB（校验 Ed25519 签名）", float64(downloaded)/(1024*1024), float64(total)/(1024*1024))
				a.reportProgress("下载 Fast Skills v"+version, detail, pct)
			}
		})
		if err != nil {
			if a.manager != nil {
				a.manager.LogError("updater", fmt.Sprintf("安装更新 v%s 失败：%v", version, err))
			}
			return nil, err
		}
		if a.manager != nil {
			a.manager.LogInfo("updater", fmt.Sprintf("Fast Skills v%s 下载校验完成，准备重启应用", version))
		}
		a.reportProgress("安装完成", "正在重启 Fast Skills 以应用新版本…", 1.0)
		return version, nil
	}, func(any) {
		a.message = fmt.Sprintf("已更新至 v%s，正在重启应用…", version)
		go func() {
			time.Sleep(350 * time.Millisecond)
			mygo.App.Relaunch()
		}()
	})
}

func (a *app) appUpdateSettingsCard(c *ui.Context) {
	ui.Column(c).FillWidth().Padding(20).Gap(14).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			if appBadgeBitmap != nil {
				ui.Image(c, appBadgeBitmap).Size(44, 44).Radius(11).Clip().Border(1, colAccentBorder)
			} else {
				ui.Row(c).Size(44, 44).Radius(11).Background(colAccentSoft).Border(1, colAccentBorder).Center().Children(func() {
					ui.Icon(c, svgLink).Size(20, 20).TextColor(colAccent)
				})
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "Fast Skills").FontSize(16).Bold().TextColor(colText1)
					statusPill(c, "v"+a.currentVersion(), svgCheck, colAccent, colAccentSoft)
					if a.appUpdate != nil {
						statusPill(c, "有新版 v"+a.appUpdate.Version, svgUp, colWarn, colWarnSoft)
					}
				})
				ui.Text(c, "更新源：GitHub Releases（KkomaJoyCoder/fast-skills-releases · Ed25519 签名校验 + 增量更新）").FontSize(12).TextColor(colText3).SingleLine()
			})
			if subtleButton(c, "check-app-update", "检查应用更新", svgRefresh, a.busy || a.updateChecking).Clicked() {
				a.checkAppUpdate(false)
			}
		})

		if a.updateStatus != "" {
			ui.Text(c, a.updateStatus).FontSize(12.5).TextColor(colText2)
		}

		if a.appUpdate != nil {
			up := a.appUpdate
			ui.Divider(c)
			ui.Column(c).FillWidth().Padding(14, 16).Gap(10).Radius(10).Background(colAccentSoft).Border(1, colAccentBorder).Children(func() {
				ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "新版本可用：v"+up.Version).FontSize(14).Bold().TextColor(colAccent)
					if !up.Date.IsZero() {
						ui.Text(c, "发布时间："+up.Date.Local().Format("2006-01-02 15:04")).FontSize(11.5).TextColor(colText2)
					}
				})
				if notes := strings.TrimSpace(up.Notes); notes != "" {
					ui.Text(c, notes).FontSize(12.5).TextColor(colText1)
				}
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					if limeLoadingButton(c, "install-app-update", "立即下载并重启更新", "正在更新…", svgUp, a.busy, false).Clicked() {
						a.installAppUpdate()
					}
					ui.Text(c, "自动验证 Ed25519 签名并替换本机应用包，无需重新配置。").FontSize(11.5).TextColor(colText2)
				})
			})
		} else {
			ui.Divider(c)
			ui.Text(c, "应用启动时会自动静默检查新版本；检测到新版本会在顶部显示绿色提示徽章，支持本机和 Mac Mini 一键升级。").FontSize(12).TextColor(colText3)
		}
	})
}
