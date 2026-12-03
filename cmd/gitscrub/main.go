//go:build js && wasm

package main

import "github.com/realaaravdas/GitScrub/internal/ui"

func main() {
	app := ui.NewApp()
	app.Mount()

	// Keep the Go WASM runtime alive indefinitely.
	select {}
}
