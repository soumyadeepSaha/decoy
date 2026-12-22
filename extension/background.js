// The service worker owns the engine and the mapping. Pages only ever get
// answers to questions, never the engine or its key.
importScripts("wasm_exec.js");

const DEFAULTS = { enabled: true, paste: true, files: true, remember: false, off: [], words: [], sites: [] };
let settings = { ...DEFAULTS };

const ready = (async () => {
  const go = new Go();
  const src = await fetch(chrome.runtime.getURL("engine.wasm"));
  const { instance } = await WebAssembly.instantiateStreaming(src, go.importObject);
  go.run(instance);
  settings = { ...DEFAULTS, ...(await chrome.storage.local.get(Object.keys(DEFAULTS))) };
  apply();
  // Chrome stops idle workers; the mapping waits in session storage, which is
  // memory only and closed to pages. On disk only if the user asked for it.
  const kept = settings.remember ? await chrome.storage.local.get("vault") : await chrome.storage.session.get("vault");
  if (kept.vault) decoyEngine.import(kept.vault);
})();

function apply() {
  decoyEngine.setWords(settings.words);
  decoyEngine.setOff(settings.off);
}

async function save() {
  await chrome.storage[settings.remember ? "local" : "session"].set({ vault: decoyEngine.export() });
}

async function tellTabs(msg) {
  for (const t of await chrome.tabs.query({})) chrome.tabs.sendMessage(t.id, msg).catch(() => {});
}

const publicSettings = () => ({ enabled: settings.enabled, paste: settings.paste, files: settings.files });

const ops = {
  hello: () => ({ settings: publicSettings(), pairs: decoyEngine.pairs() }),
  peek: (m) => ({ findings: decoyEngine.peek(m.text) }),
  cloak: async (m) => {
    const before = decoyEngine.size();
    const r = decoyEngine.cloak(m.text);
    if (decoyEngine.size() !== before) {
      await save(); // before the text leaves, so a crash cannot orphan a decoy
      tellTabs({ op: "pairs", pairs: decoyEngine.pairs() });
    }
    return { ...r, pairs: decoyEngine.pairs() };
  },
  restore: (m) => ({ texts: m.texts.map((t) => decoyEngine.restore(t)) }),
  keep: async (m) => {
    decoyEngine.keep(m.value, m.on);
    await save();
    tellTabs({ op: "recheck" });
    return {};
  },
};

// Only the popup may use these.
const own = {
  state: () => ({ settings, size: decoyEngine.size(), pairs: decoyEngine.pairs(), kinds: decoyEngine.kinds() }),
  try: (m) => decoyEngine.cloak(m.text),
  set: async (m) => {
    const was = settings.remember;
    Object.assign(settings, m.values);
    await chrome.storage.local.set(m.values);
    apply();
    if (settings.remember !== was) {
      await chrome.storage[was ? "local" : "session"].remove("vault");
      await save();
    }
    tellTabs({ op: "settings", settings: publicSettings() });
    return {};
  },
  forget: async () => {
    decoyEngine.forget();
    await chrome.storage.session.remove("vault");
    await chrome.storage.local.remove("vault");
    tellTabs({ op: "pairs", pairs: [] });
    return {};
  },
  addSite: async (m) => {
    await register(m.origin);
    settings.sites = [...new Set([...settings.sites, m.origin])];
    await chrome.storage.local.set({ sites: settings.sites });
    return {};
  },
  removeSite: async (m) => {
    const id = siteId(m.origin);
    await chrome.scripting.unregisterContentScripts({ ids: [id, id + "-page"] }).catch(() => {});
    settings.sites = settings.sites.filter((s) => s !== m.origin);
    await chrome.storage.local.set({ sites: settings.sites });
    return {};
  },
};

const siteId = (origin) => "site-" + origin.replace(/\W+/g, "-");

async function register(origin) {
  const id = siteId(origin);
  await chrome.scripting.unregisterContentScripts({ ids: [id, id + "-page"] }).catch(() => {});
  const common = { matches: [origin + "/*"], runAt: "document_start", allFrames: true, persistAcrossSessions: true };
  await chrome.scripting.registerContentScripts([
    { ...common, id: id + "-page", js: ["page.js"], world: "MAIN" },
    { ...common, id, js: ["content.js"], css: ["content.css"] },
  ]);
}

// Updating the extension drops scripts registered at run time.
chrome.runtime.onInstalled.addListener(async () => {
  await ready;
  for (const s of settings.sites) register(s).catch(() => {});
});

chrome.runtime.onMessage.addListener((m, sender, reply) => {
  const fromUs = sender.url?.startsWith(chrome.runtime.getURL(""));
  const f = ops[m.op] || (fromUs && own[m.op]);
  if (!f) return false;
  ready.then(() => f(m)).then(reply, (e) => reply({ error: String(e) }));
  return true;
});

chrome.runtime.onMessage.addListener((m, sender) => {
  if (m.op !== "badge" || !sender.tab) return false;
  chrome.action.setBadgeBackgroundColor({ tabId: sender.tab.id, color: "#0f5b46" });
  chrome.action.setBadgeText({ tabId: sender.tab.id, text: m.n ? String(m.n) : "" });
  return false;
});
