const $ = (id) => document.getElementById(id);
const ask = (m) => chrome.runtime.sendMessage(m);
const LABELS = { name: "Names", email: "Emails", phone: "Phone numbers", address: "Street addresses", birthdate: "Birth dates", card: "Payment cards", account: "Account numbers", iban: "IBAN", aadhaar: "Aadhaar", pan: "PAN", gstin: "GSTIN", upi: "UPI IDs", ssn: "US SSN", nino: "UK NI number", passport: "Passports", ip: "IP addresses", mac: "MAC addresses", key: "API keys", password: "Passwords", "private key": "Private keys", wallet: "Crypto wallets", custom: "My words" };
let state, tab, origin, covered;

const set = (values) => ask({ op: "set", values });

async function load() {
  [state, [tab]] = await Promise.all([ask({ op: "state" }), chrome.tabs.query({ active: true, currentWindow: true })]);
  const s = state.settings;
  for (const k of ["enabled", "paste", "files", "remember"]) $(k).checked = s[k];
  $("words").value = s.words.join("\n");
  $("kinds").replaceChildren(...state.kinds.map((k) => {
    const l = document.createElement("label");
    const c = Object.assign(document.createElement("input"), { type: "checkbox", checked: !s.off.includes(k) });
    c.onchange = () => {
      s.off = c.checked ? s.off.filter((x) => x !== k) : [...s.off, k];
      set({ off: s.off });
    };
    l.append(c, LABELS[k] || k);
    return l;
  }));
  try {
    const u = new URL(tab.url);
    origin = /^https?:$/.test(u.protocol) ? u.origin : null;
  } catch {
    origin = null;
  }
  const x = await chrome.tabs.sendMessage(tab.id, { op: "xray?" }, { frameId: 0 }).catch(() => null);
  covered = !!x;
  $("xray").setAttribute("aria-pressed", String(!!x?.on));
  draw();
}

function draw() {
  const host = origin ? new URL(origin).host : "";
  const added = state.settings.sites.includes(origin);
  $("status").textContent = !state.settings.enabled ? "Off everywhere" : covered ? `Watching ${host}` : origin ? `Not watching ${host}` : "Open an AI chat to use it";
  $("site").hidden = !origin || (covered && !added);
  $("site").textContent = added ? `Stop watching ${host}` : `Protect ${host}`;
  $("site").classList.toggle("main", !added);
  $("xray").hidden = !covered;
  $("size").textContent = state.size ? `${state.size} ${state.size === 1 ? "swap" : "swaps"} remembered` : "No swaps yet";
  $("forget").hidden = !state.size;
}

$("enabled").onchange = () => (set({ enabled: $("enabled").checked }), (state.settings.enabled = $("enabled").checked), draw());
for (const k of ["paste", "files", "remember"]) $(k).onchange = () => set({ [k]: $(k).checked });
$("words").oninput = () => set({ words: $("words").value.split("\n").map((w) => w.trim()).filter(Boolean) });

$("xray").onclick = async () => {
  const r = await chrome.tabs.sendMessage(tab.id, { op: "xray" }, { frameId: 0 });
  $("xray").setAttribute("aria-pressed", String(r.on));
};
$("site").onclick = async () => {
  if (state.settings.sites.includes(origin)) await ask({ op: "removeSite", origin });
  else {
    if (!(await chrome.permissions.request({ origins: [origin + "/*"] }))) return;
    await ask({ op: "addSite", origin });
  }
  await chrome.tabs.reload(tab.id);
  close();
};
$("in").oninput = async () => {
  const { texts } = await ask({ op: "restore", texts: [$("in").value] });
  $("out").hidden = !texts[0];
  $("out").textContent = texts[0];
};
$("forget").onclick = async () => {
  if ($("forget").dataset.sure) {
    await ask({ op: "forget" });
    state.size = 0;
    draw();
  } else {
    $("forget").dataset.sure = "1";
    $("forget").textContent = "Old chats will keep their decoys. Forget?";
  }
};
load();
