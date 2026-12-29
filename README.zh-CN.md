<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/wasmdroid-header-dark.svg">
    <img src="docs/wasmdroid-header-light.svg" width="549" alt="wasmdroid">
  </picture>
</h1>

<p align="center">浏览器标签页里的真正的 Android，为你的应用，也为你的 AI 智能体。</p>

<p align="center"><a href="README.md">English</a> · <b>简体中文</b> · <a href="README.zh-TW.md">繁體中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a></p>

<p align="center">本文是<a href="README.md">英文 README</a> 的翻译；如两者内容不一致，以英文版为准。</p>

<p align="center">
  <a href="https://wasmdroid.dev"><img src="https://img.shields.io/badge/Try_it_live-wasmdroid.dev-3DDC84?style=for-the-badge&logo=android&logoColor=white" alt="在线试用：wasmdroid.dev"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/Docs-how_it_works-1f2328?style=for-the-badge&logo=readthedocs&logoColor=white" alt="文档：工作原理"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/releases"><img src="https://img.shields.io/github/v/release/Aditya1404Sal/wasmdroid?filter=v*&sort=semver&label=Releases&style=for-the-badge&logo=github" alt="发行版"></a>
</p>

<p align="center">
  <a href="https://github.com/Aditya1404Sal/wasmdroid/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Aditya1404Sal/wasmdroid/ci.yml?branch=main&label=CI&style=flat-square" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Aditya1404Sal/wasmdroid?style=flat-square" alt="许可证"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/stargazers"><img src="https://img.shields.io/github/stars/Aditya1404Sal/wasmdroid?style=flat-square" alt="星标"></a>
  <a href="#features"><img src="https://img.shields.io/badge/Android-15_%7C_16_%7C_17-3DDC84?style=flat-square&logo=android&logoColor=white" alt="Android 15、16 和 17"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/runs_on-WebAssembly-654FF0?style=flat-square&logo=webassembly&logoColor=white" alt="运行于 WebAssembly"></a>
  <a href="relay/README.md#ai-agents"><img src="https://img.shields.io/badge/agents-MCP-1f2328?style=flat-square" alt="通过 MCP 连接智能体"></a>
</p>

<table>
  <tr>
    <td width="50%" valign="top">
      <b>测试你的应用。</b>拖入一个 APK，使用 adb 和 Android Studio，实时查看它的崩溃。
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
          <img src="docs/screenshots/apps-light.png" alt="手机里 Android 的应用抽屉：系统自带的应用">
        </picture>
      </p>
    </td>
    <td width="50%" valign="top">
      <b>给你的 AI 智能体一部手机。</b>它通过 MCP 连接并操作这部手机，你在一旁看着。
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
          <img src="docs/screenshots/ai-panel-light.png" alt="AI 智能体正在使用手机：展示区里是 Android 的“设置”，旁边的 AI 面板显示“My agent”正在使用这部手机，以及该智能体的各个步骤">
        </picture>
      </p>
    </td>
  </tr>
</table>

<a id="quick-start"></a>
## 快速开始

| 测试应用 | 连接 AI 智能体 |
| --- | --- |
| 1. 打开 [wasmdroid.dev](https://wasmdroid.dev)，选择 Android 15、16 或 17，然后按下“Start”（启动）。<br>2. 把你的 `.apk` 拖到手机上，或者选择该文件，它就会被安装。<br>3. 如需使用 adb：运行 `curl -fsSL https://wasmdroid.dev/relay.sh \| sh`，在“Debug”（调试）中开启“Allow adb”（允许 adb），然后运行 `adb connect 127.0.0.1:15555`。 | 1. 在智能体所在的电脑上运行 `curl -fsSL https://wasmdroid.dev/agent.sh \| sh`。如果已安装 `claude`，它会把 wasmdroid 添加到 Claude Code；对于其他客户端，它会打印出所需的命令。<br>2. 在手机的控制栏中打开“AI”面板，开启“Let an AI use this phone”（让 AI 使用这部手机）。把链接交给你的智能体。<br>3. 你的智能体用这个链接调用 `connect_phone`。页面会显示两个校验词；当它们与智能体显示的相同时，按下“Accept”（接受）。每一步操作你都看得到，按“Stop”（停止）或亲手触摸一下手机，就能收回手机。 |

<details>
<summary>Windows</summary>

在 PowerShell 中运行中继（用于 adb 或使用你自己的网络）和智能体的安装命令：

```
irm https://wasmdroid.dev/relay.ps1 | iex
irm https://wasmdroid.dev/agent.ps1 | iex
```

</details>

<a id="new-in-v12"></a>
## v12 新增内容

- **AI 链接**：位于“Debug”旁边的“AI”面板。开启“Let an AI use this phone”，把链接交给 AI，你接受之后，它就能操控这部手机。按“Stop”或亲手触摸一下手机，就能立即收回手机。AI 连接期间，手机的网络流量经由 AI 所在的电脑。
- **智能体的工具**：`wasmdroid-relay mcp` 为 MCP 客户端提供 21 个工具：连接一部手机或打开一部手机，查看屏幕（`screenshot`、`snapshot`），执行操作（`tap`、`fill`、`type`、`press`、`swipe`、`scroll`、`wait_for`），管理应用（`install_app`、`launch_app`、`stop_app`、`list_apps`、`open_url`），读取 `logs` 和 `crashes`，以及用 `ask_person` 请真人处理密码、验证码、付款、人机验证或确认。
- **AI 自己的手机**：用 `WASMDROID_AGENT=open` 启动你的中继，你的 AI 就能在你默认浏览器的新标签页中打开手机（`WASMDROID_BROWSER` 可指定另一个浏览器），无需链接：默认是 Lite（精简版）Android 17 手机。这些手机会被保存，并在“Saved phones”（已保存的手机）中列出，标明由 AI 打开。
- **更小的手机**：720p 和 480p，适用于 Android 15、16 和 17：内存占用比 1080p 分别少约 4 % 和 7 %。
- **Android 17 Lite**：Android 分得 1.5 GB 内存，480p，4 个 CPU。它同样能运行你的应用、microG 和 Aurora Store。
- **旧发行版**仍保留在各自的地址上，并且每个发行版在“What's new”（更新内容）中都有一张卡片。

<a id="features"></a>
## 功能

| | | |
| --- | --- | --- |
| **应用**<br>安装 `.apk` 或应用包，用 Google 账号登录（microG），使用 Aurora Store。 | **调试与 adb**<br>即时显示的崩溃、实时的应用日志，以及通过你自己的中继使用 adb 和 Android Studio。 | **AI 智能体**<br>AI 通过你接受的链接、经由 MCP 使用这部手机，或者打开它自己的手机。 |
| **设备设置**<br>屏幕、语言、时区、位置和网速。 | **保存与分享手机**<br>保存在浏览器中、下载为文件、同时运行多部，或在通话时分享一部手机。 | **网络**<br>wasmdroid 的中继，或你自己电脑上不限速的私人中继。 |

<details>
<summary>全部功能</summary>

<a id="start-a-phone"></a>
### 启动手机

- Android 15、16 和 17（LineageOS 22.2、23.2 和 24）完全在浏览器标签页中运行。
- 选择 Android 15、16 或 17，然后在标签页中启动它：按下“Start”后约 2.6 s，手机就可以触控操作了。
- 每个版本各自保留自己的已保存手机和数据。“Save and switch”（保存并切换）会保存你的手机，然后打开另一个版本；它会在保存的同时获取那个版本的文件。别人分享来的手机或手机文件，会在其所属的版本上打开。
- 手机显示在展示区中，控制栏就在它旁边。设置分为两组：“Phone”（手机）和“Internet”（网络）。“Phone”包括：“Full”（完整版）或“Lite”；“CPUs”（CPU 数）为 4 或 8；“Screen”（屏幕）为 480p 到 1440p；“Theme”（主题）为“Auto”（自动）、“Dark”（深色）或“Light”（浅色）。“Internet”包括 wasmdroid 的中继或私人中继。Android 15 和 16 提供 1440p、720p 和 480p 的已保存手机，均为 4 个 CPU。Android 17 提供 1440p 和 1080p（4 个和 8 个 CPU）、720p 和 480p（4 个 CPU）的已保存手机，还有 Lite（仅限 Android 17，始终为 480p、4 个 CPU）。

<a id="apps-and-files"></a>
### 应用与文件

- 用 Google 账号登录（通过 microG 提供 Google Play 服务），并用 Aurora Store 安装应用。
- 安装你自己的应用：拖入或选择一个 `.apk`，或一个应用包（`.apks`、`.xapk`、`.apkm`）。以 `.xapk` 文件提供的游戏会连同其游戏数据一起安装。
- 在手机与电脑之间传输文件。“Add files”（添加文件）把你电脑上的文件放进手机的 Download 文件夹。“Get files”（获取文件）把手机里的文件保存到你的电脑上：可以是单个文件，也可以是把一个文件夹里的文件打包成一个 `.zip`。在宽窗口中，手机旁边会有一个传送门，可以接收拖入的文件。
- 打开手机的 root 终端：手机旁边的“Terminal”（终端）。在手机或窄窗口上，它是一个逐行输入的控制台。

<a id="internet"></a>
### 网络

- 在手机里上网。
- 运行私人中继：这样手机的网络流量就会经由你自己的电脑，而且不限速。一条命令会下载一个小程序（[relay/](relay/README.md)），校验它的 SHA-256，然后在 127.0.0.1 上运行它。不需要 Python，也不需要安装其他任何东西。页面里的中继指南提供了这条命令和一个“Use my relay”（使用我的中继）按钮，按下后 Android 会改用这个中继重新启动。

<a id="debug-and-adb"></a>
### 调试与 adb

- 手机旁边的“Debug”面板：即时显示你的应用的崩溃，提供单个应用的实时日志，以及手机的屏幕、语言、时区、位置和网速（4G、3G、慢速或离线）设置。时区列表包含所有时区，位置列表为每个时区提供一座城市，两者都带搜索框；位置也可以直接输入坐标。
- “Download status”（下载状态）会把手机的配置、你的应用的崩溃和它最近的日志保存为一个文本文件；页面不会往其中加入任何 ID、密钥或 IP 地址。
- 通过你自己的中继在手机上使用 adb 和 Android Studio：在“Debug”中开启“Allow adb”，运行中继，然后在那台电脑上执行 `adb connect 127.0.0.1:15555`（详情见 [relay/](relay/README.md)）。

<a id="ai-agents"></a>
### AI 智能体

- “Debug”旁边的“AI”面板：开启“Let an AI use this phone”，你就会得到一个链接。把它粘贴给你的 AI 智能体，或者发给另一个人，让他的 AI 来使用这部手机。请像对待密码一样分享它：谁拿到它都可以发起请求，而每个 AI 都要由你来接受。链接中的密钥部分在页面上是隐藏的，按“Copy”（复制）会复制完整链接；关闭这个开关或关闭标签页后，链接即失效。
- 每个 AI 在看到任何内容之前，都需要你先接受。页面会显示两个校验词，以及该 AI 给自己起的名字；AI 那边也会显示两个词，只有两边相同时你才接受。
- AI 能看到这部手机的屏幕、其中应用的文字，以及你的应用的日志和崩溃。轮到你操作时，它看不到手机的任何内容。面板会列出它执行的每一步。按“Stop”或亲手触摸一下手机，就能收回手机；对于 AI 打开的手机，按“Let the AI go on”（让 AI 继续）可以把手机交还给它。
- 智能体的安装配置就在面板里：在 macOS 和 Linux 上运行 `curl -fsSL https://wasmdroid.dev/agent.sh | sh`，在 Windows PowerShell 中运行 `irm https://wasmdroid.dev/agent.ps1 | iex`。对于 Claude Code 以外的客户端，MCP 服务器就是命令 `wasmdroid-relay mcp`（stdio）。
- 要让你的 AI 打开它自己的手机，请用 `WASMDROID_AGENT=open` 启动你的中继：在 macOS 和 Linux 上运行 `curl -fsSL https://wasmdroid.dev/relay.sh | WASMDROID_AGENT=open sh`，在 Windows PowerShell 中运行 `$env:WASMDROID_AGENT = 'open'; irm https://wasmdroid.dev/relay.ps1 | iex`。这只适用于与中继在同一台电脑上的 AI，手机会在你默认浏览器的新标签页中打开（或在 `WASMDROID_BROWSER` 指定的浏览器中打开）。
- 中继这一侧的详情见 [relay/README.md](relay/README.md#ai-agents)（英文）。

<a id="saved-several-and-shared-phones"></a>
### 保存、多开与分享手机

- 用“Save my phone”（保存我的手机）把手机保存在这个浏览器里，以后接着用；或者把手机下载为一个文件，在另一台电脑上加载。
- 同时运行多部手机：每个标签页一部，同一个 Android 版本也可以。每部手机都有自己的名字，各自独立保存，并显示在“Saved phones”中，你可以在那里打开、重命名、下载或删除它。同一个浏览器中的手机共享一个局域网（10.0.2.15、10.0.2.16……），可用于局域网游戏和附近设备搜索。
- 每部新手机都有属于自己的 ID：它的 Android ID 以及其中应用生成的 ID，不会对所有访客都一样。
- 在通话时把你的手机分享给对方（Beta）。按下“Share”（分享），把链接发给对方。你们双方都会看到两个校验词：互相念给对方听，然后按下“Send”（发送）。手机会从你的浏览器直接传到对方的浏览器，对方接着使用自己的那份副本，登录状态也一并保留。对方无需先下载手机。

<a id="and"></a>
### 其他

- 阅读“What's new”（每个发行版一张卡片），还有“Report a problem”（报告问题）、“Delete download”（删除下载内容）和“Restart Android”（重启 Android）。
- 旧发行版仍保留在各自的地址上：<https://wasmdroid.dev/v11/>、/v10/、/v9/ 和 /v7/。

</details>

<details>
<summary>截图</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/page-dark.png">
    <img src="docs/screenshots/page-light.png" width="74%" alt="电脑上的 wasmdroid.dev：展示区里是 Android 的主屏幕，旁边是控制栏和设置">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/phone.png">
    <img src="docs/screenshots/phone-light.png" width="21%" alt="手机尺寸窗口中的页面：手机在上方，控制栏分两行排在下方">
  </picture>
</p>
<p align="center"><sub>电脑上与手机尺寸窗口中的样子，深色或浅色随你的 GitHub 主题而定</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
    <img src="docs/screenshots/ai-panel-light.png" width="74%" alt="AI 智能体正在使用手机：展示区里是 Android 的“设置”，旁边的 AI 面板显示“My agent”正在使用这部手机，以及该智能体的各个步骤">
  </picture>
</p>
<p align="center"><sub>AI 智能体正在使用手机：AI 面板显示它的名字、每一步操作，以及如何收回手机</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
    <img src="docs/screenshots/apps-light.png" width="49%" alt="手机里 Android 的应用抽屉：系统自带的应用">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/aurora.png">
    <img src="docs/screenshots/aurora-light.png" width="49%" alt="手机里的 Aurora Store，匿名登录后的主页">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/fennec.png">
    <img src="docs/screenshots/fennec-light.png" width="49%" alt="手机里的 Fennec 正在显示 Wikipedia 的 Android 条目，“Internet”下选中了“Private relay”（私人中继）">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/files.png">
    <img src="docs/screenshots/files-light.png" width="49%" alt="“Add files”：手机旁边的传送门正把一个 300 MB 的文件送进手机的 Download 文件夹">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/terminal.png">
    <img src="docs/screenshots/terminal-light.png" width="49%" alt="手机旁边的 root 终端：uname -a、Android 17、arm64-v8a 和 4 个 CPU">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/relay-guide.png">
    <img src="docs/screenshots/relay-guide-light.png" width="49%" alt="私人中继指南：打开终端，运行一条命令，然后按“Use my relay”">
  </picture>
</p>
<p align="center"><sub>应用抽屉 · Aurora Store · 通过私人中继在 Fennec 中打开的网站 · “Add files” · root 终端 · 私人中继指南</sub></p>

</details>

<a id="how-it-works"></a>
## 工作原理

本项目基于 Pooya Parsa（@pi0）的 [unkernel](https://github.com/pithings/unkernel)，即编译为 WebAssembly 的 Linux 内核。Android 移植版位于 `./unkernel` 中的派生仓库里（分支 `wasmdroid/v12`）。

```mermaid
flowchart LR
  tab["浏览器标签页"] --> kernel["编译为 WebAssembly 的 Linux 内核"]
  kernel --> emu["arm64 模拟器及其 JIT，4 或 8 个 CPU"]
  emu --> android["Android"]
  android -- "OpenGL ES" --> virgl["WebAssembly 中的 virgl"] --> webgl["WebGL2"]
  android -- "手机的网络" --> wisp["Wisp"] --> relay["中继"]
```

unkernel 把真正的 Linux 内核作为 WebAssembly 运行。针对 Android，有一个带 binder、BPF 和触摸屏的内核变体。LineageOS 的 arm64 代码运行在 unkernel 的 arm64 模拟器上，模拟器的 JIT 把这些代码翻译成 WebAssembly，在共享同一块内存的 4 个或 8 个 CPU 上运行。

Android 通过 Mesa 的 virgl 驱动用 OpenGL ES 绘图。编译为 WebAssembly 的 virglrenderer 在 WebGL2 上重放这些绘图操作。

页面恢复的是一部已经完成启动的手机的快照（冷启动大约需要一分钟）。在你按下“Start”之前，它会下载这份快照，以及系统镜像（约 750 到 850 MB，因版本而异）中被恢复的手机最先读取的那部分（总共约 400 MB）；其余部分在按下“Start”之后以流式方式载入。较小的屏幕（720p 和 480p）和 Lite 占用的内存更少，但它们的快照下载量并不更小：每份约 200 MB。所有内容都保存在浏览器中（OPFS），并用 SHA-256 校验，所以下次访问时无需再下载任何东西。

手机可以上网：它的网卡通过 Wisp（在一个 WebSocket 上承载 TCP 和 UDP）与一个中继通信，也就是设置中“Internet”下所选的那个中继。wasmdroid 的中继是一台位于芬兰的 Wisp 服务器。它只放行通过了人机验证的访客，转发到 Web 端口的 TCP 流量，每位访客最高 3 MB/s，加密连接原样转发，且不保留这些连接的任何记录。私人中继是访客自己的 Wisp 服务器：在其电脑上运行的 `relay/`（127.0.0.1，端口 6001，仅限 wasmdroid 的页面使用），或者是部署在其自己服务器上、通过 HTTPS 访问的 Wisp 服务器。此时手机的流量就从这条连接出去，UDP 也一样。

“Add files”、“Get files”和终端通过客户机里的 tty 服务访问 Android。文件以 Android 的 shell 用户身份、通过 Android 自身的存储视图写入，就像应用下载文件那样，并且会通知 Android 的媒体索引，因此 Files 应用会列出它。

“Share”会先保存手机，然后通过加密的 WebRTC 数据通道，把它从一个浏览器直接发送到另一个浏览器。Worker 上的一个房间只承载两个页面的连接建立消息和进度消息。链接的密钥位于 `#` 之后，任何请求都不会携带这一部分，两个页面都从它推导出房间和校验词。

AI 链接的工作方式与此相同。页面会生成形如 `https://wasmdroid.dev/ai#ai=...` 的链接，其密钥位于 `#` 之后；`/ai` 是一个简单的页面，用来说明这个链接是什么。智能体的程序（`wasmdroid-relay mcp`，由 `agent.sh` 或 `agent.ps1` 下载并校验）加入该链接在 Worker 上的房间，这个房间只承载连接建立消息。页面和程序都从密钥推导出房间和校验词；你按下“Accept”之后，它们通过加密的 WebRTC 数据通道通信：一条用于智能体的调用，一条用于安装所需的文件，还有一条用于手机的网络流量，这些流量随后经由 AI 所在的电脑出去。这个链接没有中继服务器：和“Share”一样，两台电脑必须直接连接。

<a id="limits"></a>
## 限制

| | |
| --- | --- |
| **浏览器** | 电脑上的 Chrome、Edge、Firefox 或 Opera，或 Android 手机上的 Chrome。暂不支持 iPhone 或 iPad。 |
| **内存** | Android 分得 2 GB（Lite：1.5 GB）。浏览器标签页大约需要 2.5 GB（Lite）到 2.8 GB（1080p 的完整版手机），具体略有出入。 |
| **应用** | 仅支持 arm64 应用。 |
| **网络** | 通过 wasmdroid 的中继：仅限到 Web 端口的 TCP，每位访客最高 3 MB/s。通过私人中继：不限速，也支持 UDP。 |

<details>
<summary>全部限制</summary>

- 电脑上的 Chrome、Edge、Firefox 或 Opera，或 Android 手机上的 Chrome。Brave 需要在该网站上关闭其 Shields 后才能使用（页面会告诉 Brave 用户该改什么）。页面检查的是它所需的功能（JSPI、WebGL2），而不是浏览器名称。
- 手机里的 Android 分得 2048 MB 内存，Lite 为 1536 MB，配 4 个或 8 个 CPU（Lite：4 个）。浏览器标签页大约需要 2.5 GB（Lite）到 2.8 GB（1080p 的完整版手机），具体略有出入。720p 和 480p 比 1080p 分别少用约 4 % 和 7 % 的内存，但它们的已保存手机下载量并不更小。
- 暂不支持 iPhone 或 iPad。
- 图形：需要 WebGL2；Windows 上的 NVIDIA 和 AMD 以及手机上的 Mali 都能正常工作。
- 手机里的网络，通过 wasmdroid 的中继：仅限到 Web 端口的 TCP（不支持 UDP），每位访客最高 3 MB/s。通过私人中继：不限速，也支持 UDP。
- 私人中继的脚本只能在电脑上运行。在手机上，请使用你自己的、通过 HTTPS 访问的 Wisp 服务器。
- Windows 上的私人中继（`relay.ps1` 和 Windows 版程序）已构建好，但还没有在 Windows PC 上试过。
- “Share”需要两个浏览器直接连接。有些网络会阻止这种连接，例如移动网络以及办公室和酒店的网络：此时请下载一份副本，改为发送文件。
- AI 链接需要 AI 所在的电脑与你的浏览器直接连接（链接没有中继服务器）。有些网络会阻止这种连接，例如移动网络以及办公室和酒店的网络；链接会保持开启，因此 AI 可以再试一次，或者在运行手机的那台电脑上运行智能体。
- AI 连接期间，手机的网络流量经由 AI 所在的电脑：应用的安全连接仍然保密，但那台电脑能看到手机连接了哪些网站，而且你的浏览器和那台电脑能看到彼此的 IP 地址。AI 连接时和离开时，已打开的连接会各断开一次。
- 自己打开手机的 AI 必须与你的中继运行在同一台电脑上，而这个中继要用 `WASMDROID_AGENT=open` 启动。AI 的程序不能比页面旧：如果更旧，页面会请你重新运行一次安装命令。
- Lite 仅适用于 Android 17，始终为 480p、4 个 CPU。大型应用在后台会更早被关闭。
- 文件：“Add files”只接受文件，不接受文件夹。“Get files”单次保存最多 1 GB。
- 仅支持 arm64 应用。
- 多部手机：一个浏览器中最多 8 部。它们之间的局域网只存在于那个浏览器内部：其他浏览器或电脑都无法访问它，而且它不支持 IPv6。
- adb 只能从运行中继的那台电脑上使用，并且手机的标签页必须保持打开。
- 在旧发行版上保存的手机，如果其构建与新页面的不同，会在那个发行版自己的地址上继续运行：页面会提供这个选项。

</details>

<a id="run-it-locally"></a>
## 在本地运行

wasmdroid 也能在你自己的电脑上运行，所用文件来自 GitHub 发行版。

你需要 Node.js 22 或更高版本、约 1.4 GB 可用磁盘空间（包含所有手机时为 2.2 GB），以及 Chrome、Edge、Firefox 或 Opera。

```
git clone https://github.com/Aditya1404Sal/wasmdroid
cd wasmdroid
node local/run.mjs
```

然后打开 <http://127.0.0.1:8497>。按 Ctrl+C 即可停止。

- 本地运行只提供 Android 17。
- 本地运行的是一个较早的发行版：它没有 AI 链接，没有 Lite，也没有 720p 或 480p 的手机。
- 首次运行会把页面、Android 镜像以及 1080、4 个 CPU 的手机（约 1.3 GB）下载到 `local-data/`，并校验每个文件的 SHA-256。之后的运行不会再下载任何东西。
- 其他手机（1440、8 个 CPU）等你在页面中选择它们时才会下载。`node local/run.mjs --all` 会一次性下载全部手机。
- 只有运行它的那台电脑能打开该页面：页面需要安全连接，而在没有 HTTPS 的情况下，浏览器只为 127.0.0.1 提供安全连接。在手机上，请使用 <https://wasmdroid.dev>。
- 手机的网络流量经由你自己的网络连接，不限速：本地服务器就是它的中继（`ws://127.0.0.1:8497/wisp/`），因此无需另外运行私人中继。它只把 TCP（不支持 UDP）转发到公网地址，绝不会转发到你自己的网络。
- 该页面没有人机验证，也没有“Share”功能。

如需自己构建页面、镜像或手机，请参阅[构建与部署](CONTRIBUTING.md#build-and-deploy-outline)（英文）。

<a id="contributing"></a>
## 参与贡献

[贡献指南](CONTRIBUTING.md) · [报告 bug](https://github.com/Aditya1404Sal/wasmdroid/issues/new/choose) · [安全](SECURITY.md) · [构建与部署](CONTRIBUTING.md#build-and-deploy-outline) · [行为准则](CODE_OF_CONDUCT.md)

<a id="legal-and-license"></a>
## 法律声明与许可证

wasmdroid 是一个独立的开源项目，与 Google LLC、LineageOS 项目或 microG 没有隶属关系，也未获得它们的认可或赞助。Android 和 Google Play 是 Google LLC 的商标。详见[法律声明](https://wasmdroid.dev/legal)。

关于 wasmdroid 吉祥物中以 Android 机器人为原型的部分：Android 机器人是根据 Google 创作和分享的作品复制或修改而成的，并按照 [Creative Commons 3.0 署名许可](https://creativecommons.org/licenses/by/3.0/)中所述的条款使用。

本仓库采用 MIT 许可证（见 `LICENSE`）。中继的程序还包含 Go 的标准库（BSD-3-Clause）、`relay/LICENSES.md` 列出的 Go 模块（[github.com/coder/websocket](https://github.com/coder/websocket)（ISC），[github.com/pion/webrtc](https://github.com/pion/webrtc) 及其大部分模块（MIT），以及 github.com/google/uuid、github.com/wlynxg/anet 和 golang.org/x/crypto、net、sys、time（BSD-3-Clause）），以及吉祥物。`unkernel` 子模块保留其自身的许可证：除非文件另有说明，否则为 GPL-2.0-or-later；Linux 内核补丁为 GPL-2.0-only；JavaScript SDK 和页面（`js/`、`web/`）为 MIT。网站提供的 Android 镜像（每个 Android 版本一个）包含 LineageOS、六个 F-Droid 应用（来自 Fossify 的 Calculator、Notes 和 File Manager，以及 Etar、Fennec F-Droid 和 Aurora Store）和 microG，各自遵循其自身的许可证。[法律声明](https://wasmdroid.dev/legal)列出了每个版本的源代码出处。
