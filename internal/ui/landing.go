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
					<option value="10" %s>10 commits</option>
					<option value="15" %s>15 commits</option>
					<option value="25" %s>25 commits</option>
					<option value="35" %s>35 commits</option>
				</select>
			</div>
		</div>`,
			html.EscapeString(a.token),
			html.EscapeString(a.preferredBranch),
			selectedIf(a.maxCommits == 10),
			selectedIf(a.maxCommits == 15),
			selectedIf(a.maxCommits == 25),
			selectedIf(a.maxCommits == 35),
		)
	}

	statusHTML := ""
	if a.loading {
		pct := 12
		if a.progress.Total > 0 {
			pct = 15 + (a.progress.Done*80)/a.progress.Total
			if pct > 98 {
				pct = 98
			}
		}
		statusHTML = fmt.Sprintf(`
		<div class="status-banner loading">
			<div style="display:flex;justify-content:space-between;align-items:center;">
				<strong>%s</strong>
				<span style="color:var(--text-secondary);font-size:12px;">%s</span>
			</div>
			<div class="progress-track"><div class="progress-fill" style="width:%d%%"></div></div>
		</div>`,
			html.EscapeString(a.progress.Stage),
			html.EscapeString(a.progress.Detail),
			pct,
		)
	} else if a.loadError != "" {
		statusHTML = fmt.Sprintf(`<div class="status-banner error">%s</div>`, html.EscapeString(a.loadError))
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
				<span class="brand-dot">GS</span>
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
				<button class="btn-pill" data-action="load-preset" data-url="https://github.com/kelseyhightower/nocode">kelseyhightower/nocode</button>
				<button class="advanced-toggle" data-action="toggle-advanced">Options ▾</button>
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
	if a.view == viewLanding {
		a.renderLanding()
	}
}

func selectedIf(cond bool) string {
	if cond {
		return "selected"
	}
	return ""
}
