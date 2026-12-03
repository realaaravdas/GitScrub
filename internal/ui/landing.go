//go:build js && wasm

package ui

import (
	"fmt"
	"html"
	"strings"
	"syscall/js"

	"github.com/realaaravdas/GitScrub/internal/provider"
)

func (a *App) renderLanding() {
	root := byID("app")
	themeLabel := "Light Mode"
	if getTheme() == "light" {
		themeLabel = "Dark Mode"
	}

	advPanel := ""
	if a.showLandingAdvanced {
		advPanel = fmt.Sprintf(`
		<div class="advanced-panel" style="grid-template-columns:1fr 140px 130px;">
			<div class="field-group">
				<label>Optional Access Token (Higher Rate Limit)</label>
				<input id="landing-token" class="field-input mono" type="password" placeholder="ghp_... or glpat-..." value="%s" />
			</div>
			<div class="field-group">
				<label>Branch (Optional)</label>
				<input id="landing-branch" class="field-input mono" type="text" placeholder="default" value="%s" />
			</div>
			<div class="field-group">
				<label>Commit Depth</label>
				<select id="landing-depth" class="field-input">
					<option value="8" %s>8 commits</option>
					<option value="10" %s>10 commits</option>
					<option value="15" %s>15 commits</option>
					<option value="25" %s>25 commits</option>
					<option value="35" %s>35 commits</option>
				</select>
			</div>
		</div>`,
			html.EscapeString(a.token),
			html.EscapeString(a.preferredBranch),
			selectedIf(a.maxCommits == 8),
			selectedIf(a.maxCommits == 10),
			selectedIf(a.maxCommits == 15),
			selectedIf(a.maxCommits == 25),
			selectedIf(a.maxCommits == 35),
		)
	}

	statusHTML := ""
	if a.loading {
		statusHTML = renderLoadingCardHTML(a.progress)
	} else if a.loadError != "" {
		recoveryHTML := ""
		if strings.Contains(strings.ToLower(a.loadError), "rate limit") {
			recoveryHTML = fmt.Sprintf(`
			<div class="error-recovery">
				<input id="err-token-input" class="field-input mono" type="password" placeholder="Paste GitHub token (ghp_...) for 5,000 req/hr" value="%s" />
				<button type="button" class="btn-primary" style="padding:7px 14px;font-size:12px;" data-action="retry-with-token">Retry</button>
				<button type="button" class="btn-pill" data-action="trigger-patch-upload">Upload git log -p</button>
			</div>`, html.EscapeString(a.token))
		}
		statusHTML = fmt.Sprintf(`<div class="status-banner error"><div>%s</div>%s</div>`, html.EscapeString(a.loadError), recoveryHTML)
	}

	recentHTML := ""
	if recent := listRecentCachedRepos(); len(recent) > 0 {
		var rb strings.Builder
		rb.WriteString(`<div class="quick-picks"><span class="quick-label">Cached (0 API calls):</span>`)
		for _, r := range recent {
			rb.WriteString(fmt.Sprintf(
				`<button class="btn-pill" data-action="load-cached" data-cache-key="%s" data-url="%s" title="%d commits cached locally">%s <span style="opacity:0.65;">(%s)</span></button>`,
				html.EscapeString(r.Key),
				html.EscapeString(r.URL),
				r.Commits,
				html.EscapeString(r.Name),
				html.EscapeString(r.Branch),
			))
		}
		rb.WriteString(`</div>`)
		recentHTML = rb.String()
	}

	copyCmdText := "Copy: git log -n 20 -p > history.patch"
	if a.copiedGitLogCmd {
		copyCmdText = "Copied git log command!"
	}

	disabledAttr := ""
	btnText := "Open Repository"
	if a.loading {
		disabledAttr = "disabled"
		btnText = "Loading…"
	}

	markup := fmt.Sprintf(`
	<div class="landing">
		<div class="landing-top-actions">
			<button class="btn-pill" data-action="go-home">← Overview</button>
			<button class="btn-pill" data-action="toggle-theme">%s</button>
		</div>
		<div class="landing-card">
			<div class="brand-badge">
				<span class="brand-dot">` + iconBrand + `</span>
				<span>GitScrub · Serverless Go WASM</span>
			</div>
			<h1 class="landing-title">Watch any codebase write itself.</h1>
			<p class="landing-subtitle">
				Paste any public GitHub or GitLab link or <span class="mono">.git</span> clone URL. Browse the repository and scrub through real-time simulated cursor edits on a DevTools waterfall timeline.
			</p>
			<form id="landing-form" class="repo-form">
				<div class="search-pill">
					<input id="repo-url-input" type="text" placeholder="https://github.com/owner/repo.git  or  owner/repo" value="%s" autocomplete="off" spellcheck="false" />
					<button type="submit" class="btn-primary" %s>%s</button>
				</div>
			</form>
			<div class="quick-picks">
				<span class="quick-label">Try:</span>
				<button class="btn-pill active" data-action="load-demo">Interactive Demo (novakit)</button>
				<button class="btn-pill" data-action="load-preset" data-url="https://github.com/octocat/Hello-World.git">octocat/Hello-World</button>
				<button class="btn-pill" data-action="load-preset" data-url="https://github.com/golang/example">golang/example</button>
				<button class="btn-pill" data-action="load-preset" data-url="https://gitlab.com/gitlab-org/cli">gitlab-org/cli</button>
				<button class="advanced-toggle" data-action="toggle-advanced">Options ▾</button>
			</div>
			%s
			<div class="offline-patch-bar">
				<span class="quick-label">No API limits · Offline / Private repos:</span>
				<input id="patch-file-input" type="file" accept=".patch,.diff,.txt,.log" style="display:none;" />
				<button type="button" class="btn-pill" data-action="trigger-patch-upload">Upload git log -p file</button>
				<button type="button" class="btn-pill mono" style="font-size:11px;" data-action="copy-gitlog-cmd">%s</button>
			</div>
			%s
			%s
			<div class="feature-grid">
				<div class="feature-tile">
					<h3>Flying Multiplayer Cursors</h3>
					<p>Every commit compiles into character-level cursor moves, insertions, and deletions across files.</p>
				</div>
				<div class="feature-tile">
					<h3>DevTools Waterfall Scrubbing</h3>
					<p>Inspect commits and file changes in a Chrome DevTools–inspired timeline with range zoom handles.</p>
				</div>
				<div class="feature-tile">
					<h3>100%% Go &amp; Serverless</h3>
					<p>Runs completely inside your browser via WebAssembly—zero backend required, ready for Cloudflare Pages.</p>
				</div>
			</div>
		</div>
	</div>`,
		html.EscapeString(themeLabel),
		html.EscapeString(a.urlInput),
		disabledAttr,
		btnText,
		recentHTML,
		html.EscapeString(copyCmdText),
		advPanel,
		statusHTML,
	)

	setHTML(root, markup)
	a.bindLandingEvents()
}

func (a *App) bindLandingEvents() {
	form := byID("landing-form")
	if form.Truthy() {
		addEvent(form, "submit", func(ev js.Value) {
			ev.Call("preventDefault")
			a.syncLandingInputs()
			a.startRepoLoad(a.urlInput)
		})
	}
	inp := byID("repo-url-input")
	if inp.Truthy() {
		addEvent(inp, "input", func(ev js.Value) {
			a.urlInput = inp.Get("value").String()
		})
	}
	tok := byID("landing-token")
	if tok.Truthy() {
		addEvent(tok, "input", func(ev js.Value) {
			a.token = strings.TrimSpace(tok.Get("value").String())
			setStorage("gitscrub-token", a.token)
		})
	}
	br := byID("landing-branch")
	if br.Truthy() {
		addEvent(br, "input", func(ev js.Value) {
			a.preferredBranch = strings.TrimSpace(br.Get("value").String())
		})
	}
	depth := byID("landing-depth")
	if depth.Truthy() {
		addEvent(depth, "change", func(ev js.Value) {
			var n int
			fmt.Sscanf(depth.Get("value").String(), "%d", &n)
			if n > 0 {
				a.maxCommits = n
			}
		})
	}
	patchInp := byID("patch-file-input")
	if patchInp.Truthy() {
		addEvent(patchInp, "change", func(ev js.Value) {
			files := patchInp.Get("files")
			if files.Truthy() && files.Get("length").Int() > 0 {
				a.handlePatchFile(files.Index(0))
			}
		})
	}
}

func (a *App) syncLandingInputs() {
	if inp := byID("repo-url-input"); inp.Truthy() {
		a.urlInput = inp.Get("value").String()
	}
	if tok := byID("landing-token"); tok.Truthy() {
		a.token = strings.TrimSpace(tok.Get("value").String())
		setStorage("gitscrub-token", a.token)
	}
	if br := byID("landing-branch"); br.Truthy() {
		a.preferredBranch = strings.TrimSpace(br.Get("value").String())
	}
}

func (a *App) updateLoadingStatus(p provider.LoadProgress) {
	a.progress = p
	if a.view != viewLanding {
		return
	}
	card := byID("loading-card")
	if !card.Truthy() {
		a.renderLanding()
		return
	}
	pct := computeOverallPct(p)
	if el := byID("load-stage"); el.Truthy() {
		setText(el, p.Stage)
	}
	if el := byID("load-pct"); el.Truthy() {
		setText(el, fmt.Sprintf("%d%%", pct))
	}
	if el := byID("load-detail"); el.Truthy() {
		setText(el, p.Detail)
	}
	if el := byID("load-fill"); el.Truthy() {
		el.Get("style").Set("width", fmt.Sprintf("%d%%", pct))
	}
	if el := byID("load-stages"); el.Truthy() {
		setHTML(el, renderStagePillsHTML(p.StageIndex))
	}
	if el := byID("load-metrics"); el.Truthy() {
		setHTML(el, renderLoadMetricsHTML(p))
	}
}

func computeOverallPct(p provider.LoadProgress) int {
	sub := 0.0
	if p.Total > 0 {
		sub = float64(p.Done) / float64(p.Total)
		if sub < 0 {
			sub = 0
		}
		if sub > 1 {
			sub = 1
		}
	}
	var pct float64
	switch p.StageIndex {
	case 1:
		pct = 6 + sub*12
	case 2:
		pct = 18 + sub*17
	case 3:
		pct = 35 + sub*33
	case 4:
		pct = 68 + sub*24
	case 5:
		pct = 92 + sub*7
	default:
		pct = 10 + sub*85
	}
	if pct < 5 {
		pct = 5
	}
	if pct > 99 {
		pct = 99
	}
	return int(pct)
}

func renderStagePillsHTML(activeIdx int) string {
	stages := []struct {
		idx   int
		label string
	}{
		{1, "Repo"},
		{2, "Commits & Tree"},
		{3, "Diffs"},
		{4, "Snapshots"},
		{5, "Timeline"},
	}
	var b strings.Builder
	for _, s := range stages {
		cls := "load-stage-pill"
		if s.idx < activeIdx {
			cls += " done"
		} else if s.idx == activeIdx {
			cls += " active"
		}
		fmt.Fprintf(&b, `<span class="%s">%s</span>`, cls, s.label)
	}
	return b.String()
}

func renderLoadMetricsHTML(p provider.LoadProgress) string {
	kb := float64(p.BytesLoaded) / 1024.0
	snapStr := "—"
	if p.SnapshotsTotal > 0 {
		snapStr = fmt.Sprintf("%d/%d", p.SnapshotsDone, p.SnapshotsTotal)
	}
	filesStr := "—"
	if p.FilesFound > 0 {
		filesStr = fmt.Sprintf("%d", p.FilesFound)
	}
	commitsStr := "—"
	if p.CommitsLoaded > 0 {
		commitsStr = fmt.Sprintf("%d", p.CommitsLoaded)
	}
	return fmt.Sprintf(
		`<span class="load-metric-chip"><span>Files</span><strong class="mono">%s</strong></span>`+
			`<span class="load-metric-chip"><span>Commits</span><strong class="mono">%s</strong></span>`+
			`<span class="load-metric-chip"><span>Snapshots</span><strong class="mono">%s</strong></span>`+
			`<span class="load-metric-chip"><span>Data</span><strong class="mono">%.0f KB</strong></span>`,
		filesStr, commitsStr, snapStr, kb,
	)
}

func renderLoadingCardHTML(p provider.LoadProgress) string {
	pct := computeOverallPct(p)
	return fmt.Sprintf(`
	<div id="loading-card" class="loading-card">
		<div class="loading-head">
			<div class="morph-orb-wrap" aria-hidden="true">
				<div class="morph-orb"></div>
				<div class="morph-orb-core"></div>
			</div>
			<div class="loading-copy">
				<div class="loading-title-row">
					<div style="display:flex;align-items:center;gap:8px;">
						<strong id="load-stage">%s</strong>
						<span id="load-pct" class="mono load-pct">%d%%</span>
					</div>
					<button type="button" class="btn-pill load-cancel-btn" data-action="cancel-load">Cancel</button>
				</div>
				<div id="load-detail" class="loading-detail">%s</div>
			</div>
		</div>
		<div id="load-stages" class="load-stages">%s</div>
		<div class="progress-track"><div id="load-fill" class="progress-fill" style="width:%d%%"></div></div>
		<div id="load-metrics" class="load-metrics">%s</div>
	</div>`,
		html.EscapeString(p.Stage),
		pct,
		html.EscapeString(p.Detail),
		renderStagePillsHTML(p.StageIndex),
		pct,
		renderLoadMetricsHTML(p),
	)
}

func selectedIf(cond bool) string {
	if cond {
		return "selected"
	}
	return ""
}
