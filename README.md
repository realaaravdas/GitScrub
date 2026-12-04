# GitScrub

**Live Site:** [https://gitscrub.pages.dev](https://gitscrub.pages.dev)

**GitScrub** is a 100% Go (WebAssembly), serverless web application for browsing any public Git repository and replaying its commit history in real time—complete with flying Google-Docs-style simulated cursors and a Chrome DevTools–inspired waterfall timeline.

## Features

- **100% Go & Serverless**: Compiled to WebAssembly (`GOOS=js GOARCH=wasm`) with zero backend servers. Fetches repository metadata, file trees, commit diffs, and raw files directly from GitHub and GitLab public CORS-enabled APIs in the browser.
- **Any Public Repo URL, Clone Link & Branch**: Paste GitHub or GitLab web URLs, HTTPS `.git` clone links, SSH `git@...` remotes, branch links, or `owner/repo` shorthand—and switch branches live from the workspace toolbar. Includes a built-in multi-author interactive demo (`apple-style/novakit`).
- **Flying Multiplayer Cursors & Block Animations**: Unified diffs compile into character-level cursor glides, fading insert/delete line highlights, highlight-and-drag block deletions (`selecting NL` → `deleting NL`), and block copy-paste (`⌘V paste` / `⌘V moved block`) overlays.
- **Concurrent Merges, Rebases & Anti-Strobe Split View**: Parallel multi-author commits and merge/rebase co-authors edit simultaneously in an automatic side-by-side split editor with dwell cooldown hysteresis so rapid edits never strobe.
- **Chrome DevTools–Style Waterfall Timeline**: HiDPI Canvas overview with color-coded parallel lanes, purple merge/rebase milestone diamonds, draggable blue zoom handles, hover tooltips, and a filterable `Name | Status | Type | Initiator | Size | Waterfall` inspector table.
- **Zero-API Persistent Browser Cache & `git log -p` Fallback**: Loaded repositories persist in the browser's Cache API for instant reloads with 0 repeat API calls. You can also upload any local `git log -n 20 -p > history.patch` file to replay private or offline repositories with zero network or API limits.
- **Apple-Inspired Design**: SF Pro / SF Mono typography, translucent frosted-glass surfaces, macOS-style floating pill scrollbars, Light & Dark modes, morphing liquid-orb loader with live telemetry, and keyboard shortcuts (`Space` play/pause, `←`/`→` step commits, `Cmd/Ctrl+K` switch repo).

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

GitScrub builds into a completely static `dist/` directory with `_headers` configured for `application/wasm` and `image/svg+xml`.

1. Push this repository to GitHub or GitLab.
2. In **Cloudflare Pages**, create a new project connected to the repository.
3. Configure build settings:
   - **Build command**: `bash build.sh`
   - **Build output directory**: `dist`
4. Deploy!

## License

MIT License — Created by **Aarav Das**. See [LICENSE](LICENSE) for details.
