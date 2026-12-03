//go:build js && wasm

package ui

import (
	"fmt"
	"html"
	"path/filepath"
	"strings"

	"github.com/realaaravdas/GitScrub/internal/highlight"
	"github.com/realaaravdas/GitScrub/internal/replay"
)

const codeLineHeightPx = 21.0

func (a *App) renderEditor() {
	if a.engine == nil {
		return
	}

	// Render breadcrumb & active authors header.
	bc := byID("editor-breadcrumb")
	if bc.Truthy() {
		if a.engine.ActiveFile == "" {
			setHTML(bc, `<span class="breadcrumb-file">Select a file to inspect</span>`)
		} else {
			parts := strings.Split(a.engine.ActiveFile, "/")
			var sb strings.Builder
			for i, p := range parts {
				if i > 0 {
					sb.WriteString(`<span style="opacity:0.45;">/</span>`)
				}
				if i == len(parts)-1 {
					fmt.Fprintf(&sb, `<span class="breadcrumb-file">%s</span>`, html.EscapeString(p))
				} else {
					fmt.Fprintf(&sb, `<span>%s</span>`, html.EscapeString(p))
				}
			}
			setHTML(bc, sb.String())
		}
	}

	// Active editors pills (shows concurrent multi-author editing across files!)
	activeEd := byID("active-editors")
	if activeEd.Truthy() {
		allCursors := a.engine.AllActiveCursors()
		var sb strings.Builder
		if len(allCursors) >= 2 {
			badgeText := fmt.Sprintf("%d editing", len(allCursors))
			if a.engine.CurrentCommit >= 0 && a.engine.CurrentCommit < len(a.engine.Repo.Commits) {
				cc := a.engine.Repo.Commits[a.engine.CurrentCommit]
				if cc.IsMerge {
					badgeText = "Merge · 2+ editing"
				} else if cc.IsRebase {
					badgeText = "Rebase · 2+ editing"
				}
			}
			fmt.Fprintf(&sb, `<span class="concurrent-badge">%s %s</span>`, iconMerge, html.EscapeString(badgeText))
		}
		for _, c := range allCursors {
			base := filepath.Base(c.File)
			fmt.Fprintf(&sb,
				`<button class="editor-author-chip" data-jump-file="%s" style="background:%s;" title="Jump to %s (%s)">%s · %s:%d</button>`,
				html.EscapeString(c.File),
				html.EscapeString(c.Color),
				html.EscapeString(c.Author),
				html.EscapeString(c.File),
				html.EscapeString(firstName(c.Author)),
				html.EscapeString(base),
				c.TargetLine,
			)
		}
		setHTML(activeEd, sb.String())
	}

	codeEl := byID("code-lines")
	if !codeEl.Truthy() {
		return
	}

	file := a.engine.ActiveFile
	if file == "" {
		setHTML(codeEl, `<div class="editor-empty"><div>Press <strong>Play</strong> or click any file on the left to start exploring.</div></div>`)
		a.renderCursorsOnly()
		return
	}

	if a.fetchingFile == file {
		setHTML(codeEl, fmt.Sprintf(`<div class="editor-empty"><div class="boot-spinner"></div><div>Fetching <span class="mono">%s</span>…</div></div>`, html.EscapeString(file)))
		a.renderCursorsOnly()
		return
	}

	lines, ok := a.engine.GetFileLines(file)
	if !ok {
		setHTML(codeEl, fmt.Sprintf(`<div class="editor-empty"><div>File <span class="mono">%s</span> has not been created yet at this point in the timeline.</div></div>`, html.EscapeString(file)))
		a.renderCursorsOnly()
		return
	}

	highlighted := highlight.HighlightLines(file, lines)
	fileHL := a.engine.LineHighlights[file]

	var b strings.Builder
	b.Grow(len(lines) * 96)
	for i, markup := range highlighted {
		lineNum := i + 1
		hlClass := ""
		if fileHL != nil {
			if hl, has := fileHL[lineNum]; has {
				if hl.Kind == replay.HighlightInsert {
					hlClass = " hl-insert"
				} else if hl.Kind == replay.HighlightDelete {
					hlClass = " hl-delete"
				}
			}
		}
		if markup == "" {
			markup = " "
		}
		fmt.Fprintf(&b,
			`<div class="code-line%s"><span class="line-num">%d</span><span class="line-gutter"></span><span class="line-content">%s</span></div>`,
			hlClass,
			lineNum,
			markup,
		)
	}

	setHTML(codeEl, b.String())
	a.measureCharWidth()
	a.renderCursorsOnly()
}

func (a *App) renderCursorsOnly() {
	layer := byID("cursor-layer")
	if !layer.Truthy() || a.engine == nil {
		return
	}

	cursors := a.engine.ActiveCursorsForFile(a.engine.ActiveFile)
	if len(cursors) == 0 {
		setHTML(layer, "")
		return
	}

	cw := a.charWidth
	if cw <= 0 {
		cw = 7.5
	}

	viewW := 700.0
	if scrollEl := byID("editor-scroll"); scrollEl.Truthy() {
		if w := scrollEl.Get("clientWidth").Float(); w > 120 {
			viewW = w - 90.0
		}
	}

	lines, _ := a.engine.GetFileLines(a.engine.ActiveFile)

	var b strings.Builder
	for _, c := range cursors {
		// Render highlight-and-drag or paste selection block behind the caret when active.
		if c.Selection != nil && c.Selection.StartLine > 0 && c.Selection.EndLine >= c.Selection.StartLine {
			selTop := float64(c.Selection.StartLine-1) * codeLineHeightPx
			lineSpan := c.Selection.EndLine - c.Selection.StartLine + 1
			selH := float64(lineSpan) * codeLineHeightPx
			maxCols := 28
			for ln := c.Selection.StartLine; ln <= c.Selection.EndLine; ln++ {
				if ln-1 >= 0 && ln-1 < len(lines) {
					n := len([]rune(lines[ln-1]))
					if n > maxCols {
						maxCols = n
					}
				}
			}
			if c.Selection.EndCol > maxCols {
				maxCols = c.Selection.EndCol
			}
			selW := float64(maxCols)*cw + 16.0
			if selW < 180 {
				selW = 180
			}
			selCls := "sim-selection sel-" + c.Selection.Mode
			styleColor := ""
			if c.Selection.Mode == "select" {
				styleColor = fmt.Sprintf("border-color:%s;", html.EscapeString(c.Color))
			}
			fmt.Fprintf(&b,
				`<div class="%s" style="top:%.2fpx;left:0;width:%.2fpx;height:%.2fpx;%s"></div>`,
				selCls, selTop, selW, selH, styleColor,
			)
		}

		x := c.VisualCol * cw
		y := (c.VisualLine - 1.0) * codeLineHeightPx
		if y < 0 {
			y = 0
		}
		if x < 0 {
			x = 0
		}
		actionLabel := c.Action
		if actionLabel == "" {
			actionLabel = "editing"
		}
		labelCls := "sim-label"
		if x > viewW-145 {
			labelCls = "sim-label flip-left"
		}
		fmt.Fprintf(&b,
			`<div class="sim-cursor" style="transform:translate3d(%.2fpx, %.2fpx, 0);">`+
				`<div class="sim-caret" style="background:%s;"><div class="sim-caret-glow" style="background:%s;"></div></div>`+
				`<div class="%s" style="background:%s;"><span>%s</span><span class="sim-action">%s</span></div>`+
				`</div>`,
			x, y,
			html.EscapeString(c.Color),
			html.EscapeString(c.Color),
			labelCls,
			html.EscapeString(c.Color),
			html.EscapeString(firstName(c.Author)),
			html.EscapeString(actionLabel),
		)
	}
	setHTML(layer, b.String())

	// Auto-scroll editor smoothly to follow primary active cursor when playing.
	if a.engine.FollowCursor && a.engine.Playing && len(cursors) > 0 {
		a.ensureCursorVisible(cursors[0])
	}
}

func (a *App) ensureCursorVisible(c *replay.CursorState) {
	scrollEl := byID("editor-scroll")
	if !scrollEl.Truthy() {
		return
	}
	targetY := (c.VisualLine - 1.0) * codeLineHeightPx
	scrollTop := scrollEl.Get("scrollTop").Float()
	clientH := scrollEl.Get("clientHeight").Float()
	if clientH <= 0 {
		return
	}
	margin := 72.0
	if targetY < scrollTop+margin {
		scrollEl.Set("scrollTop", maxFloat(0, targetY-margin))
	} else if targetY > scrollTop+clientH-margin {
		scrollEl.Set("scrollTop", targetY-clientH+margin)
	}
}

func (a *App) measureCharWidth() {
	if a.charWidth > 0 {
		return
	}
	probe := byID("char-probe")
	if !probe.Truthy() {
		return
	}
	w := probe.Call("getBoundingClientRect").Get("width").Float()
	if w > 10 {
		a.charWidth = w / 20.0 // probe contains 20 'M' chars
	}
}

func firstName(full string) string {
	parts := strings.Fields(full)
	if len(parts) == 0 {
		return "User"
	}
	return parts[0]
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
