//go:build js && wasm

package ui

import (
	"fmt"
	"html"
	"math"
	"path/filepath"
	"strings"
	"syscall/js"

	"github.com/realaaravdas/GitScrub/internal/provider"
	"github.com/realaaravdas/GitScrub/internal/replay"
)

type dragMode uint8

const (
	dragNone dragMode = iota
	dragScrub
	dragLeftHandle
	dragRightHandle
)

func (a *App) renderWaterfallCanvas() {
	canvas := byID("waterfall-canvas")
	if !canvas.Truthy() || a.engine == nil {
		return
	}

	rect := canvas.Call("getBoundingClientRect")
	w := rect.Get("width").Float()
	h := rect.Get("height").Float()
	if w <= 10 || h <= 10 {
		return
	}

	dpr := window.Get("devicePixelRatio").Float()
	if dpr < 1 {
		dpr = 1
	}

	targetW := int(math.Round(w * dpr))
	targetH := int(math.Round(h * dpr))
	if canvas.Get("width").Int() != targetW || canvas.Get("height").Int() != targetH {
		canvas.Set("width", targetW)
		canvas.Set("height", targetH)
	}

	ctx := canvas.Call("getContext", "2d")
	ctx.Call("save")
	ctx.Call("scale", dpr, dpr)

	isDark := getTheme() == "dark"
	bgColor := "#1e1e23"
	rulerTextColor := "#9ea4b0"
	gridColor := "rgba(255,255,255,0.08)"
	dimOverlay := "rgba(0,0,0,0.42)"
	if !isDark {
		bgColor = "#f0f0f5"
		rulerTextColor = "#5c626d"
		gridColor = "rgba(0,0,0,0.08)"
		dimOverlay = "rgba(255,255,255,0.58)"
	}

	// Background
	ctx.Set("fillStyle", bgColor)
	ctx.Call("fillRect", 0, 0, w, h)

	const rulerH = 22.0
	const padX = 8.0
	innerW := w - padX*2
	if innerW < 20 {
		innerW = 20
	}

	// Vertical grid lines & Chrome DevTools–style ruler ticks
	ticks := 8
	ctx.Set("font", `11px -apple-system, BlinkMacSystemFont, "SF Pro Text", sans-serif`)
	ctx.Set("textBaseline", "middle")
	ctx.Set("strokeStyle", gridColor)
	ctx.Set("lineWidth", 1)

	totalCommits := len(a.engine.Repo.Commits)
	for i := 0; i <= ticks; i++ {
		frac := float64(i) / float64(ticks)
		x := math.Floor(padX+frac*innerW) + 0.5
		ctx.Call("beginPath")
		ctx.Call("moveTo", x, 0)
		ctx.Call("lineTo", x, h)
		ctx.Call("stroke")

		if i > 0 && i < ticks {
			label := fmt.Sprintf("%.0f%%", frac*100)
			if totalCommits > 0 {
				cNum := int(math.Round(frac*float64(totalCommits-1))) + 1
				label = fmt.Sprintf("C%d · %.0f%%", cNum, frac*100)
			}
			ctx.Set("fillStyle", rulerTextColor)
			ctx.Call("fillText", label, x-22, rulerH/2)
		}
	}

	// Ruler bottom divider
	ctx.Set("strokeStyle", gridColor)
	ctx.Call("beginPath")
	ctx.Call("moveTo", 0, rulerH+0.5)
	ctx.Call("lineTo", w, rulerH+0.5)
	ctx.Call("stroke")

	// Draw stacked horizontal waterfall bars (DevTools Network overview style!)
	// Greedy lane packing places concurrent overlapping edits on distinct parallel lanes.
	const laneCount = 7
	lanesTop := rulerH + 7
	lanesH := h - lanesTop - 6
	laneStep := lanesH / float64(laneCount)
	barH := math.Max(3.5, math.Min(6.5, laneStep-2.5))

	var laneEnds [laneCount]float64
	mergeMarkers := make(map[int]float64)

	for _, ent := range a.engine.Entries {
		x1 := padX + ent.StartFrac*innerW
		x2 := padX + ent.EndFrac*innerW
		bw := math.Max(4.0, x2-x1)

		lane := 0
		found := false
		for l := 0; l < laneCount; l++ {
			if ent.StartFrac >= laneEnds[l]-0.0005 {
				lane = l
				found = true
				break
			}
		}
		if !found {
			bestEnd := laneEnds[0]
			for l := 1; l < laneCount; l++ {
				if laneEnds[l] < bestEnd {
					bestEnd = laneEnds[l]
					lane = l
				}
			}
		}
		laneEnds[lane] = ent.EndFrac
		y := lanesTop + float64(lane)*laneStep

		color := waterfallBarColor(ent)
		ctx.Set("fillStyle", color)
		ctx.Call("fillRect", x1, y, bw, barH)

		if ent.IsMerge || ent.IsRebase {
			if _, exists := mergeMarkers[ent.CommitIdx]; !exists {
				mergeMarkers[ent.CommitIdx] = x1
			}
		}

		// Highlight selected entry subtly
		if ent.ID == a.engine.SelectedEntry {
			ctx.Set("strokeStyle", "#ffffff")
			ctx.Set("lineWidth", 1)
			ctx.Call("strokeRect", x1-0.5, y-0.5, bw+1, barH+1)
		}
	}

	// Draw purple diamond milestone markers on the ruler for Merge / Rebase commits.
	for _, mx := range mergeMarkers {
		ctx.Set("fillStyle", "#af52de")
		ctx.Call("beginPath")
		ctx.Call("moveTo", mx, rulerH-5)
		ctx.Call("lineTo", mx+4, rulerH-1)
		ctx.Call("lineTo", mx, rulerH+3)
		ctx.Call("lineTo", mx-4, rulerH-1)
		ctx.Call("closePath")
		ctx.Call("fill")
	}

	// Dim regions outside selected zoom window [zoomStart, zoomEnd]
	zx1 := padX + a.zoomStart*innerW
	zx2 := padX + a.zoomEnd*innerW
	if a.zoomStart > 0.002 {
		ctx.Set("fillStyle", dimOverlay)
		ctx.Call("fillRect", padX, rulerH, zx1-padX, h-rulerH)
	}
	if a.zoomEnd < 0.998 {
		ctx.Set("fillStyle", dimOverlay)
		ctx.Call("fillRect", zx2, rulerH, (padX+innerW)-zx2, h-rulerH)
	}

	// Selected commit milestone line (coral/red line like DevTools load line)
	if a.engine.SelectedEntry >= 0 && a.engine.SelectedEntry < len(a.engine.Entries) {
		sel := a.engine.Entries[a.engine.SelectedEntry]
		sx := math.Floor(padX+sel.StartFrac*innerW) + 0.5
		ctx.Set("strokeStyle", "rgba(255, 107, 107, 0.85)")
		ctx.Set("lineWidth", 1.5)
		ctx.Call("beginPath")
		ctx.Call("moveTo", sx, rulerH)
		ctx.Call("lineTo", sx, h)
		ctx.Call("stroke")
	}

	// Current playhead vertical line (blue line like DevTools DOMContentLoaded)
	px := math.Floor(padX+a.engine.Progress*innerW) + 0.5
	ctx.Set("strokeStyle", "#5e9eff")
	ctx.Set("lineWidth", 2)
	ctx.Call("beginPath")
	ctx.Call("moveTo", px, 0)
	ctx.Call("lineTo", px, h)
	ctx.Call("stroke")

	// Playhead top cap pill
	ctx.Set("fillStyle", "#5e9eff")
	ctx.Call("fillRect", px-4, 0, 8, 5)

	// Hover crosshair
	if a.hoverFrac >= 0 && a.hoverFrac <= 1 {
		hx := math.Floor(padX+a.hoverFrac*innerW) + 0.5
		ctx.Set("strokeStyle", "rgba(180,180,195,0.45)")
		ctx.Set("lineWidth", 1)
		ctx.Call("beginPath")
		ctx.Call("moveTo", hx, rulerH)
		ctx.Call("lineTo", hx, h)
		ctx.Call("stroke")
	}

	// Left & right blue range selection handles (matching screenshot)
	drawRangeHandle(ctx, zx1, h)
	drawRangeHandle(ctx, zx2, h)

	ctx.Call("restore")
}

func drawRangeHandle(ctx js.Value, x, h float64) {
	hx := math.Floor(x) + 0.5
	ctx.Set("strokeStyle", "#1f8eed")
	ctx.Set("lineWidth", 2)
	ctx.Call("beginPath")
	ctx.Call("moveTo", hx, 0)
	ctx.Call("lineTo", hx, h)
	ctx.Call("stroke")

	// Grip pill on top ruler
	ctx.Set("fillStyle", "#1f8eed")
	ctx.Call("fillRect", hx-4, 2, 8, 16)
	ctx.Set("fillStyle", "#ffffff")
	ctx.Call("fillRect", hx-1, 6, 2, 8)
}

func waterfallBarColor(ent replay.TimelineEntry) string {
	switch ent.Status {
	case provider.StatusAdded:
		return "#34c759" // green
	case provider.StatusDeleted:
		return "#ff453a" // coral red
	}
	switch ent.Category {
	case provider.CatStyle:
		return "#af52de" // purple
	case provider.CatDocs:
		return "#8e8e93" // gray
	case provider.CatConfig:
		return "#ff9f0a" // orange
	default:
		return "#3b82f6" // DevTools blue
	}
}

func (a *App) renderTimelineTable() {
	tbody := byID("devtools-tbody")
	if !tbody.Truthy() || a.engine == nil {
		return
	}

	search := strings.ToLower(strings.TrimSpace(a.timelineFilterText))
	span := a.zoomEnd - a.zoomStart
	if span < 0.01 {
		span = 0.01
	}

	var b strings.Builder
	visibleCount := 0

	for _, ent := range a.engine.Entries {
		// Filter by selected zoom range
		if ent.EndFrac < a.zoomStart-0.0001 || ent.StartFrac > a.zoomEnd+0.0001 {
			continue
		}
		// Filter by status / merge pill
		if a.timelineStatusFilter == "merges" {
			if !ent.IsMerge && !ent.IsRebase && !ent.Concurrent {
				continue
			}
		} else if a.timelineStatusFilter != "all" && string(ent.Status) != a.timelineStatusFilter {
			continue
		}
		// Filter by search text
		if search != "" {
			if !strings.Contains(strings.ToLower(ent.File), search) &&
				!strings.Contains(strings.ToLower(ent.Author), search) &&
				!strings.Contains(strings.ToLower(ent.Message), search) &&
				!strings.Contains(strings.ToLower(ent.ShortSHA), search) {
				continue
			}
		}

		visibleCount++
		selCls := ""
		if ent.ID == a.engine.SelectedEntry {
			selCls = ` class="selected"`
		}

		relStart := ((ent.StartFrac - a.zoomStart) / span) * 100
		relWidth := ((ent.EndFrac - ent.StartFrac) / span) * 100
		if relStart < 0 {
			relStart = 0
		}
		if relStart > 97 {
			relStart = 97
		}
		if relWidth < 2 {
			relWidth = 2
		}
		if relStart+relWidth > 100 {
			relWidth = 100 - relStart
		}

		baseName := filepath.Base(ent.File)
		statusCls := "status-" + string(ent.Status)
		barCol := waterfallBarColor(ent)
		deltaStr := fmt.Sprintf("+%d / -%d", ent.Additions, ent.Deletions)
		tagHTML := ""
		if ent.IsMerge {
			tagHTML = `<span class="meta-tag tag-merge">merge</span>`
		} else if ent.IsRebase {
			tagHTML = `<span class="meta-tag tag-rebase">rebase</span>`
		} else if ent.Concurrent {
			tagHTML = `<span class="meta-tag tag-concurrent">parallel</span>`
		}

		fmt.Fprintf(&b,
			`<tr%s data-entry-id="%d" title="%s — %s">`+
				`<td><span class="mono" style="font-weight:600;">%s</span> %s <span style="color:var(--text-muted);font-size:10.5px;">%s</span></td>`+
				`<td><span class="status-badge %s">%s</span></td>`+
				`<td style="color:var(--text-secondary);">%s</td>`+
				`<td><span style="display:inline-flex;align-items:center;gap:5px;"><span class="author-dot" style="background:%s;"></span>%s</span></td>`+
				`<td class="mono" style="color:var(--text-secondary);">%s</td>`+
				`<td><div class="mini-waterfall-track"><div class="mini-waterfall-bar" style="left:%.2f%%;width:%.2f%%;background:%s;"></div></div></td>`+
				`</tr>`,
			selCls,
			ent.ID,
			html.EscapeString(ent.ShortSHA),
			html.EscapeString(ent.Message),
			html.EscapeString(baseName),
			tagHTML,
			html.EscapeString(ent.File),
			statusCls,
			html.EscapeString(string(ent.Status)),
			html.EscapeString(string(ent.Category)),
			html.EscapeString(ent.Color),
			html.EscapeString(ent.Author),
			html.EscapeString(deltaStr),
			relStart,
			relWidth,
			barCol,
		)
	}

	if visibleCount == 0 {
		b.WriteString(`<tr><td colspan="6" style="text-align:center;padding:18px;color:var(--text-muted);">No edits match the current timeline window or filter.</td></tr>`)
	}

	setHTML(tbody, b.String())

	if summary := byID("timeline-range-label"); summary.Truthy() {
		setText(summary, fmt.Sprintf("%.0f%% – %.0f%% · %d edits", a.zoomStart*100, a.zoomEnd*100, visibleCount))
	}
}

func (a *App) bindWaterfallInteractions() {
	canvas := byID("waterfall-canvas")
	if !canvas.Truthy() {
		return
	}

	fracFromEvent := func(ev js.Value) (float64, float64) {
		rect := canvas.Call("getBoundingClientRect")
		w := rect.Get("width").Float()
		padX := 8.0
		innerW := w - padX*2
		if innerW <= 1 {
			innerW = 1
		}
		x := ev.Get("clientX").Float() - rect.Get("left").Float()
		frac := (x - padX) / innerW
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		return frac, x
	}

	addEvent(canvas, "mousedown", func(ev js.Value) {
		frac, x := fracFromEvent(ev)
		rect := canvas.Call("getBoundingClientRect")
		w := rect.Get("width").Float()
		padX := 8.0
		innerW := w - padX*2
		zx1 := padX + a.zoomStart*innerW
		zx2 := padX + a.zoomEnd*innerW

		if math.Abs(x-zx1) <= 9 {
			a.waterfallDrag = dragLeftHandle
		} else if math.Abs(x-zx2) <= 9 {
			a.waterfallDrag = dragRightHandle
		} else {
			a.waterfallDrag = dragScrub
			a.engine.Playing = false
			a.engine.SeekToProgress(frac)
			a.refreshWorkspaceUI()
		}
	})

	addEvent(window, "mousemove", func(ev js.Value) {
		if a.view != viewWorkspace || a.engine == nil {
			return
		}
		if a.waterfallDrag != dragNone {
			frac, _ := fracFromEvent(ev)
			switch a.waterfallDrag {
			case dragScrub:
				a.engine.SeekToProgress(frac)
				a.refreshWorkspaceUI()
			case dragLeftHandle:
				if frac > a.zoomEnd-0.04 {
					frac = a.zoomEnd - 0.04
				}
				if frac < 0 {
					frac = 0
				}
				a.zoomStart = frac
				a.renderWaterfallCanvas()
				a.renderTimelineTable()
			case dragRightHandle:
				if frac < a.zoomStart+0.04 {
					frac = a.zoomStart + 0.04
				}
				if frac > 1 {
					frac = 1
				}
				a.zoomEnd = frac
				a.renderWaterfallCanvas()
				a.renderTimelineTable()
			}
		}
	})

	addEvent(window, "mouseup", func(ev js.Value) {
		a.waterfallDrag = dragNone
	})

	addEvent(canvas, "mousemove", func(ev js.Value) {
		if a.engine == nil {
			return
		}
		frac, x := fracFromEvent(ev)
		a.hoverFrac = frac
		a.updateWaterfallTooltip(frac, x)
		a.renderWaterfallCanvas()
	})

	addEvent(canvas, "mouseleave", func(ev js.Value) {
		a.hoverFrac = -1
		if tip := byID("waterfall-tooltip"); tip.Truthy() {
			tip.Get("style").Set("display", "none")
		}
		a.renderWaterfallCanvas()
	})

	addEvent(canvas, "dblclick", func(ev js.Value) {
		a.zoomStart = 0
		a.zoomEnd = 1
		a.renderWaterfallCanvas()
		a.renderTimelineTable()
	})
}

func (a *App) updateWaterfallTooltip(frac, mouseX float64) {
	tip := byID("waterfall-tooltip")
	if !tip.Truthy() || a.engine == nil || len(a.engine.Entries) == 0 {
		return
	}

	var matched *replay.TimelineEntry
	for i := range a.engine.Entries {
		ent := &a.engine.Entries[i]
		if frac >= ent.StartFrac && frac <= ent.EndFrac {
			matched = ent
			break
		}
	}
	if matched == nil {
		// Closest entry
		bestDist := 2.0
		for i := range a.engine.Entries {
			ent := &a.engine.Entries[i]
			mid := (ent.StartFrac + ent.EndFrac) / 2
			d := math.Abs(frac - mid)
			if d < bestDist {
				bestDist = d
				matched = ent
			}
		}
	}
	if matched == nil {
		tip.Get("style").Set("display", "none")
		return
	}

	setHTML(tip, fmt.Sprintf(
		`<div style="display:flex;align-items:center;gap:6px;margin-bottom:2px;">`+
			`<span class="author-dot" style="background:%s;"></span>`+
			`<strong>%s</strong> <span class="mono" style="color:var(--text-muted);">%s</span>`+
			`</div>`+
			`<div class="mono" style="font-size:10.5px;">%s <span style="color:var(--green);">+%d</span> <span style="color:var(--red);">-%d</span></div>`+
			`<div style="color:var(--text-secondary);max-width:260px;overflow:hidden;text-overflow:ellipsis;">%s</div>`,
		html.EscapeString(matched.Color),
		html.EscapeString(matched.Author),
		html.EscapeString(matched.ShortSHA),
		html.EscapeString(matched.File),
		matched.Additions,
		matched.Deletions,
		html.EscapeString(matched.Message),
	))
	tip.Get("style").Set("display", "block")
	leftPx := mouseX + 12
	if leftPx > 480 {
		leftPx = mouseX - 240
		if leftPx < 8 {
			leftPx = 8
		}
	}
	tip.Get("style").Set("left", fmt.Sprintf("%.0fpx", leftPx))
}
