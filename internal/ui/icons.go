//go:build js && wasm

package ui

const (
	iconBrand = `<svg width="13" height="13" viewBox="0 0 64 64" fill="none"><path d="M20 17v30" stroke="#fff" stroke-width="5.5" stroke-linecap="round"/><path d="M20 40c0-9 15-7 15-16" stroke="#fff" stroke-width="5.2" stroke-linecap="round"/><circle cx="20" cy="17" r="5" fill="#fff"/><circle cx="20" cy="47" r="5" fill="#fff"/><circle cx="35" cy="23" r="4.8" fill="#64D2FF"/><path d="M36 33.5c0-1.3 1.4-2.1 2.5-1.4l12 7.4c1 .6 1 2.2 0 2.8l-12 7.4c-1.1.7-2.5-.1-2.5-1.4V33.5Z" fill="#fff"/></svg>`

	iconBranch = `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="4.5" cy="3.5" r="1.75"/><circle cx="11.5" cy="5" r="1.75"/><circle cx="4.5" cy="12.5" r="1.75"/><path d="M4.5 5.25v5.5M11.5 6.75c0 2.5-2.5 3-7 3"/></svg>`

	iconMerge = `<svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="4.5" cy="3.5" r="1.6"/><circle cx="11.5" cy="12.5" r="1.6"/><circle cx="4.5" cy="12.5" r="1.6"/><path d="M4.5 5.1v5.8M4.5 5.5c0 3 7 2 7 5.4"/></svg>`

	iconPlay = `<svg width="11" height="11" viewBox="0 0 16 16" fill="currentColor"><path d="M4.5 2.75a.75.75 0 0 1 1.14-.64l8 5a.75.75 0 0 1 0 1.28l-8 5A.75.75 0 0 1 4.5 12.75v-10Z"/></svg>`

	iconPause = `<svg width="11" height="11" viewBox="0 0 16 16" fill="currentColor"><rect x="3.5" y="2.5" width="3.2" height="11" rx="1"/><rect x="9.3" y="2.5" width="3.2" height="11" rx="1"/></svg>`

	iconPrev = `<svg width="12" height="12" viewBox="0 0 16 16" fill="currentColor"><rect x="2.5" y="3" width="1.8" height="10" rx=".9"/><path d="M13 3.4a.65.65 0 0 0-1-.54L5.5 7.46a.65.65 0 0 0 0 1.08L12 13.14a.65.65 0 0 0 1-.54V3.4Z"/></svg>`

	iconNext = `<svg width="12" height="12" viewBox="0 0 16 16" fill="currentColor"><rect x="11.7" y="3" width="1.8" height="10" rx=".9"/><path d="M3 3.4a.65.65 0 0 1 1-.54l6.5 4.6a.65.65 0 0 1 0 1.08L4 13.14a.65.65 0 0 1-1-.54V3.4Z"/></svg>`

	iconFolder = `<svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M1.75 4.25A1.25 1.25 0 0 1 3 3h3.2l1.3 1.5H13a1.25 1.25 0 0 1 1.25 1.25v6A1.25 1.25 0 0 1 13 13H3a1.25 1.25 0 0 1-1.25-1.25v-7.5Z"/></svg>`

	iconFolderOpen = `<svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M1.75 4.25A1.25 1.25 0 0 1 3 3h3.1l1.2 1.4H12.5a1.2 1.2 0 0 1 1.2 1.2V7H3.4a1.2 1.2 0 0 0-1.15.86L1.75 11.5v-7.25Z"/><path d="M2.25 12.2 3.3 7.8a1 1 0 0 1 .97-.8h9.98a.85.85 0 0 1 .82 1.08l-1.1 4.12a1 1 0 0 1-.97.8H3a.8.8 0 0 1-.75-.8Z"/></svg>`

	iconFile = `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M3.5 2.5h5.7l3.3 3.3v7.7a1 1 0 0 1-1 1h-8a1 1 0 0 1-1-1v-10a1 1 0 0 1 1-1Z"/><path d="M9 2.5v3.5h3.5"/></svg>`

	iconSun = `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><circle cx="8" cy="8" r="3"/><path d="M8 1.5v1.4M8 13.1v1.4M1.5 8h1.4M13.1 8h1.4M3.4 3.4l1 1M11.6 11.6l1 1M12.6 3.4l-1 1M4.4 11.6l-1 1"/></svg>`

	iconMoon = `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M13.2 10.1A5.5 5.5 0 0 1 5.9 2.8a5.6 5.6 0 1 0 7.3 7.3Z"/></svg>`

	iconSettings = `<svg width="13" height="13" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.45" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="2.1"/><path d="M8 1.8v1.3M8 12.9v1.3M3.6 3.6l.9.9M11.5 11.5l.9.9M1.8 8h1.3M12.9 8h1.3M3.6 12.4l.9-.9M11.5 4.5l.9-.9"/></svg>`
)
