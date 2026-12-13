# Proposal: a minimal automation API (agent mode, phase 1)

## Motivation

Most cloud agent sandboxes — CI runners, coding-agent VMs, browser-agent
environments — have **no KVM / nested virtualisation**, so the standard
Android emulator cannot run there at all. wasmdroid removes that blocker:
a real Android 17 / LineageOS 24 system inside a browser tab, with no
install and no cloud phone.

That makes wasmdroid a natural fit for a fast-growing use case: **AI
agents verifying Android apps they just built**. Today the page is
designed only for humans, so an agent can only click coordinates from
screenshots — flaky and not reproducible as a test.

This proposal asks for **one small phase only**: a minimal automation
surface that makes the human flow scriptable. Everything else is listed
briefly as future directions, explicitly out of scope here.

## Phase 1 — the ask

Four small additions, no protocol changes:

1. **Readiness event** — a `wasmdroid:ready` DOM event (plus
   `window.wasmdroid.state`) fired when the restored system is booted
   and interactive, so automation can wait for a real signal instead of
   guessing with sleeps.
2. **Programmatic APK install** — `window.wasmdroid.installApk(fileOrUrl)`
   doing exactly what drag-and-drop does today.
3. **Frame screenshot** — `window.wasmdroid.screenshot()` returning a
   PNG blob of the Android framebuffer only, so an agent does not have
   to screenshot (and crop) the whole browser window.
4. **Stable selectors** — `data-testid` attributes on the main controls
   (Start button, file input) so Playwright/CDP drivers do not depend
   on visible text or layout.

With just these four, an agent can already run the full loop:
open the page → wait for `wasmdroid:ready` → install an APK →
screenshot the result → attach it to a build report.

## Non-goals for phase 1

- **No change to the public demo's anti-abuse posture.** Turnstile and
  the rate limits on wasmdroid.dev stay exactly as they are. Phase 1 is
  about the page's own API, not about removing the gate; anyone who
  needs an ungated instance can self-host.
- No input injection, no UI-tree access, no performance promises.
  The goal is *functional* verification (does the app launch, render,
  and respond), not benchmarking.

## Future directions (out of scope, noted so phase 1 stays small)

- **Phase 2 — input + observation:** `tap` / `swipe` / `keyEvent`
  injection, and a read-only UI/accessibility tree dump so agents can
  find elements by text or role instead of coordinates. (Likely the
  hardest part, because it crosses the Wasm boundary.)
- **Phase 3 — self-hosted agent mode:** an explicit flag for
  self-hosted deployments (no captcha, operator's own proxy, pre-seeded
  image cache), which becomes possible once the snapshot tooling and
  the Wisp server are published. A thin MCP wrapper could then expose
  `boot` / `install_apk` / `screenshot` to agent frameworks.

Splitting it this way keeps phase 1 reviewable in one sitting, and each
later phase can be judged on its own.

## Offer

Happy to prototype phase 1 (items 1, 3 and 4 look self-contained in the
site code) if the direction sounds right — or to split this into
smaller issues instead, if that is preferred.
