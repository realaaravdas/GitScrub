//go:build js && wasm

package ui

import (
	"context"
	"fmt"
	"html"
	"strings"
	"syscall/js"
	"time"

	"github.com/realaaravdas/GitScrub/internal/giturl"
	"github.com/realaaravdas/GitScrub/internal/provider"
	"github.com/realaaravdas/GitScrub/internal/replay"
)

type viewKind uint8

const (
	viewHome viewKind = iota
	viewLanding
	viewWorkspace
)

// App coordinates the entire GitScrub Go WASM frontend.
type App struct {
	view                viewKind
	urlInput            string
	preferredBranch     string
	token               string
	maxCommits          int
	showLandingAdvanced bool
	showSettingsModal   bool
	loading             bool
	loadCancel          context.CancelFunc
	branchLoading       bool
	progress            provider.LoadProgress
	loadError           string
	repoCache           map[string]*provider.Repository
	currentCacheKey     string
	loadedFromCache     bool
	copiedGitLogCmd     bool

	engine               *replay.Engine
	expandedDirs         map[string]bool
	sidebarSearch        string
	fetchingFile         string
	zoomStart            float64
	zoomEnd              float64
	hoverFrac            float64
	waterfallDrag        dragMode
	timelineStatusFilter string
	timelineFilterText   string
	charWidth            float64
	drawerHeight         float64
	resizingDrawer       bool
	lastFrameTime        float64
}

// NewApp creates and mounts the GitScrub application.
func NewApp() *App {
	a := &App{
		view:                 viewHome,
		token:                getStorage("gitscrub-token", ""),
		maxCommits:           10,
		repoCache:            make(map[string]*provider.Repository),
		expandedDirs:         make(map[string]bool),
		zoomStart:            0,
		zoomEnd:              1,
		hoverFrac:            -1,
		timelineStatusFilter: "all",
		drawerHeight:         280,
	}
	return a
}

// Mount attaches global delegated event listeners, starts the animation loop, and renders the initial landing page.
func (a *App) Mount() {
	a.attachGlobalDelegation()
	a.renderHome()
	a.startAnimationLoop()
}

func (a *App) attachGlobalDelegation() {
	appRoot := byID("app")
	addEvent(appRoot, "click", func(ev js.Value) {
		target := ev.Get("target")
		if !target.Truthy() {
			return
		}

		// Handle [data-action]
		if actionEl := closestWithAttr(target, "data-action"); actionEl.Truthy() {
			action := actionEl.Call("getAttribute", "data-action").String()
			a.handleAction(action, actionEl)
			return
		}

		// Handle sidebar folder click
		if dirEl := closestWithAttr(target, "data-tree-dir"); dirEl.Truthy() {
			p := dirEl.Call("getAttribute", "data-tree-dir").String()
			a.expandedDirs[p] = !a.expandedDirs[p]
			a.renderFileTree()
			return
		}

		// Handle sidebar file click
		if fileEl := closestWithAttr(target, "data-tree-file"); fileEl.Truthy() {
			p := fileEl.Call("getAttribute", "data-tree-file").String()
			a.openFile(p)
			return
		}

		// Handle active collaborator chip click (jump to their file)
		if jumpEl := closestWithAttr(target, "data-jump-file"); jumpEl.Truthy() && a.engine != nil {
			p := jumpEl.Call("getAttribute", "data-jump-file").String()
			a.engine.SetActiveFile(p)
			a.expandParentDirs(p)
			a.refreshWorkspaceUI()
			return
		}

		// Handle DevTools waterfall table row click
		if rowEl := closestWithAttr(target, "data-entry-id"); rowEl.Truthy() && a.engine != nil {
			var id int
			fmt.Sscanf(rowEl.Call("getAttribute", "data-entry-id").String(), "%d", &id)
			a.engine.Playing = false
			a.engine.SeekToEntry(id)
			a.expandParentDirs(a.engine.ActiveFile)
			a.refreshWorkspaceUI()
			return
		}

		// Handle filter pill click
		if filterEl := closestWithAttr(target, "data-status-filter"); filterEl.Truthy() {
			a.timelineStatusFilter = filterEl.Call("getAttribute", "data-status-filter").String()
			a.renderTimelineToolbarPills()
			a.renderTimelineTable()
			return
		}
	})

	// Keyboard shortcuts in workspace
	addEvent(doc, "keydown", func(ev js.Value) {
		activeTag := doc.Get("activeElement").Get("tagName").String()
		isInput := activeTag == "INPUT" || activeTag == "TEXTAREA" || activeTag == "SELECT"

		key := ev.Get("key").String()
		metaOrCtrl := ev.Get("metaKey").Bool() || ev.Get("ctrlKey").Bool()

		if metaOrCtrl && strings.ToLower(key) == "k" {
			ev.Call("preventDefault")
			a.returnToLanding()
			return
		}

		if a.view != viewWorkspace || a.engine == nil || isInput {
			return
		}

		switch key {
		case " ":
			ev.Call("preventDefault")
			a.togglePlay()
		case "ArrowLeft":
			ev.Call("preventDefault")
			a.stepCommit(-1)
		case "ArrowRight":
			ev.Call("preventDefault")
			a.stepCommit(1)
		}
	})

	// Redraw waterfall canvas on window resize & handle drawer resizing
	addEvent(window, "resize", func(ev js.Value) {
		if a.view == viewWorkspace {
			a.renderWaterfallCanvas()
		}
	})
	addEvent(window, "mousemove", func(ev js.Value) {
		if !a.resizingDrawer || a.view != viewWorkspace {
			return
		}
		winH := window.Get("innerHeight").Float()
		y := ev.Get("clientY").Float()
		nextH := winH - y
		if nextH < 160 {
			nextH = 160
		}
		if nextH > winH*0.62 {
			nextH = winH * 0.62
		}
		a.drawerHeight = nextH
		if drawer := byID("timeline-drawer"); drawer.Truthy() {
			drawer.Get("style").Set("height", fmt.Sprintf("%.0fpx", nextH))
		}
		a.renderWaterfallCanvas()
	})
	addEvent(window, "mouseup", func(ev js.Value) {
		a.resizingDrawer = false
	})
}

func (a *App) handleAction(action string, el js.Value) {
	switch action {
	case "toggle-theme":
		toggleTheme()
		switch a.view {
		case viewHome:
			a.renderHome()
		case viewLanding:
			a.renderLanding()
		default:
			a.updateTopbarState()
			a.renderWaterfallCanvas()
		}
	case "open-app":
		a.view = viewLanding
		a.renderLanding()
	case "go-home":
		if a.engine != nil {
			a.engine.Playing = false
		}
		a.view = viewHome
		a.renderHome()
	case "toggle-advanced":
		a.syncLandingInputs()
		a.showLandingAdvanced = !a.showLandingAdvanced
		a.renderLanding()
	case "load-demo":
		a.loadDemoRepo()
	case "load-preset":
		u := el.Call("getAttribute", "data-url").String()
		a.urlInput = u
		a.startRepoLoad(u)
	case "load-cached":
		key := el.Call("getAttribute", "data-cache-key").String()
		u := el.Call("getAttribute", "data-url").String()
		a.loadCachedRepo(key, u)
	case "refresh-repo":
		a.refreshCurrentRepo()
	case "copy-gitlog-cmd":
		nav := js.Global().Get("navigator")
		if nav.Truthy() && nav.Get("clipboard").Truthy() {
			nav.Get("clipboard").Call("writeText", "git log -n 20 -p > history.patch")
		}
		a.copiedGitLogCmd = true
		a.renderLanding()
	case "trigger-patch-upload":
		if inp := byID("patch-file-input"); inp.Truthy() {
			inp.Call("click")
		}
	case "retry-with-token":
		if tok := byID("err-token-input"); tok.Truthy() {
			a.token = strings.TrimSpace(tok.Get("value").String())
			setStorage("gitscrub-token", a.token)
		}
		a.loadError = ""
		a.startRepoLoad(a.urlInput)
	case "cancel-load":
		if a.loadCancel != nil {
			a.loadCancel()
			a.loadCancel = nil
		}
		a.loading = false
		a.loadError = ""
		a.renderLanding()
	case "go-landing":
		a.returnToLanding()
	case "toggle-play":
		a.togglePlay()
	case "prev-commit":
		a.stepCommit(-1)
	case "next-commit":
		a.stepCommit(1)
	case "toggle-follow":
		if a.engine != nil {
			a.engine.FollowCursor = !a.engine.FollowCursor
			a.updateTopbarState()
		}
	case "close-split":
		if a.engine != nil {
			a.engine.SecondaryFile = ""
			a.renderEditor()
		}
	case "reset-zoom":
		a.zoomStart = 0
		a.zoomEnd = 1
		a.renderWaterfallCanvas()
		a.renderTimelineTable()
	case "open-settings":
		a.showSettingsModal = true
		a.renderSettingsModal()
	case "close-settings":
		a.showSettingsModal = false
		a.renderSettingsModal()
	case "save-settings":
		if tok := byID("modal-token"); tok.Truthy() {
			a.token = strings.TrimSpace(tok.Get("value").String())
			setStorage("gitscrub-token", a.token)
		}
		if depth := byID("modal-depth"); depth.Truthy() {
			var n int
			fmt.Sscanf(depth.Get("value").String(), "%d", &n)
			if n > 0 {
				a.maxCommits = n
			}
		}
		a.showSettingsModal = false
		a.renderSettingsModal()
	}
}

func (a *App) loadDemoRepo() {
	if a.loading {
		return
	}
	repo, err := provider.LoadDemo()
	if err != nil {
		a.loadError = err.Error()
		a.renderLanding()
		return
	}
	a.loadedFromCache = false
	a.currentCacheKey = ""
	a.enterWorkspace(repo)
}

func (a *App) loadCachedRepo(key, rawURL string) {
	if a.loading || key == "" {
		return
	}
	if cached, ok := a.repoCache[key]; ok && cached != nil {
		a.urlInput = rawURL
		a.loadedFromCache = true
		a.currentCacheKey = key
		a.enterWorkspace(cached)
		return
	}
	go func() {
		if cached, ok := loadRepoFromPersistentCache(key); ok {
			a.repoCache[key] = cached
			a.urlInput = rawURL
			a.loadedFromCache = true
			a.currentCacheKey = key
			a.enterWorkspace(cached)
			return
		}
		// Cache miss: fall back to normal load if URL is present.
		if rawURL != "" {
			a.startRepoLoad(rawURL)
		}
	}()
}

func (a *App) refreshCurrentRepo() {
	if a.engine == nil || a.engine.Repo.IsDemo {
		return
	}
	rawURL := a.urlInput
	if rawURL == "" {
		rawURL = a.engine.Repo.Ref.WebURL()
	}
	key := a.currentCacheKey
	delete(a.repoCache, key)
	a.view = viewLanding
	a.engine.Playing = false
	go func() {
		deleteRepoFromPersistentCache(key)
		a.startRepoLoad(rawURL)
	}()
}

func (a *App) handlePatchFile(file js.Value) {
	if !file.Truthy() || a.loading {
		return
	}
	name := file.Get("name").String()
	a.loading = true
	a.loadError = ""
	a.progress = provider.LoadProgress{
		Stage:      "Timeline",
		StageIndex: 5,
		Detail:     "Parsing local patch " + name + " (0 API calls)…",
		Done:       1,
		Total:      2,
	}
	a.renderLanding()

	go func() {
		txtVal, ok := awaitPromise(file.Call("text"))
		if !ok || txtVal.Type() != js.TypeString {
			a.loading = false
			a.loadError = "Could not read selected patch file."
			a.renderLanding()
			return
		}
		repo, err := provider.ParseGitLogPatch(name, txtVal.String())
		a.loading = false
		if err != nil {
			a.loadError = err.Error()
			a.renderLanding()
			return
		}
		a.loadedFromCache = false
		a.currentCacheKey = ""
		a.enterWorkspace(repo)
	}()
}

func (a *App) startRepoLoad(rawURL string) {
	if a.loading {
		return
	}
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "demo" || rawURL == "novakit" {
		a.loadDemoRepo()
		return
	}

	ref, err := giturl.Parse(rawURL)
	if err != nil {
		a.loadError = err.Error()
		a.renderLanding()
		return
	}
	if ref.Branch == "" && strings.TrimSpace(a.preferredBranch) != "" {
		ref.Branch = strings.TrimSpace(a.preferredBranch)
	}

	cacheKey := fmt.Sprintf("%s/%s@%s#%d", ref.Host, ref.DisplayName(), ref.Branch, a.maxCommits)
	if cached, ok := a.repoCache[cacheKey]; ok && cached != nil {
		a.urlInput = rawURL
		a.loadError = ""
		a.loadedFromCache = true
		a.currentCacheKey = cacheKey
		a.enterWorkspace(cached)
		return
	}

	a.urlInput = rawURL
	a.loading = true
	a.loadError = ""
	a.progress = provider.LoadProgress{
		Stage:      "Repo",
		StageIndex: 1,
		Detail:     "Checking local cache & resolving " + ref.DisplayName() + "…",
		Done:       0,
		Total:      1,
	}
	a.renderLanding()

	token := a.token
	depth := a.maxCommits
	ctx, cancel := context.WithCancel(context.Background())
	a.loadCancel = cancel

	go func() {
		defer cancel()
		defer func() {
			if r := recover(); r != nil {
				a.loading = false
				a.loadCancel = nil
				a.loadError = fmt.Sprintf("Unexpected error compiling repository timeline: %v", r)
				a.renderLanding()
			}
		}()

		// Check persistent Cache API / localStorage before making any network calls!
		if cached, ok := loadRepoFromPersistentCache(cacheKey); ok {
			a.repoCache[cacheKey] = cached
			a.loading = false
			a.loadCancel = nil
			a.loadedFromCache = true
			a.currentCacheKey = cacheKey
			a.enterWorkspace(cached)
			return
		}

		var repo *provider.Repository
		var fetchErr error

		onProg := func(p provider.LoadProgress) {
			a.updateLoadingStatus(p)
		}

		switch ref.Provider {
		case giturl.ProviderGitLab:
			repo, fetchErr = provider.FetchGitLabRepo(ctx, ref, depth, token, onProg)
		default:
			repo, fetchErr = provider.FetchGitHubRepo(ctx, ref, depth, token, onProg)
		}

		if ctx.Err() == context.Canceled {
			a.loading = false
			a.renderLanding()
			return
		}
		if fetchErr != nil {
			a.loading = false
			a.loadError = fetchErr.Error()
			a.renderLanding()
			return
		}
		a.updateLoadingStatus(provider.LoadProgress{
			Stage:          "Timeline",
			StageIndex:     5,
			Detail:         "Compiling flying cursors & DevTools waterfall…",
			Done:           1,
			Total:          1,
			FilesFound:     len(repo.AllFiles),
			CommitsLoaded:  len(repo.Commits),
			SnapshotsDone:  a.progress.SnapshotsDone,
			SnapshotsTotal: a.progress.SnapshotsTotal,
			BytesLoaded:    a.progress.BytesLoaded,
		})
		time.Sleep(16 * time.Millisecond)

		resolvedKey := fmt.Sprintf("%s/%s@%s#%d", ref.Host, ref.DisplayName(), repo.DefaultBranch, depth)
		a.repoCache[cacheKey] = repo
		a.repoCache[resolvedKey] = repo
		a.loadedFromCache = false
		a.currentCacheKey = resolvedKey

		// Persist asynchronously into browser Cache API so future reloads need 0 API calls.
		go saveRepoToPersistentCache(resolvedKey, rawURL, repo)
		if cacheKey != resolvedKey {
			go saveRepoToPersistentCache(cacheKey, rawURL, repo)
		}

		a.loading = false
		a.loadCancel = nil
		a.enterWorkspace(repo)
	}()
}

func (a *App) enterWorkspace(repo *provider.Repository) {
	a.engine = replay.NewEngine(repo)
	a.view = viewWorkspace
	a.zoomStart = 0
	a.zoomEnd = 1
	a.hoverFrac = -1
	a.timelineStatusFilter = "all"
	a.timelineFilterText = ""
	a.sidebarSearch = ""
	a.expandedDirs = make(map[string]bool)
	if a.engine.ActiveFile != "" {
		a.expandParentDirs(a.engine.ActiveFile)
	}
	// Start playback automatically at 1x speed so the user immediately sees cursors come alive!
	a.engine.Playing = true
	a.renderWorkspaceShell()
	a.refreshWorkspaceUI()
}

func (a *App) returnToLanding() {
	if a.engine != nil {
		a.engine.Playing = false
	}
	a.view = viewLanding
	a.renderLanding()
}

func (a *App) renderWorkspaceShell() {
	if a.engine == nil {
		return
	}
	repo := a.engine.Repo
	root := byID("app")

	fileCountLabel := fmt.Sprintf("%d files", len(repo.AllFiles))
	if len(repo.AllFiles) == 1 {
		fileCountLabel = "1 file"
	}

	branches := repo.Branches
	if len(branches) == 0 && repo.DefaultBranch != "" {
		branches = []string{repo.DefaultBranch}
	}
	var branchOpts strings.Builder
	for _, b := range branches {
		sel := ""
		if b == repo.DefaultBranch {
			sel = " selected"
		}
		fmt.Fprintf(&branchOpts, `<option value="%s"%s>%s</option>`, html.EscapeString(b), sel, html.EscapeString(b))
	}

	cacheBadgeHTML := ""
	if a.loadedFromCache && !repo.IsDemo && repo.Ref.Host != "local" {
		cacheBadgeHTML = `<button class="btn-pill cached-pill" data-action="refresh-repo" title="Loaded from local browser cache (0 API calls) — Click to refresh">Cached · ↻</button>`
	} else if !repo.IsDemo && repo.Ref.Host != "local" {
		cacheBadgeHTML = `<button class="icon-btn" data-action="refresh-repo" title="Refresh Repository from Remote">↻</button>`
	}

	markup := fmt.Sprintf(`
	<div class="workspace">
		<header class="topbar">
			<div class="topbar-left">
				<button class="brand-dot" data-action="go-landing" title="Switch Repo">` + iconBrand + `</button>
				<button class="repo-switcher" data-action="go-landing" title="Switch Repository (Cmd/Ctrl+K)">
					<span>%s</span>
				</button>
				<label class="branch-wrap" title="Switch Branch">
					<span class="branch-ico">%s</span>
					<select id="branch-select" class="branch-select">%s</select>
				</label>
				%s
			</div>
			<div class="topbar-center">
				<div class="transport-group">
					<button class="icon-btn" data-action="prev-commit" title="Previous Commit (←)">%s</button>
					<button id="play-btn" class="play-btn" data-action="toggle-play">%s Pause</button>
					<button class="icon-btn" data-action="next-commit" title="Next Commit (→)">%s</button>
				</div>
				<select id="speed-select" class="speed-select" title="Replay Speed">
					<option value="0.5">0.5×</option>
					<option value="1" selected>1×</option>
					<option value="2">2×</option>
					<option value="4">4×</option>
					<option value="8">8×</option>
				</select>
				<button id="follow-btn" class="btn-pill active" data-action="toggle-follow" title="Automatically follow active editing cursor">Follow Cursor</button>
			</div>
			<div class="topbar-right">
				<div id="commit-pill" class="commit-pill">
					<span id="commit-dot" class="author-dot" style="background:var(--accent);"></span>
					<span id="commit-sha" class="mono" style="font-weight:600;"></span>
					<span id="commit-msg" class="commit-pill-msg"></span>
				</div>
				<button class="btn-pill" data-action="open-settings" title="Settings">%s</button>
				<button id="theme-btn" class="btn-pill" data-action="toggle-theme" title="Toggle Theme"></button>
			</div>
		</header>

		<div class="main-area">
			<aside class="sidebar">
				<div class="sidebar-header">
					<div class="sidebar-title-row">
						<span>Explorer</span>
						<span>%s</span>
					</div>
					<input id="sidebar-search" class="sidebar-search" type="text" placeholder="Filter files…" />
				</div>
				<div id="file-tree" class="file-tree"></div>
			</aside>

			<section id="editor-split" class="editor-split">
				<div id="primary-pane" class="editor-pane editor-col">
					<div class="editor-header">
						<div id="editor-breadcrumb" class="breadcrumb"></div>
						<div id="active-editors" class="active-editors"></div>
					</div>
					<div id="editor-scroll" class="editor-scroll">
						<div class="code-canvas">
							<span id="char-probe" style="position:absolute;visibility:hidden;white-space:pre;">MMMMMMMMMMMMMMMMMMMM</span>
							<div id="code-lines"></div>
							<div id="cursor-layer" class="cursor-layer"></div>
						</div>
					</div>
				</div>
				<div id="secondary-pane" class="editor-pane editor-col">
					<div class="editor-header">
						<div id="secondary-breadcrumb" class="breadcrumb"></div>
						<button class="btn-pill split-close-btn" data-action="close-split" title="Close Split View">Close Split</button>
					</div>
					<div id="secondary-scroll" class="editor-scroll">
						<div class="code-canvas">
							<div id="secondary-code-lines"></div>
							<div id="secondary-cursor-layer" class="cursor-layer"></div>
						</div>
					</div>
				</div>
			</section>
		</div>

		<div id="timeline-resizer" class="timeline-resizer"><div class="timeline-resizer-grip"></div></div>
		<section id="timeline-drawer" class="timeline-drawer" style="height:%.0fpx;">
			<div class="devtools-toolbar">
				<div class="devtools-toolbar-left">
					<strong style="font-size:11.5px;margin-right:4px;">Timeline Waterfall</strong>
					<div id="timeline-filter-pills" style="display:flex;gap:4px;"></div>
					<input id="timeline-search" class="devtools-filter-input" type="text" placeholder="Filter file, author, SHA…" />
				</div>
				<div class="devtools-toolbar-right">
					<span id="timeline-range-label" class="mono" style="font-size:11px;color:var(--text-secondary);"></span>
					<button class="btn-pill" style="padding:3px 9px;font-size:11px;" data-action="reset-zoom">Reset Zoom</button>
				</div>
			</div>

			<div class="waterfall-overview-wrap">
				<canvas id="waterfall-canvas"></canvas>
				<div id="waterfall-tooltip" class="waterfall-tooltip"></div>
			</div>

			<div class="devtools-table-wrap">
				<table class="devtools-table">
					<thead>
						<tr>
							<th style="width:28%%;">Name</th>
							<th style="width:10%%;">Status</th>
							<th style="width:9%%;">Type</th>
							<th style="width:17%%;">Initiator</th>
							<th style="width:11%%;">Size</th>
							<th style="width:25%%;">Waterfall</th>
						</tr>
					</thead>
					<tbody id="devtools-tbody"></tbody>
				</table>
			</div>
		</section>
	</div>
	<div id="modal-root"></div>`,
		html.EscapeString(repo.Name),
		iconBranch,
		branchOpts.String(),
		cacheBadgeHTML,
		iconPrev,
		iconPause,
		iconNext,
		iconSettings,
		fileCountLabel,
		a.drawerHeight,
	)

	setHTML(root, markup)
	a.bindWorkspaceEvents()
	a.renderTimelineToolbarPills()
}

func (a *App) bindWorkspaceEvents() {
	if brSel := byID("branch-select"); brSel.Truthy() {
		addEvent(brSel, "change", func(ev js.Value) {
			nextBranch := brSel.Get("value").String()
			a.switchBranch(nextBranch)
		})
	}
	if speedSel := byID("speed-select"); speedSel.Truthy() {
		addEvent(speedSel, "change", func(ev js.Value) {
			if a.engine == nil {
				return
			}
			var spd float64
			fmt.Sscanf(speedSel.Get("value").String(), "%f", &spd)
			if spd > 0 {
				a.engine.Speed = spd
			}
		})
	}
	if sbSearch := byID("sidebar-search"); sbSearch.Truthy() {
		addEvent(sbSearch, "input", func(ev js.Value) {
			a.sidebarSearch = sbSearch.Get("value").String()
			a.renderFileTree()
		})
	}
	if tlSearch := byID("timeline-search"); tlSearch.Truthy() {
		addEvent(tlSearch, "input", func(ev js.Value) {
			a.timelineFilterText = tlSearch.Get("value").String()
			a.renderTimelineTable()
		})
	}
	if resizer := byID("timeline-resizer"); resizer.Truthy() {
		addEvent(resizer, "mousedown", func(ev js.Value) {
			ev.Call("preventDefault")
			a.resizingDrawer = true
		})
	}
	a.bindWaterfallInteractions()
}

func (a *App) renderTimelineToolbarPills() {
	wrap := byID("timeline-filter-pills")
	if !wrap.Truthy() {
		return
	}
	opts := []struct {
		key   string
		label string
	}{
		{"all", "All"},
		{"added", "Added"},
		{"modified", "Modified"},
		{"deleted", "Deleted"},
		{"merges", "Merges & Parallel"},
	}
	var b strings.Builder
	for _, o := range opts {
		cls := "filter-pill"
		if a.timelineStatusFilter == o.key {
			cls += " active"
		}
		fmt.Fprintf(&b, `<button class="%s" data-status-filter="%s">%s</button>`, cls, o.key, o.label)
	}
	setHTML(wrap, b.String())
}

func (a *App) refreshWorkspaceUI() {
	a.updateTopbarState()
	a.renderFileTree()
	a.renderEditor()
	a.renderWaterfallCanvas()
	a.renderTimelineTable()
}

func (a *App) updateTopbarState() {
	if a.engine == nil {
		return
	}
	if playBtn := byID("play-btn"); playBtn.Truthy() {
		if a.engine.Playing {
			setHTML(playBtn, iconPause+` <span>Pause</span>`)
			playBtn.Get("classList").Call("add", "playing")
		} else {
			label := "Play"
			if a.engine.Progress >= 0.999 {
				label = "Replay"
			}
			setHTML(playBtn, iconPlay+` <span>`+label+`</span>`)
			playBtn.Get("classList").Call("remove", "playing")
		}
	}
	if followBtn := byID("follow-btn"); followBtn.Truthy() {
		if a.engine.FollowCursor {
			followBtn.Get("classList").Call("add", "active")
		} else {
			followBtn.Get("classList").Call("remove", "active")
		}
	}
	if themeBtn := byID("theme-btn"); themeBtn.Truthy() {
		if getTheme() == "dark" {
			setHTML(themeBtn, iconSun+` <span>Light</span>`)
		} else {
			setHTML(themeBtn, iconMoon+` <span>Dark</span>`)
		}
	}

	if a.branchLoading {
		if sha := byID("commit-sha"); sha.Truthy() {
			setText(sha, "Switching…")
		}
		if msg := byID("commit-msg"); msg.Truthy() {
			setText(msg, "Loading branch commits")
		}
		return
	}

	if len(a.engine.Repo.Commits) > 0 {
		idx := a.engine.CurrentCommit
		if idx < 0 {
			idx = 0
		}
		if idx >= len(a.engine.Repo.Commits) {
			idx = len(a.engine.Repo.Commits) - 1
		}
		c := a.engine.Repo.Commits[idx]
		if dot := byID("commit-dot"); dot.Truthy() {
			if col, ok := a.engine.AuthorColors[strings.TrimSpace(c.Author)]; ok {
				dot.Get("style").Set("background", col)
			}
		}
		if sha := byID("commit-sha"); sha.Truthy() {
			setText(sha, fmt.Sprintf("%d/%d · %s", idx+1, len(a.engine.Repo.Commits), c.ShortSHA))
		}
		if msg := byID("commit-msg"); msg.Truthy() {
			setText(msg, provider.FirstLine(c.Message))
		}
	}
}

func (a *App) switchBranch(branch string) {
	if a.engine == nil || a.branchLoading || branch == "" || branch == a.engine.Repo.DefaultBranch {
		return
	}
	if a.engine.Repo.IsDemo {
		repo, err := provider.LoadDemoBranch(branch)
		if err == nil {
			a.enterWorkspace(repo)
		}
		return
	}

	ref := a.engine.Repo.Ref
	ref.Branch = branch
	existingBranches := a.engine.Repo.Branches
	a.branchLoading = true
	a.engine.Playing = false
	a.updateTopbarState()

	token := a.token
	depth := a.maxCommits
	go func() {
		ctx := context.Background()
		var repo *provider.Repository
		var err error
		if ref.Provider == giturl.ProviderGitLab {
			repo, err = provider.FetchGitLabRepo(ctx, ref, depth, token, nil)
		} else {
			repo, err = provider.FetchGitHubRepo(ctx, ref, depth, token, nil)
		}
		a.branchLoading = false
		if err != nil {
			a.loadError = err.Error()
			a.updateTopbarState()
			return
		}
		if len(repo.Branches) <= 1 && len(existingBranches) > 1 {
			repo.Branches = existingBranches
		}
		a.enterWorkspace(repo)
	}()
}

func (a *App) togglePlay() {
	if a.engine == nil {
		return
	}
	if !a.engine.Playing && a.engine.Progress >= 0.999 {
		a.engine.SeekToProgress(0)
	}
	a.engine.Playing = !a.engine.Playing
	a.updateTopbarState()
}

func (a *App) stepCommit(delta int) {
	if a.engine == nil || len(a.engine.Repo.Commits) == 0 {
		return
	}
	a.engine.Playing = false
	next := a.engine.CurrentCommit + delta
	if next < 0 {
		next = 0
	}
	if next >= len(a.engine.Repo.Commits) {
		next = len(a.engine.Repo.Commits) - 1
	}
	a.engine.SeekToCommit(next)
	if len(a.engine.Repo.Commits[next].Files) > 0 {
		a.engine.SetActiveFile(a.engine.Repo.Commits[next].Files[0].Path)
		a.expandParentDirs(a.engine.ActiveFile)
	}
	a.refreshWorkspaceUI()
}

func (a *App) openFile(filePath string) {
	if a.engine == nil {
		return
	}
	a.engine.FollowCursor = false
	a.engine.SetActiveFile(filePath)
	a.expandParentDirs(filePath)

	// If file content is already available in live replay or FinalFiles, render immediately.
	if _, ok := a.engine.GetFileLines(filePath); ok {
		a.refreshWorkspaceUI()
		return
	}

	// Otherwise fetch raw file on demand from GitHub/GitLab!
	if a.engine.Repo.IsDemo || a.engine.Repo.Ref.Host == "local" {
		a.refreshWorkspaceUI()
		return
	}

	a.fetchingFile = filePath
	a.refreshWorkspaceUI()

	repo := a.engine.Repo
	go func() {
		ctx := context.Background()
		var content string
		var err error
		if repo.Ref.Provider == giturl.ProviderGitLab {
			content, err = provider.FetchGitLabRawFile(ctx, repo.Ref, repo.LatestSHA, filePath)
		} else {
			content, err = provider.FetchGitHubRawFile(ctx, repo.Ref, repo.LatestSHA, filePath)
		}
		if a.fetchingFile == filePath {
			a.fetchingFile = ""
		}
		if err == nil {
			repo.FinalFiles[filePath] = content
		} else {
			repo.FinalFiles[filePath] = fmt.Sprintf("// Could not load %s: %v", filePath, err)
		}
		if a.view == viewWorkspace && a.engine != nil && a.engine.ActiveFile == filePath {
			a.renderEditor()
		}
	}()
}

func (a *App) expandParentDirs(filePath string) {
	parts := strings.Split(filePath, "/")
	cur := ""
	for i := 0; i < len(parts)-1; i++ {
		if cur == "" {
			cur = parts[i]
		} else {
			cur = cur + "/" + parts[i]
		}
		a.expandedDirs[cur] = true
	}
}

func (a *App) renderSettingsModal() {
	root := byID("modal-root")
	if !root.Truthy() {
		return
	}
	if !a.showSettingsModal {
		setHTML(root, "")
		return
	}

	markup := fmt.Sprintf(`
	<div class="modal-backdrop">
		<div class="modal-card">
			<div class="modal-header">
				<h2>Repository Settings</h2>
				<button class="btn-pill" data-action="close-settings">Close</button>
			</div>
			<div class="field-group">
				<label>GitHub / GitLab Access Token (Stored Locally)</label>
				<input id="modal-token" class="field-input mono" type="password" placeholder="ghp_... or glpat-..." value="%s" />
			</div>
			<div class="field-group">
				<label>Commit Window Depth (Next Load)</label>
				<select id="modal-depth" class="field-input">
					<option value="8" %s>8 commits</option>
					<option value="10" %s>10 commits</option>
					<option value="15" %s>15 commits</option>
					<option value="25" %s>25 commits</option>
					<option value="35" %s>35 commits</option>
				</select>
			</div>
			<div style="display:flex;justify-content:flex-end;gap:8px;margin-top:4px;">
				<button class="btn-pill" data-action="close-settings">Cancel</button>
				<button class="btn-primary" data-action="save-settings">Save</button>
			</div>
		</div>
	</div>`,
		html.EscapeString(a.token),
		selectedIf(a.maxCommits == 8),
		selectedIf(a.maxCommits == 10),
		selectedIf(a.maxCommits == 15),
		selectedIf(a.maxCommits == 25),
		selectedIf(a.maxCommits == 35),
	)
	setHTML(root, markup)
}

func (a *App) startAnimationLoop() {
	var cb js.Func
	cb = js.FuncOf(func(this js.Value, args []js.Value) any {
		ts := 0.0
		if len(args) > 0 {
			ts = args[0].Float() / 1000.0
		}
		if a.lastFrameTime == 0 {
			a.lastFrameTime = ts
		}
		dt := ts - a.lastFrameTime
		a.lastFrameTime = ts

		if a.view == viewWorkspace && a.engine != nil {
			prevFile := a.engine.ActiveFile
			prevSecondary := a.engine.SecondaryFile
			prevSelected := a.engine.SelectedEntry
			wasPlaying := a.engine.Playing

			changed := a.engine.Tick(dt)
			if changed {
				if a.engine.ActiveFile != prevFile || a.engine.SecondaryFile != prevSecondary {
					if a.engine.ActiveFile != "" {
						a.expandParentDirs(a.engine.ActiveFile)
					}
					if a.engine.SecondaryFile != "" {
						a.expandParentDirs(a.engine.SecondaryFile)
					}
					a.renderFileTree()
				}
				a.renderEditor()
				a.updateTopbarState()
				a.renderWaterfallCanvas()
				if a.engine.SelectedEntry != prevSelected {
					a.renderTimelineTable()
				}
			} else if len(a.engine.Cursors) > 0 {
				a.renderCursorsOnly()
			}

			if wasPlaying && !a.engine.Playing {
				a.updateTopbarState()
			}
		}

		window.Call("requestAnimationFrame", cb)
		return nil
	})
	window.Call("requestAnimationFrame", cb)
}
