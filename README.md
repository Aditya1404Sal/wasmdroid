<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/wasmdroid-header-dark.svg">
    <img src="docs/wasmdroid-header-light.svg" width="549" alt="wasmdroid">
  </picture>
</h1>

<p align="center">Real Android in a browser tab, for your apps and for your AI agent.</p>

<p align="center"><b>English</b> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a></p>

<p align="center">
  <a href="https://wasmdroid.dev"><img src="https://img.shields.io/badge/Try_it_live-wasmdroid.dev-3DDC84?style=for-the-badge&logo=android&logoColor=white" alt="Try it live: wasmdroid.dev"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/Docs-how_it_works-1f2328?style=for-the-badge&logo=readthedocs&logoColor=white" alt="Docs: how it works"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/releases"><img src="https://img.shields.io/github/v/release/Aditya1404Sal/wasmdroid?filter=v*&sort=semver&label=Releases&style=for-the-badge&logo=github" alt="Releases"></a>
</p>

<p align="center">
  <a href="https://github.com/Aditya1404Sal/wasmdroid/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Aditya1404Sal/wasmdroid/ci.yml?branch=main&label=CI&style=flat-square" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Aditya1404Sal/wasmdroid?style=flat-square" alt="License"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/stargazers"><img src="https://img.shields.io/github/stars/Aditya1404Sal/wasmdroid?style=flat-square" alt="Stars"></a>
  <a href="#features"><img src="https://img.shields.io/badge/Android-15_%7C_16_%7C_17-3DDC84?style=flat-square&logo=android&logoColor=white" alt="Android 15, 16 and 17"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/runs_on-WebAssembly-654FF0?style=flat-square&logo=webassembly&logoColor=white" alt="Runs on WebAssembly"></a>
  <a href="relay/README.md#ai-agents"><img src="https://img.shields.io/badge/agents-MCP-1f2328?style=flat-square" alt="Agents over MCP"></a>
</p>

<table>
  <tr>
    <td width="50%" valign="top">
      <b>Test your apps.</b> Drop in an APK, use adb and Android Studio, and watch its crashes live.
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
          <img src="docs/screenshots/apps-light.png" alt="Android's app drawer in the phone: the apps that come with it, and Settings beside it">
        </picture>
      </p>
    </td>
    <td width="50%" valign="top">
      <b>Give your AI agent a phone.</b> It connects over MCP and uses the phone, while you watch.
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
          <img src="docs/screenshots/ai-panel-light.png" alt="An AI agent uses the phone: Android's Settings on the stage, the AI panel beside it with “My agent” uses this phone, and the agent's steps in the AI steps tab under it">
        </picture>
      </p>
    </td>
  </tr>
</table>

## Quick start

| Test an app | Connect an AI agent |
| --- | --- |
| 1. Open [wasmdroid.dev](https://wasmdroid.dev), choose Android 15, 16 or 17 under New phone, and press Start.<br>2. Drag your `.apk` onto the phone and drop it on Install the app, or press Install APK at the top: it installs.<br>3. For adb: run `curl -fsSL https://wasmdroid.dev/relay.sh \| sh`, turn on Allow adb in Debug, then `adb connect 127.0.0.1:15555`. | 1. On the agent's computer, run `curl -fsSL https://wasmdroid.dev/agent.sh \| sh`. It adds wasmdroid to Claude Code when `claude` is installed, and prints the command for any other client.<br>2. Open AI in the rail and turn on Let an AI use this phone. Give the link to your agent.<br>3. Your agent calls `connect_phone` with the link. The page shows two check words; press Accept when they are the same as the agent's. You see each step, and Stop or a touch of yours takes the phone back. |

<details>
<summary>Windows</summary>

In PowerShell, the relay for adb or your own internet, and the agent's set-up:

```
irm https://wasmdroid.dev/relay.ps1 | iex
irm https://wasmdroid.dev/agent.ps1 | iex
```

</details>

## New in v13

- **A new page, a workbench:** a rail of named icons (Phones, Files, Debug, AI, Internet, Settings) opens one panel at
  a time beside the phone, and the phone stands alone on a quiet stage. A bottom panel holds Logcat, Crashes, Terminal,
  AI steps and Transfers, and a status bar shows the phone's state. Notices show in the stage's corner and stay behind
  the status bar's bell.
- **Start in one press, Save one press away:** New phone, in Phones, lists Android 15, 16, 17 and 17 Lite with the
  screen and the CPUs, and Start is on the stage. A saved phone shows Continue there instead (Enter presses either).
  Once Android runs, the status bar's save state, or ⌘S (Ctrl+S), opens Save this phone: name it, then press Save.
- **Files as a tree:** the phone's shared folders with their counts and sizes. Get saves a file, Get as .zip a
  folder's files. A file dragged onto the phone goes to Install the app or Add to Download.
- **Internet:** the way the phone's traffic goes, then wasmdroid's relay, Your relay (with the relay guide's steps) or
  Your server.
- **A power key** under the phone, beside Back, Home and Apps: Lock screen, Restart Android and Turn off.
- **A command list:** press ⌘K (Ctrl+K on Windows and Linux) to find a panel or an action and run it. ⌘/ (Ctrl+/)
  lists the keyboard shortcuts, and Settings has a search field too.
- **On a phone,** the panels open as sheets from a tab bar at the bottom: Phones, Files, Debug, AI and More.
- **Older releases** stay at their own address, and each has a card in What's new.

## Features

| | | |
| --- | --- | --- |
| **Apps**<br>Install an `.apk` or an app bundle, sign in with Google (microG) and use Aurora Store. | **Debug and adb**<br>Crashes as they happen, a live app log, and adb and Android Studio through your own relay. | **AI agents**<br>An AI uses the phone over MCP through a link you accept, or opens phones of its own. |
| **Device settings**<br>Screen, language, time zone, location and network speed. | **Saved and shared phones**<br>Save in the browser, download as a file, run several, or share a phone on a call. | **Internet**<br>wasmdroid's relay, or a private relay on your own computer with no speed cap. |

<details>
<summary>All features</summary>

### Start a phone

- Android 15, 16 and 17 (LineageOS 22.2, 23.2 and 24) run entirely in a browser tab.
- Choose Android 15, 16 or 17, then start it in a tab: the phone is ready to touch about 2.6 s after Start.
- Each version keeps its own saved phone and its own data. Save and switch saves your phone, then opens another
  version; it gets that version's files while it saves. A shared phone or a phone file opens on its own version.
- Use the phone on a stage, with one panel at a time beside it from the rail: Phones, Files, Debug, AI, Internet and
  Settings. Settings has Phone (CPUs 4 or 8, Screen 480p to 1440p, Kind Full or Lite, Theme Auto, Dark or Light), This
  browser (each version's download and the saved phones) and Help; Internet has wasmdroid's relay, Your relay and Your
  server. Android 15 and 16 have saved phones at 1440p, 720p and 480p with 4 CPUs. Android 17 has them at 1440p and
  1080p with 4 and 8 CPUs, at 720p and 480p with 4, and Lite (Android 17 only, always 480p with 4 CPUs).

### Apps and files

- Sign in with a Google account (Google Play services through microG) and install apps with Aurora Store.
- Install your own apps: drop or pick a `.apk`, or an app bundle (`.apks`, `.xapk`, `.apkm`). Games in `.xapk` files
  get their game data.
- Move files in and out of the phone in Files, a tree of the phone's shared folders. Add files, or a file dropped on
  Add to Download over the phone, puts files from your computer in the phone's Download folder. Get saves a file to your
  computer, and Get as .zip a folder's files as one `.zip`. While files move, a portal beside the phone shows them, and
  Transfers lists them.
- Open a root terminal into the phone: the Terminal tab under the phone. On a phone or a narrow window it is a line
  console, in More.

### Internet

- Browse the internet in the phone.
- Run a private relay: the phone's internet then goes through your own computer, with no speed cap. One command
  fetches a small program ([relay/](relay/README.md)), checks its SHA-256 and runs it on 127.0.0.1. No Python,
  nothing else to install. Your relay, in Internet, shows the command and a Use my relay button, which restarts
  Android with it.

### Debug and adb

- Debug in the rail: pick your app, and its crashes as they happen and its live log show in the Crashes and Logcat
  tabs under the phone. Debug also sets the phone's screen, language, time zone, location and network speed (4G, 3G,
  slow or offline). The time zone list has every zone, and the location list a city in each, both with a search
  field; a location can also be typed as coordinates.
- Download status saves the phone's setup, your app's crashes and its recent log as one text file; the page adds no
  IDs, keys or internet addresses to it.
- Use adb and Android Studio on the phone through your own relay: turn on Allow adb in Debug, run the relay, then
  `adb connect 127.0.0.1:15555` on that computer ([relay/](relay/README.md) has the details).

### AI agents

- AI, in the rail: turn on Let an AI use this phone and you get a link. Paste it into your AI agent, or send it to
  someone whose AI should use this phone. Share it like a password: whoever has it can ask, and you accept each AI. The
  link's secret is hidden on the page (Copy copies all of it), and the link ends when you turn it off or close the tab.
- You accept each AI before it sees anything. The page shows two check words and the name the AI gives itself; the AI
  shows two words too, and you accept only if they are the same.
- The AI sees this phone's screen, its apps' text, your app's log and crashes. While it is your turn, it sees nothing
  of the phone. The AI steps tab under the phone lists each step it takes. Stop, or a touch of yours, takes the phone
  back; for a phone the AI opened, Let the AI go on gives it back.
- The set-up for your agent is in AI, under Set up your agent: `curl -fsSL https://wasmdroid.dev/agent.sh | sh` on
  macOS and Linux, `irm https://wasmdroid.dev/agent.ps1 | iex` in Windows PowerShell. For a client other than Claude
  Code, the MCP server is the command `wasmdroid-relay mcp` (stdio).
- The agent's tools: `wasmdroid-relay mcp` gives an MCP client 21 tools: connect to a phone or open one, see the
  screen (`screenshot`, `snapshot`), act (`tap`, `fill`, `type`, `press`, `swipe`, `scroll`, `wait_for`), manage apps
  (`install_app`, `launch_app`, `stop_app`, `list_apps`, `open_url`), read `logs` and `crashes`, and `ask_person` for a
  password, a code, a payment, a captcha or a confirmation.
- To let your AI open phones of its own, start your relay with `WASMDROID_AGENT=open`: on macOS and Linux
  `curl -fsSL https://wasmdroid.dev/relay.sh | WASMDROID_AGENT=open sh`, in Windows PowerShell
  `$env:WASMDROID_AGENT = 'open'; irm https://wasmdroid.dev/relay.ps1 | iex`. That is only for an AI on the
  same computer as the relay, and the phones open in new tabs of your default browser (or the one `WASMDROID_BROWSER`
  names), lite Android 17 phones by default. They are saved, and Phones lists them as opened by the AI.
- [relay/README.md](relay/README.md#ai-agents) has the details of the relay's side.

### Saved, several and shared phones

- Save my phone in this browser and continue it later: This phone's Save, the status bar's save state or ⌘S opens
  Save this phone, where you name it and press Save. Or download the phone as one file and load it on another
  computer (Load from file, in Phones).
- Run several phones: one per tab, also of the same Android version. Each has a name, saves on its own and shows in
  Phones (Saved phones, or Other phones while one runs), where you open, rename, download or delete it. The phones of
  one browser share a local network (10.0.2.15, 10.0.2.16, ...), for LAN games and nearby search.
- Every new phone gets IDs of its own: its Android ID and the IDs its apps make are not the same for every visitor.
- Share your phone with someone on a call (Beta). Press Share in This phone and send them the link. You both see two
  check words: read them to each other, then press Send. The phone goes from your browser straight to theirs, and they
  go on with their own copy, logins included. They download no phone first.

### And

- Read What's new at the top (each release as a card). Settings has Report a problem and Delete download, and Restart
  Android is in This phone and under the power key.
- Press ⌘K (Ctrl+K on Windows and Linux) to find a panel or an action and run it; ⌘/ (Ctrl+/) lists the keyboard
  shortcuts.
- Older releases stay at their own address: https://wasmdroid.dev/v12/, /v11/, /v10/, /v9/ and /v7/.

</details>

<details>
<summary>Screenshots</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/page-dark.png">
    <img src="docs/screenshots/page-light.png" width="74%" alt="wasmdroid.dev on a computer: Android's home screen on the stage, the rail and This phone beside it, the status bar under it">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/phone.png">
    <img src="docs/screenshots/phone-light.png" width="21%" alt="The page on a phone-sized window: the phone on top, its keys under it and the tab bar at the bottom">
  </picture>
</p>
<p align="center"><sub>On a computer and on a phone-sized window, dark or light as your GitHub theme</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
    <img src="docs/screenshots/ai-panel-light.png" width="74%" alt="An AI agent uses the phone: Android's Settings on the stage, the AI panel beside it with “My agent” uses this phone, and the agent's steps in the AI steps tab under it">
  </picture>
</p>
<p align="center"><sub>An AI agent uses the phone: the AI panel shows its name, the AI steps tab each step, and Stop over the phone takes it back</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/debug.png">
    <img src="docs/screenshots/debug-light.png" width="74%" alt="Debug: the Debug panel beside the phone with the app, Device and adb, and the app's crash in the Crashes tab under it">
  </picture>
</p>
<p align="center"><sub>Debug: your app's crash as it happens, in the Crashes tab under the phone</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
    <img src="docs/screenshots/apps-light.png" width="49%" alt="Android's app drawer in the phone: the apps that come with it, and Settings beside it">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/aurora.png">
    <img src="docs/screenshots/aurora-light.png" width="49%" alt="Aurora Store in the phone, on its home screen after an anonymous login">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/fennec.png">
    <img src="docs/screenshots/fennec-light.png" width="49%" alt="Fennec in the phone showing Wikipedia's Android article, with Internet beside it: the phone's route and wasmdroid's relay">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/files.png">
    <img src="docs/screenshots/files-light.png" width="49%" alt="Add files: a 300 MB file goes into the phone's Download folder, shown by the portal beside the phone, with Files open">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/terminal.png">
    <img src="docs/screenshots/terminal-light.png" width="49%" alt="The root terminal in the Terminal tab under the phone: uname -a, Android 17, arm64-v8a and 4 CPUs">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/relay-guide.png">
    <img src="docs/screenshots/relay-guide-light.png" width="49%" alt="The private relay guide in Internet, under Your relay: run one command, then Use my relay">
  </picture>
</p>
<p align="center"><sub>The app drawer · Aurora Store · A website in Fennec · Add files · the root terminal · the private relay guide</sub></p>

</details>

## How it works

Built on [unkernel](https://github.com/pithings/unkernel) by Pooya Parsa (@pi0): the Linux kernel compiled to
WebAssembly. The Android port lives in the fork in `./unkernel` (branch `wasmdroid/v13`).

```mermaid
flowchart LR
  tab["Browser tab"] --> kernel["Linux kernel compiled to WebAssembly"]
  kernel --> emu["arm64 emulator and its JIT, 4 or 8 CPUs"]
  emu --> android["Android"]
  android -- "OpenGL ES" --> virgl["virgl in WebAssembly"] --> webgl["WebGL2"]
  android -- "the phone's network" --> wisp["Wisp"] --> relay["a relay"]
```

unkernel runs the real Linux kernel as WebAssembly. For Android there is a kernel variant with binder, BPF and a touch
screen. LineageOS's arm64 code runs on unkernel's arm64 emulator, whose JIT translates it to WebAssembly, on 4 or 8
CPUs that share one memory.

Android draws with OpenGL ES through Mesa's virgl driver. virglrenderer, compiled to WebAssembly, replays the drawing
on WebGL2.

The page restores a snapshot of a phone that has already booted (a cold boot takes about a minute). Before you press
Start it downloads the snapshot plus the part of the system image (about 750 to 850 MB, by version) that a restored
phone reads first (about 400 MB in all); the rest streams in after Start. The smaller screens (720p and 480p) and Lite
use less memory, but their snapshots are not smaller downloads: each is about 200 MB. Everything is kept in the browser
(OPFS) and checked by SHA-256, so the next visit downloads nothing.

The phone has internet: its network card speaks Wisp (TCP and UDP over one WebSocket) to a relay, the one chosen
in Internet. wasmdroid's relay is a Wisp server in Finland. It lets in only visitors who passed the captcha, carries
TCP to web ports at up to 3 MB/s per visitor, passes the encrypted connections on and keeps no record of them. A
private relay is a Wisp server of the visitor's own: `relay/` on their computer (127.0.0.1, port 6001,
wasmdroid's page only), or one on their server behind HTTPS. The phone's traffic then leaves through that connection,
UDP too.

Files (Add files, Get) and the terminal reach Android through the guest's tty server. A file goes in as Android's shell
user through Android's own storage view, as an app's download does, and Android's media index is told, so the Files
app lists it.

Share saves the phone, then sends it over a WebRTC data channel, encrypted, straight from one browser to the other. A
room on the Worker carries only the two pages' set-up and progress messages. The link's secret sits after its `#`,
which no request carries, and both pages derive the room and the check words from it.

The AI link works the same way. The page makes a link of the form `https://wasmdroid.dev/ai#ai=...`, whose secret is
after the `#`; `/ai` is a plain page that says what the link is. The agent's program (`wasmdroid-relay mcp`, which
`agent.sh` or `agent.ps1` fetches and checks) joins the link's room on the Worker, which carries only the set-up
messages. The page and the program derive the room and the check words from the secret, and after you press Accept
they talk over WebRTC data channels, encrypted: one for the agent's calls, one for a file an install needs, and one for
the phone's internet, which then leaves through the AI's computer. There is no relay server for the link: as with Share,
the two computers must connect directly.

## Limits

| | |
| --- | --- |
| **Browsers** | Chrome, Edge, Firefox or Opera on a computer, or Chrome on an Android phone. No iPhone or iPad yet. |
| **Memory** | Android gets 2 GB (Lite: 1.5 GB). The browser tab needs about 2.5 GB (Lite) to 2.8 GB (a full phone at 1080p), more or less. |
| **Apps** | arm64 apps only. |
| **Internet** | Through wasmdroid's relay: TCP to web ports only, up to 3 MB/s per visitor. Through a private relay: no speed cap, UDP too. |

<details>
<summary>All limits</summary>

- Chrome, Edge, Firefox or Opera on a computer, or Chrome on an Android phone. Brave works after its Shields are turned
  off for the site (the page tells Brave users what to change). The page checks for the features it needs (JSPI, WebGL2),
  not for browser names.
- The phone's Android gets 2048 MB of memory, or 1536 MB in Lite, with 4 or 8 CPUs (Lite: 4). The browser tab needs about
  2.5 GB (Lite) to 2.8 GB (a full phone at 1080p), more or less. 720p and 480p use about 4 % and 7 % less memory than
  1080p, and their saved phones are not smaller downloads.
- No iPhone or iPad yet.
- Graphics: it needs WebGL2; NVIDIA and AMD on Windows and Mali on phones work.
- Internet in the phone, through wasmdroid's relay: TCP to web ports only (no UDP), up to 3 MB/s per visitor.
  Through a private relay: no speed cap, UDP too.
- The private relay's script runs on computers only. On a phone, use a Wisp server of your own behind HTTPS.
- The private relay on Windows (`relay.ps1` and the Windows programs) is built but not yet tried on a Windows PC.
- Share needs the two browsers to connect directly. Some networks block that, such as phone networks, offices and
  hotels: download a copy and send the file instead.
- The AI link needs the AI's computer and your browser to connect directly (there is no relay server for links). Some
  networks block that, such as phone networks, offices and hotels; the link stays on, so the AI can try again, or run the
  agent on the phone's computer.
- While an AI is connected, the phone's internet goes through the AI's computer: apps' secure connections stay private,
  but that computer sees which sites the phone connects to, and your browser and that computer see each other's internet
  address. Open connections drop once when the AI connects and once when it leaves.
- An AI that opens its own phones must run on the same computer as your relay, which you start with
  `WASMDROID_AGENT=open`. The AI's program must not be older than the page: if it is, the page asks you to run the
  set-up command again.
- Lite is Android 17 only, always at 480p with 4 CPUs. Big apps close sooner in the background.
- Files: Add files takes files, not folders. One save from Get or Get as .zip is up to 1 GB.
- arm64 apps only.
- Several phones: at most 8 in one browser. The local network between them stays inside that browser: no other browser
  or computer reaches it, and it has no IPv6.
- adb works only from the computer that runs the relay, and with the phone's tab open.
- A phone saved on an older release continues on that release's own address when its build differs from the new
  page's: the page offers it.

</details>

## Run it locally

wasmdroid also runs on your own computer, from the files of a GitHub release.

You need Node.js 22 or later, about 1.4 GB of free disk (2.2 GB with every phone), and Chrome, Edge, Firefox or Opera.

```
git clone https://github.com/Aditya1404Sal/wasmdroid
cd wasmdroid
node local/run.mjs
```

Then open http://127.0.0.1:8497. Ctrl+C stops it.

- The local run serves Android 17 only.
- The local run is an earlier release: it has no AI link, no Lite and no 720p or 480p phones.
- The first run downloads the page, the Android image and the phone for 1080 with 4 CPUs (about 1.3 GB) into
  `local-data/`, and checks each file's SHA-256. Later runs download nothing.
- The other phones (1440, 8 CPUs) download when you pick them in the page. `node local/run.mjs --all`
  downloads them all at once.
- Only the computer that runs it can open the page: the page needs a secure connection, and without HTTPS a browser
  gives one only to 127.0.0.1. On a phone, use https://wasmdroid.dev.
- The phone's internet goes through your own connection, with no speed cap: the local server is its relay
  (`ws://127.0.0.1:8497/wisp/`), so there is no private relay to run. It carries TCP (no UDP) to public addresses
  only, never to your own network.
- The page has no human check and no Share.

To build the page, the image or the phones yourself, see [Build and deploy](CONTRIBUTING.md#build-and-deploy-outline).

## Contributing

[Contributing guide](CONTRIBUTING.md) · [Report a bug](https://github.com/Aditya1404Sal/wasmdroid/issues/new/choose) ·
[Security](SECURITY.md) · [Build and deploy](CONTRIBUTING.md#build-and-deploy-outline) · [Code of conduct](CODE_OF_CONDUCT.md)

## Legal and license

wasmdroid is an independent open-source project. It is not affiliated with, endorsed or sponsored by Google LLC, the LineageOS project or microG. Android and Google Play are trademarks of Google LLC. See [Legal](https://wasmdroid.dev/legal).

For the wasmdroid mascot, where it is modelled on the Android robot: The Android robot is reproduced or modified from work created and shared by Google and used according to terms described in the [Creative Commons 3.0 Attribution License](https://creativecommons.org/licenses/by/3.0/).

MIT for this repo (see `LICENSE`). The relay's programs also carry Go's standard library (BSD-3-Clause), the Go
modules that `relay/LICENSES.md` lists ([github.com/coder/websocket](https://github.com/coder/websocket) (ISC),
[github.com/pion/webrtc](https://github.com/pion/webrtc) and most of its modules (MIT), and github.com/google/uuid,
github.com/wlynxg/anet and golang.org/x/crypto, net, sys and time (BSD-3-Clause)), and the mascot. The `unkernel` submodule keeps its own licenses: GPL-2.0-or-later unless a file says otherwise,
GPL-2.0-only for the Linux kernel patches, and MIT for the JavaScript SDK and the page (`js/`, `web/`).
The Android images that the site serves, one per Android version, hold LineageOS and six F-Droid apps (Calculator, Notes and File Manager from Fossify, Etar, Fennec F-Droid and Aurora Store) and microG, each under its own license. [Legal](https://wasmdroid.dev/legal) lists the sources of each version.
