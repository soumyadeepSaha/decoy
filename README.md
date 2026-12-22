<p align="center"><img src="brand/duck.svg" width="120" alt="A painted duck decoy"></p>
<h1 align="center">Decoy</h1>
<p align="center"><b>Your private data gets a stunt double.</b><br>
AI chats see realistic fakes. You see the real thing.</p>

![The Decoy playground: a typed email with private values highlighted, and below the waterline the version an AI sees](docs/img/hero.png)

People paste names, phone numbers, medical details and API keys into AI chats all day. Decoy is a browser extension that swaps each of them for a believable fake just before the message leaves, then puts the real ones back in the reply.

```
You type    Tell Priya Sharma (+91 98765 43210) her HbA1c is 7.9
AI sees     Tell Rowan Hartwell (+91 00260 30126) her HbA1c is 7.9
AI writes   Dear Rowan, your HbA1c of 7.9 is above the usual target...
You read    Dear Priya, your HbA1c of 7.9 is above the usual target...
```

Placeholders like `[NAME_1]` make an AI write stiffly and lose track of who is who. A decoy reads like the real thing, so the answer does too.

- **Local.** No server, account, API key or telemetry. It works with the network cable pulled out.
- **Its own neural network.** 2.1 million weights, written from scratch in Go: tokenizer, convolutions, backprop, int8 quantisation. No ML library.
- **Fakes that cannot be real.** Card decoys fail the checksum, phone decoys use numbers nobody can hold, and emails go to `example.com`.
- **Fails closed.** If a swap cannot be confirmed, the message is not sent.
- **One engine, three forms.** Browser extension (WebAssembly), command line tool, API proxy.

## Install the extension

Chrome, Edge, Brave and other Chromium browsers. You do not need Go.

1. [Download the code](https://github.com/soumyadeepSaha/decoy/archive/refs/heads/main.zip) and unzip it.
2. Open `chrome://extensions` and turn on **Developer mode**.
3. Press **Load unpacked** and choose the `extension` folder.

It is set up for ChatGPT, Claude, Gemini, AI Studio, Copilot, Perplexity, Grok, DeepSeek, Mistral, Meta AI, Poe, HuggingChat, Qwen, Kimi and Duck.ai. For any other site, open the popup and press **Protect**.

What you get:

- Private values are highlighted as you type. A small duck by the message box counts them, and you can choose to send any of them as they are.
- Pasted text and attached text files (`.csv`, `.log`, `.env`, code) are swapped before the page sees them.
- Replies are restored as they stream in, and so is text copied with the site's Copy button.
- **Show what the AI sees** flips the whole page to the decoy version.

## Protect code and agents

```sh
go install github.com/soumyadeepSaha/decoy/cmd/decoy@latest
```

```sh
decoy run -- python agent.py        # protect one program's API traffic
decoy proxy                         # or keep a proxy on localhost:7777
decoy scan src/ .env                # list private values; exits 1 if there are any
cat app.log | decoy cloak -map m.json | your-llm-cli | decoy restore -map m.json
```

`decoy run` starts a proxy on a free local port and sets `OPENAI_BASE_URL`, `ANTHROPIC_BASE_URL` and `GOOGLE_GEMINI_BASE_URL` for the program it launches. Anything that respects those variables is covered. Streaming, tool calls and tool results are handled, so an agent reads your real files while the model reads decoys. Requests it cannot inspect, such as file uploads, are refused unless you pass `-allow-uploads`.

## What it catches

| Group | Kinds |
|---|---|
| People | names, emails, phone numbers, street addresses, birth dates |
| Money | payment cards, account numbers, IBAN, UPI, crypto wallets |
| IDs | Aadhaar, PAN, GSTIN, US SSN, UK National Insurance, passports |
| Secrets | passwords, private keys, JWTs, keys for OpenAI, Anthropic, AWS, GitHub, GitLab, Google, Slack, Stripe, Razorpay, Hugging Face, npm, SendGrid, and long random strings |
| Network | IPv4, IPv6, MAC addresses |
| Yours | any words you list |

Well-known people stay as they are. A question about Einstein should remain about Einstein.

## How good is it?

Everything except names is found by pattern and checksum. Names need judgement, and this is how the network scores on text it never trained on:

| Test | Name words caught | Flagged words that were names |
|---|---|---|
| Real emails, reviews and forum posts ([UNER English-EWT](https://github.com/UniversalNER/UNER_English-EWT) test set) | 87% | 79% |
| Unseen names in unseen prompt templates (synthetic) | 94% | 98% |
| Noisy tweets and comments ([WNUT-17](https://github.com/leondz/emerging_entities_17) test set) | 42% | 70% |

It leans toward hiding, because a name swapped by mistake is restored on your screen and a name missed is gone. Lower-case names and one-word nicknames are the weakest spot. It knows names in Latin script only.

Reproduce it with `make eval`. Details are in [MODEL.md](MODEL.md).

## What it cannot do

- **Images, PDFs and Office files** are not read. The extension warns you when you attach one.
- **It misses some names.** Look at the highlights before you send, and add the words that matter most to the list in the popup.
- **Context can identify people.** "The only dentist in Digha" needs no name.
- **The chat page can read its own screen.** Restored text is ordinary page text. Decoy controls what gets sent, and cannot guard against a site that deliberately spies on what it displays. Text you type by hand is visible to the page until you send it; pasted text is swapped first.
- **City names, employers and job titles** are left alone so that answers stay useful.

The tests drive the real extension in Chromium against the editors these sites are built on (ProseMirror, Lexical, Quill and a plain text box), not against the live sites, which change without notice. If one breaks, [open an issue](https://github.com/soumyadeepSaha/decoy/issues).

## How it works

```
        typed or pasted text
                 |
   rules + checksums + neural net       engine/, nn/
                 |
   real value  <->  decoy  mapping      in memory, never on disk unless you ask
        |                     |
   what you see          what is sent
```

- `engine/` finds values, makes decoys and restores them, including numbers the AI re-spaced and decoys cut in half by streaming.
- `nn/` is the network. `cmd/decoy-train` trains it.
- `proxy/` rewrites OpenAI, Anthropic and Gemini traffic without disturbing any other byte of the JSON.
- `extension/` is plain JavaScript around `engine.wasm`. `docs/` is the website, playground included.

The mapping stays in memory and is gone when the browser closes. In the popup you can choose to keep it on disk so old chats stay readable.

## Build and test

```sh
make test     # Go tests
make wasm     # rebuild extension/engine.wasm
make e2e      # drive the extension in a real browser
make train    # download the data and train the network again
```

## Licence

MIT. Fonts on the website are under the SIL Open Font License. `wasm_exec.js` comes from the Go project (BSD). Training data and its licences are listed in [MODEL.md](MODEL.md).
