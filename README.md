# GitScrub

**GitScrub** is a 100% Go (WebAssembly), serverless web application for browsing any public Git repository and replaying its commit history in real time with flying Google-Docs-style simulated cursors and a Chrome DevTools–inspired waterfall timeline.

## Features

- **100% Go & Serverless**: Written in Go (`GOOS=js GOARCH=wasm`) with zero backend servers. Repository data is fetched directly from GitHub and GitLab public CORS-enabled APIs in the browser.
- **Any Public Repo URL or Clone Link**: Accepts GitHub/GitLab web URLs, HTTPS `.git` clone links, SSH `git@...` links, or `owner/repo` shorthand. Includes a built-in multi-author interactive demo (`apple-style/novakit`).
- **Flying Multiplayer Cursors**: Compiles unified diffs into character-level cursor movements, insertions, and deletions with smooth spring-eased cursor gliding and fading line highlights.
- **DevTools Waterfall Timeline**: HiDPI Canvas overview with stacked color-coded edit bars, draggable blue range-selection handles, scrubbable playhead, hover tooltips, and a filterable `Name | Status | Type | Initiator | Size | Waterfall` table.
- **Apple-Inspired Design**: Crisp SF Pro / SF Mono typography, translucent frosted-glass surfaces, Light & Dark modes, and instant keyboard shortcuts (`Space` play/pause, `←`/`→` step commits, `Cmd/Ctrl+K` switch repo).

## Local Development

### Prerequisites
- Go 1.24+ (tested with Go 1.27)

### Build & Run
On Windows (PowerShell):
```powershell
.\build.ps1
go run ./cmd/devserver
```

On macOS / Linux:
```bash
bash build.sh
go run ./cmd/devserver
```

Then open `http://localhost:8080`.

### Run Unit Tests
```bash
go test ./...
```

## Deploy to Cloudflare Pages

GitScrub builds into a completely static `dist/` directory with `_headers` configured for `application/wasm`.

1. Push this repository to GitHub/GitLab.
2. In **Cloudflare Pages**, create a new project connected to the repo.
3. Configure build settings:
   - **Build command**: `bash build.sh`
   - **Build output directory**: `dist`
4. Deploy! Cloudflare Pages includes Go in its build image; if you want to pin a specific Go version, set `GO_VERSION` in Cloudflare Pages environment variables.

## License

MIT License — see [LICENSE](LICENSE) for details.
