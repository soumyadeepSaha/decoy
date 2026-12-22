// Package proxy sits between an AI client and its API. Requests go out with
// decoys in place of private values; replies, streamed or not, come back with
// the real values restored. It speaks the OpenAI, Anthropic and Gemini JSON
// shapes and anything that resembles them.
package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/soumyadeepSaha/decoy/engine"
)

const maxBody = 64 << 20

// Proxy is an http.Handler.
type Proxy struct {
	Engine *engine.Engine
	// Routes maps a first path segment to an upstream base URL. The empty key
	// takes everything else.
	Routes map[string]*url.URL
	// AllowOpaque forwards bodies Decoy cannot read, such as file uploads.
	// Off by default: what cannot be checked is not sent.
	AllowOpaque bool
	// AnyHost accepts requests addressed to names other than localhost.
	AnyHost bool
	// Log, if set, receives one line per request. It never contains values.
	Log    func(string)
	Client *http.Client
}

// Defaults are the public APIs behind /openai, /anthropic and /gemini.
func Defaults() map[string]*url.URL {
	r := map[string]*url.URL{}
	for k, v := range map[string]string{
		"openai":    "https://api.openai.com",
		"anthropic": "https://api.anthropic.com",
		"gemini":    "https://generativelanguage.googleapis.com",
	} {
		r[k], _ = url.Parse(v)
	}
	return r
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"type": "decoy_error", "message": "decoy: " + msg}})
}

func local(hostport string) bool {
	h, _, err := net.SplitHostPort(hostport)
	if err != nil {
		h = hostport
	}
	h = strings.Trim(h, "[]")
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (p *Proxy) target(path string) (*url.URL, string) {
	seg, rest, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	if u := p.Routes[seg]; u != nil && seg != "" {
		return u, "/" + rest
	}
	return p.Routes[""], path
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A web page that points its own domain at 127.0.0.1 must not get in.
	if !p.AnyHost && !local(r.Host) {
		fail(w, http.StatusForbidden, "only requests addressed to localhost are accepted")
		return
	}
	base, path := p.target(r.URL.EscapedPath())
	if base == nil {
		fail(w, http.StatusNotFound, "no upstream for this path; use /openai, /anthropic or /gemini, or start with -to URL")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		fail(w, http.StatusRequestEntityTooLarge, "request body is over 64 MB")
		return
	}
	var found []engine.Finding
	if len(bytes.TrimSpace(body)) > 0 {
		out, fs, err := p.cloak(body)
		switch {
		case err == nil:
			body, found = out, fs
		case !p.AllowOpaque:
			fail(w, http.StatusUnsupportedMediaType, "this request is not JSON, so it cannot be checked and was not sent; restart with -allow-uploads to let it through")
			return
		}
	}

	u := *base
	full := strings.TrimSuffix(base.EscapedPath(), "/") + path
	u.RawPath = full
	if u.Path, err = url.PathUnescape(full); err != nil {
		fail(w, http.StatusBadRequest, "bad path")
		return
	}
	u.RawQuery = r.URL.RawQuery
	req, err := http.NewRequestWithContext(r.Context(), r.Method, u.String(), bytes.NewReader(body))
	if err != nil {
		fail(w, http.StatusBadRequest, "bad request")
		return
	}
	req.Header = r.Header.Clone()
	for _, h := range []string{"Accept-Encoding", "Connection", "Content-Length", "Host", "Keep-Alive", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade"} {
		req.Header.Del(h) // without Accept-Encoding, net/http unzips for us
	}
	c := p.Client
	if c == nil {
		c = http.DefaultClient
	}
	start := time.Now()
	res, err := c.Do(req)
	if err != nil {
		if r.Context().Err() == nil {
			fail(w, http.StatusBadGateway, "could not reach "+u.Host)
		}
		return
	}
	defer res.Body.Close()
	for k, vs := range res.Header {
		if k != "Content-Length" && k != "Connection" && k != "Transfer-Encoding" {
			w.Header()[k] = vs
		}
	}
	ct := res.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "text/event-stream") {
		w.WriteHeader(res.StatusCode)
		p.events(w, res.Body)
	} else {
		b, err := io.ReadAll(res.Body)
		if err != nil {
			fail(w, http.StatusBadGateway, "the reply from "+u.Host+" was cut off")
			return
		}
		if strings.Contains(ct, "json") {
			if out, err := rewrite(b, p.restoreValue); err == nil {
				b = out
			}
		} else if strings.HasPrefix(ct, "text/") {
			b = []byte(p.Engine.Restore(string(b)))
		}
		w.WriteHeader(res.StatusCode)
		w.Write(b)
	}
	if p.Log != nil {
		p.Log(fmt.Sprintf("%s %s  %d  %s  %s", r.Method, r.URL.Path, res.StatusCode, time.Since(start).Round(time.Millisecond), Summary(found)))
	}
}

// Summary counts findings by kind: "hid 3 (name 2, key 1)".
func Summary(fs []engine.Finding) string {
	n := map[engine.Kind]int{}
	total := 0
	for _, f := range fs {
		if !f.Kept {
			n[f.Kind]++
			total++
		}
	}
	if total == 0 {
		return "nothing to hide"
	}
	var parts []string
	for k, c := range n {
		parts = append(parts, fmt.Sprintf("%s %d", k, c))
	}
	sort.Strings(parts)
	return fmt.Sprintf("hid %d (%s)", total, strings.Join(parts, ", "))
}

// free marks subtrees that hold user data under arbitrary keys: tool inputs
// and results. Everything in them is checked, whatever the key is called.
var free = map[string]bool{"input": true, "arguments": true, "args": true, "response": true, "output": true}

// structural keys carry protocol values that must arrive unchanged. Signed
// reasoning is left alone in both directions, or its signature would break.
var structural = map[string]bool{"model": true, "role": true, "type": true, "id": true, "name": true, "data": true,
	"media_type": true, "mime_type": true, "mimeType": true, "signature": true, "thoughtSignature": true, "thinking": true, "encrypted_content": true,
	"format": true, "detail": true, "effort": true, "service_tier": true, "status": true, "object": true, "stop_reason": true, "finish_reason": true, "finishReason": true}

func fixed(path []string) bool {
	if len(path) == 0 {
		return false
	}
	k := path[len(path)-1]
	if k == "thinking" || k == "signature" || k == "thoughtSignature" || k == "encrypted_content" {
		return true
	}
	for i, q := range path[:len(path)-1] {
		// The Responses API also calls its whole message list "input"; there
		// the usual keys still apply.
		if free[q] && !(i == 0 && (q == "input" || q == "output")) {
			return false
		}
		if i == 0 && (q == "tools" || q == "functions" || q == "tool_choice" || q == "response_format") {
			return true
		}
	}
	return structural[k] || strings.HasSuffix(k, "_id")
}

func embedded(path []string) bool { return len(path) > 0 && path[len(path)-1] == "arguments" }

func (p *Proxy) cloak(body []byte) ([]byte, []engine.Finding, error) {
	var all []engine.Finding
	var f func(path []string, s string) string
	f = func(path []string, s string) string {
		if fixed(path) || strings.HasPrefix(s, "data:") && len(s) > 256 {
			return s
		}
		if embedded(path) { // JSON inside a JSON string
			if out, err := rewrite([]byte(s), func(q []string, s string) string { return f(nil, s) }); err == nil {
				return string(out)
			}
		}
		out, fs := p.Engine.Cloak(s)
		all = append(all, fs...)
		return out
	}
	out, err := rewrite(body, f)
	return out, all, err
}

func (p *Proxy) restoreValue(path []string, s string) string {
	if fixed(path) {
		return s
	}
	if embedded(path) {
		if out, err := rewrite([]byte(s), func(_ []string, s string) string { return p.Engine.Restore(s) }); err == nil {
			return string(out)
		}
	}
	return p.Engine.Restore(s)
}
