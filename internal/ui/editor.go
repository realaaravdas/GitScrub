//go:build js && wasm

package ui

import (
	"fmt"
	"html"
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

	// Active editors pills
	activeEd := byID("active-editors")
	if activeEd.Truthy() {
		cursors := a.engine.ActiveCursorsForFile(a.engine.ActiveFile)
		var sb strings.Builder
		for _, c := range cursors {
			fmt.Fprintf(&sb,
				`<span class="editor-author-chip" style="background:%s;">%s · L%d</span>`,
				html.EscapeString(c.Color),
				html.EscapeString(firstName(c.Author)),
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

	var b strings.Builder
	for _, c := range cursors {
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
		fmt.Fprintf(&b,
			`<div class="sim-cursor" style="transform:translate3d(%.2fpx, %.2fpx, 0);">`+
				`<div class="sim-caret" style="background:%s;"><div class="sim-caret-glow" style="background:%s;"></div></div>`+
				`<div class="sim-label" style="background:%s;"><span>%s</span><span class="sim-action">%s</span></div>`+
				`</div>`,
			x, y,
			html.EscapeString(c.Color),
			html.EscapeString(c.Color),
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
