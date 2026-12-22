// Watches the message box, swaps private values before a message leaves, and
// restores them in what the page shows. If a swap cannot be confirmed, nothing
// is sent.
(() => {
  if (globalThis.__decoyContent) return;
  globalThis.__decoyContent = true;

  const WAIT = 8000; // first use may have to start the engine
  let settings = { enabled: true, paste: true, files: true };
  let pairs = []; // [decoy, real]
  let decoyRx = null;
  let realOf = new Map();
  let numeric = false;
  let xray = false; // show the page as the assistant sees it

  const alive = () => !!chrome.runtime?.id;
  const ask = (m) =>
    new Promise((ok, no) => {
      if (!alive()) return no(new Error("Decoy was updated. Reload this page."));
      const t = setTimeout(() => no(new Error("Decoy did not answer.")), WAIT);
      chrome.runtime.sendMessage(m).then(
        (r) => (clearTimeout(t), r && !r.error ? ok(r) : no(new Error(r?.error || "Decoy did not answer."))),
        (e) => (clearTimeout(t), no(e)),
      );
    });

  // ---- matching --------------------------------------------------------

  const WORD = /[\p{L}\p{N}\p{M}]/u;
  const esc = (s) => s.replace(/[\\^$.*+?()[\]{}|/]/g, "\\$&");
  const wordFirst = (s) => WORD.test(String.fromCodePoint(s.codePointAt(0)));
  const wordLast = (s) => WORD.test([...s.slice(-2)].at(-1));
  function matcher(list) {
    if (!list.length) return null;
    const alts = [...new Set(list)]
      .sort((a, b) => b.length - a.length)
      .map((s) => (wordFirst(s) ? "(?<![\\p{L}\\p{N}\\p{M}])" : "") + esc(s) + (wordLast(s) ? "(?![\\p{L}\\p{N}\\p{M}])" : ""));
    return new RegExp(alts.join("|"), "gu");
  }

  function setPairs(p) {
    pairs = p;
    realOf = new Map();
    numeric = false;
    for (const [d, r] of p) {
      realOf.set(d, r);
      if (/^\p{L}+$/u.test(d) && !realOf.has(d.toUpperCase())) realOf.set(d.toUpperCase(), r.toUpperCase());
      if (d.replace(/\D/g, "").length >= 7) numeric = true;
    }
    decoyRx = matcher([...realOf.keys()]);
    if (document.documentElement) restoreTree(document.documentElement);
    refresh();
  }

  // ---- restoring what the page shows -------------------------------------

  const SKIP = new Set(["SCRIPT", "STYLE", "NOSCRIPT", "TEXTAREA"]);
  const canMark = typeof Highlight === "function" && CSS.highlights;
  const restoredMarks = canMark ? new Highlight() : null;
  const foundMarks = canMark ? new Highlight() : null;
  if (canMark) {
    CSS.highlights.set("decoy-restored", restoredMarks);
    CSS.highlights.set("decoy-found", foundMarks);
  }
  const marksOf = new WeakMap(); // text node -> its ranges
  const asSent = new WeakMap(); // text node -> { sent, shown }

  const editable = (n) => {
    const p = n.parentElement;
    return !p || SKIP.has(p.tagName) || p.isContentEditable || !!p.closest("[contenteditable]:not([contenteditable=false])");
  };

  function show(node, text, spans) {
    for (const r of marksOf.get(node) || []) restoredMarks?.delete(r);
    marksOf.delete(node);
    if (node.nodeValue !== text) node.nodeValue = text;
    if (!canMark || !spans?.length) return;
    const rs = spans.map(([s, e]) => {
      const r = new Range();
      r.setStart(node, s);
      r.setEnd(node, e);
      restoredMarks.add(r);
      return r;
    });
    marksOf.set(node, rs);
  }

  const slow = new Map(); // nodes whose numbers need the engine's help
  function restoreNode(node) {
    const text = node.nodeValue;
    if (xray || !decoyRx || !text || text.length < 2) return;
    const prev = asSent.get(node);
    if (prev && prev.shown === text) return;
    let hit = false;
    const spans = [];
    let shift = 0;
    decoyRx.lastIndex = 0;
    const shown = text.replace(decoyRx, (m, at) => {
      hit = true;
      const real = realOf.get(m);
      spans.push([at + shift, at + shift + real.length]);
      shift += real.length - m.length;
      return real;
    });
    if (hit) {
      if (editable(node)) return;
      asSent.set(node, { sent: text, shown });
      show(node, shown, spans);
    } else if (numeric && /\d[\d ().-]{5,}\d/.test(text) && !editable(node)) {
      if (!slow.size) setTimeout(restoreSlow, 0);
      slow.set(node, text);
    }
  }

  async function restoreSlow() {
    const batch = [...slow];
    slow.clear();
    const { texts } = await ask({ op: "restore", texts: batch.map((b) => b[1]) }).catch(() => ({ texts: [] }));
    texts.forEach((shown, i) => {
      const [node, was] = batch[i];
      if (shown === was || node.nodeValue !== was || xray) return;
      asSent.set(node, { sent: was, shown });
      show(node, shown, null);
    });
  }

  function eachText(root, f) {
    if (root.nodeType === Node.TEXT_NODE) return f(root);
    const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    const all = [];
    while (w.nextNode()) all.push(w.currentNode);
    all.forEach(f);
  }
  const restoreTree = (root) => decoyRx && eachText(root, restoreNode);

  // Mutation callbacks run before the next paint, so decoys never flash up.
  const watcher = new MutationObserver((ms) => {
    if (!decoyRx) return;
    for (const m of ms) {
      if (m.type === "characterData") restoreNode(m.target);
      else m.addedNodes.forEach(restoreTree);
    }
  });
  watcher.observe(document, { subtree: true, childList: true, characterData: true });

  function setXray(on) {
    xray = on;
    eachText(document.documentElement, (n) => {
      const s = asSent.get(n);
      if (s && n.nodeValue === (on ? s.shown : s.sent)) {
        show(n, on ? s.sent : s.shown, null);
      }
    });
    if (!on) restoreTree(document.documentElement);
  }

  // ---- reading and writing the message box -------------------------------

  const isField = (el) => el instanceof HTMLTextAreaElement;
  function composerOf(e) {
    for (const n of e.composedPath()) {
      if (!(n instanceof HTMLElement)) continue;
      if (isField(n)) return n.readOnly || n.disabled ? null : n;
      if (n.isContentEditable) {
        let top = n;
        while (top.parentElement?.isContentEditable) top = top.parentElement;
        return top;
      }
    }
    return null;
  }

  const BLOCK = /^(P|DIV|LI|PRE|BLOCKQUOTE|H[1-6]|TR)$/;
  // The text of a rich editor, plus where each piece of it lives in the DOM.
  function read(el) {
    if (isField(el)) return { text: el.value, segs: null };
    let text = "";
    const segs = [];
    const walk = (n) => {
      for (const c of n.childNodes) {
        if (c.nodeType === Node.TEXT_NODE) {
          segs.push([c, text.length]);
          text += c.nodeValue;
        } else if (c.nodeName === "BR") {
          if (!/trailingBreak/.test(c.className)) text += "\n";
        } else if (c.nodeType === Node.ELEMENT_NODE && c.getAttribute("contenteditable") !== "false") {
          const block = BLOCK.test(c.nodeName);
          if (block && text && !text.endsWith("\n")) text += "\n";
          walk(c);
          if (block && c.nextSibling && !text.endsWith("\n")) text += "\n";
        }
      }
    };
    walk(el);
    return { text: text.replaceAll("\u00a0", " "), segs };
  }

  function rangeOf(segs, start, end) {
    const spot = (at, last) => {
      for (let i = segs.length - 1; i >= 0; i--) {
        const [n, s] = segs[i];
        if (last ? s < at : s <= at) return [n, Math.min(at - s, n.nodeValue.length)];
      }
      return null;
    };
    const a = spot(start, false);
    const b = spot(end, true);
    if (!a || !b) return null;
    const r = new Range();
    r.setStart(...a);
    r.setEnd(...b);
    return r;
  }

  const pause = (ms) => new Promise((r) => setTimeout(r, ms));
  const selectionOf = (el) => el.getRootNode().getSelection?.() || getSelection();

  function setField(el, text) {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(el, text);
    el.dispatchEvent(new InputEvent("input", { bubbles: true, composed: true, inputType: "insertText" }));
  }

  // Editors keep their own model of the text, so changes have to arrive the
  // way a person's would: select, then type or paste.
  async function insert(el, text) {
    if (isField(el)) {
      const [s, e] = [el.selectionStart, el.selectionEnd];
      setField(el, el.value.slice(0, s) + text + el.value.slice(e));
      el.setSelectionRange(s + text.length, s + text.length);
      return;
    }
    if (text.includes("\n")) {
      const dt = new DataTransfer();
      dt.setData("text/plain", text);
      const ev = new ClipboardEvent("paste", { bubbles: true, cancelable: true, composed: true, clipboardData: dt });
      ours.add(ev);
      const node = selectionOf(el).focusNode;
      const at = node?.nodeType === Node.TEXT_NODE ? node.parentElement : node;
      if (!(at && el.contains(at) ? at : el).dispatchEvent(ev)) return;
    }
    document.execCommand("insertText", false, text);
  }

  const squash = (s) => s.replace(/\s+/g, "");
  const gone = (text, fs) => {
    const t = squash(text);
    return fs.every((f) => t.includes(squash(f.decoy))) && !matcher(fs.map((f) => f.value))?.test(text);
  };

  // swap replaces every private value in the box and confirms that it worked.
  async function swap(el) {
    const { text } = read(el);
    const r = await ask({ op: "cloak", text });
    setPairs(r.pairs);
    const fs = r.findings.filter((f) => !f.kept);
    if (!fs.length) return { ok: true, fs };
    guard(fs);
    if (isField(el)) {
      setField(el, r.text);
      await pause(0);
      return { ok: gone(read(el).text, fs), fs };
    }
    el.focus();
    const sel = selectionOf(el);
    for (const f of [...fs].reverse()) {
      const range = rangeOf(read(el).segs, f.start, f.end);
      if (!range) break;
      sel.removeAllRanges();
      sel.addRange(range);
      await pause(12); // editors pick up the selection asynchronously
      await insert(el, f.decoy);
      await pause(0);
    }
    await pause(20);
    if (!gone(read(el).text, fs)) {
      const all = new Range();
      all.selectNodeContents(el);
      sel.removeAllRanges();
      sel.addRange(all);
      await pause(20);
      await insert(el, r.text);
      await pause(40);
    }
    return { ok: gone(read(el).text, fs), fs };
  }

  // ---- watching what is typed ---------------------------------------------

  let box = null; // the message box last typed in
  let last = { text: "", findings: [] }; // newest check of it
  let asked = 0;
  let timer = 0;
  const open = () => last.findings.filter((f) => !f.kept);

  async function check(el) {
    const { text } = read(el);
    const n = ++asked;
    if (text.trim() === "") {
      last = { text, findings: [] };
      return render();
    }
    if (text === last.text) return render();
    const r = await ask({ op: "peek", text }).catch(() => null);
    if (!r || n !== asked) return;
    last = { text, findings: r.findings };
    document.dispatchEvent(new CustomEvent("decoy-settled"));
    mark(el);
    render();
  }

  function mark(el) {
    foundMarks?.clear();
    if (!foundMarks || isField(el)) return;
    const { text, segs } = read(el);
    if (text !== last.text) return;
    for (const f of open()) {
      const r = rangeOf(segs, f.start, f.end);
      if (r) foundMarks.add(r);
    }
  }

  function refresh() {
    if (busy || !box?.isConnected || !settings.enabled) return;
    last = { text: null, findings: [] };
    check(box);
  }

  addEventListener("input", (e) => {
    const el = settings.enabled && composerOf(e);
    if (!el) return;
    box = el;
    foundMarks?.clear();
    clearTimeout(timer);
    timer = setTimeout(() => check(el), 110);
  }, true);
  addEventListener("focusin", (e) => {
    const el = composerOf(e);
    if (el && el !== box) {
      box = el;
      if (settings.enabled) check(el);
    }
  }, true);

  // ---- holding the send --------------------------------------------------

  const ours = new WeakSet(); // events Decoy made itself
  let passing = false;
  let busy = false;

  const stop = (e) => {
    e.preventDefault();
    e.stopImmediatePropagation();
  };
  // True when the text on screen has been checked and holds nothing private.
  const clear = (el) => {
    const { text } = read(el);
    return text.trim() === "" || (text === last.text && el === box && !open().length);
  };

  async function send(el, resend) {
    busy = true;
    box = el;
    say("work", "Checking");
    try {
      const r = await swap(el);
      if (!r.ok) throw new Error("This page did not accept the swap.");
      asked++; // drop any check still on its way
      last = { text: read(el).text, findings: [] };
      foundMarks?.clear();
      passing = true;
      try {
        await resend();
      } finally {
        passing = false;
      }
      r.fs.length ? say("done", `Sent with ${count(r.fs.length, "decoy", "decoys")}`) : render();
    } catch (e) {
      say("fail", `Not sent. ${e.message}`);
    } finally {
      busy = false;
    }
  }

  const SENDISH = /\bsend\b|submit|send-?button|senden|envoyer|enviar|invia|भेज|পাঠা/i;
  const nameOf = (b) => [b.getAttribute("aria-label"), b.dataset.testid, b.title, b.id, b.getAttribute("type") === "submit" ? "submit" : ""].join(" ");
  function area(el) {
    let a = el;
    for (let i = 0; i < 8 && a.parentElement; i++) {
      a = a.parentElement;
      if (a.tagName === "FORM" || a.querySelector("button,[role=button]")) return a.closest("form") || a;
    }
    return a;
  }
  function sendButton(el) {
    let a = area(el);
    for (let i = 0; i < 4 && a; i++, a = a.parentElement) {
      const b = [...a.querySelectorAll("button,[role=button]")].filter((b) => !b.disabled && b.getAttribute("aria-disabled") !== "true" && SENDISH.test(nameOf(b)));
      if (b.length) return b.at(-1);
    }
    return null;
  }

  addEventListener("keydown", (e) => {
    if (passing || ours.has(e) || !settings.enabled) return;
    if (e.key !== "Enter" || e.shiftKey || e.altKey || e.isComposing || e.keyCode === 229) return;
    const el = composerOf(e);
    if (!el) return;
    if (busy) return stop(e);
    if (clear(el)) return;
    stop(e);
    const target = e.composedPath()[0];
    const { ctrlKey, metaKey } = e;
    send(el, async () => {
      const before = read(el).text;
      for (const type of ["keydown", "keypress", "keyup"]) {
        const k = new KeyboardEvent(type, { key: "Enter", code: "Enter", keyCode: 13, which: 13, bubbles: true, cancelable: true, composed: true, ctrlKey, metaKey });
        ours.add(k);
        (target.isConnected ? target : el).dispatchEvent(k);
      }
      await pause(150);
      // Some pages only trust real key presses; press their button instead.
      if (el.isConnected && read(el).text === before) sendButton(el)?.click();
    });
  }, true);

  addEventListener("click", (e) => {
    if (passing || ours.has(e) || !settings.enabled || !box?.isConnected) return;
    const b = e.composedPath().find((n) => n instanceof HTMLElement && (n.tagName === "BUTTON" || n.getAttribute("role") === "button"));
    if (!b || box.contains(b) || !SENDISH.test(nameOf(b))) return;
    if (busy) return stop(e);
    if (clear(box)) return;
    stop(e);
    const el = box;
    send(el, async () => (b.isConnected && !b.disabled ? b : sendButton(el))?.click());
  }, true);

  addEventListener("submit", (e) => {
    if (passing || !settings.enabled || !box?.isConnected || !e.target.contains(box)) return;
    if (busy) return stop(e);
    if (clear(box)) return;
    stop(e);
    const form = e.target;
    send(box, async () => form.requestSubmit());
  }, true);

  // Pasted text is swapped before the page sees it at all.
  addEventListener("paste", (e) => {
    if (ours.has(e) || !settings.enabled || !settings.paste) return;
    const el = composerOf(e);
    const from = e.clipboardData;
    const text = from?.getData("text/plain");
    if (!el || !text || from.files.length) return;
    const kept = [...from.types].map((t) => [t, from.getData(t)]);
    const target = e.composedPath()[0];
    stop(e);
    ask({ op: "cloak", text }).then(async (r) => {
      const fs = r.findings.filter((f) => !f.kept);
      const dt = new DataTransfer();
      if (fs.length) {
        setPairs(r.pairs);
        guard(fs);
        dt.setData("text/plain", r.text);
      } else for (const [t, d] of kept) dt.setData(t, d);
      const ev = new ClipboardEvent("paste", { bubbles: true, cancelable: true, composed: true, clipboardData: dt });
      ours.add(ev);
      if ((target.isConnected ? target : el).dispatchEvent(ev)) {
        if (isField(el)) await insert(el, r.text);
        else document.execCommand("insertText", false, r.text);
      }
      box = el;
      if (fs.length) say("done", `Pasted with ${count(fs.length, "decoy", "decoys")}`);
      setTimeout(() => check(el), 60);
    }, (err) => say("fail", `Not pasted. ${err.message}`));
  }, true);

  // ---- files ----------------------------------------------------------------

  const TEXTY = /\.(txt|md|csv|tsv|json|jsonl|ya?ml|xml|html?|css|m?[jt]sx?|py|go|rs|rb|php|java|kt|c|h|cc|cpp|cs|sh|sql|log|ini|toml|env|conf|cfg|tex|srt|eml)$|^\.env/i;
  const DOCS = /\.(pdf|docx?|xlsx?|pptx?|odt|ods|rtf)$/i;
  const texty = (f) => f.size < 3e6 && (f.type.startsWith("text/") || TEXTY.test(f.name));

  async function cleanFiles(files) {
    const dt = new DataTransfer();
    let n = 0;
    for (const f of files) {
      if (!texty(f)) {
        dt.items.add(f);
        continue;
      }
      const r = await ask({ op: "cloak", text: await f.text() });
      const fs = r.findings.filter((x) => !x.kept);
      if (fs.length) {
        n += fs.length;
        setPairs(r.pairs);
        guard(fs);
        dt.items.add(new File([r.text], f.name, { type: f.type, lastModified: f.lastModified }));
      } else dt.items.add(f);
    }
    const docs = [...files].filter((f) => DOCS.test(f.name));
    if (n) say("done", `Attached with ${count(n, "decoy", "decoys")}`);
    if (docs.length) say("fail", `${docs[0].name} was attached as it is. Decoy can only check text files.`);
    return dt;
  }

  addEventListener("change", (e) => {
    const input = e.composedPath()[0];
    if (ours.has(e) || !settings.enabled || !settings.files || input?.type !== "file" || !input.files?.length) return;
    const files = [...input.files];
    if (!files.some((f) => texty(f) || DOCS.test(f.name))) return;
    stop(e);
    cleanFiles(files).then((dt) => {
      input.files = dt.files;
      const ev = new Event("change", { bubbles: true, composed: true });
      ours.add(ev);
      input.dispatchEvent(ev);
    }, (err) => ((input.value = ""), say("fail", `Not attached. ${err.message}`)));
  }, true);

  addEventListener("drop", (e) => {
    const files = [...(e.dataTransfer?.files || [])];
    if (ours.has(e) || !settings.enabled || !settings.files || !files.some((f) => texty(f) || DOCS.test(f.name))) return;
    const target = e.composedPath()[0];
    const { clientX, clientY } = e;
    stop(e);
    cleanFiles(files).then((dt) => {
      const ev = new DragEvent("drop", { bubbles: true, cancelable: true, composed: true, dataTransfer: dt, clientX, clientY });
      ours.add(ev);
      target.dispatchEvent(ev);
    }, (err) => say("fail", `Not attached. ${err.message}`));
  }, true);

  // ---- second lock: requests and clipboard, asked for by page.js -----------

  const guarded = new Map(); // real -> decoy, values flagged on this page
  const guard = (fs) => fs.forEach((f) => f.value.length >= 4 && guarded.set(f.value, f.decoy));

  function fixOut(body) {
    const live = new Map(guarded);
    for (const f of last.findings) f.kept ? live.delete(f.value) : f.value.length >= 4 && live.set(f.value, f.decoy);
    if (!live.size) return body;
    const map = new Map();
    for (const [r, d] of live) {
      const j = (s) => JSON.stringify(s).slice(1, -1);
      map.set(r, d).set(j(r), j(d)).set(j(j(r)), j(j(d)));
    }
    const rx = matcher([...map.keys()]);
    const fix = (s) => s.replace(rx, (m) => map.get(m));
    let fixed;
    if (/^[\w.~%+-]+=/.test(body)) {
      const q = new URLSearchParams(body);
      const out = new URLSearchParams();
      let hit = false;
      for (const [k, v] of q) {
        const f = fix(v);
        hit ||= f !== v;
        out.append(k, f);
      }
      fixed = hit ? out.toString() : body;
    } else fixed = fix(body);
    // The decoy is in use now, so the engine has to remember it.
    if (fixed !== body && last.text) ask({ op: "cloak", text: last.text }).then((r) => setPairs(r.pairs), () => {});
    return fixed;
  }

  document.addEventListener("decoy-ask", (e) => {
    let detail = null;
    try {
      const { kind, text } = JSON.parse(e.detail);
      if (kind === "out" && settings.enabled) detail = fixOut(text);
      // Text typed since the last check could be in this request: hold it.
      if (kind === "wait" && settings.enabled && box?.isConnected && !clear(box) && read(box).text !== last.text) detail = "yes";
      if (kind === "in" && decoyRx && !xray) detail = text.replace(decoyRx, (m) => realOf.get(m));
    } catch {}
    document.dispatchEvent(new CustomEvent("decoy-answer", { detail }));
  });

  // ---- the tag beside the message box -------------------------------------

  const count = (n, one, many) => `${n} ${n === 1 ? one : many}`;
  let ui = null;
  let note = null; // { kind, text } shown instead of the count
  let noteTimer = 0;
  let expanded = false;

  function build() {
    const host = document.createElement("decoy-tag");
    host.style.cssText = "all:initial;position:fixed;z-index:2147483646;top:0;left:0;width:0;height:0";
    const root = host.attachShadow({ mode: "closed" });
    root.innerHTML = `<style>
      :host{color-scheme:light}
      *{box-sizing:border-box;font:500 13px/1.35 ui-sans-serif,system-ui,-apple-system,"Segoe UI",sans-serif;margin:0}
      .wrap{position:fixed;display:flex;flex-direction:column;align-items:flex-end;gap:6px}
      .wrap[hidden]{display:none}
      .tag{display:flex;align-items:center;gap:7px;border:0;border-radius:999px;padding:5px 12px 5px 6px;background:#0f5b46;color:#fff;cursor:pointer;box-shadow:0 1px 4px rgb(8 40 32/.35)}
      .tag:hover{background:#0b4938}
      .tag:focus-visible,.row button:focus-visible{outline:2px solid #e2a21b;outline-offset:2px}
      .tag.fail{background:#8c2f1b;border-radius:12px;max-width:340px;text-align:left}
      .tag svg{width:22px;height:22px;flex:none}
      .list{width:min(400px,calc(100vw - 24px));max-height:min(320px,50vh);overflow:auto;background:#fff;color:#14211f;border-radius:14px;box-shadow:0 6px 28px rgb(8 40 32/.32);padding:4px 0}
      .row{display:grid;grid-template-columns:1fr auto;gap:2px 12px;align-items:center;padding:9px 14px}
      .row+.row{border-top:1px solid #dce6e8}
      .v{overflow-wrap:anywhere;font-weight:600}
      .d{overflow-wrap:anywhere;color:#0f6b52}
      .kept .d{color:#8c2f1b}
      .row button{grid-row:1/3;grid-column:2;border:1px solid #b9cacd;background:#fff;color:#14211f;border-radius:8px;padding:5px 10px;cursor:pointer}
      .row button:hover{background:#edf3f4}
    </style><div class="wrap" hidden><div class="list" hidden></div><button class="tag" type="button"><svg viewBox="0 0 128 128" aria-hidden="true"><path fill="#6b3420" d="M20 74c1 24 18 36 48 36 30 0 47-14 52-41 1-6-5-7-9-4-9 7-20 8-31 3-16-8-38-9-60 6Z"/><path fill="#cfdcdf" d="M46 84c12-16 40-17 66-10-6 17-19 25-36 25-14 0-25-5-30-15Z"/><path fill="#9fb4b9" d="M58 88c14-8 32-9 47-6-7 11-18 16-30 16-8 0-14-4-17-10Z"/><path fill="#178463" d="M34 26c4-12 17-18 29-14 12 4 18 15 16 27-1 9 1 17 4 25-13 6-33 7-47 1 5-7 5-15 1-22-3-6-5-11-3-17Z"/><path fill="#fff" d="M36.5 62c14 6 33 5 46 0 .8 2.5 1.4 4.7 1.6 7-15 6-34 6-49.6 0 1-2.3 1.6-4.6 2-7Z"/><path fill="#e2a21b" d="M35 30C23 29 11 33 4 40c-2 2-1 5 2 6 10 3 22 3 31-2 2-5 1-10-2-14Z"/><path fill="#b87a08" d="M5 41c10 2 21 1 32-3 .4 2 .5 4 0 6-9 5-21 5-31 2-2-1-3-3-1-5Z"/><circle cx="51" cy="29" r="5" fill="#fff"/><circle cx="50" cy="29" r="3.2" fill="#14211f"/></svg><span></span></button></div>`;
    document.documentElement.append(host);
    ui = { host, wrap: root.querySelector(".wrap"), list: root.querySelector(".list"), tag: root.querySelector(".tag"), label: root.querySelector("span") };
    ui.tag.onclick = () => {
      if (note?.kind === "fail") {
        note = null;
      } else expanded = !expanded;
      render();
    };
    const again = () => ui && !ui.wrap.hidden && requestAnimationFrame(place);
    addEventListener("scroll", again, true);
    addEventListener("resize", again);
  }

  function say(kind, text) {
    note = { kind, text };
    clearTimeout(noteTimer);
    if (kind !== "work") noteTimer = setTimeout(() => ((note = null), render()), kind === "fail" ? 9000 : 2600);
    render();
  }

  // Decoys already sitting in the box, from a paste or an earlier swap.
  function placed() {
    if (!decoyRx || !last.text) return [];
    decoyRx.lastIndex = 0;
    return [...new Set(last.text.match(decoyRx) || [])].map((d) => ({ decoy: d, value: realOf.get(d) }));
  }

  function render() {
    const fs = settings.enabled ? last.findings : [];
    const seen = new Map();
    for (const f of fs) if (!seen.has(f.value)) seen.set(f.value, f);
    const in_ = settings.enabled ? placed() : [];
    const hide = [...seen.values()].filter((f) => !f.kept).length;
    if (window === top) chrome.runtime?.id && chrome.runtime.sendMessage({ op: "badge", n: hide }).catch(() => {});
    const any = note || seen.size || in_.length;
    if (!any && !ui) return;
    if (!ui || !ui.host.isConnected) build();
    ui.wrap.hidden = !any;
    if (!any) return void (expanded = false);
    ui.tag.className = "tag " + (note?.kind || "");
    ui.label.textContent = note ? note.text : hide ? `${count(hide, "value", "values")} to swap when you send` : in_.length ? `${count(in_.length, "decoy", "decoys")} in place` : `Sending ${count(seen.size, "real value", "real values")}`;
    ui.tag.setAttribute("aria-expanded", String(expanded));
    ui.list.hidden = !expanded || !(seen.size + in_.length);
    ui.list.textContent = "";
    if (!ui.list.hidden) {
      const row = (value, decoy, kept, label, act) => {
        const r = document.createElement("div");
        r.className = "row" + (kept ? " kept" : "");
        const v = document.createElement("div");
        v.className = "v";
        v.textContent = value.length > 80 ? value.slice(0, 77) + "..." : value;
        const d = document.createElement("div");
        d.className = "d";
        d.textContent = kept ? "will be sent as it is" : "AI sees " + (decoy.length > 60 ? decoy.slice(0, 57) + "..." : decoy);
        const b = document.createElement("button");
        b.type = "button";
        b.textContent = label;
        b.onclick = act;
        r.append(v, b, d);
        ui.list.append(r);
      };
      for (const f of seen.values()) row(f.value, f.decoy, f.kept, f.kept ? "Swap it" : "Send real", () => keep(f.value, !f.kept));
      for (const p of in_) row(p.value, p.decoy, false, "Use real", () => putBack(p));
    }
    place();
  }

  function place() {
    if (!ui || ui.wrap.hidden) return;
    let r = box?.isConnected ? box.getBoundingClientRect() : new DOMRect(innerWidth - 320, innerHeight - 90, 300, 40);
    for (let a = box?.parentElement, i = 0; a && i < 6; a = a.parentElement, i++) {
      const p = a.getBoundingClientRect();
      if (p.height > 340 || p.width > r.width + 260) break;
      r = p;
      if (a.tagName === "FORM") break;
    }
    ui.wrap.style.right = Math.max(8, innerWidth - r.right + 6) + "px";
    ui.wrap.style.bottom = Math.min(innerHeight - 40, Math.max(8, innerHeight - r.top + 6)) + "px";
  }

  async function keep(value, on) {
    on ? guarded.delete(value) : null;
    await ask({ op: "keep", value, on }).catch(() => {});
    refresh();
  }

  async function putBack(p) {
    await keep(p.value, true);
    const el = box;
    if (!el?.isConnected) return;
    if (isField(el)) setField(el, el.value.replaceAll(p.decoy, p.value));
    else {
      for (let i = 0; i < 20; i++) {
        const { text, segs } = read(el);
        const at = text.indexOf(p.decoy);
        if (at < 0) break;
        const sel = selectionOf(el);
        el.focus();
        sel.removeAllRanges();
        sel.addRange(rangeOf(segs, at, at + p.decoy.length));
        await pause(12);
        await insert(el, p.value);
        await pause(0);
      }
    }
    check(el);
  }

  // ---- start ---------------------------------------------------------------

  chrome.runtime.onMessage.addListener((m, _, reply) => {
    if (m.op === "pairs") setPairs(m.pairs);
    if (m.op === "recheck") refresh();
    if (m.op === "xray") setXray(m.on ?? !xray), reply({ on: xray });
    if (m.op === "xray?") reply({ on: xray });
    if (m.op === "settings") {
      settings = m.settings;
      if (!settings.enabled) {
        foundMarks?.clear();
        last = { text: null, findings: [] };
      }
      render();
      refresh();
    }
  });
  ask({ op: "hello" }).then((r) => {
    settings = r.settings;
    setPairs(r.pairs);
  }, () => {});
})();
