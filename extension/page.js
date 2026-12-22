// Runs in the page's own world, as a second lock behind content.js. Requests
// that still hold a value Decoy has flagged (a draft being auto-saved, a send
// button it did not recognise) are fixed on the way out. Text a "Copy" button
// puts on the clipboard gets its real values back.
(() => {
  if (window.__decoy) return;
  Object.defineProperty(window, "__decoy", { value: true });

  const doc = document;
  const dispatch = EventTarget.prototype.dispatchEvent;
  const ask = (kind, text) => {
    let answer = null;
    const on = (e) => (answer = e.detail);
    doc.addEventListener("decoy-answer", on, { once: true });
    dispatch.call(doc, new CustomEvent("decoy-ask", { detail: JSON.stringify({ kind, text }) }));
    doc.removeEventListener("decoy-answer", on);
    return typeof answer === "string" ? answer : text;
  };
  const out = (body) => {
    if (typeof body === "string") return ask("out", body);
    if (body instanceof URLSearchParams) return new URLSearchParams(ask("out", body.toString()));
    return body;
  };

  const fetch0 = window.fetch;
  window.fetch = function (input, init) {
    try {
      const has = init?.body != null || (input instanceof Request && input.body);
      if (has && ask("wait", "") === "yes") {
        return new Promise((go) => {
          const t = setTimeout(go, 3000);
          doc.addEventListener("decoy-settled", () => (clearTimeout(t), go()), { once: true });
        }).then(() => guarded.call(this, input, init));
      }
    } catch {}
    return guarded.call(this, input, init);
  };
  function guarded(input, init) {
    try {
      if (init && init.body != null) {
        const b = out(init.body);
        if (b !== init.body) init = { ...init, body: b };
      } else if (input instanceof Request && input.body && !init) {
        const type = input.headers.get("content-type") || "";
        if (/json|text|urlencoded/.test(type)) {
          return input.clone().text().then((t) => {
            const b = out(t);
            return b === t ? fetch0.call(this, input) : fetch0.call(this, new Request(input, { body: b }));
          });
        }
      }
    } catch {}
    return fetch0.call(this, input, init);
  }

  const wrap = (proto, name) => {
    const f0 = proto?.[name];
    if (!f0) return;
    proto[name] = function (...a) {
      try {
        const i = name === "sendBeacon" ? 1 : 0;
        if (a.length > i) a[i] = out(a[i]);
      } catch {}
      return f0.apply(this, a);
    };
  };
  wrap(XMLHttpRequest.prototype, "send");
  wrap(WebSocket.prototype, "send");
  wrap(Navigator.prototype, "sendBeacon");

  const clip = window.Clipboard?.prototype;
  if (clip) {
    const text0 = clip.writeText;
    clip.writeText = function (t) {
      return text0.call(this, ask("in", String(t)));
    };
    const write0 = clip.write;
    clip.write = function (items) {
      const fixed = [...items].map((it) => {
        const parts = {};
        for (const type of it.types) {
          parts[type] = type.startsWith("text/")
            ? it.getType(type).then(async (b) => new Blob([ask("in", await b.text())], { type }))
            : it.getType(type);
        }
        return new ClipboardItem(parts, { presentationStyle: it.presentationStyle });
      });
      return write0.call(this, fixed);
    };
  }
})();
