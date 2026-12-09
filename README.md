<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/wasmdroid-header-dark.svg">
    <img src="docs/wasmdroid-header-light.svg" width="549" alt="wasmdroid">
  </picture>
</h1>

Android 17 (LineageOS 24) running entirely in a browser tab: https://wasmdroid.dev

<p align="center">
  <img src="docs/screenshots/1-captcha.png" width="24%" alt="A captcha while the phone downloads">
  <img src="docs/screenshots/2-start.png" width="24%" alt="The Start button once the download is done">
  <img src="docs/screenshots/3-home.png" width="24%" alt="Android's home screen in the tab">
  <img src="docs/screenshots/4-apps.png" width="24%" alt="The app list">
</p>
<p align="center"><sub>A captcha while the phone downloads → Start → Android's home screen → its apps</sub></p>

Built on [unkernel](https://github.com/pithings/unkernel) by Pooya Parsa (@pi0): the Linux kernel compiled to
WebAssembly. The Android port lives in the fork in `./unkernel` (branch `wasmdroid/v3`).

## How it works

unkernel runs the real Linux kernel as WebAssembly. For Android there is a kernel variant with binder, BPF and a touch
screen. LineageOS 24's arm64 code runs on unkernel's arm64 emulator, whose JIT translates it to WebAssembly, on 4 or 8
CPUs that share one memory.

Android draws with OpenGL ES through Mesa's virgl driver. virglrenderer, compiled to WebAssembly, replays the drawing
on WebGL2.

The page restores a snapshot of a phone that has already booted (a cold boot takes about a minute). Before you press
Start it downloads the snapshot plus the part of the 900 MB system image that a restored phone reads first (about
620 MB in all); the rest streams in after Start. Everything is kept in the browser (OPFS) and checked by SHA-256, so
the next visit downloads nothing.

The phone has internet: its network card speaks Wisp (TCP over a WebSocket) to a small proxy server, and only
visitors who passed the captcha get through.

## Limits

- Chrome or Edge on a computer, or Chrome on an Android phone (it needs JSPI).
- The tab uses about 3 GB of memory (with 4 CPUs).
- No iPhone or iPad yet.
- Internet in the phone: TCP to web ports only (no UDP), up to 1 MB/s per visitor.
- arm64 apps only.

## Repo layout

```
unkernel/   git submodule: the Android port of unkernel (branch wasmdroid/v3)
worker/     the Cloudflare Worker that serves the private bucket (worker.mjs, its tests, file-bucket.mjs, wrangler.jsonc)
site/       build-site.sh builds the page from ./unkernel; assemble-site.mjs picks the files into site/dist (git-ignored)
local/      local.sh and serve-local.mjs: a local stand-in for the Worker, the bucket and Turnstile
deploy/     r2-put.mjs (upload to R2), wr.sh (wrangler with the token), secrets.sh, upload.sh, smoke.sh
```

## Build and deploy (outline)

Clone with `git clone --recurse-submodules`. The site needs inputs that are built with the fork's `guest/` and `kernel/`
tooling (see `unkernel/guest/README.md`, "The android image"): the Android kernel bundle, the image folder
(`android.erofs` and `android.id`), the default kernel, the distros folder and the GL build. The scripts read them
from environment variables:

| Variable | What it is | Default |
| --- | --- | --- |
| `WASMDROID_ANDROID_KERNEL` | the built Android kernel bundle (`android-wasmdroid.wasm`) | required |
| `WASMDROID_ANDROID_KERNEL_SHA256` | the sha256 that bundle must have | the line in `site/android-kernel.sha256` |
| `WASMDROID_IMAGE_DIR` | folder with `android.erofs` and `android.id` | required (local server: `./image`) |
| `KW_KERNEL` | the default kernel bundle (`default.wasm`) | required |
| `KW_DISTROS` | the distros folder | required |
| `KW_GL` | the GL build folder | required |
| `WASMDROID_UNKERNEL` | the unkernel tree | `./unkernel` |
| `TURNSTILE_KEY` | the public Turnstile site key for a deploy build | Cloudflare's test key |
| `KW_WISP` | the page's Wisp server, the site's own `/wisp/` route (e.g. `wss://wasmdroid.dev/wisp/`) | none: no internet |
| `DISTRO_URL` | the image's path on the site (a deploy names it by image id) | `/files/distros/android.erofs` |
| `SITE_DIR` | where the site is assembled | `site/dist` |
| `BUILD_LOG` | the build log | `logs/build-site.log` |
| `SET_DIR` | the snapshot sets: `<resolution>/<look>/home.kwsnap.gz` and `data.kwsparse.gz` | `./set` |
| `SET_PREFIX` | the sets' path in the bucket and on the site (`upload.sh`, `smoke.sh`); the page reads `lineage/v5` | `lineage/v5` |
| `IMAGE_FILE` | local server: the image file | `$WASMDROID_IMAGE_DIR/android.erofs` |
| `PORT` | local server port | `8497` |
| `STOP`, `DELAY_MS`, `COOKIE_MAX_AGE`, `READ_LOG` | local server test knobs (daily-stop answer, delay, cookie age, read log file) | off |
| `WRANGLER_BIN` | the wrangler executable | `wrangler` on PATH |

1. `site/build-site.sh` builds the page and assembles `site/dist`.
2. `local/local.sh up` serves it locally on 127.0.0.1 (with `SET_DIR` and `WASMDROID_IMAGE_DIR` set).
3. `deploy/upload.sh` uploads the image and the snapshot sets to R2.
4. `deploy/secrets.sh worker/wrangler.jsonc` sets the Worker's secrets (`WISP_KEY` too when `WISP_KEY_FILE` names
   the Wisp server's key file), then `deploy/wr.sh deploy`.
5. `deploy/smoke.sh <base URL> <image path>` checks the deployed site from outside.

The deploy scripts read the Cloudflare token, account id, R2 keys and Turnstile secret from
`~/.config/wasmdroid/cloudflare.env` and never print them. The snapshot sets are made with test tools that are not in
this repo yet.

The internet: the Worker's `/wisp/` route takes the page's WebSocket only with the session cookie and the site's own
Origin, then passes it to the Wisp server (`https://wisp.wasmdroid.dev/wisp/` in `worker/worker.mjs`) with the
`X-Wisp-Key` header and the visitor's address in `X-Real-IP` (IPv6 by /64). The Wisp server itself is not in this
repo: wisp-server-python behind Caddy, which checks the key; per-visitor limits, no UDP, and a firewall that lets it
reach only public addresses on web ports.

## License

MIT for this repo (see `LICENSE`). The `unkernel` submodule keeps its own licenses: GPL-2.0-or-later unless a file
says otherwise, GPL-2.0-only for the Linux kernel patches, and MIT for the JavaScript SDK and the page (`js/`, `web/`).
The Android image that the site serves holds LineageOS and seven F-Droid apps, each under its own license.
