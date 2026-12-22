// End-to-end check: loads the unpacked extension in Chromium, types like a
// person, and looks at what actually went over the wire.
import { chromium } from "playwright";
import { buildSync } from "esbuild";
import { mkdtempSync, readFileSync, mkdirSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const ext = join(here, "../extension");
const shots = process.env.SHOTS;
if (shots) mkdirSync(shots, { recursive: true });
const js = buildSync({ entryPoints: [join(here, "app.jsx")], bundle: true, write: false, minify: true, jsx: "transform", define: { "process.env.NODE_ENV": '"production"' } }).outputFiles[0].text;
const html = readFileSync(join(here, "page.html"), "utf8");

const ctx = await chromium.launchPersistentContext(mkdtempSync(join(tmpdir(), "decoy-")), {
  executablePath: process.env.CHROME || undefined,
  channel: process.env.CHROME ? undefined : "chromium",
  headless: true,
  viewport: { width: 1000, height: 640 },
  deviceScaleFactor: 2,
  args: [`--disable-extensions-except=${ext}`, `--load-extension=${ext}`],
  permissions: ["clipboard-read", "clipboard-write"],
});

let wire = []; // every body the page sent
await ctx.route("https://**/*", async (route) => {
  const r = route.request();
  const path = new URL(r.url()).pathname;
  if (path === "/app.js") return route.fulfill({ contentType: "text/javascript", body: js });
  if (path === "/api/chat") {
    const b = r.postData();
    wire.push(b);
    let text;
    if (b.startsWith("f.req=")) text = JSON.parse(JSON.parse(new URLSearchParams(b).get("f.req"))[1])[0];
    else text = JSON.parse(b).messages[0].content;
    return route.fulfill({ contentType: "text/plain; charset=utf-8", body: `Here is what I got:\n${text}\nDone.` });
  }
  if (path.startsWith("/api/")) {
    wire.push(r.postData());
    return route.fulfill({ body: "ok" });
  }
  return route.fulfill({ contentType: "text/html", body: html });
});

let failed = 0;
const check = (ok, what, more) => {
  console.log(`${ok ? "  ok  " : "  FAIL"} ${what}`);
  if (!ok) (failed++, more !== undefined && console.log("       ", more));
};
const PRIVATE = ["Priya", "Sharma", "acme.in", "98765", "43210", "abcdEFGH1234"];
const leaks = () => PRIVATE.filter((p) => wire.some((w) => decodeURIComponent(w.replaceAll("+", " ")).includes(p)));
const MSG = "Write to Priya Sharma at priya.sharma@acme.in or +91 98765 43210. My key is sk-proj-abcdEFGH1234abcdEFGH5678";
const squash = (s) => s.replace(/\s+/g, " ").trim();
const BOX = ".ProseMirror, [contenteditable=true], textarea";

async function visit(url) {
  wire = [];
  const page = await ctx.newPage();
  page.on("pageerror", (e) => check(false, "page error", e.message));
  await page.goto(url);
  await page.locator(BOX).first().click();
  return page;
}
const replied = async (page) => {
  page.replies = (page.replies || 0) + 1;
  await page.waitForFunction((n) => {
    const all = document.querySelectorAll(".ai p");
    return all.length === n && /Done\.$/.test(all[n - 1].textContent);
  }, page.replies, { timeout: 15000 });
};
const texts = async (page) => ({ you: squash(await page.locator(".you p").last().textContent()), ai: squash(await page.locator(".ai p").last().textContent()) });

for (const [site, editor] of [["https://chatgpt.com", "prosemirror"], ["https://www.perplexity.ai", "lexical"], ["https://gemini.google.com", "quill"], ["https://chat.deepseek.com", "textarea"]]) {
  console.log(`\n${editor} (as on ${new URL(site).host})`);

  let page = await visit(`${site}/?editor=${editor}`);
  await page.keyboard.type(MSG, { delay: 4 });
  await page.keyboard.press("Enter"); // at once, before any check has finished
  await replied(page);
  check(!leaks().length, "typed and sent with Enter: nothing private left the page", leaks());
  let t = await texts(page);
  check(t.you === MSG && t.ai === `Here is what I got: ${MSG} Done.`, "the page shows the real values, streamed reply included", t);
  await page.locator(".ai button").last().click();
  check(squash(await page.evaluate(() => navigator.clipboard.readText())).includes(MSG), "the Copy button copies real values");

  wire = [];
  await page.locator(BOX).first().click();
  await page.keyboard.type("Is Priya free on Friday?", { delay: 4 });
  await page.waitForTimeout(500);
  if (shots) await page.screenshot({ path: join(shots, `${editor}-typing.png`) });
  await page.locator(".go").click();
  await replied(page);
  t = await texts(page);
  check(!leaks().length && wire.length > 0 && t.ai.includes("Is Priya free on Friday?"), "sent with the button: swapped and restored", [leaks(), t]);
  if (shots) await page.screenshot({ path: join(shots, `${editor}-after.png`) });
  await page.close();

  page = await visit(`${site}/?editor=${editor}`);
  await page.evaluate((m) => navigator.clipboard.writeText(m), "First line for Priya Sharma\nCall +91 98765 43210");
  await page.keyboard.press("ControlOrMeta+V");
  await page.waitForTimeout(700);
  const inBox = await page.locator(BOX).first().evaluate((e) => e.value ?? e.innerText);
  check(!/Priya|98765/.test(inBox) && /First line for \w+ \w+\s+Call \+91 00/.test(inBox), "pasted text is swapped before the page sees it", inBox);
  await page.keyboard.press("Enter");
  await replied(page);
  t = await texts(page);
  check(!leaks().length && t.ai.includes("First line for Priya Sharma"), "and restored in the reply", [leaks(), t]);
  await page.close();

  page = await visit(`${site}/?editor=${editor}`);
  await page.keyboard.type("What is the capital of France?", { delay: 4 });
  await page.waitForTimeout(400);
  await page.keyboard.press("Enter");
  await replied(page);
  check((await texts(page)).you === "What is the capital of France?", "an ordinary message goes through untouched");
  await page.close();
}

console.log("\nsecond lock");
{
  const page = await visit("https://chatgpt.com/?editor=prosemirror&label=%E2%96%B2"); // a button nobody could recognise
  await page.keyboard.type(MSG, { delay: 4 });
  await page.waitForTimeout(1200);
  check(wire.length > 0 && !leaks().length, "a draft saved while typing holds only decoys", wire);
  await page.locator(".go").click();
  await replied(page);
  check(!leaks().length, "an unrecognised send button still sends only decoys", leaks());
  check((await texts(page)).ai.includes(MSG), "and the reply is restored", await texts(page));
  await page.close();
}

console.log("\nfiles");
{
  const page = await visit("https://claude.ai/?editor=prosemirror");
  await page.locator("input[type=file]").setInputFiles([{ name: "team.csv", mimeType: "text/csv", buffer: Buffer.from("name,phone\nPriya Sharma,+91 98765 43210\n") }]);
  await page.waitForTimeout(800);
  check(wire.length === 1 && !leaks().length && wire[0].startsWith("name,phone\n"), "values inside an attached CSV are swapped", wire);
  await page.close();
}

console.log("\nextension pages");
{
  const sw = ctx.serviceWorkers()[0];
  const id = new URL(sw.url()).host;
  const page = await ctx.newPage();
  page.on("pageerror", (e) => check(false, "popup error", e.message));
  await page.setViewportSize({ width: 344, height: 620 });
  await page.goto(`chrome-extension://${id}/popup.html`);
  await page.waitForFunction(() => document.querySelectorAll("#kinds label").length > 10);
  check(/swaps remembered/.test(await page.locator("#size").textContent()), "the popup opens and counts swaps");
  if (shots) await page.screenshot({ path: join(shots, "popup.png") });
  await page.locator("#words").fill("Falcon");
  await page.locator("#enabled").uncheck({ force: true });
  await page.waitForTimeout(200);

  const chat = await visit("https://chatgpt.com/?editor=prosemirror");
  await chat.keyboard.type("Hello from Priya Sharma");
  await chat.waitForTimeout(300);
  await chat.keyboard.press("Enter");
  await replied(chat);
  check(leaks().length > 0, "switched off, it does nothing");
  await page.locator("#enabled").check({ force: true });
  await page.waitForTimeout(200);
  wire = [];
  await chat.locator(BOX).first().click();
  await chat.keyboard.type("Status of Falcon?");
  await chat.keyboard.press("Enter");
  await replied(chat);
  check(wire.length && !wire.some((w) => w.includes("Falcon")) && (await texts(chat)).ai.includes("Falcon"), "a custom word is hidden and restored", wire);
  await chat.close();
  await page.close();
}

await ctx.close();
console.log(failed ? `\n${failed} failed` : "\nall passed");
process.exit(failed ? 1 : 0);
