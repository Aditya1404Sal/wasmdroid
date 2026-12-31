<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/wasmdroid-header-dark.svg">
    <img src="docs/wasmdroid-header-light.svg" width="549" alt="wasmdroid">
  </picture>
</h1>

<p align="center">在瀏覽器分頁中執行的真正 Android，供你的應用程式與 AI 代理程式使用。</p>
<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <b>繁體中文</b> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a></p>
<p align="center">本文依據<a href="README.md">英文版 README.md</a> 的 commit <a href="https://github.com/Aditya1404Sal/wasmdroid/commit/8dd0d0d4aab3512c353a8fd45634df4098330225"><code>8dd0d0d</code></a> 翻譯；若兩者內容不一致，請以英文版為準。</p>

<p align="center">
  <a href="https://wasmdroid.dev"><img src="https://img.shields.io/badge/Try_it_live-wasmdroid.dev-3DDC84?style=for-the-badge&logo=android&logoColor=white" alt="線上試用：wasmdroid.dev"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/Docs-how_it_works-1f2328?style=for-the-badge&logo=readthedocs&logoColor=white" alt="文件：運作原理"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/releases"><img src="https://img.shields.io/github/v/release/Aditya1404Sal/wasmdroid?filter=v*&sort=semver&label=Releases&style=for-the-badge&logo=github" alt="發行版本"></a>
</p>

<p align="center">
  <a href="https://github.com/Aditya1404Sal/wasmdroid/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Aditya1404Sal/wasmdroid/ci.yml?branch=main&label=CI&style=flat-square" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Aditya1404Sal/wasmdroid?style=flat-square" alt="授權"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/stargazers"><img src="https://img.shields.io/github/stars/Aditya1404Sal/wasmdroid?style=flat-square" alt="星星數"></a>
  <a href="#features"><img src="https://img.shields.io/badge/Android-15_%7C_16_%7C_17-3DDC84?style=flat-square&logo=android&logoColor=white" alt="Android 15、16 與 17"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/runs_on-WebAssembly-654FF0?style=flat-square&logo=webassembly&logoColor=white" alt="在 WebAssembly 上執行"></a>
  <a href="relay/README.md#ai-agents"><img src="https://img.shields.io/badge/agents-MCP-1f2328?style=flat-square" alt="透過 MCP 連接代理程式"></a>
</p>

<table>
  <tr>
    <td width="50%" valign="top">
      <b>測試你的應用程式。</b>拖入 APK，使用 adb 與 Android Studio，並即時查看應用程式當機的情況。
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
          <img src="docs/screenshots/apps-light.png" alt="手機裡的 Android 應用程式匣：內建的應用程式">
        </picture>
      </p>
    </td>
    <td width="50%" valign="top">
      <b>給你的 AI 代理程式一支手機。</b>它透過 MCP 連線並操作手機，你在一旁看著。
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
          <img src="docs/screenshots/ai-panel-light.png" alt="AI 代理程式正在使用手機：舞台上是 Android 的「Settings」（設定），旁邊的 AI 面板顯示「“My agent” uses this phone」（「My agent」正在使用這支手機）與代理程式的步驟">
        </picture>
      </p>
    </td>
  </tr>
</table>

<a id="quick-start"></a>
## 快速開始

| 測試應用程式 | 連接 AI 代理程式 |
| --- | --- |
| 1. 開啟 [wasmdroid.dev](https://wasmdroid.dev)，選擇 Android 15、16 或 17，然後按「Start」（開始）。<br>2. 把你的 `.apk` 拖放到手機上，或選取它，就會開始安裝。<br>3. 若要使用 adb：執行 `curl -fsSL https://wasmdroid.dev/relay.sh \| sh`，在「Debug」（偵錯）中開啟「Allow adb」（允許 adb），然後執行 `adb connect 127.0.0.1:15555`。 | 1. 在代理程式所在的電腦上執行 `curl -fsSL https://wasmdroid.dev/agent.sh \| sh`。若已安裝 `claude`，它會把 wasmdroid 加入 Claude Code；它也會印出供其他任何用戶端使用的指令。<br>2. 在手機的控制項中打開「AI」，再開啟「Let an AI use this phone」（讓 AI 使用這支手機）。把連結交給你的代理程式。<br>3. 你的代理程式以這個連結呼叫 `connect_phone`。頁面會顯示兩個驗證詞；與代理程式顯示的相同時，按下「Accept」（接受）。每個步驟你都看得到，按「Stop」（停止）或你自己觸碰手機，就能收回手機。 |

<details>
<summary>Windows</summary>

PowerShell 中的指令，分別用於中繼站（供 adb 使用，或讓手機改走你自己的網路）與代理程式的安裝設定：

```
irm https://wasmdroid.dev/relay.ps1 | iex
irm https://wasmdroid.dev/agent.ps1 | iex
```

</details>

<a id="new-in-v12"></a>
## v12 新功能

- **AI 連結**：「AI」面板，位於「Debug」旁邊。開啟「Let an AI use this phone」，把連結交給 AI，你接受之後，它就會操作手機。按「Stop」或你自己觸碰手機，會立刻收回手機。AI 連線期間，手機的網路流量會經過 AI 所在的電腦。
- **代理程式的工具**：`wasmdroid-relay mcp` 為 MCP 用戶端提供 21 個工具：連接到手機或自行開啟一支手機、查看螢幕（`screenshot`、`snapshot`）、操作（`tap`、`fill`、`type`、`press`、`swipe`、`scroll`、`wait_for`）、管理應用程式（`install_app`、`launch_app`、`stop_app`、`list_apps`、`open_url`）、讀取 `logs` 與 `crashes`，以及在需要密碼、驗證碼、付款、人機驗證或確認時，用 `ask_person` 請人協助。
- **AI 自己的手機**：以 `WASMDROID_AGENT=open` 啟動你的中繼站，你的 AI 就能在預設瀏覽器的新分頁中開啟手機（可用 `WASMDROID_BROWSER` 指定其他瀏覽器），不需要連結：預設開啟 Android 17 的 Lite 手機。這些手機都會儲存下來，並在「Saved phones」（已儲存的手機）中標示為由 AI 開啟。
- **更小的手機**：720p 與 480p，適用於 Android 15、16 與 17，記憶體用量分別比 1080p 少約 4 % 與 7 %。
- **Android 17 Lite**：Android 可用 1.5 GB、480p、4 個 CPU。它同樣能執行你的應用程式、microG 與 Aurora Store。
- **舊版本**保留在各自的網址，並在「What's new」（新功能）中各有一張卡片。

<a id="features"></a>
## 功能

| | | |
| --- | --- | --- |
| **應用程式**<br>安裝 `.apk` 或應用程式套件（app bundle），以 Google 帳號登入（microG），並使用 Aurora Store。 | **偵錯與 adb**<br>當機一發生就顯示、即時應用程式記錄，以及透過你自己的中繼站使用 adb 與 Android Studio。 | **AI 代理程式**<br>AI 透過你接受的連結，經由 MCP 使用手機，或自行開啟手機。 |
| **裝置設定**<br>螢幕、語言、時區、位置與網路速度。 | **儲存與分享手機**<br>儲存在瀏覽器中、下載成檔案、同時執行多支，或在通話中分享手機。 | **網路**<br>wasmdroid 的中繼站，或在你自己電腦上執行、不限速的私人中繼站。 |

<details>
<summary>所有功能</summary>

<a id="start-a-phone"></a>
### 啟動手機

- Android 15、16 與 17（LineageOS 22.2、23.2 與 24）完全在瀏覽器分頁中執行。
- 選擇 Android 15、16 或 17，然後在分頁中啟動它：按下「Start」後約 2.6 秒，手機就能觸控操作。
- 每個版本都有自己的已儲存手機與自己的資料。「Save and switch」（儲存並切換）會儲存你的手機，然後開啟另一個版本；它會在儲存的同時取得該版本的檔案。分享來的手機或手機檔案會以它自己的版本開啟。
- 手機顯示在舞台上，控制項就在旁邊。設定分成兩組。「Phone」（手機）：「Full」（完整）或「Lite」（精簡）；「CPUs」（CPU 數量）4 或 8；「Screen」（螢幕）480p 至 1440p；「Theme」（主題）「Auto」（自動）、「Dark」（深色）或「Light」（淺色）。「Internet」（網路）：wasmdroid 的中繼站或私人中繼站。Android 15 與 16 有 1440p、720p 與 480p 的已儲存手機，皆為 4 個 CPU。Android 17 則有 1440p 與 1080p（4 與 8 個 CPU）、720p 與 480p（4 個 CPU），以及 Lite（僅限 Android 17，固定為 480p、4 個 CPU）。

<a id="apps-and-files"></a>
### 應用程式與檔案

- 以 Google 帳號登入（透過 microG 提供 Google Play 服務），並用 Aurora Store 安裝應用程式。
- 安裝你自己的應用程式：拖放或選取 `.apk`，或應用程式套件（`.apks`、`.xapk`、`.apkm`）。`.xapk` 檔案中的遊戲會一併取得遊戲資料。
- 把檔案移入或移出手機。「Add files」（加入檔案）會把電腦上的檔案放進手機的「Download」資料夾。「Get files」（取得檔案）會把手機的檔案存到你的電腦：單一檔案，或把一個資料夾的檔案打包成一個 `.zip`。在寬視窗中，手機旁邊會有一個傳送門，可以接收拖放的檔案。
- 開啟手機的 root 終端機：「Terminal」（終端機），位於手機旁邊。在手機或較窄的視窗上，它會以文字主控台呈現。

<a id="internet"></a>
### 網路

- 在手機中瀏覽網路。
- 執行私人中繼站：手機的網路流量就會經過你自己的電腦，不限速。一行指令會下載一個小程式（[relay/](relay/README.md)），檢查它的 SHA-256，並在 127.0.0.1 上執行。不需要 Python，也不必安裝其他東西。頁面的中繼站指南提供這行指令，以及「Use my relay」（使用我的中繼站）按鈕，按下後會改用它重新啟動 Android。

<a id="debug-and-adb"></a>
### 偵錯與 adb

- 手機旁的「Debug」：即時顯示你的應用程式當機、單一應用程式的即時記錄，以及手機的螢幕、語言、時區、位置與網路速度（4G、3G、慢速或離線）。時區清單包含所有時區，位置清單則在每個時區各列一座城市，兩者都有搜尋欄位；位置也可以直接輸入座標。
- 「Download status」（下載狀態資訊）會把手機的設定、你的應用程式的當機資訊與最近的記錄存成一個文字檔；頁面不會在其中加入任何 ID、金鑰或網路位址。
- 透過你自己的中繼站，在手機上使用 adb 與 Android Studio：在「Debug」中開啟「Allow adb」，執行中繼站，然後在那台電腦上執行 `adb connect 127.0.0.1:15555`（詳情見 [relay/](relay/README.md)）。

<a id="ai-agents"></a>
### AI 代理程式

- AI 面板位於「Debug」旁邊：開啟「Let an AI use this phone」，你就會得到一個連結。把它貼到你的 AI 代理程式中，或傳給某人，讓對方的 AI 使用這支手機。分享時請把它當成密碼看待：任何拿到連結的人都能提出請求，而每個 AI 都要由你接受。連結的祕密在頁面上會隱藏起來，按「Copy」（複製）則會複製完整連結。當你關閉開關或關閉分頁時，連結就會失效。
- 每個 AI 在看到任何東西之前，都要先經過你接受。頁面會顯示兩個驗證詞，以及 AI 自稱的名稱；AI 那邊也會顯示兩個詞，只有兩邊相同時你才接受。
- AI 能看到這支手機的螢幕、其中應用程式的文字，以及你的應用程式的記錄與當機。輪到你操作時，它看不到手機的任何內容。面板會列出它的每個步驟。按「Stop」或你自己觸碰手機，就能收回手機；如果是 AI 開啟的手機，按「Let the AI go on」（讓 AI 繼續）就會把手機交還給它。
- 代理程式的安裝設定就在面板裡：在 macOS 與 Linux 上執行 `curl -fsSL https://wasmdroid.dev/agent.sh | sh`，在 Windows PowerShell 中執行 `irm https://wasmdroid.dev/agent.ps1 | iex`。若用戶端不是 Claude Code，MCP 伺服器就是指令 `wasmdroid-relay mcp`（stdio）。
- 若要讓你的 AI 自行開啟手機，請以 `WASMDROID_AGENT=open` 啟動中繼站：在 macOS 與 Linux 上是 `curl -fsSL https://wasmdroid.dev/relay.sh | WASMDROID_AGENT=open sh`，在 Windows PowerShell 中是 `$env:WASMDROID_AGENT = 'open'; irm https://wasmdroid.dev/relay.ps1 | iex`。這只適用於與中繼站在同一台電腦上的 AI，手機會在你預設瀏覽器的新分頁中開啟（或在 `WASMDROID_BROWSER` 指定的瀏覽器中開啟）。
- [relay/README.md](relay/README.md#ai-agents)（英文）有中繼站這一端的詳細說明。

<a id="saved-several-and-shared-phones"></a>
### 已儲存、多支與分享的手機

- 用「Save my phone」（儲存我的手機）把手機存在這個瀏覽器中，之後再繼續使用；或把手機下載成一個檔案，在另一台電腦上載入。
- 同時執行多支手機：每個分頁一支，同一個 Android 版本也可以開多支。每支手機都有自己的名稱、各自儲存，並顯示在「Saved phones」中，你可以在那裡開啟、重新命名、下載或刪除它。同一個瀏覽器中的手機共用一個區域網路（10.0.2.15、10.0.2.16、...），可用於區域網路遊戲與搜尋附近裝置。
- 每支新手機都有自己的 ID，包括 Android ID 與應用程式產生的 ID；不同訪客的手機不會共用相同 ID。
- 在通話中把你的手機分享給某人（Beta）。按「Share」（分享），把連結傳給對方。你們兩人都會看到兩個驗證詞：互相唸給對方聽，然後按「Send」（傳送）。手機會從你的瀏覽器直接傳到對方的瀏覽器，對方接著使用自己的副本，連同登入狀態。對方不必預先下載手機映像檔。

<a id="and"></a>
### 其他

- 閱讀「What's new」（每個版本一張卡片），以及使用「Report a problem」（回報問題）、「Delete download」（刪除下載內容）與「Restart Android」（重新啟動 Android）。
- 舊版本保留在各自的網址：<https://wasmdroid.dev/v11/>、/v10/、/v9/ 與 /v7/。

</details>

<details>
<summary>螢幕截圖</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/page-dark.png">
    <img src="docs/screenshots/page-light.png" width="74%" alt="電腦上的 wasmdroid.dev：舞台上是 Android 的主畫面，旁邊是控制項與設定">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/phone.png">
    <img src="docs/screenshots/phone-light.png" width="21%" alt="手機大小視窗中的頁面：手機在上方，控制項分兩排位於下方">
  </picture>
</p>
<p align="center"><sub>電腦上與手機大小的視窗中，深色或淺色依你的 GitHub 主題而定</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
    <img src="docs/screenshots/ai-panel-light.png" width="74%" alt="AI 代理程式正在使用手機：舞台上是 Android 的「Settings」（設定），旁邊的 AI 面板顯示「“My agent” uses this phone」（「My agent」正在使用這支手機）與代理程式的步驟">
  </picture>
</p>
<p align="center"><sub>AI 代理程式正在使用手機：AI 面板會顯示它的名稱、每個步驟，以及如何收回手機</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
    <img src="docs/screenshots/apps-light.png" width="49%" alt="手機裡的 Android 應用程式匣：內建的應用程式">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/aurora.png">
    <img src="docs/screenshots/aurora-light.png" width="49%" alt="手機中的 Aurora Store，以匿名方式登入後的首頁">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/fennec.png">
    <img src="docs/screenshots/fennec-light.png" width="49%" alt="手機中的 Fennec 顯示 Wikipedia 的 Android 條目，「Internet」下選擇了「Private relay」（私人中繼站）">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/files.png">
    <img src="docs/screenshots/files-light.png" width="49%" alt="「Add files」：手機旁的傳送門把一個 300 MB 的檔案送進手機的「Download」資料夾">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/terminal.png">
    <img src="docs/screenshots/terminal-light.png" width="49%" alt="手機旁的 root 終端機：uname -a、Android 17、arm64-v8a 與 4 個 CPU">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/relay-guide.png">
    <img src="docs/screenshots/relay-guide-light.png" width="49%" alt="私人中繼站指南：開啟終端機，執行一行指令，然後按「Use my relay」">
  </picture>
</p>
<p align="center"><sub>應用程式匣 · Aurora Store · 透過私人中繼站在 Fennec 中開啟網站 · 「Add files」 · root 終端機 · 私人中繼站指南</sub></p>

</details>

<a id="how-it-works"></a>
## 運作原理

建構於 Pooya Parsa（@pi0）的 [unkernel](https://github.com/pithings/unkernel) 之上：也就是編譯成 WebAssembly 的 Linux 核心。Android 移植版位於 `./unkernel` 中的 fork（分支 `wasmdroid/v12`）。

```mermaid
flowchart LR
  tab["瀏覽器分頁"] --> kernel["編譯成 WebAssembly 的 Linux 核心"]
  kernel --> emu["arm64 模擬器及其 JIT，4 或 8 個 CPU"]
  emu --> android["Android"]
  android -- "OpenGL ES" --> virgl["WebAssembly 版的 virgl"] --> webgl["WebGL2"]
  android -- "手機的網路" --> wisp["Wisp"] --> relay["中繼站"]
```

unkernel 把真正的 Linux 核心當作 WebAssembly 來執行。Android 使用一個支援 binder、BPF 與觸控螢幕的核心變體。LineageOS 的 arm64 程式碼在 unkernel 的 arm64 模擬器上執行，模擬器的 JIT 會把它轉譯成 WebAssembly，並在共用同一塊記憶體的 4 或 8 個 CPU 上執行。

Android 透過 Mesa 的 virgl 驅動程式以 OpenGL ES 繪圖。編譯成 WebAssembly 的 virglrenderer 會在 WebGL2 上重播這些繪圖。

頁面會從快照還原一支已經開機完成的手機（冷開機大約需要一分鐘）。在你按下「Start」之前，它會先下載快照，以及還原後的手機最先讀取的那一部分系統映像檔（整個映像檔依版本約 750 至 850 MB），合計約 400 MB；其餘部分會在按下「Start」後串流載入。較小的螢幕（720p 與 480p）以及 Lite 使用較少記憶體，但它們的快照下載量並沒有比較小：每個約 200 MB。所有內容都保存在瀏覽器中（OPFS），並以 SHA-256 驗證，因此下次造訪時不需要再下載任何東西。

手機可以上網：它的網路卡以 Wisp（在單一 WebSocket 上傳送 TCP 與 UDP）與中繼站溝通，也就是設定中「Internet」下所選的那一個。wasmdroid 的中繼站是一台位於芬蘭的 Wisp 伺服器。它只讓通過人機驗證的訪客連線，以每位訪客最高 3 MB/s 的速度把 TCP 傳送到網頁連接埠，直接轉送加密連線，且不保留這些連線的任何紀錄。私人中繼站則是訪客自己的 Wisp 伺服器：在自己電腦上執行的 `relay/`（127.0.0.1，連接埠 6001，僅限 wasmdroid 的頁面使用），或是架在自己伺服器上、以 HTTPS 對外提供的 Wisp 伺服器。手機的流量接著就從那條連線出去，UDP 也一樣。

「Add files」、「Get files」與終端機透過客體系統的 tty 伺服器連到 Android。檔案會以 Android 的 shell 使用者身分，經由 Android 自己的儲存空間檢視寫入，就像應用程式下載檔案一樣，並通知 Android 的媒體索引，因此「Files」（檔案）應用程式會列出它。

「Share」會先儲存手機，再透過加密的 WebRTC 資料通道，直接從一個瀏覽器傳送到另一個瀏覽器。Worker 上的房間只傳遞兩個頁面建立連線與回報進度的訊息。連結的祕密位於 `#` 之後，任何請求都不會帶上這一部分，兩個頁面都由它推導出房間與驗證詞。

AI 連結的運作方式也一樣。頁面會產生 `https://wasmdroid.dev/ai#ai=...` 形式的連結，其祕密位於 `#` 之後；`/ai` 是一個簡單的頁面，說明這個連結是什麼。代理程式端的程式（`wasmdroid-relay mcp`，由 `agent.sh` 或 `agent.ps1` 下載並驗證）會加入該連結在 Worker 上的房間，這個房間只傳遞建立連線用的訊息。頁面與程式都由祕密推導出房間與驗證詞，在你按下「Accept」之後，它們透過加密的 WebRTC 資料通道溝通：一條用於代理程式的呼叫，一條用於安裝時需要的檔案，另一條用於手機的網路，此時手機的網路流量會經過 AI 所在的電腦。連結沒有中繼伺服器：與「Share」一樣，兩台電腦必須能直接連線。

<a id="limits"></a>
## 限制

| | |
| --- | --- |
| **瀏覽器** | 電腦上的 Chrome、Edge、Firefox 或 Opera，或 Android 手機上的 Chrome。目前尚不支援 iPhone 或 iPad。 |
| **記憶體** | Android 可用 2 GB（Lite：1.5 GB）。瀏覽器分頁大約需要 2.5 GB（Lite）到 2.8 GB（1080p 的完整手機）左右。 |
| **應用程式** | 僅限 arm64 應用程式。 |
| **網路** | 透過 wasmdroid 的中繼站：僅限連往網頁連接埠的 TCP，每位訪客最高 3 MB/s。透過私人中繼站：不限速，也支援 UDP。 |

<details>
<summary>所有限制</summary>

- 電腦上的 Chrome、Edge、Firefox 或 Opera，或 Android 手機上的 Chrome。Brave 需要對此網站關閉 Shields 後才能使用（頁面會告訴 Brave 使用者要改什麼）。頁面檢查的是它需要的功能（JSPI、WebGL2），而不是瀏覽器名稱。
- 手機的 Android 可使用 2048 MB 記憶體，Lite 為 1536 MB，CPU 為 4 或 8 個（Lite：4 個）。瀏覽器分頁大約需要 2.5 GB（Lite）到 2.8 GB（1080p 的完整手機）左右。720p 與 480p 使用的記憶體分別比 1080p 少約 4 % 與 7 %，但它們的已儲存手機下載量並沒有比較小。
- 尚不支援 iPhone 或 iPad。
- 圖形：需要 WebGL2；Windows 上的 NVIDIA 與 AMD，以及手機上的 Mali 都能運作。
- 手機內的網路，透過 wasmdroid 的中繼站：僅限連往網頁連接埠的 TCP（不支援 UDP），每位訪客最高 3 MB/s。透過私人中繼站：不限速，也支援 UDP。
- 私人中繼站的指令碼只能在電腦上執行。在手機上，請使用你自己架設、以 HTTPS 對外提供的 Wisp 伺服器。
- Windows 上的私人中繼站（`relay.ps1` 與 Windows 程式）已經建置完成，但尚未在 Windows 電腦上實際測試。
- 「Share」需要兩個瀏覽器能直接連線。有些網路會阻擋，例如行動網路、辦公室與飯店的網路：請改為下載副本，然後傳送檔案。
- AI 連結需要 AI 所在的電腦與你的瀏覽器能直接連線（連結沒有中繼伺服器）。有些網路會阻擋，例如行動網路、辦公室與飯店的網路；連結會保持開啟，所以 AI 可以再試一次；你也可以改在執行手機的那台電腦上執行代理程式。
- AI 連線期間，手機的網路流量會經過 AI 所在的電腦：應用程式的安全連線仍保有隱私，但那台電腦會看到手機連到哪些網站，而且你的瀏覽器與那台電腦會看到彼此的網路位址。AI 連線時與離開時，現有的連線各會中斷一次。
- 自行開啟手機的 AI 必須與你的中繼站在同一台電腦上執行，而中繼站要以 `WASMDROID_AGENT=open` 啟動。AI 的程式不能比頁面舊：如果比較舊，頁面會請你再執行一次安裝設定指令。
- Lite 僅限 Android 17，固定為 480p、4 個 CPU。大型應用程式在背景中會比較早被關閉。
- 檔案：「Add files」只接受檔案，不接受資料夾。「Get files」單次儲存最多 1 GB。
- 僅限 arm64 應用程式。
- 多支手機：一個瀏覽器中最多 8 支。它們之間的區域網路只存在於那個瀏覽器內：其他瀏覽器或電腦都無法連到它，而且它沒有 IPv6。
- adb 只能從執行中繼站的那台電腦使用，而且手機的分頁必須開著。
- 在舊版本中儲存的手機，如果其建置與新頁面不同，會在該版本自己的網址上繼續執行：頁面會提供這個選項。

</details>

<a id="run-it-locally"></a>
## 在本機執行

wasmdroid 也能用 GitHub 發行版本中的檔案，在你自己的電腦上執行。

你需要 Node.js 22 或更新版本、約 1.4 GB 的可用磁碟空間（包含所有手機則為 2.2 GB），以及 Chrome、Edge、Firefox 或 Opera。

```
git clone https://github.com/Aditya1404Sal/wasmdroid
cd wasmdroid
node local/run.mjs
```

接著開啟 <http://127.0.0.1:8497>。按 Ctrl+C 即可停止。

- 本機執行只提供 Android 17。
- 本機執行是較早的版本：沒有 AI 連結、沒有 Lite，也沒有 720p 或 480p 的手機。
- 第一次執行會把頁面、Android 映像檔，以及 1080、4 個 CPU 的手機（約 1.3 GB）下載到 `local-data/`，並檢查每個檔案的 SHA-256。之後執行不需要再下載任何東西。
- 其他手機（1440、8 個 CPU）會在你於頁面中選取時下載。`node local/run.mjs --all` 會一次全部下載。
- 只有執行它的那台電腦能開啟頁面：頁面需要安全連線，而在沒有 HTTPS 的情況下，瀏覽器只會把 127.0.0.1 視為安全連線。在手機上，請使用 <https://wasmdroid.dev>。
- 手機的網路流量會經過你自己的連線，不限速：本機伺服器就是它的中繼站（`ws://127.0.0.1:8497/wisp/`），所以不需要另外執行私人中繼站。它只把 TCP（不支援 UDP）傳送到公開位址，絕不會連到你自己的網路。
- 頁面沒有人機驗證，也沒有「Share」。

若要自行建置頁面、映像檔或手機，請參閱[建置與部署](CONTRIBUTING.md#build-and-deploy-outline)（英文）。

<a id="contributing"></a>
## 參與貢獻

[貢獻指南](CONTRIBUTING.md)（英文） · [回報錯誤](https://github.com/Aditya1404Sal/wasmdroid/issues/new/choose) ·
[安全性](SECURITY.md)（英文） · [建置與部署](CONTRIBUTING.md#build-and-deploy-outline)（英文） · [行為準則](CODE_OF_CONDUCT.md)（英文）

<a id="legal-and-license"></a>
## 法律與授權

wasmdroid 是一個獨立的開源專案，與 Google LLC、LineageOS 專案或 microG 沒有關聯，也未獲得它們的背書或贊助。Android 與 Google Play 是 Google LLC 的商標。請參閱[法律聲明](https://wasmdroid.dev/legal)。

關於 wasmdroid 吉祥物以 Android 機器人為原型的部分：Android 機器人是根據 Google 創作並分享的作品重製或修改而成，並依照 [Creative Commons 3.0 Attribution License](https://creativecommons.org/licenses/by/3.0/)（創用 CC 3.0 姓名標示授權）所述的條款使用。

本儲存庫採用 MIT 授權（見 `LICENSE`）。中繼站的程式還包含 Go 的標準函式庫（BSD-3-Clause）、`relay/LICENSES.md` 所列的 Go 模組（[github.com/coder/websocket](https://github.com/coder/websocket)（ISC）、[github.com/pion/webrtc](https://github.com/pion/webrtc) 及其大部分模組（MIT），以及 github.com/google/uuid、github.com/wlynxg/anet 與 golang.org/x/crypto、net、sys 和 time（BSD-3-Clause）），以及吉祥物。`unkernel` 子模組保留各自的授權：除非檔案另有說明，否則為 GPL-2.0-or-later；Linux 核心修補程式為 GPL-2.0-only；JavaScript SDK 與頁面（`js/`、`web/`）為 MIT。網站提供的 Android 映像檔（每個 Android 版本一個）包含 LineageOS、六個 F-Droid 應用程式（Fossify 的 Calculator、Notes 與 File Manager，以及 Etar、Fennec F-Droid 與 Aurora Store）以及 microG，各自採用其本身的授權。[法律聲明](https://wasmdroid.dev/legal)列出每個版本的原始碼。
