$ErrorActionPreference = "Stop"

$distDir = Join-Path $PSScriptRoot "dist"
New-Item -ItemType Directory -Force -Path $distDir | Out-Null

Write-Host "Building Go WebAssembly binary..." -ForegroundColor Cyan
$env:GOOS = "js"
$env:GOARCH = "wasm"
go build -ldflags="-s -w" -o (Join-Path $distDir "app.wasm") ./cmd/gitscrub
$buildExit = $LASTEXITCODE
Remove-Item Env:GOOS -ErrorAction SilentlyContinue
Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
if ($buildExit -ne 0) {
    throw "go build failed with exit code $buildExit"
}

$goroot = (go env GOROOT).Trim()
$wasmExecLib = Join-Path $goroot "lib\wasm\wasm_exec.js"
$wasmExecMisc = Join-Path $goroot "misc\wasm\wasm_exec.js"

if (Test-Path $wasmExecLib) {
    Copy-Item $wasmExecLib (Join-Path $distDir "wasm_exec.js") -Force
} elseif (Test-Path $wasmExecMisc) {
    Copy-Item $wasmExecMisc (Join-Path $distDir "wasm_exec.js") -Force
} else {
    throw "Could not find wasm_exec.js in GOROOT ($goroot)"
}

Copy-Item (Join-Path $PSScriptRoot "web\index.html") (Join-Path $distDir "index.html") -Force
Copy-Item (Join-Path $PSScriptRoot "web\favicon.svg") (Join-Path $distDir "favicon.svg") -Force
Copy-Item (Join-Path $PSScriptRoot "web\styles.css") (Join-Path $distDir "styles.css") -Force
Copy-Item (Join-Path $PSScriptRoot "web\_headers") (Join-Path $distDir "_headers") -Force

$size = (Get-Item (Join-Path $distDir "app.wasm")).Length
Write-Host ("Built dist/app.wasm ({0:N2} MB)" -f ($size / 1MB)) -ForegroundColor Green
