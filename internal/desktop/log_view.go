package desktop

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type logEntry struct {
	FullTime  string
	ShortTime string
	Level     string // raw: ERROR | WARN | INFO
	Kind      string // error | warn | ok | info
	Module    string
	Message   string
	Raw       string
}

var reLogLine = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}(?:\.\d+)?)\s+\[([A-Z]+)\s*\]\s+\[([^\]]+)\]\s*(.*)$`)

func classifyLogKind(level, msg string) string {
	switch strings.ToUpper(strings.TrimSpace(level)) {
	case "ERROR":
		return "error"
	case "WARN":
		return "warn"
	default:
		lower := strings.ToLower(msg)
		if strings.Contains(msg, "完成") ||
			strings.Contains(msg, "自动挂载/修复") ||
			strings.Contains(msg, "成功") ||
			strings.Contains(lower, " ok") ||
			strings.HasPrefix(lower, "installed ") ||
			strings.HasPrefix(lower, "added ") {
			return "ok"
		}
		return "info"
	}
}

// parseLogEntries parses structured app.log lines in newest-first order so the
// latest runtime events appear immediately at the top like macOS Console.
func parseLogEntries(raw string) []logEntry {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	lines := strings.Split(raw, "\n")
	entries := make([]logEntry, 0, len(lines))
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		if m := reLogLine.FindStringSubmatch(line); m != nil {
			fullTime := m[1]
			shortTime := fullTime
			if len(fullTime) > 5 {
				shortTime = fullTime[5:] // "MM-DD HH:MM:SS.mmm"
			}
			level := strings.TrimSpace(m[2])
			module := strings.TrimSpace(m[3])
			msg := strings.TrimSpace(m[4])
			entries = append(entries, logEntry{
				FullTime:  fullTime,
				ShortTime: shortTime,
				Level:     level,
				Kind:      classifyLogKind(level, msg),
				Module:    module,
				Message:   msg,
				Raw:       line,
			})
		} else {
			entries = append(entries, logEntry{
				Level:   "INFO",
				Kind:    "info",
				Module:  "raw",
				Message: line,
				Raw:     line,
			})
		}
	}
	return entries
}

func logKindVisual(kind string) (label string, fg, bg, rowTint ui.Color) {
	switch kind {
	case "error":
		return "ERROR", colDanger, colDangerSoft, ui.RGBA(248, 113, 113, 0.065)
	case "warn":
		return "WARN", colWarn, colWarnSoft, ui.RGBA(251, 191, 36, 0.055)
	case "ok":
		return "OK", colAccent, colAccentSoft, ui.Transparent
	default:
		return "INFO", colBlue, colBlueSoft, ui.Transparent
	}
}

func moduleTint(module string) (fg, bg ui.Color) {
	switch {
	case strings.HasPrefix(module, "vault"):
		return colPurple, colPurpleSoft
	case strings.HasPrefix(module, "scheduler"):
		return colBlue, colBlueSoft
	case strings.HasPrefix(module, "mount"), strings.HasPrefix(module, "install"):
		return colAccent, colAccentSoft
	case strings.HasPrefix(module, "agent"):
		return ui.Hex("#22d3ee"), ui.RGBA(6, 182, 212, 0.14)
	default:
		return colText2, colBgSubtle
	}
}

func (a *app) runtimeLogPanel(c *ui.Context) {
	if a.logLevelFilter == "" {
		a.logLevelFilter = "all"
	}
	if a.logListState == nil {
		a.logListState = &ui.ListState{}
	}

	entries := parseLogEntries(a.logText)
	cntErr, cntWarn, cntOK, cntInfo := 0, 0, 0, 0
	for _, e := range entries {
		switch e.Kind {
		case "error":
			cntErr++
		case "warn":
			cntWarn++
		case "ok":
			cntOK++
		default:
			cntInfo++
		}
	}

	q := strings.ToLower(strings.TrimSpace(a.logSearch))
	filtered := make([]logEntry, 0, len(entries))
	for _, e := range entries {
		if a.logLevelFilter != "all" && e.Kind != a.logLevelFilter {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Module+" "+e.Message+" "+e.Level+" "+e.FullTime), q) {
			continue
		}
		filtered = append(filtered, e)
	}

	if a.logSelected >= len(filtered) {
		a.logSelected = -1
	}

	ui.Column(c).FillWidth().Padding(16, 18).Gap(12).Radius(14).Background(colBgSurface).Border(1, colLine).InsetShadow(0, 1, 0, 0, colInsetHighlight).Children(func() {
		// Header: Title + Path + Action buttons
		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "运行与定时同步日志").FontSize(14.5).Bold().TextColor(colText1)
				logLoc := a.logPath
				if logLoc == "" {
					logLoc = filepath.Join(a.state.Root, "logs", "app.log")
				}
				ui.Text(c, logLoc+"（最新置顶 · 已脱敏）").FontSize(11.5).TextColor(colText3).SingleLine()
			})
			ui.Row(c).Gap(6).Shrink(0).Children(func() {
				if subtleButton(c, "log-refresh", "刷新日志", svgRefresh, a.busy).Clicked() {
					a.refreshLogs()
					a.message = "已刷新最新运行日志。"
				}
				if subtleButton(c, "log-copy", "复制全部", svgCopy, a.logText == "").Clicked() {
					a.copyText(a.logText)
					a.message = "已复制运行日志到剪贴板。"
				}
				if subtleButton(c, "log-open-dir", "打开目录", svgFolder, a.busy).Clicked() {
					dir := filepath.Join(a.state.Root, "logs")
					if a.logPath != "" {
						dir = filepath.Dir(a.logPath)
					}
					a.openFolder(dir)
				}
				if dangerGhostButton(c, "log-clear", "清空日志", a.busy || a.logText == "").Clicked() {
					a.work("清空运行日志", func() (any, error) { return nil, a.manager.ClearLogs() }, func(any) {
						a.refreshLogs()
						a.logSelected = -1
					})
				}
			})
		})

		// macOS Console-style level filter pills + search box
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			type levelPill struct {
				id, label string
				count     int
				dot       ui.Color
				hasDot    bool
			}
			pills := []levelPill{
				{id: "all", label: "全部", count: len(entries)},
				{id: "error", label: "错误", count: cntErr, dot: colDanger, hasDot: true},
				{id: "warn", label: "警告", count: cntWarn, dot: colWarn, hasDot: true},
				{id: "ok", label: "成功", count: cntOK, dot: colAccent, hasDot: true},
				{id: "info", label: "信息", count: cntInfo, dot: colBlue, hasDot: true},
			}
			ui.Row(c).Gap(4).Padding(3).Radius(10).Background(colBgSubtle).Border(1, colLine).AlignItems(ui.Center).Children(func() {
				for _, p := range pills {
					active := a.logLevelFilter == p.id
					btn := ui.ButtonBase(c.Key("log-lvl-"+p.id)).Label(p.label).Height(28).Padding(0, 10).Radius(7).Gap(5).AlignItems(ui.Center).Cursor(ui.CursorPointer).Transition(ui.ElementTransition{Duration: 140 * time.Millisecond, Colors: true})
					if active {
						btn.Background(colBgElevated).Border(1, colLineStrong)
					} else if btn.Hovered() {
						btn.Background(colBgHover)
					}
					btn.Children(func() {
						if p.hasDot {
							statusDot(c, p.dot, 6)
						}
						txtCol := colText2
						if active {
							txtCol = colText1
						}
						ui.Text(c, p.label).FontSize(12).FontWeight(500).TextColor(txtCol).SingleLine()
						ui.Text(c, fmt.Sprintf("%d", p.count)).FontSize(11).TextColor(colText3).SingleLine()
					})
					if btn.Clicked() {
						a.logLevelFilter = p.id
						a.logSelected = -1
					}
				}
			})
			ui.Spacer(c)
			ui.TextInput(c.Key("log-search"), &a.logSearch).Label("搜索日志").Placeholder("过滤模块、关键字…").Width(240)
		})

		// Console Table Container
		ui.Column(c).FillWidth().Radius(11).Background(colBgApp).Border(1, colLine).Clip().Children(func() {
			// Column header bar
			ui.Row(c).FillWidth().Height(30).Padding(0, 12).Gap(10).Background(colBgElevated).BorderWidth(0, 0, 1, 0).BorderColor(colLine).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "级别").Width(72).FontSize(11).Bold().TextColor(colText3).SingleLine()
				ui.Text(c, "时间").Width(134).FontSize(11).Bold().TextColor(colText3).SingleLine()
				ui.Text(c, "模块").Width(104).FontSize(11).Bold().TextColor(colText3).SingleLine()
				ui.Text(c, "消息").Grow(1).FontSize(11).Bold().TextColor(colText3).SingleLine()
			})

			if len(filtered) == 0 {
				ui.Column(c).FillWidth().Height(240).Center().Gap(6).Children(func() {
					if len(entries) == 0 {
						ui.Text(c, "暂无运行日志").FontSize(13.5).Bold().TextColor(colText2)
						ui.Text(c, "执行同步、安装、扫描或定时检查后将实时显示在这里。").FontSize(12).TextColor(colText3)
					} else {
						ui.Text(c, "当前筛选条件下没有匹配日志").FontSize(13.5).Bold().TextColor(colText2)
						if subtleButton(c, "log-reset-filter", "清除筛选", nil, false).Clicked() {
							a.logLevelFilter = "all"
							a.logSearch = ""
						}
					}
				})
			} else {
				a.logListState.Selected = &a.logSelected
				a.logListState.RowHeight = 34
				ui.List(c.Key("log-console-list"), a.logListState, len(filtered), func(i int) {
					e := filtered[i]
					lvlLabel, fg, bg, rowTint := logKindVisual(e.Kind)
					modFg, modBg := moduleTint(e.Module)
					selected := a.logSelected == i

					row := ui.Row(c.Key(fmt.Sprintf("log-r-%d", i))).FillWidth().Height(34).Padding(0, 12).Gap(10).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(255, 255, 255, 0.035)).Cursor(ui.CursorPointer)
					switch {
					case selected:
						row.Background(colAccentSoft)
					case row.Hovered():
						row.Background(colBgHover)
					case rowTint != ui.Transparent:
						row.Background(rowTint)
					case i%2 == 1:
						row.Background(ui.RGBA(255, 255, 255, 0.018))
					}

					row.Children(func() {
						// Level dot + colored badge
						ui.Row(c).Width(72).Shrink(0).AlignItems(ui.Center).Children(func() {
							ui.Row(c).Gap(5).Padding(2, 7).Radius(6).Background(bg).AlignItems(ui.Center).Children(func() {
								statusDot(c, fg, 6)
								ui.Text(c, lvlLabel).FontSize(10.5).Bold().TextColor(fg).SingleLine()
							})
						})

						// Timestamp
						ts := e.ShortTime
						if ts == "" {
							ts = "—"
						}
						ui.Text(c, ts).Width(134).Shrink(0).FontSize(11.5).TextColor(colText3).SingleLine()

						// Module badge
						ui.Row(c).Width(104).Shrink(0).AlignItems(ui.Center).Children(func() {
							ui.Row(c).Padding(2, 7).Radius(6).Background(modBg).AlignItems(ui.Center).Children(func() {
								ui.Text(c, e.Module).FontSize(11).FontWeight(500).TextColor(modFg).SingleLine()
							})
						})

						// Message text
						msgCol := colText1
						if e.Kind == "error" {
							msgCol = colDanger
						} else if e.Kind == "warn" {
							msgCol = colWarn
						}
						ui.Text(c, e.Message).Grow(1).MinWidth(0).FontSize(12.5).TextColor(msgCol).SingleLine()
					})
				}).FillWidth().Height(330)
			}
		})

		// macOS Console-style Detail Inspector for the selected entry (or newest entry)
		if len(filtered) > 0 {
			idx := a.logSelected
			if idx < 0 || idx >= len(filtered) {
				idx = 0
			}
			cur := filtered[idx]
			lvlLabel, fg, bg, _ := logKindVisual(cur.Kind)
			modFg, modBg := moduleTint(cur.Module)

			ui.Column(c.Key("log-detail-inspector")).FillWidth().Padding(12, 14).Gap(6).Radius(10).Background(colBgSubtle).Border(1, colLine).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Gap(5).Padding(2, 8).Radius(6).Background(bg).AlignItems(ui.Center).Children(func() {
						statusDot(c, fg, 6)
						ui.Text(c, lvlLabel).FontSize(10.5).Bold().TextColor(fg).SingleLine()
					})
					ui.Row(c).Padding(2, 8).Radius(6).Background(modBg).AlignItems(ui.Center).Children(func() {
						ui.Text(c, cur.Module).FontSize(11).FontWeight(500).TextColor(modFg).SingleLine()
					})
					if cur.FullTime != "" {
						ui.Text(c, cur.FullTime).FontSize(11.5).TextColor(colText3).SingleLine()
					}
					ui.Spacer(c)
					if ghostButton(c, "log-copy-one", "复制此条", svgCopy, false).Clicked() {
						a.copyText(cur.Raw)
						a.message = "已复制该条日志。"
					}
				})
				ui.Text(c, cur.Message).FontSize(12.5).TextColor(colText1)
			})
		}
	})
}
