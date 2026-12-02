package desktop

import (
	"hash/fnv"
	"time"

	"fastskills/internal/branding"
	"github.com/egoist/mygo/ui"
)

// Obsidian Dark + Electric Lime (#ABEE68) design tokens matching Concept B.
var (
	colBgApp          = ui.Hex("#090a0d")
	colBgSidebar      = ui.Hex("#0e1015")
	colBgSurface      = ui.Hex("#12151c")
	colBgElevated     = ui.Hex("#181c26")
	colBgSubtle       = ui.RGBA(255, 255, 255, 0.04)
	colBgHover        = ui.RGBA(255, 255, 255, 0.06)
	colBgActive       = ui.RGBA(255, 255, 255, 0.095)
	colLine           = ui.RGBA(255, 255, 255, 0.075)
	colLineStrong     = ui.RGBA(255, 255, 255, 0.14)
	colInsetHighlight = ui.RGBA(255, 255, 255, 0.06)
	colBackdrop       = ui.RGBA(0, 0, 0, 0.64)

	colText1 = ui.Hex("#f3f5f8")
	colText2 = ui.Hex("#9ba3b4")
	colText3 = ui.Hex("#636b7c")

	colAccent        = ui.Hex("#abee68")
	colAccentHover   = ui.Hex("#9be453")
	colAccentPressed = ui.Hex("#87d43f")
	colAccentFg      = ui.Hex("#0e1905")
	colAccentSoft    = ui.RGBA(171, 238, 104, 0.13)
	colAccentBorder  = ui.RGBA(171, 238, 104, 0.32)

	colWarn       = ui.Hex("#fbbf24")
	colWarnSoft   = ui.RGBA(251, 191, 36, 0.13)
	colWarnBorder = ui.RGBA(251, 191, 36, 0.28)

	colDanger       = ui.Hex("#f87171")
	colDangerSoft   = ui.RGBA(248, 113, 113, 0.13)
	colDangerBorder = ui.RGBA(248, 113, 113, 0.30)

	colBlue         = ui.Hex("#60a5fa")
	colBlueSoft     = ui.RGBA(96, 165, 250, 0.14)
	colBlueBorder   = ui.RGBA(96, 165, 250, 0.32)
	colPurple       = ui.Hex("#b794f6")
	colPurpleSoft   = ui.RGBA(167, 139, 250, 0.14)
	colPurpleBorder = ui.RGBA(167, 139, 250, 0.32)
)

type iconTint struct {
	fg, bg ui.Color
	svg    *ui.SVG
}

var (
	svgLink         = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>`)
	svgGrid         = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1.8"/><rect x="14" y="3" width="7" height="7" rx="1.8"/><rect x="3" y="14" width="7" height="7" rx="1.8"/><rect x="14" y="14" width="7" height="7" rx="1.8"/></svg>`)
	svgBranch       = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="6" y1="3" x2="6" y2="15"/><circle cx="18" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M18 9a9 9 0 0 1-9 9"/></svg>`)
	svgCPU          = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="4" width="16" height="16" rx="2.5"/><rect x="9" y="9" width="6" height="6" rx="1"/><path d="M9 1v3M15 1v3M9 20v3M15 20v3M20 9h3M20 14h3M1 9h3M1 14h3"/></svg>`)
	svgClock        = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/></svg>`)
	svgSliders      = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><line x1="4" y1="21" x2="4" y2="14"/><line x1="4" y1="10" x2="4" y2="3"/><line x1="12" y1="21" x2="12" y2="12"/><line x1="12" y1="8" x2="12" y2="3"/><line x1="20" y1="21" x2="20" y2="16"/><line x1="20" y1="12" x2="20" y2="3"/><line x1="2" y1="14" x2="6" y2="14"/><line x1="10" y1="8" x2="14" y2="8"/><line x1="18" y1="16" x2="22" y2="16"/></svg>`)
	svgSearch       = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"><circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/></svg>`)
	svgPlus         = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>`)
	svgRefresh      = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>`)
	svgCheck        = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>`)
	svgUp           = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V5"/><path d="m5 12 7-7 7 7"/></svg>`)
	svgLock         = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg>`)
	svgFolder       = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`)
	svgClose        = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg>`)
	svgRadar        = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="4.5"/><path d="M12 12 18.5 5.5"/></svg>`)
	svgAlert        = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M12 8v5"/><circle cx="12" cy="16.5" r="0.6" fill="currentColor"/></svg>`)
	svgCode         = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m8 9-4 3 4 3"/><path d="m16 9 4 3-4 3"/><path d="m13 5-2 14"/></svg>`)
	svgSpark        = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m12 3 2.4 6.6L21 12l-6.6 2.4L12 21l-2.4-6.6L3 12l6.6-2.4Z"/></svg>`)
	svgGlobe        = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18"/><path d="M12 3a13 13 0 0 1 0 18 13 13 0 0 1 0-18z"/></svg>`)
	svgDoc          = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="M8 13h8M8 17h5"/></svg>`)
	svgCloud        = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/></svg>`)
	svgDown         = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14"/><path d="m19 12-7 7-7-7"/></svg>`)
	svgKey          = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="7.5" cy="15.5" r="5.5"/><path d="m21 2-9.6 9.6"/><path d="m15.5 7.5 3 3L22 7l-3-3"/></svg>`)
	svgCopy         = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>`)
	svgPanelClose   = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2.5"/><path d="M9 3v18"/><path d="m16 9-3 3 3 3"/></svg>`)
	svgPanelOpen    = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2.5"/><path d="M9 3v18"/><path d="m14 9 3 3-3 3"/></svg>`)
	svgChevronDown  = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`)
	svgChevronRight = mustSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`)
)

func mustSVG(data string) *ui.SVG { return ui.MustParseSVG([]byte(data)) }

var appBadgeBitmap = func() *ui.Bitmap {
	bmp, err := ui.DecodeBitmapScaled(branding.BadgePNG(), 128)
	if err != nil {
		return nil
	}
	return bmp
}()

func theme() *ui.Theme {
	t := ui.DarkTheme()
	t.Dark = true
	t.Background = colBgApp
	t.Surface = colBgElevated
	t.SurfaceHover = ui.Hex("#202634")
	t.SurfacePressed = ui.Hex("#262d3d")
	t.Border = colLineStrong
	t.Text = colText1
	t.TextMuted = colText2
	t.Accent = colAccent
	t.AccentHover = colAccentHover
	t.AccentPressed = colAccentPressed
	t.AccentText = colAccentFg
	t.InactiveAccent = colAccent
	t.Success = colAccent
	t.Warning = colWarn
	t.Danger = colDanger
	t.Focus = colAccent
	t.Selection = ui.RGBA(171, 238, 104, 0.24)
	t.Scrollbar = ui.RGBA(255, 255, 255, 0.16)
	t.ScrollbarWidth = 6
	t.FontSize = 13.5
	t.Radius = 8
	t.Spacing = 4
	t.FocusRingWidth = 2
	return t
}

func skillVisual(name string) iconTint {
	palette := []iconTint{
		{fg: ui.Hex("#a78bfa"), bg: ui.RGBA(139, 92, 246, 0.14), svg: svgCode},
		{fg: ui.Hex("#60a5fa"), bg: ui.RGBA(59, 130, 246, 0.14), svg: svgSpark},
		{fg: ui.Hex("#22d3ee"), bg: ui.RGBA(6, 182, 212, 0.14), svg: svgGlobe},
		{fg: colAccent, bg: colAccentSoft, svg: svgLink},
		{fg: colWarn, bg: colWarnSoft, svg: svgBranch},
		{fg: ui.Hex("#fb7185"), bg: ui.RGBA(244, 63, 94, 0.14), svg: svgDoc},
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return palette[int(h.Sum32())%len(palette)]
}

func skillIconBox(c *ui.Context, name string, size float32) {
	v := skillVisual(name)
	ui.Row(c).Size(size, size).Radius(9).Background(v.bg).Center().Shrink(0).Children(func() {
		ui.Icon(c, v.svg).Size(size*0.5, size*0.5).TextColor(v.fg)
	})
}

func statusDot(c *ui.Context, color ui.Color, size float32) {
	ui.Box(c).Size(size, size).Radius(size / 2).Background(color).Shrink(0)
}

type tabOption struct {
	id    string
	label string
	badge string
	warn  bool
}

// segmentedTabs renders a clean horizontal tab bar for splitting dense pages into focused sections.
func segmentedTabs(c *ui.Context, groupKey string, current *string, items []tabOption) {
	ui.Row(c.Key(groupKey)).Gap(4).Padding(4).Radius(11).Background(colBgSubtle).Border(1, colLine).AlignItems(ui.Center).Children(func() {
		for _, item := range items {
			active := *current == item.id
			btn := ui.ButtonBase(c.Key(groupKey+"-"+item.id)).Label(item.label).Height(30).Padding(0, 13).Radius(8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Transition(ui.ElementTransition{Duration: 150 * time.Millisecond, Colors: true})
			if active {
				btn.Background(colBgElevated).Border(1, colLineStrong).InsetShadow(0, 1, 0, 0, colInsetHighlight)
			} else if btn.Hovered() {
				btn.Background(colBgHover)
			}
			btn.Children(func() {
				txtCol := colText2
				if active {
					txtCol = colText1
				}
				ui.Text(c, item.label).FontSize(12.5).FontWeight(500).TextColor(txtCol).SingleLine()
				if item.badge != "" {
					bg, fg := colBgSubtle, colText3
					if item.warn {
						bg, fg = colWarnSoft, colWarn
					} else if active {
						bg, fg = colAccentSoft, colAccent
					}
					ui.Row(c).Padding(1, 6).Radius(99).Background(bg).Center().Children(func() {
						ui.Text(c, item.badge).FontSize(10.5).Bold().TextColor(fg).SingleLine()
					})
				}
			})
			if btn.Clicked() {
				*current = item.id
			}
		}
	})
}

func statusPill(c *ui.Context, label string, icon *ui.SVG, fg, bg ui.Color) {
	ui.Row(c).Gap(5).Padding(3, 9).Radius(99).Background(bg).AlignItems(ui.Center).Shrink(0).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(12, 12).TextColor(fg)
		}
		ui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(fg).SingleLine()
	})
}

func sourceStatusPill(c *ui.Context, st string, pinned bool) {
	if pinned {
		statusPill(c, "固定版本", svgLock, colText2, colBgSubtle)
		return
	}
	switch st {
	case "up-to-date", "updated":
		statusPill(c, status(st), svgCheck, colAccent, colAccentSoft)
	case "update-available":
		statusPill(c, "有更新", svgUp, colWarn, colWarnSoft)
	case "error", "diverged":
		statusPill(c, status(st), svgAlert, colDanger, colDangerSoft)
	default:
		statusPill(c, status(st), svgFolder, colText2, colBgSubtle)
	}
}

func limeButton(c *ui.Context, key, label string, icon *ui.SVG, disabled bool) ui.Element {
	return limeLoadingButton(c, key, label, label, icon, false, disabled)
}

func limeLoadingButton(c *ui.Context, key, label, busyLabel string, icon *ui.SVG, loading, disabled bool) ui.Element {
	showLabel := label
	if loading && busyLabel != "" {
		showLabel = busyLabel
	}
	el := ui.ButtonBase(c.Key(key)).Label(showLabel).Disabled(disabled || loading).Height(32).Padding(0, 13).Radius(8).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer).Transition(ui.ElementTransition{Duration: 140 * time.Millisecond, Colors: true})
	bg := colAccent
	if el.Hovered() && !disabled && !loading {
		bg = colAccentHover
	}
	el.Background(bg).Children(func() {
		if loading {
			ui.Spinner(c).Size(14, 14).TextColor(colAccentFg)
		} else if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(colAccentFg)
		}
		ui.Text(c, showLabel).FontSize(13).Bold().TextColor(colAccentFg).SingleLine()
	})
	return el
}

func subtleButton(c *ui.Context, key, label string, icon *ui.SVG, disabled bool) ui.Element {
	el := ui.ButtonBase(c.Key(key)).Label(label).Disabled(disabled).Height(32).Padding(0, 12).Radius(8).Gap(6).AlignItems(ui.Center).Border(1, colLineStrong).Cursor(ui.CursorPointer).Transition(ui.ElementTransition{Duration: 140 * time.Millisecond, Colors: true})
	bg := colBgSurface
	if el.Hovered() && !disabled {
		bg = colBgHover
	}
	el.Background(bg).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(colText2)
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(colText1).SingleLine()
	})
	return el
}

func warnButton(c *ui.Context, key, label string, icon *ui.SVG, disabled bool) ui.Element {
	el := ui.ButtonBase(c.Key(key)).Label(label).Disabled(disabled).Height(28).Padding(0, 10).Radius(7).Gap(5).AlignItems(ui.Center).Border(1, colWarnBorder).Cursor(ui.CursorPointer)
	bg := colWarnSoft
	if el.Hovered() && !disabled {
		bg = ui.RGBA(251, 191, 36, 0.2)
	}
	el.Background(bg).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(12, 12).TextColor(colWarn)
		}
		ui.Text(c, label).FontSize(12).Bold().TextColor(colWarn).SingleLine()
	})
	return el
}

func ghostButton(c *ui.Context, key, label string, icon *ui.SVG, disabled bool) ui.Element {
	el := ui.ButtonBase(c.Key(key)).Label(label).Disabled(disabled).Height(30).Padding(0, 10).Radius(7).Gap(6).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if el.Hovered() && !disabled {
		el.Background(colBgHover)
	}
	el.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(14, 14).TextColor(colText2)
		}
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(colText2).SingleLine()
	})
	return el
}

func dangerGhostButton(c *ui.Context, key, label string, disabled bool) ui.Element {
	el := ui.ButtonBase(c.Key(key)).Label(label).Disabled(disabled).Height(28).Padding(0, 10).Radius(7).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if el.Hovered() && !disabled {
		el.Background(colDangerSoft)
	}
	el.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(colDanger).SingleLine()
	})
	return el
}

func blueButton(c *ui.Context, key, label string, icon *ui.SVG, disabled bool) ui.Element {
	el := ui.ButtonBase(c.Key(key)).Label(label).Disabled(disabled).Height(28).Padding(0, 10).Radius(7).Gap(5).AlignItems(ui.Center).Border(1, colBlueBorder).Cursor(ui.CursorPointer)
	bg := colBlueSoft
	if el.Hovered() && !disabled {
		bg = ui.RGBA(96, 165, 250, 0.22)
	}
	el.Background(bg).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(12, 12).TextColor(colBlue)
		}
		ui.Text(c, label).FontSize(12).Bold().TextColor(colBlue).SingleLine()
	})
	return el
}

func dangerButton(c *ui.Context, key, label string, icon *ui.SVG, disabled bool) ui.Element {
	el := ui.ButtonBase(c.Key(key)).Label(label).Disabled(disabled).Height(28).Padding(0, 10).Radius(7).Gap(5).AlignItems(ui.Center).Border(1, colDangerBorder).Cursor(ui.CursorPointer)
	bg := colDangerSoft
	if el.Hovered() && !disabled {
		bg = ui.RGBA(248, 113, 113, 0.22)
	}
	el.Background(bg).Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(12, 12).TextColor(colDanger)
		}
		ui.Text(c, label).FontSize(12).Bold().TextColor(colDanger).SingleLine()
	})
	return el
}

func agentMonogram(name, id string) string {
	switch id {
	case "claude":
		return "CC"
	case "codex":
		return "CX"
	case "antigravity":
		return "AG"
	case "antigravity-cli":
		return "AC"
	case "qoder":
		return "QD"
	case "codex-plus":
		return "C+"
	case "kiro":
		return "KR"
	case "cursor":
		return "CU"
	case "trae":
		return "TR"
	case "windsurf":
		return "WS"
	case "copilot":
		return "CP"
	case "factory":
		return "FD"
	case "gemini-cli":
		return "GM"
	case "opencode":
		return "OC"
	case "cline":
		return "CL"
	case "roo":
		return "RO"
	case "goose":
		return "GS"
	}
	r := []rune(name)
	if len(r) >= 2 {
		return string(r[:2])
	}
	if len(r) == 1 {
		return string(r)
	}
	return "AG"
}

func shortAgentName(name, id string) string {
	switch id {
	case "claude":
		return "Claude"
	case "codex":
		return "Codex"
	case "antigravity":
		return "AGY"
	case "antigravity-cli":
		return "AGY CLI"
	case "qoder":
		return "Qoder"
	case "kiro":
		return "Kiro"
	case "cursor":
		return "Cursor"
	case "trae":
		return "Trae"
	case "windsurf":
		return "Windsurf"
	case "copilot":
		return "Copilot"
	case "factory":
		return "Factory"
	case "gemini-cli":
		return "Gemini"
	case "opencode":
		return "OpenCode"
	case "cline":
		return "Cline"
	case "roo":
		return "Roo"
	case "goose":
		return "Goose"
	case "codex-plus":
		return "Codex+"
	}
	if name == "Claude Code" {
		return "Claude"
	}
	return name
}
