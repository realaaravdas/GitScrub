//go:build js && wasm

package ui

import (
	"syscall/js"
)

var (
	doc    = js.Global().Get("document")
	window = js.Global().Get("window")
)

func byID(id string) js.Value {
	return doc.Call("getElementById", id)
}

func setHTML(el js.Value, markup string) {
	if el.Truthy() {
		el.Set("innerHTML", markup)
	}
}

func setText(el js.Value, text string) {
	if el.Truthy() {
		el.Set("textContent", text)
	}
}

func addEvent(el js.Value, event string, fn func(js.Value)) {
	if !el.Truthy() {
		return
	}
	cb := js.FuncOf(func(this js.Value, args []js.Value) any {
		var ev js.Value
		if len(args) > 0 {
			ev = args[0]
		}
		fn(ev)
		return nil
	})
	el.Call("addEventListener", event, cb)
}

func closestWithAttr(target js.Value, attr string) js.Value {
	cur := target
	for cur.Truthy() && cur.Get("nodeType").Int() == 1 {
		if cur.Call("hasAttribute", attr).Bool() {
			return cur
		}
		cur = cur.Get("parentElement")
	}
	return js.Null()
}

func getTheme() string {
	t := doc.Get("documentElement").Call("getAttribute", "data-theme")
	if t.Type() == js.TypeString && t.String() != "" {
		return t.String()
	}
	return "dark"
}

func toggleTheme() string {
	next := "light"
	if getTheme() == "light" {
		next = "dark"
	}
	doc.Get("documentElement").Call("setAttribute", "data-theme", next)
	ls := js.Global().Get("localStorage")
	if ls.Truthy() {
		ls.Call("setItem", "gitscrub-theme", next)
	}
	return next
}

func getStorage(key, fallback string) string {
	ls := js.Global().Get("localStorage")
	if !ls.Truthy() {
		return fallback
	}
	v := ls.Call("getItem", key)
	if v.Type() == js.TypeString && v.String() != "" {
		return v.String()
	}
	return fallback
}

func setStorage(key, val string) {
	ls := js.Global().Get("localStorage")
	if ls.Truthy() {
		ls.Call("setItem", key, val)
	}
}
