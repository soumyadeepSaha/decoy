// A stand-in chat app. The message box is one of the real editors that AI
// chats are built on; everything around it is React, streaming included.
import React, { useEffect, useRef, useState } from "react";
import { createRoot } from "react-dom/client";

import { EditorState } from "prosemirror-state";
import { EditorView } from "prosemirror-view";
import { schema } from "prosemirror-schema-basic";
import { keymap } from "prosemirror-keymap";
import { baseKeymap } from "prosemirror-commands";
import { history } from "prosemirror-history";

import { createEditor, $getRoot, $createParagraphNode, KEY_ENTER_COMMAND, COMMAND_PRIORITY_HIGH, CLEAR_EDITOR_COMMAND } from "lexical";
import { registerRichText } from "@lexical/rich-text";

import Quill from "quill";

const q = new URLSearchParams(location.search);
const kind = q.get("editor") || "prosemirror";

function mount(el, onSend, onEdit) {
  if (kind === "prosemirror") {
    const enter = (s, d, v) => (onSend(), true);
    const state = () => EditorState.create({ schema, plugins: [history(), keymap({ Enter: enter }), keymap(baseKeymap)] });
    const view = new EditorView(el, { state: state(), dispatchTransaction(tr) { view.updateState(view.state.apply(tr)); if (tr.docChanged) onEdit(); } });
    return { get: () => view.state.doc.textBetween(0, view.state.doc.content.size, "\n"), clear: () => view.updateState(state()) };
  }
  if (kind === "lexical") {
    const root = document.createElement("div");
    root.contentEditable = "true";
    el.append(root);
    const ed = createEditor({ namespace: "x", onError: (e) => { throw e; } });
    ed.setRootElement(root);
    registerRichText(ed);
    ed.registerCommand(KEY_ENTER_COMMAND, (e) => { if (e?.shiftKey) return false; e?.preventDefault(); onSend(); return true; }, COMMAND_PRIORITY_HIGH);
    ed.registerTextContentListener(onEdit);
    return { get: () => ed.getEditorState().read(() => $getRoot().getTextContent()), clear: () => ed.update(() => { $getRoot().clear().append($createParagraphNode()); }) };
  }
  if (kind === "quill") {
    const d = document.createElement("div");
    el.append(d);
    d.addEventListener("keydown", (e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); e.stopPropagation(); onSend(); } }, true);
    const ed = new Quill(d, { modules: { toolbar: false } });
    ed.on("text-change", onEdit);
    return { get: () => ed.getText().replace(/\n$/, ""), clear: () => ed.setText("") };
  }
}

function Field({ onSend, api }) {
  const [v, set] = useState("");
  api.current = { get: () => v, clear: () => set("") };
  return <textarea value={v} onChange={(e) => (set(e.target.value), window.__edit?.(e.target.value))} onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); onSend(); } }} />;
}

function App() {
  const [msgs, setMsgs] = useState([]);
  const host = useRef();
  const api = useRef();
  const sendRef = useRef();
  const draft = (t) => t && fetch("/api/draft", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ draft: t }) });

  sendRef.current = async () => {
    const text = api.current.get();
    if (!text.trim()) return;
    api.current.clear();
    setMsgs((m) => [...m, { who: "you", text }, { who: "ai", text: "" }]);
    let reply;
    if (kind === "quill") { // Gemini style: form-encoded JSON inside JSON over XHR
      reply = await new Promise((ok) => {
        const x = new XMLHttpRequest();
        x.open("POST", "/api/chat");
        x.setRequestHeader("content-type", "application/x-www-form-urlencoded");
        x.onload = () => ok(x.responseText);
        x.send("f.req=" + encodeURIComponent(JSON.stringify([null, JSON.stringify([text])])) + "&at=tok");
      });
    } else reply = await (await fetch("/api/chat", { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify({ messages: [{ role: "user", content: text }] }) })).text();
    for (let i = 1; i <= reply.length + 2; i += 3) { // stream, cutting decoys anywhere
      await new Promise((r) => setTimeout(r, 4));
      setMsgs((m) => [...m.slice(0, -1), { who: "ai", text: reply.slice(0, i) }]);
    }
  };
  useEffect(() => {
    if (kind === "textarea") return;
    let t;
    api.current = mount(host.current, () => sendRef.current(), () => { clearTimeout(t); t = setTimeout(() => draft(api.current.get()), 400); });
  }, []);
  const label = q.get("label") ?? "Send message";
  return <>
    <main>{msgs.map((m, i) => <div key={i} className={"msg " + m.who}><p>{m.text}</p>{m.who === "ai" && <button onClick={() => navigator.clipboard.writeText(m.text)}>Copy</button>}</div>)}</main>
    <form onSubmit={(e) => { e.preventDefault(); sendRef.current(); }}>
      {kind === "textarea" ? <Field onSend={() => sendRef.current()} api={api} /> : <div ref={host} className="host" />}
      <div className="bar"><input type="file" multiple onChange={async (e) => { for (const f of e.target.files) fetch("/api/file", { method: "POST", body: await f.text() }); }} />
      <button type="button" className="go" aria-label={label} onClick={() => sendRef.current()}>↑</button></div>
    </form>
  </>;
}
createRoot(document.getElementById("app")).render(<App />);
