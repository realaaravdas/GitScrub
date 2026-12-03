//go:build js && wasm

package ui

import (
	"fmt"
	"html"
	"strings"

	"github.com/realaaravdas/GitScrub/internal/provider"
)

func (a *App) renderFileTree() {
	container := byID("file-tree")
	if !container.Truthy() || a.engine == nil {
		return
	}

	// Build a map of files currently being edited by active cursors.
	activeFileColors := make(map[string]string)
	for _, c := range a.engine.Cursors {
		if c.LastActive < 5.0 {
			activeFileColors[c.File] = c.Color
		}
	}

	filter := strings.ToLower(strings.TrimSpace(a.sidebarSearch))
	var b strings.Builder
	a.writeTreeNodes(&b, a.engine.Repo.Tree, 0, filter, activeFileColors)

	if b.Len() == 0 {
		b.WriteString(`<div style="padding:14px 12px;color:var(--text-muted);font-size:12px;">No matching files</div>`)
	}
	setHTML(container, b.String())
}

func (a *App) writeTreeNodes(b *strings.Builder, node *provider.TreeNode, depth int, filter string, activeColors map[string]string) {
	if node == nil {
		return
	}
	for _, ch := range node.Children {
		if ch.IsDir {
			if filter != "" && !dirHasMatch(ch, filter) {
				continue
			}
			expanded := a.expandedDirs[ch.Path] || filter != ""
			caret := "▸"
			folderIcon := iconFolder
			if expanded {
				caret = "▾"
				folderIcon = iconFolderOpen
			}
			padLeft := 8 + depth*14
			fmt.Fprintf(b,
				`<div class="tree-row" data-tree-dir="%s" style="padding-left:%dpx;"><span class="tree-caret">%s</span><span class="tree-icon" style="color:var(--accent);">%s</span><span class="tree-label">%s</span></div>`,
				html.EscapeString(ch.Path),
				padLeft,
				caret,
				folderIcon,
				html.EscapeString(ch.Name),
			)
			if expanded {
				a.writeTreeNodes(b, ch, depth+1, filter, activeColors)
			}
		} else {
			if filter != "" && !strings.Contains(strings.ToLower(ch.Path), filter) {
				continue
			}
			activeCls := ""
			if ch.Path == a.engine.ActiveFile || ch.Path == a.engine.SecondaryFile {
				activeCls = " active"
			}
			padLeft := 8 + depth*14
			dotHTML := ""
			if col, ok := activeColors[ch.Path]; ok {
				dotHTML = fmt.Sprintf(`<span class="live-pulse" style="background:%s;"></span>`, html.EscapeString(col))
			}
			iconColor := fileIconColor(ch.Name)
			fmt.Fprintf(b,
				`<div class="tree-row%s" data-tree-file="%s" style="padding-left:%dpx;"><span class="tree-caret"></span><span class="tree-icon" style="color:%s;">%s</span><span class="tree-label">%s</span>%s</div>`,
				activeCls,
				html.EscapeString(ch.Path),
				padLeft,
				iconColor,
				iconFile,
				html.EscapeString(ch.Name),
				dotHTML,
			)
		}
	}
}

func dirHasMatch(dir *provider.TreeNode, filter string) bool {
	for _, ch := range dir.Children {
		if ch.IsDir {
			if dirHasMatch(ch, filter) {
				return true
			}
		} else if strings.Contains(strings.ToLower(ch.Path), filter) {
			return true
		}
	}
	return false
}

func fileIconColor(name string) string {
	_, cat := provider.ClassifyFile(name)
	switch cat {
	case provider.CatCode:
		return "var(--accent)"
	case provider.CatStyle:
		return "var(--purple)"
	case provider.CatConfig:
		return "var(--orange)"
	case provider.CatDocs:
		return "var(--green)"
	default:
		return "var(--text-muted)"
	}
}
