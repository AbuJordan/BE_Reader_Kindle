# Bilingual Edition Reader — Kindle WebKit App

Experimental Kindle WebKit (Mesquite / WAF) + static ARM Go companion server port of the open-source [Bilingual Edition Reader](https://github.com/AbuJordan/bilingual-reader) for reading standard DRM-free EPUBs and sentence-aligned bilingual `.be` editions on jailbroken Amazon Kindle e-readers.

- **Website:** https://bilingualedition.com
- **Upstream Reader (Web / Android / Android E-Ink):** https://github.com/AbuJordan/bilingual-reader

---

## Architecture

- **Frontend (`src/`):** Preact (`preact/compat`) compiled with Vite + `@vitejs/plugin-legacy` into an ES5 non-module bundle tuned for 16-level grayscale E-Ink displays and older Kindle Mesquite WebKit runtimes.
- **Companion Server (`server/`):** Zero-dependency static pure-Go binary (`CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7`) listening on `http://127.0.0.1:8787`. Because it is statically linked with zero `libc` dependency, a single binary runs across both **`armhf` (`kindlehf`, firmware 5.16.3+ like KT6 / PW5 / PW6 / Scribe)** and **`armel` (firmware < 5.16.3)** Kindles.
- **Kindle Integration (`kindle/`):** KUAL extension + Mesquite WAF bootstrapper that avoids `file://` CORS restrictions and `/mnt/us` `noexec` mount limits.

---

## Installing & Running the Phase 0 Capability Probe on Kindle

1. Build the KUAL extension archive locally (`npm run package:kual`) or download `be-reader-kindle-kual.zip` from GitHub Actions.
2. Plug your jailbroken Kindle into your PC via USB and extract `be-reader-kindle-kual.zip` into the root of the Kindle USB drive so that `/mnt/us/extensions/be-reader/` exists.
3. Optional: drop any `.be` or `.epub` book into `/mnt/us/documents/BilingualEditions/`.
4. Eject USB, open **KUAL → Bilingual Edition Reader → Run Capability Probe (KT6 Diagnostics)**.
5. On the Probe screen, tap the **Loopback XHR**, **HTML5 `<audio>`**, **Native GStreamer Audio**, and **Turn Test Page** buttons, then tap **Save Report to USB**.
6. Plug back into USB and inspect `/mnt/us/be_probe_report.txt` (and `/mnt/us/be_shell_probe.txt` / `/mnt/us/be_server.log`).

---

## Local Desktop Development

```bash
npm install
# Terminal 1: run Go companion server locally (creates ./sample-books)
cd server && go run . --addr 127.0.0.1:8787 --web-dir ../dist
# Terminal 2: run Vite dev server proxying /api -> 127.0.0.1:8787
npm run dev
```

Build the ready-to-install Kindle KUAL ZIP (`release/be-reader-kindle-kual.zip`):

```bash
npm run package:kual
```

---

## License

This project is licensed under the **GNU Affero General Public License v3.0 (AGPL-3.0)** — see the [LICENSE](./LICENSE) file for details.
