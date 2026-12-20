# Bilingual Edition Reader — Kindle Edition

An open-source Kindle WebKit (Mesquite / WAF) + static ARM Go companion server port of [Bilingual Edition Reader](https://github.com/AbuJordan/bilingual-reader) for reading standard DRM-free `.epub` books and sentence-aligned bilingual `.be` editions on jailbroken Amazon Kindle e-readers.

- **Website & Web Reader:** https://bilingualedition.com · https://reader.bilingualedition.com
- **Upstream Reader (Web / Android / Android E-Ink):** https://github.com/AbuJordan/bilingual-reader
- **Kindle Jailbreaking Guide:** https://kindlemodding.org/jailbreaking/index.html

---

## Features

- **E-Ink Optimized Bilingual Reader:** High-contrast 16-level grayscale UI (zero animations, Dark Mode, customizable font/margins/line spacing, configurable E-Ink ghosting refresh, automatic RTL Arabic/Hebrew and LTR layouts).
- **Tap-to-Translate & Word Highlighting:** Tap any sentence or word for instant bilingual translations, word-level SQLite alignment highlights, and inline footnotes.
- **5-Tab Word Analysis Pane:**
  - **AI:** Contextual word & grammar explanations plus multi-turn **Follow-Up Q&A**.
  - **Examples:** Parallel corpus example sentences.
  - **Forms:** Grammatical forms, conjugations, and root breakdowns.
  - **Dict:** Instant (< 2 ms) **Downloadable Offline Dictionaries** (all 180+ packs from the same CDN as the Android/Web app, including Buckwalter Morphological Arabic–English, Wiktionary, FreeDict, and CC-CEDICT).
  - **Concordance:** Instant in-book search across every chapter with one-tap chapter jump.
- **Sentence-Synced Audiobooks over Bluetooth:** Pure-Go MP3 decoder piped directly into Kindle's GStreamer `mixersink` (works even on Kindles where Amazon stripped MP3 decoders), with live sentence highlighting and automatic E-Ink page turns.
- **Phone QR Sign-In & BYOK OpenRouter:** Sign in to your existing Bilingual Edition account (Google, Facebook, or Email) and use your existing AI Credits by scanning a QR code on your Kindle with your phone — or paste your own OpenRouter API key directly in **Settings**.

---

## Prerequisites: Jailbreaking Your Kindle

This app requires a **jailbroken** Kindle (it does **not** require any specific jailbreak — it works across Vera, WinterBreak, AdBreak, LanguageBreak, WatchThis, and other standard Kindle jailbreaks).

If your Kindle is not yet jailbroken, follow the community guides at:
- **Kindle Modding Wiki:** https://kindlemodding.org/jailbreaking/index.html

You will also want either:
- **KUAL** (Kindle Unified Application Launcher), **or**
- **Scriptlets** enabled (common on newer jailbreaks for firmware 5.16.x–5.20.x, allowing you to launch the reader directly from your Kindle Library).

---

## Supported Kindle Models & Firmware

Because the companion server (`be-server-arm`) is compiled as a **100% static pure-Go binary (`CGO_ENABLED=0`, `GOARM=7`)** with zero `libc` dependency, the exact same binary runs on both modern **`armhf` (`kindlehf`)** and older **`armel`** Kindles:

| Category | Models / Firmware | Compatibility |
|---|---|---|
| **Modern `kindlehf` (`armhf`)** | Kindle Basic 11th/12th Gen (incl. **KT6 2024**), Paperwhite 5 (11th) & 6 (12th), Scribe, Colorsoft, Oasis 3 — **fw 5.16.3 – 5.20.x** | **Full support** (tested on KT6 fw 5.20.3.0.1). Launch via Library Scriptlet or KUAL. |
| **Older `armel` (ARMv7)** | Paperwhite 2 / 3 / 4, Voyage, Oasis 1 / 2, Basic 7th–10th Gen — **fw 5.4 – 5.16.2** | **Supported** (single static binary + ES5 Safari 5.0 WebKit UI). Launch via **KUAL**. |
| **Legacy ARMv6** | Kindle Keyboard (K3), K4, K5 Touch | **Not supported** (ARMv6 CPU, low RAM, pre-Mesquite browser). |

### Feature Notes Across Models
- **Audiobooks:** Require a Bluetooth-capable Kindle with GStreamer 1.0 (`mixersink`). Non-Bluetooth Kindles still support all reading, alignment, offline dictionary, concordance, and AI features.
- **Display Scaling:** Automatically adapts to 167–212 PPI older Kindles, 300 PPI Paperwhite/Basic/Oasis, and large-screen Scribe displays.
- **Memory:** Designed for 512 MB–1 GB Kindles (at most 2 offline dictionaries are kept in memory at once; chapter word-alignment SQLite databases load on demand).

---

## Installation

### Option A: Download Prebuilt Package
1. Download `be-reader-kindle-kual.zip` from the latest **GitHub Actions** workflow artifact (`Build Kindle KUAL Package`) on this repository (or build it locally with `npm run package:kual`).
2. Plug your jailbroken Kindle into your computer via USB.
3. Extract `be-reader-kindle-kual.zip` into the **root of the Kindle's Internal Storage** (`/mnt/us/`) so that these paths exist:
   - `extensions/be-reader/` *(KUAL extension, static ARM server, WebKit UI)*
   - `documents/BE_Reader.sh` & `documents/BE_Reader_Probe.sh` *(Library scriptlets for fw 5.16.x–5.20.x)*
4. Create the folder `documents/BilingualEditions/` (if not already present) and copy your `.be` or DRM-free `.epub` books into it.
5. Safely eject USB.

### Option B: Updating on Windows MTP Kindles (KT6 / PW5 / PW6 / Scribe)
Windows Explorer over MTP sometimes silently skips overwriting existing files inside `extensions/be-reader/`. If you are updating an existing install from a Windows PC after running `npm run package:kual`, use the included deploy script (which cleanly replaces code folders while preserving your `extensions/be-reader/data/` — account session, offline dictionaries, settings, and reading progress):

```powershell
powershell -ExecutionPolicy Bypass -File scripts/deploy-kindle-mtp.ps1
```

### Launching the App
- **With Scriptlets enabled (fw 5.16.x–5.20.x):** Tap **BE Reader** directly in your Kindle Library.
- **With KUAL (all firmware versions):** Open **KUAL → Bilingual Edition Reader → Launch Reader**.

---

## First-Time Setup on Your Kindle

1. **Download an Offline Dictionary (Recommended):**
   - Make sure Kindle Wi-Fi is turned on.
   - Tap **Dictionaries** in the Library top bar (or open a book → **Settings → Offline Dictionaries**).
   - Pick a pack for your book's language pair (for example, *Morphological Arabic–English (Buckwalter)* or *Wiktionary*) and tap **Download**. Lookups will then work completely offline in milliseconds.
2. **Sign In for AI Analysis (Phone QR Code or BYOK Key):**
   - Tap **Sign In** in the top bar (or open **Settings → Sign In via Phone QR**).
   - Point your phone camera at the QR code on the Kindle screen → open `reader.bilingualedition.com/link` → sign in with Google/Facebook/Email on your phone → tap **Approve Kindle Sign-In**. (You can also enter the 8-character pairing code inside the Android app under **Account → Kindle QR / Pairing Code Sign-In**.)
   - **Prefer your own API key?** Open **Settings** (or the **OpenRouter Key** tab in the Sign In modal) and paste your own OpenRouter key (`sk-or-v1-...`).
3. **Listen to Synced Audiobooks:**
   - Pair Bluetooth headphones in your Kindle's system Bluetooth settings before launching **BE Reader**.
   - Open any `.be` book with an integrated audiobook and tap **Play** in the bottom bar.

---

## Debugging & Troubleshooting (Using Antigravity or Claude Code)

Because Kindle models and firmware versions vary widely (different Mesquite WebKit builds, GStreamer pipelines, screen DPIs, and jailbreak setups), **you are strongly encouraged to use an AI coding agent such as [Google Antigravity](https://antigravity.google/) or [Claude Code](https://docs.anthropic.com/en/docs/claude-code) to debug any issues you hit on your specific Kindle!**

This repo is structured to make AI-assisted debugging fast and empirical:

1. **Pull the diagnostic logs from your Kindle over USB:**
   - `be_server.log` (root of Kindle USB storage) — full HTTP request log, Go server errors, audio pipeline output, and client-side JavaScript `window.onerror` reports.
   - `be_probe_report.txt` — run **BE Reader Probe** (from Library or **KUAL → Run Capability Probe**), tap the test buttons, and tap **Save Report to USB**. This captures your Kindle's exact WebKit user-agent, viewport/DPI, JS feature support, SQLite/GStreamer binaries, and audio probe results.
   - `be_audio_chrome_diag.txt` — dumps installed GStreamer 1.0 plugins and active Mesquite `config.xml`.
2. **Hand those logs to Antigravity or Claude Code along with this repo** and describe what happened on your Kindle.
3. **Key Kindle constraints to keep in mind when patching:**
   - `/mnt/us` is mounted `noexec` — [`kindle/kual/bin/start.sh`](kindle/kual/bin/start.sh) copies `be-server-arm` to `/tmp/be-reader/` before executing it.
   - All `.sh` scripts must use **Unix LF** line endings (`.gitattributes` and `scripts/package-kual.mjs` enforce this automatically).
   - Kindle's Mesquite browser is **AppleWebKit/534.26+ (Safari 5.0)** — keep frontend code ES5-compatible via Vite Legacy (`ie >= 9, safari >= 5`), avoid CSS `flex`/`gap`/custom properties (`var(--...)`), and use `XMLHttpRequest` instead of `fetch`.

---

## Architecture

- **Frontend (`src/`):** Preact (`preact/compat`) compiled with Vite + `@vitejs/plugin-legacy` into an ES5 non-module bundle tuned for 16-level grayscale E-Ink displays and Safari 5.0 WebKit.
- **Companion Server (`server/`):** Static pure-Go HTTP server (`127.0.0.1:8787`) handling `.be`/`.epub` parsing, chapter SQLite word-alignment queries, cached in-book concordance indexing, downloadable offline dictionaries (`bilingual-dicts.pages.dev`), pure-Go MP3 decoding into GStreamer `mixersink`, Phone QR auth, and AI proxying.
- **Kindle Integration (`kindle/`):** KUAL extension, Library scriptlets, and Mesquite WAF bootstrap (`config.xml` with `configureSearchBar=none` to hide the top system bar).

---

## Local Desktop Development & Building

```bash
npm install

# Run Go unit tests
cd server && go test -v ./...

# Local dev (Terminal 1: Go companion server; Terminal 2: Vite dev server)
cd server && go run . --addr 127.0.0.1:8787 --web-dir ../dist
npm run dev

# Build ready-to-install Kindle ZIP -> release/be-reader-kindle-kual.zip
npm run package:kual

# Build KPM (Kindle Package Manager) .kpkg -> release/be-reader_<ver>_kindlehf-kindlepw2.kpkg
npm run package:kpkg
```

---

## License

This project is licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)** — see the [LICENSE](./LICENSE) file for details.
