# Contributing

Thank you for helping. The sections below say how to report a bug, how this repository and its `unkernel` submodule
fit together, how to run the tests, and how commits are written. The last two sections are the repository's layout and
the outline of how the site is built and deployed.

By taking part you agree to the [Code of Conduct](CODE_OF_CONDUCT.md). To report a security problem, read
[SECURITY.md](SECURITY.md) first: it is not an issue.

## Report a bug

Open an issue with the [Bug report](https://github.com/Aditya1404Sal/wasmdroid/issues/new?template=bug.yml) form. It
asks for what happened, the steps, your browser and computer, and the Android version and screen.

If a phone is running, press Download status in the page's Debug panel and attach the text file. It holds the phone's
setup, your app's crashes and its recent log; the page adds no IDs, keys or internet addresses to it.

## How this repository and the submodule fit

- `unkernel/` is a git submodule: the Android port of [unkernel](https://github.com/pithings/unkernel), kept in
  [a fork](https://github.com/Aditya1404Sal/unkernel) on the branch `wasmdroid/v12`. It holds the page's source (`web/`)
  and the guest and kernel tooling. Clone with `git clone --recurse-submodules`.
- This repository holds what surrounds the page: the Worker (`worker/`), the site's assembly (`site/`), the relay
  (`relay/`), the local run (`local/`) and the deploy scripts (`deploy/`).
- A change to the page goes to the fork. A pull request here that moves the submodule's pin says so, and why.

## Tests

Everything below uses Node 26 and Go 1.26.4 (`relay/build.sh` asks for exactly that Go).

```
node --test worker/*.test.mjs                  # the Worker, and the rooms for Share and the AI link
node --test site/site-keep.test.mjs            # the site's assembly and the chunk map check
node --test local/*.test.mjs                   # the local run's relay and public address
cd relay && go test ./...                      # the relay program
node --test relay/scripts.test.mjs             # the four scripts
```

GitHub runs all of them in the CI workflow (the Relay job and the Tests job), and the relay's `.ps1` checks under
`pwsh`. Left out of CI, by name, because they need inputs a plain checkout does not have:

- `relay/scripts.test.mjs`'s checks that read the page's words and the AI link's fixtures: they need the submodule.
  Run them with `UNKERNEL_DIR=<the unkernel tree>`; without it they skip themselves and say so.
- `relay/scripts.test.mjs`'s checks of the built programs (the pins against `SHA256SUMS`, running this computer's
  program): they need a build. Run them with `RELAY_BIN_DIR=<relay/build.sh's folder>`.

## Commits

One line: the area, a colon, and an imperative sentence in lower case, such as `relay: refuse a lite open at a screen
other than 480p`. The areas are the folders (`relay`, `worker`, `local`, `site`, `deploy`), `readme`, `docs` and `ci`.
Say why in the message's body when the line cannot.

## Repo layout

```
unkernel/   git submodule: the Android port of unkernel (branch wasmdroid/v12)
worker/     the Cloudflare Worker that serves the private bucket (worker.mjs, its tests, file-bucket.mjs, wrangler.jsonc),
            Share's rooms (share-room.mjs) and the AI link's rooms (link-room.mjs), both Durable Objects
site/       build-site.sh builds the page from ./unkernel as one release; assemble-site.mjs puts it in site/dist
            (git-ignored) beside the kept releases; check-remap.mjs (the image's chunk map) and site-keep.test.mjs
relay/      the private relay: relay.sh and relay.ps1 (served at /relay.sh and /relay.ps1), the Go program they fetch from
            /relay/ (wasmdroid-relay, a Wisp server on 127.0.0.1 that also serves an AI agent), agent.sh and agent.ps1 (the
            agent's set-up, served at /agent.sh and /agent.ps1), build.sh and their tests; see relay/README.md
local/      local.sh and serve-local.mjs: a local stand-in for the Worker, the bucket and Turnstile; run.mjs (Run it
            locally), wisp.mjs (its relay) and make-release.mjs (its release's files, listed in release.json)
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
| `RELAY_BIN_DIR` | the relay programs and their `SHA256SUMS` (`relay/build.sh OUT`); the scripts must pin these sums | required |
| `DISTRO_URL` | the image's path on the site (a deploy names it by image id) | `/files/distros/android.erofs` |
| `SITE_DIR` | where the site is assembled | `site/dist` |
| `BUILD_LOG` | the build log | `logs/build-site.log` |
| `PREV_SITE` | the previous deploy folder, whose kept releases stay in the site (see Releases below) | none: only this release |
| `RELEASE_DATE` | the release's day in `releases.json` (`YYYY-MM-DD`) | today (UTC); a rebuild of a kept release keeps its day |
| `PAGES_BASE` | GitHub Pages: the path a project page is served under (`/wasmdroid/`), written in front of the pages' asset URLs; the site gets a `.nojekyll` | none: the site is built for the root (Workers) |
| `REMAP_JSON` | the served image's chunk map, which the built page must carry | `$WASMDROID_IMAGE_DIR/android.erofs.remap.json` when it exists |
| `SET_DIR` | the snapshot sets: `<resolution>/<look>/home.kwsnap.gz` and `data.kwsparse.gz` | `./set` |
| `SET_PREFIX` | the sets' path in the bucket and on the site (`upload.sh`, `smoke.sh`); the page reads its sets under `lineage/v6`, so set `SET_PREFIX=lineage/v6` | `lineage/v5` |
| `IMAGE_FILE` | local server: the image file | `$WASMDROID_IMAGE_DIR/android.erofs` |
| `PORT` | local server port | `8497` |
| `STOP`, `DELAY_MS`, `COOKIE_MAX_AGE`, `READ_LOG` | local server test knobs (daily-stop answer, delay, cookie age, read log file) | off |
| `WRANGLER_BIN` | the wrangler executable | `wrangler` on PATH |

1. `relay/build.sh OUT` builds the local relay's programs (Go 1.26.4) into a folder outside the repo: `RELAY_BIN_DIR`.
   The four scripts (`relay.sh`, `relay.ps1`, `agent.sh`, `agent.ps1`) pin its `SHA256SUMS`.
2. `site/build-site.sh` builds the page and assembles `site/dist` (see Releases below), with the relay's scripts at
   `/relay.sh` and `/relay.ps1` and its programs under `/relay/`.
3. `local/local.sh up` serves it locally on 127.0.0.1 (with `SET_DIR` and `WASMDROID_IMAGE_DIR` set).
4. `deploy/upload.sh` uploads the image and the snapshot sets to R2.
5. `deploy/secrets.sh worker/wrangler.jsonc` sets the Worker's secrets (`WISP_KEY` too when `WISP_KEY_FILE` names
   the Wisp server's key file), then `deploy/wr.sh deploy`.
6. `deploy/smoke.sh <base URL> <image path>` checks the deployed site from outside.

GitHub Pages: `.github/workflows/pages.yml` builds the same site (`site/build-site.sh`) and publishes `site/dist` at
`https://<owner>.github.io/<repo>/`; set Settings > Pages > Build and deployment > Source to GitHub Actions. The build
inputs are not in the repository (the Android kernel, the image folder, the default kernel, the distros and GL build
folders): put them on a release of the repository (tag `pages-inputs`: `android-wasmdroid.wasm`, `default.wasm`,
`distros.tar.gz`, `gl.tar.gz`, an image folder's `android.erofs` and `android.id`) or name their URLs in the
repository's Actions variables (`KERNEL_URL`, `KW_KERNEL_URL`, `KW_DISTROS_URL`, `KW_GL_URL`, `WASMDROID_IMAGE_BASE`,
`DISTRO_URL`), with the SHA-256s (`*_SHA256`, `WASMDROID_IMAGE_SHA256`); the workflow's header lists them. The workflow builds
the relay programs itself. Locally: `PAGES_BASE=/wasmdroid/ site/build-site.sh`, then `PAGES_BASE=/wasmdroid/ node
site/github-pages.mjs site/dist` checks the pages load their files under the path. A Pages site has no Worker: Share, the
AI link and the image by `/files/` are the Worker's.

Releases: each release of the page is a folder of the site. Its id is `RELEASE` in `unkernel/web/src/releases.ts`;
`site/build-site.sh` builds the page for `/<id>/` and puts it, what it loads and the kernel in `site/dist/<id>/`. `/` is
a copy of the latest release's page, and `/releases.json` lists the kept releases, latest last, with the build each one
runs. A saved phone continues only on a page of its own build, so a deploy keeps the earlier releases: `PREV_SITE` is
the previous deploy folder (apart from `SITE_DIR`: neither may hold the other), and each release its `releases.json`
lists is copied from it. A rebuild of a listed release (a page-only fix) must have the same build and memory; it keeps
that release's old files, which tabs opened before the deploy still load, and its day, unless `RELEASE_DATE` gives
one. Without `PREV_SITE` the site holds only this release. With `REMAP_JSON` the build fails unless the page carries
that chunk map. After the assembly the script checks that `releases.json` names this build and that `/` loads the
latest release's files. `node --test site/site-keep.test.mjs` tests the assembly and the chunk map check.

For a Run it locally release, build the page with `KW_WASMDROID_LOCAL=1` (the page's texts for a local run),
the phones' manifests in `unkernel/web/public/lineage/v6/`, `KW_WISP=ws://127.0.0.1:8497/wisp/` and `DISTRO_URL`
naming the image by the first 16 hex digits of its SHA-256 (`/files/distros/android-<16 hex digits>.erofs`). Then
`node local/make-release.mjs --tag TAG --site SITE --image FILE --sets SETS --out OUT` puts the release's files and
their `SHA256SUMS` in `OUT` (the page without the private relay's files) and writes `local/release.json`.
`node --test local/*.test.mjs` tests the local run's relay (`local/wisp.mjs`).

The deploy scripts read the Cloudflare token, account id, R2 keys and Turnstile secret from
`~/.config/wasmdroid/cloudflare.env` and never print them. The snapshot sets are made with test tools that are not in
this repo yet.

The internet: the Worker's `/wisp/` route takes the page's WebSocket only with the session cookie and the site's own
Origin, then passes it to the Wisp server (`https://wisp.wasmdroid.dev/wisp/` in `worker/worker.mjs`) with the
`X-Wisp-Key` header and the visitor's address in `X-Real-IP` (IPv6 by /64). The Wisp server itself is not in this
repo: wisp-server-python behind Caddy, which checks the key; per-visitor limits, no UDP, and a firewall that lets it
reach only public addresses on web ports.

A private relay: `relay/` is a small Wisp server for one's own computer, so the phone's internet goes through that
computer's connection (TCP and UDP, no per-visitor limit). `curl -fsSL https://wasmdroid.dev/relay.sh | sh` (or
`irm https://wasmdroid.dev/relay.ps1 | iex` on Windows) fetches the program for that computer, checks its SHA-256 and
runs it on 127.0.0.1; it takes wasmdroid's page only and refuses that computer and its local network. Nothing to
install first: no Python.
