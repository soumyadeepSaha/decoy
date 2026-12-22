const $ = (id) => document.getElementById(id);
const samples = {
  mail: {
    text: "Write a firm but friendly email to my landlord, Mr. Debashish Mukherjee (d.mukherjee@gmail.com).\nThe geyser at 14 Lake View Road has been broken for two weeks.\nMy number is +91 98765 43210.\n\nThanks,\nAnanya Sen",
    reply: "Dear Mr. Mukherjee,\nThe geyser at 14 Lake View Road has now been out of order for two weeks. Please arrange a repair by Friday, or call me on +91 98765 43210 to fix a time.\nRegards,\nAnanya Sen",
  },
  health: {
    text: "Patient name: Rohan Mehta\nDOB: 14/03/1988\nInsurance account number 50100234567891\n\nRohan's HbA1c is 7.9. Explain what that means in simple words I can share with his wife Kavita.",
    reply: "An HbA1c of 7.9 means Rohan's average blood sugar over the last three months was above the usual target. Kavita can help by joining him on a daily walk. His doctor should review the result.",
  },
  code: {
    text: "Why does this fail to connect?\n\nDATABASE_URL=postgres://admin:Tr0ub4dor&3@54.231.10.9:5432/prod\nOPENAI_API_KEY=sk-proj-9fKq2LmX7vRtB4nW8sYd3HcJ\nALERT_EMAIL=meera@brightlabs.io",
    reply: "The & in Tr0ub4dor&3 has to be percent-encoded inside a URL. Use %26 in its place, and check that 54.231.10.9 accepts connections on port 5432.",
  },
};
let reply = "";

function fill(el, text, spans) { // spans: [start, end]
  el.replaceChildren();
  let at = 0;
  for (const [s, e, tag] of spans) {
    el.append(text.slice(at, s));
    const b = document.createElement(tag || "b");
    b.textContent = text.slice(s, e);
    el.append(b);
    at = e;
  }
  el.append(text.slice(at) + (el.id === "paint" ? "\n" : ""));
}

// Where the replacements of a cloak landed in its output.
function landed(findings) {
  let shift = 0;
  return findings.map((f) => {
    const s = f.start + shift;
    shift += f.decoy.length - (f.end - f.start);
    return [s, s + f.decoy.length];
  });
}

function draw() {
  const you = $("you");
  you.style.height = "auto";
  you.style.height = you.scrollHeight + "px";
  if (!window.decoyEngine) return;
  const r = decoyEngine.cloak(you.value);
  fill($("paint"), you.value, r.findings.map((f) => [f.start, f.end, "mark"]));
  fill($("ai"), r.text, landed(r.findings));
  $("replies").hidden = !reply;
  if (reply) {
    const a = decoyEngine.cloak(reply);
    fill($("raw"), a.text, landed(a.findings));
    fill($("real"), decoyEngine.restore(a.text), a.findings.map((f) => [f.start, f.end]));
  }
}

function use(name) {
  for (const b of document.querySelectorAll("[data-s]")) b.setAttribute("aria-pressed", String(b.dataset.s === name));
  $("you").value = samples[name].text;
  reply = samples[name].reply;
  window.decoyEngine?.forget();
  draw();
}
for (const b of document.querySelectorAll("[data-s]")) b.onclick = () => use(b.dataset.s);
let timer;
$("you").oninput = () => {
  reply = ""; // the example answer no longer fits what is typed
  for (const b of document.querySelectorAll("[data-s]")) b.setAttribute("aria-pressed", "false");
  clearTimeout(timer);
  timer = setTimeout(() => (window.decoyEngine?.forget(), draw()), 60);
  $("paint").replaceChildren();
};
addEventListener("resize", draw);
use("mail");

(async () => {
  try {
    const go = new Go();
    const bytes = await (await fetch("engine.wasm")).arrayBuffer();
    const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
    go.run(instance);
  } catch {
    $("ai").textContent = "The engine could not load. Reload the page to try again.";
    return;
  }
  for (const tr of $("table").rows) {
    tr.cells[1].textContent = decoyEngine.cloak(tr.cells[0].textContent).text;
  }
  draw();
})();
