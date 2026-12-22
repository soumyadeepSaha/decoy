//go:build js && wasm

// Command decoy-wasm is the engine for browsers. It defines one global,
// decoyEngine, whose offsets are UTF-16 so they fit JavaScript strings.
package main

import (
	"syscall/js"
	"unicode/utf8"

	"github.com/soumyadeepSaha/decoy/engine"
)

func main() {
	e := engine.New()
	fn := func(f func(a []js.Value) any) js.Func {
		return js.FuncOf(func(_ js.Value, a []js.Value) any { return f(a) })
	}
	list := func(v js.Value) (out []string) {
		for i := 0; i < v.Length(); i++ {
			out = append(out, v.Index(i).String())
		}
		return
	}
	js.Global().Set("decoyEngine", js.ValueOf(map[string]any{
		"peek": fn(func(a []js.Value) any { t := a[0].String(); return findings(t, e.Peek(t)) }),
		"cloak": fn(func(a []js.Value) any {
			t := a[0].String()
			out, fs := e.Cloak(t)
			return map[string]any{"text": out, "findings": findings(t, fs)}
		}),
		"restore": fn(func(a []js.Value) any { return e.Restore(a[0].String()) }),
		"pairs": fn(func(a []js.Value) any {
			out := []any{}
			for _, p := range e.Pairs() {
				out = append(out, []any{p.Decoy, p.Real})
			}
			return out
		}),
		"keep":     fn(func(a []js.Value) any { e.Keep(a[0].String(), a[1].Bool()); return nil }),
		"setWords": fn(func(a []js.Value) any { e.SetWords(list(a[0])); return nil }),
		"setOff": fn(func(a []js.Value) any {
			var ks []engine.Kind
			for _, k := range list(a[0]) {
				ks = append(ks, engine.Kind(k))
			}
			e.SetOff(ks)
			return nil
		}),
		"kinds": fn(func([]js.Value) any {
			var out []any
			for _, k := range engine.Kinds {
				out = append(out, string(k))
			}
			return out
		}),
		"size":   fn(func([]js.Value) any { return e.Len() }),
		"forget": fn(func([]js.Value) any { e.Forget(); return nil }),
		"export": fn(func([]js.Value) any { return string(e.Export()) }),
		"import": fn(func(a []js.Value) any { return e.Import([]byte(a[0].String())) == nil }),
	}))
	select {}
}

func findings(text string, fs []engine.Finding) any {
	o := make([]any, 0, len(fs))
	at, u := 0, 0
	to := func(b int) int {
		for at < b {
			r, n := utf8.DecodeRuneInString(text[at:])
			at += n
			u++
			if r > 0xFFFF {
				u++
			}
		}
		return u
	}
	for _, f := range fs {
		s := to(f.Start)
		o = append(o, map[string]any{"kind": string(f.Kind), "start": s, "end": to(f.End), "value": f.Value, "decoy": f.Decoy, "kept": f.Kept})
	}
	return o
}
