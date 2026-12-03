//go:build js && wasm

package ui

import (
	"fmt"
	"html"
)

func (a *App) renderHome() {
	root := byID("app")
	themeLabel := "Light Mode"
	if getTheme() == "light" {
		themeLabel = "Dark Mode"
	}

	markup := fmt.Sprintf(`
	<div class="home-page">
		<nav class="home-nav">
			<div class="home-nav-inner">
				<div class="home-brand">
					<span class="brand-dot">` + iconBrand + `</span>
					<span class="home-brand-name">GitScrub</span>
				</div>
				<div class="home-nav-links">
					<a class="home-nav-link" href="#features">Features</a>
					<a class="home-nav-link" href="#how-it-works">How It Works</a>
				</div>
				<div class="home-nav-actions">
					<button class="btn-pill" data-action="toggle-theme">%s</button>
					<button class="btn-primary home-launch-btn" data-action="open-app">Launch App →</button>
				</div>
			</div>
		</nav>

		<main class="home-main">
			<section class="home-hero">
				<div class="brand-badge">
					<span class="brand-dot">` + iconBrand + `</span>
					<span>100%% Go WebAssembly · Serverless</span>
				</div>
				<h1 class="home-hero-title">Watch any git history<br />unfold in real time.</h1>
				<p class="home-hero-subtitle">
					Give GitScrub any public GitHub or GitLab repository link. Browse the entire codebase cleanly and watch simulated author cursors fly across files—timed on a DevTools waterfall timeline.
				</p>
				<div class="home-cta-row">
					<button class="btn-primary home-cta-primary" data-action="open-app">Launch App →</button>
					<button class="btn-pill home-cta-secondary" data-action="load-demo">Try Interactive Demo</button>
				</div>

				<div class="preview-window" aria-label="Interactive GitScrub preview">
					<div class="preview-titlebar">
						<div class="traffic-lights">
							<span class="tl tl-red"></span>
							<span class="tl tl-yellow"></span>
							<span class="tl tl-green"></span>
						</div>
						<div class="preview-title-pill mono">apple-style/novakit · main</div>
						<div class="preview-badge-live">Live Replay · 1×</div>
					</div>

					<div class="preview-body">
						<div class="preview-sidebar">
							<div class="preview-sb-title">EXPLORER</div>
							<div class="preview-sb-item">▾ core</div>
							<div class="preview-sb-item preview-sb-active">● spring.go <span class="live-pulse" style="background:#007aff;"></span></div>
							<div class="preview-sb-item">● timeline.go <span class="live-pulse" style="background:#34c759;"></span></div>
							<div class="preview-sb-item">● render.go</div>
							<div class="preview-sb-item">▸ styles</div>
							<div class="preview-sb-item">● README.md</div>
						</div>

						<div class="preview-editor mono">
							<div class="preview-code-row"><span class="preview-ln">12</span><span class="tok-kw">func</span> <span class="tok-fn">SnappySpring</span>() Spring {</div>
							<div class="preview-code-row preview-hl-add"><span class="preview-ln">13</span>&nbsp;&nbsp;<span class="tok-kw">return</span> Spring{Stiffness: <span class="tok-num">420</span>, Damping: <span class="tok-num">32</span>}</div>
							<div class="preview-code-row"><span class="preview-ln">14</span>}</div>
							<div class="preview-code-row"><span class="preview-ln">15</span></div>
							<div class="preview-code-row"><span class="preview-ln">16</span><span class="tok-kw">func</span> (s Spring) <span class="tok-fn">Step</span>(pos, vel, target, dt <span class="tok-type">float64</span>) {</div>
							<div class="preview-code-row preview-hl-add"><span class="preview-ln">17</span>&nbsp;&nbsp;force := -s.Stiffness * (pos - target)</div>
							<div class="preview-code-row"><span class="preview-ln">18</span>&nbsp;&nbsp;drag := -s.Damping * vel</div>

							<div class="preview-cursor preview-cursor-elena">
								<div class="preview-caret" style="background:#007aff;"></div>
								<div class="preview-cursor-tag" style="background:#007aff;">Elena typing</div>
							</div>
							<div class="preview-cursor preview-cursor-sora">
								<div class="preview-caret" style="background:#34c759;"></div>
								<div class="preview-cursor-tag" style="background:#34c759;">Sora editing</div>
							</div>
						</div>
					</div>

					<div class="preview-waterfall">
						<div class="preview-wf-ruler">
							<span>C1 · 0%%</span>
							<span>C3 · 25%%</span>
							<span>C5 · 50%%</span>
							<span>C7 · 75%%</span>
							<span>C9 · 100%%</span>
						</div>
						<div class="preview-wf-lanes">
							<div class="preview-wf-bar" style="left:4%%;width:14%%;top:6px;background:#34c759;"></div>
							<div class="preview-wf-bar" style="left:17%%;width:12%%;top:16px;background:#af52de;"></div>
							<div class="preview-wf-bar" style="left:28%%;width:18%%;top:6px;background:#3b82f6;"></div>
							<div class="preview-wf-bar" style="left:45%%;width:11%%;top:26px;background:#ff9f0a;"></div>
							<div class="preview-wf-bar" style="left:55%%;width:16%%;top:16px;background:#3b82f6;"></div>
							<div class="preview-wf-bar" style="left:70%%;width:13%%;top:6px;background:#34c759;"></div>
							<div class="preview-wf-bar" style="left:82%%;width:14%%;top:26px;background:#ff453a;"></div>
							<div class="preview-playhead"></div>
						</div>
					</div>
				</div>
			</section>

			<section id="features" class="home-section">
				<div class="home-section-head">
					<span class="home-eyebrow">Built for Speed &amp; Clarity</span>
					<h2>Every commit, alive on screen.</h2>
				</div>
				<div class="bento-grid">
					<div class="bento-card">
						<div class="bento-icon" style="background:rgba(0,122,255,0.14);color:var(--accent);">⌖</div>
						<h3>Flying Multiplayer Cursors</h3>
						<p>Unified diffs compile into character-level insertions, deletions, and spring-eased cursor movements—like watching Google Docs at 10× speed.</p>
					</div>
					<div class="bento-card">
						<div class="bento-icon" style="background:rgba(52,199,89,0.14);color:var(--green);">▤</div>
						<h3>DevTools Waterfall Timeline</h3>
						<p>Inspect every file edit on a Chrome DevTools–inspired waterfall canvas with draggable blue zoom handles and a filterable detail table.</p>
					</div>
					<div class="bento-card">
						<div class="bento-icon" style="background:rgba(175,82,222,0.14);color:var(--purple);">◈</div>
						<h3>100%% Go &amp; Serverless</h3>
						<p>Compiled cleanly to WebAssembly (<span class="mono">app.wasm</span>). Runs entirely in your browser with zero backend servers—ready for Cloudflare Pages.</p>
					</div>
					<div class="bento-card">
						<div class="bento-icon" style="background:rgba(255,149,0,0.14);color:var(--orange);">⎇</div>
						<h3>Any Public Git Link</h3>
						<p>Paste a GitHub or GitLab web URL, HTTPS <span class="mono">.git</span> clone link, SSH <span class="mono">git@...</span> remote, or <span class="mono">owner/repo</span> shorthand and browse the full file tree.</p>
					</div>
				</div>
			</section>

			<section id="how-it-works" class="home-section">
				<div class="home-section-head">
					<span class="home-eyebrow">Workflow</span>
					<h2>From clone URL to live replay in seconds.</h2>
				</div>
				<div class="steps-strip">
					<div class="step-card">
						<span class="step-num">01</span>
						<h3>Paste a public repo</h3>
						<p>Enter any GitHub or GitLab URL or <span class="mono">.git</span> clone link—or launch our built-in multi-author demo immediately.</p>
					</div>
					<div class="step-card">
						<span class="step-num">02</span>
						<h3>Scrub the waterfall</h3>
						<p>Drag the playhead or zoom handles on the DevTools-style overview to isolate commits, authors, or file types.</p>
					</div>
					<div class="step-card">
						<span class="step-num">03</span>
						<h3>Watch cursors code live</h3>
						<p>Hit Play and follow author carets as they bounce between files, highlight diffs, and write code in real time.</p>
					</div>
				</div>
			</section>

			<section class="home-cta-banner">
				<h2>Ready to explore a repository?</h2>
				<p>Open the workspace now to paste a repository link or test the interactive demo.</p>
				<div class="home-cta-row">
					<button class="btn-primary home-cta-primary" data-action="open-app">Open GitScrub →</button>
					<button class="btn-pill home-cta-secondary" data-action="load-demo">Try Interactive Demo</button>
				</div>
			</section>
		</main>

		<footer class="home-footer">
			<span>GitScrub · Coded 100%% in Go WebAssembly</span>
			<span>Created by Aarav Das</span>
		</footer>
	</div>`,
		html.EscapeString(themeLabel),
	)

	setHTML(root, markup)
}
