//go:build js && wasm

package ui

import (
	"encoding/json"
	"net/url"
	"syscall/js"
	"time"

	"github.com/realaaravdas/GitScrub/internal/provider"
)

const (
	repoCacheName    = "gitscrub-repos-v1"
	recentStorageKey = "gitscrub-recent-repos"
)

// RecentRepo describes a cached repository entry stored locally for zero-API reloads.
type RecentRepo struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Branch   string `json:"branch"`
	URL      string `json:"url"`
	Commits  int    `json:"commits"`
	CachedAt int64  `json:"cachedAt"`
}

func awaitPromise(p js.Value) (js.Value, bool) {
	if !p.Truthy() || p.Get("then").Type() != js.TypeFunction {
		return js.Undefined(), false
	}
	type result struct {
		val js.Value
		ok  bool
	}
	ch := make(chan result, 1)
	var thenFn, catchFn js.Func
	thenFn = js.FuncOf(func(this js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		ch <- result{val: v, ok: true}
		return nil
	})
	catchFn = js.FuncOf(func(this js.Value, args []js.Value) any {
		ch <- result{val: js.Undefined(), ok: false}
		return nil
	})
	p.Call("then", thenFn, catchFn)
	res := <-ch
	thenFn.Release()
	catchFn.Release()
	return res.val, res.ok
}

func cacheRequestURL(key string) string {
	return "https://gitscrub.local/v1/" + url.PathEscape(key)
}

func openBrowserCache() (js.Value, bool) {
	caches := window.Get("caches")
	if !caches.Truthy() || caches.Get("open").Type() != js.TypeFunction {
		return js.Undefined(), false
	}
	return awaitPromise(caches.Call("open", repoCacheName))
}

func saveRepoToPersistentCache(key, rawURL string, repo *provider.Repository) {
	if repo == nil || key == "" {
		return
	}
	rawBytes, err := json.Marshal(repo)
	if err != nil {
		return
	}
	payload := string(rawBytes)

	saved := false
	if cacheObj, ok := openBrowserCache(); ok && cacheObj.Truthy() {
		respCtor := js.Global().Get("Response")
		if respCtor.Truthy() {
			headers := js.Global().Get("Object").New()
			headers.Set("Content-Type", "application/json")
			init := js.Global().Get("Object").New()
			init.Set("headers", headers)
			resp := respCtor.New(payload, init)
			if _, ok := awaitPromise(cacheObj.Call("put", cacheRequestURL(key), resp)); ok {
				saved = true
			}
		}
	}

	// Fallback for environments without Cache API (bounded to 1.5 MB).
	if !saved && len(payload) < 1500*1024 {
		setStorage("gitscrub-cache:"+key, payload)
		saved = true
	}

	if saved {
		recordRecentRepo(RecentRepo{
			Key:      key,
			Name:     repo.Name,
			Branch:   repo.DefaultBranch,
			URL:      rawURL,
			Commits:  len(repo.Commits),
			CachedAt: time.Now().Unix(),
		})
	}
}

func loadRepoFromPersistentCache(key string) (*provider.Repository, bool) {
	if key == "" {
		return nil, false
	}
	var payload string
	if cacheObj, ok := openBrowserCache(); ok && cacheObj.Truthy() {
		if resp, ok := awaitPromise(cacheObj.Call("match", cacheRequestURL(key))); ok && resp.Truthy() {
			if txtVal, ok := awaitPromise(resp.Call("text")); ok && txtVal.Type() == js.TypeString {
				payload = txtVal.String()
			}
		}
	}
	if payload == "" {
		payload = getStorage("gitscrub-cache:"+key, "")
	}
	if payload == "" {
		return nil, false
	}
	var repo provider.Repository
	if err := json.Unmarshal([]byte(payload), &repo); err != nil {
		return nil, false
	}
	if len(repo.Commits) == 0 {
		return nil, false
	}
	return &repo, true
}

func deleteRepoFromPersistentCache(key string) {
	if key == "" {
		return
	}
	if cacheObj, ok := openBrowserCache(); ok && cacheObj.Truthy() {
		awaitPromise(cacheObj.Call("delete", cacheRequestURL(key)))
	}
	ls := js.Global().Get("localStorage")
	if ls.Truthy() {
		ls.Call("removeItem", "gitscrub-cache:"+key)
	}
}

func listRecentCachedRepos() []RecentRepo {
	raw := getStorage(recentStorageKey, "")
	if raw == "" {
		return nil
	}
	var list []RecentRepo
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	return list
}

func recordRecentRepo(entry RecentRepo) {
	existing := listRecentCachedRepos()
	out := make([]RecentRepo, 0, 6)
	out = append(out, entry)
	for _, item := range existing {
		if item.Key == entry.Key || (item.Name == entry.Name && item.Branch == entry.Branch) {
			continue
		}
		out = append(out, item)
		if len(out) >= 6 {
			break
		}
	}
	if b, err := json.Marshal(out); err == nil {
		setStorage(recentStorageKey, string(b))
	}
}
