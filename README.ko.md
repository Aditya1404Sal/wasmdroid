<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/wasmdroid-header-dark.svg">
    <img src="docs/wasmdroid-header-light.svg" width="549" alt="wasmdroid">
  </picture>
</h1>

<p align="center">앱과 AI 에이전트를 위한, 브라우저 탭 속의 진짜 Android.</p>

<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a> · <a href="README.ja.md">日本語</a> · <b>한국어</b></p>

<p align="center">이 문서는 <a href="README.md">영어 README</a>의 번역본이며, 두 문서의 내용이 다르면 영어 README가 우선합니다.</p>

<p align="center">
  <a href="https://wasmdroid.dev"><img src="https://img.shields.io/badge/Try_it_live-wasmdroid.dev-3DDC84?style=for-the-badge&logo=android&logoColor=white" alt="바로 사용해 보기: wasmdroid.dev"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/Docs-how_it_works-1f2328?style=for-the-badge&logo=readthedocs&logoColor=white" alt="문서: 작동 방식"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/releases"><img src="https://img.shields.io/github/v/release/Aditya1404Sal/wasmdroid?filter=v*&sort=semver&label=Releases&style=for-the-badge&logo=github" alt="릴리스"></a>
</p>

<p align="center">
  <a href="https://github.com/Aditya1404Sal/wasmdroid/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Aditya1404Sal/wasmdroid/ci.yml?branch=main&label=CI&style=flat-square" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Aditya1404Sal/wasmdroid?style=flat-square" alt="라이선스"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/stargazers"><img src="https://img.shields.io/github/stars/Aditya1404Sal/wasmdroid?style=flat-square" alt="스타"></a>
  <a href="#features"><img src="https://img.shields.io/badge/Android-15_%7C_16_%7C_17-3DDC84?style=flat-square&logo=android&logoColor=white" alt="Android 15, 16, 17"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/runs_on-WebAssembly-654FF0?style=flat-square&logo=webassembly&logoColor=white" alt="WebAssembly에서 실행"></a>
  <a href="relay/README.md#ai-agents"><img src="https://img.shields.io/badge/agents-MCP-1f2328?style=flat-square" alt="MCP로 연결하는 에이전트"></a>
</p>

<table>
  <tr>
    <td width="50%" valign="top">
      <b>앱 테스트.</b> APK를 끌어다 놓고 adb와 Android Studio를 사용하면서, 앱의 크래시를 실시간으로 지켜볼 수 있습니다.
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
          <img src="docs/screenshots/apps-light.png" alt="휴대폰 속 Android 앱 서랍: 기본으로 들어 있는 앱들">
        </picture>
      </p>
    </td>
    <td width="50%" valign="top">
      <b>AI 에이전트에게 휴대폰을.</b> 에이전트가 MCP로 연결해 휴대폰을 사용하는 동안, 여러분은 그 모습을 지켜볼 수 있습니다.
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
          <img src="docs/screenshots/ai-panel-light.png" alt="AI 에이전트가 휴대폰을 사용하는 모습: 스테이지에는 Android 설정이 열려 있고, 그 옆 AI 패널에는 “My agent” uses this phone 문구와 에이전트의 단계가 표시됩니다">
        </picture>
      </p>
    </td>
  </tr>
</table>

<a id="quick-start"></a>

## 빠른 시작

| 앱 테스트하기 | AI 에이전트 연결하기 |
| --- | --- |
| 1. [wasmdroid.dev](https://wasmdroid.dev)를 열고 Android 15, 16, 17 중 하나를 고른 뒤 "Start"(시작) 버튼을 누릅니다.<br>2. `.apk` 파일을 휴대폰 위에 끌어다 놓거나 직접 선택하면 설치됩니다.<br>3. adb를 쓰려면 `curl -fsSL https://wasmdroid.dev/relay.sh \| sh`를 실행하고, "Debug"(디버그)에서 "Allow adb"(adb 허용) 옵션을 켠 다음 `adb connect 127.0.0.1:15555`를 실행합니다. | 1. 에이전트가 실행되는 컴퓨터에서 `curl -fsSL https://wasmdroid.dev/agent.sh \| sh`를 실행합니다. `claude`가 설치되어 있으면 wasmdroid를 Claude Code에 추가하고, 다른 클라이언트용으로는 필요한 명령을 출력합니다.<br>2. 휴대폰 컨트롤에서 "AI"를 열고 "Let an AI use this phone"(AI가 이 휴대폰을 사용하도록 허용)을 켠 다음, 링크를 에이전트에게 전달합니다.<br>3. 에이전트가 그 링크로 `connect_phone`을 호출합니다. 페이지에 확인 단어 두 개가 표시되면, 에이전트 쪽 단어와 같을 때 "Accept"(수락) 버튼을 누릅니다. 에이전트의 각 단계를 볼 수 있으며, "Stop"(중지) 버튼을 누르거나 직접 화면을 터치하면 휴대폰이 다시 여러분에게 돌아옵니다. |

<details>
<summary>Windows</summary>

PowerShell에서 실행하는, adb나 내 인터넷 연결을 위한 릴레이와 에이전트 설정 명령입니다:

```
irm https://wasmdroid.dev/relay.ps1 | iex
irm https://wasmdroid.dev/agent.ps1 | iex
```

</details>

<a id="new-in-v12"></a>

## v12의 새로운 기능

- **AI 링크:** "Debug" 옆의 "AI"에 있습니다. "Let an AI use this phone"을 켜고 AI에게 링크를 주면, 여러분이 수락한 뒤부터 AI가 휴대폰을 조작합니다. "Stop"을 누르거나 직접 터치하면 즉시 휴대폰을 되찾습니다. AI가 연결되어 있는 동안 휴대폰의 인터넷은 AI의 컴퓨터를 거칩니다.
- **에이전트의 도구:** `wasmdroid-relay mcp`는 MCP 클라이언트에 21개의 도구를 제공합니다: 휴대폰에 연결하거나 새로 열기, 화면 보기(`screenshot`, `snapshot`), 조작(`tap`, `fill`, `type`, `press`, `swipe`, `scroll`, `wait_for`), 앱 관리(`install_app`, `launch_app`, `stop_app`, `list_apps`, `open_url`), `logs`와 `crashes` 읽기, 그리고 비밀번호, 인증 코드, 결제, 캡차, 확인이 필요할 때 사람에게 요청하는 `ask_person`.
- **AI가 직접 여는 휴대폰:** 릴레이를 `WASMDROID_AGENT=open`으로 시작하면, AI가 링크 없이도 기본 브라우저의 새 탭에서 휴대폰을 열 수 있습니다(다른 브라우저는 `WASMDROID_BROWSER`로 지정합니다). 기본값은 Android 17 Lite 휴대폰입니다. 이 휴대폰들은 저장되며, "Saved phones"(저장된 휴대폰)에 AI가 연 휴대폰으로 표시됩니다.
- **더 작은 휴대폰:** Android 15, 16, 17에서 720p와 480p를 지원합니다. 1080p보다 메모리를 각각 약 4 %, 7 % 덜 씁니다.
- **Android 17 Lite:** Android용 메모리 1.5 GB, 480p, CPU 4개. 내 앱과 microG, Aurora Store도 실행됩니다.
- **이전 릴리스**는 각자의 주소에 그대로 남아 있으며, "What's new"(새로운 기능)에 릴리스마다 카드가 하나씩 있습니다.

<a id="features"></a>

## 기능

| | | |
| --- | --- | --- |
| **앱**<br>`.apk`나 앱 번들을 설치하고, Google로 로그인하고(microG), Aurora Store를 사용합니다. | **디버그와 adb**<br>발생 즉시 보이는 크래시, 실시간 앱 로그, 그리고 내 릴레이를 통한 adb와 Android Studio. | **AI 에이전트**<br>AI가 여러분이 수락한 링크를 통해 MCP로 휴대폰을 사용하거나, 직접 휴대폰을 엽니다. |
| **기기 설정**<br>화면, 언어, 시간대, 위치, 네트워크 속도. | **저장·공유 휴대폰**<br>브라우저에 저장하거나, 파일로 다운로드하거나, 여러 대를 실행하거나, 통화 중에 휴대폰을 공유합니다. | **인터넷**<br>wasmdroid 릴레이, 또는 내 컴퓨터에서 속도 제한 없이 실행하는 개인 릴레이. |

<details>
<summary>전체 기능</summary>

<a id="start-a-phone"></a>

### 휴대폰 시작하기

- Android 15, 16, 17(LineageOS 22.2, 23.2, 24) 전체가 브라우저 탭 안에서 실행됩니다.
- Android 15, 16, 17 중 하나를 고른 뒤 탭에서 시작합니다. "Start"를 누르고 약 2.6초 뒤면 휴대폰을 터치할 수 있습니다.
- 버전마다 저장된 휴대폰과 데이터가 따로 있습니다. "Save and switch"(저장 후 전환)는 휴대폰을 저장한 다음 다른 버전을 열며, 저장하는 동안 그 버전의 파일을 받습니다. 공유받은 휴대폰이나 휴대폰 파일은 그 휴대폰이 속한 버전으로 열립니다.
- 휴대폰은 스테이지에 표시되고, 그 옆에 컨트롤이 있습니다. 설정은 두 그룹으로 나뉩니다. "Phone"(휴대폰) 그룹에는 "Full"(전체 버전) 또는 "Lite"(경량 버전), "CPUs"(CPU 수) 4 또는 8, "Screen"(화면) 480p~1440p, "Theme"(테마) "Auto"(자동)·"Dark"(어둡게)·"Light"(밝게)가 있고, "Internet"(인터넷) 그룹에는 "wasmdroid's relay"(wasmdroid 릴레이) 또는 "Private relay"(개인 릴레이)가 있습니다. Android 15와 16에는 1440p, 720p, 480p에 CPU 4개인 저장된 휴대폰이 있습니다. Android 17에는 1440p와 1080p(CPU 4개와 8개), 720p와 480p(CPU 4개), 그리고 Lite(Android 17 전용, 항상 480p에 CPU 4개)의 저장된 휴대폰이 있습니다.

<a id="apps-and-files"></a>

### 앱과 파일

- Google 계정으로 로그인하고(microG를 통한 Google Play 서비스), Aurora Store로 앱을 설치합니다.
- 내 앱 설치: `.apk`나 앱 번들(`.apks`, `.xapk`, `.apkm`)을 끌어다 놓거나 선택합니다. `.xapk` 파일로 된 게임은 게임 데이터도 함께 받습니다.
- 휴대폰 안팎으로 파일을 옮깁니다. "Add files"(파일 추가)는 컴퓨터의 파일을 휴대폰의 Download 폴더에 넣습니다. "Get files"(파일 가져오기)는 휴대폰의 파일을 컴퓨터에 저장합니다. 파일 하나를 그대로 저장하거나, 한 폴더의 파일들을 `.zip` 하나로 묶어 저장합니다. 넓은 창에서는 휴대폰 옆의 포털에 파일을 끌어다 놓을 수 있습니다.
- 휴대폰 옆의 "Terminal"(터미널)에서 휴대폰의 루트 터미널을 엽니다. 휴대폰이나 좁은 창에서는 줄 단위 콘솔로 표시됩니다.

<a id="internet"></a>

### 인터넷

- 휴대폰에서 인터넷을 탐색할 수 있습니다.
- 개인 릴레이를 실행하면 휴대폰의 인터넷이 속도 제한 없이 내 컴퓨터를 거쳐 나갑니다. 명령 하나로 작은 프로그램([relay/](relay/README.md))을 받아 SHA-256을 확인한 뒤 127.0.0.1에서 실행합니다. Python이나 그 밖의 프로그램을 따로 설치할 필요가 없습니다. 페이지의 릴레이 안내에 그 명령과 "Use my relay"(내 릴레이 사용) 버튼이 있으며, 이 버튼을 누르면 그 릴레이로 Android를 다시 시작합니다.

<a id="debug-and-adb"></a>

### 디버그와 adb

- 휴대폰 옆의 "Debug"에서는 앱의 크래시를 발생 즉시 확인하고, 앱 하나의 실시간 로그를 보며, 휴대폰의 화면, 언어, 시간대, 위치, 네트워크 속도(4G, 3G, 느림, 오프라인)를 설정합니다. 시간대 목록에는 모든 시간대가, 위치 목록에는 시간대마다 도시가 하나씩 있으며, 둘 다 검색 창이 있습니다. 위치는 좌표로 입력할 수도 있습니다.
- "Download status"(상태 다운로드)는 휴대폰의 구성, 앱의 크래시와 최근 로그를 텍스트 파일 하나로 저장합니다. 페이지는 이 파일에 ID, 키, 인터넷 주소를 넣지 않습니다.
- 내 릴레이를 통해 휴대폰에서 adb와 Android Studio를 사용합니다. "Debug"에서 "Allow adb"를 켜고 릴레이를 실행한 다음, 그 컴퓨터에서 `adb connect 127.0.0.1:15555`를 실행합니다(자세한 내용은 [relay/](relay/README.md)에 있습니다).

<a id="ai-agents"></a>

### AI 에이전트

- "Debug" 옆의 AI 패널에서 "Let an AI use this phone"을 켜면 링크가 생깁니다. 이 링크를 AI 에이전트에 붙여 넣거나, 자신의 AI로 이 휴대폰을 사용하게 할 사람에게 보냅니다. 링크는 비밀번호처럼 다뤄야 합니다. 링크를 가진 사람은 누구나 연결을 요청할 수 있으며, 각 AI는 여러분이 수락해야 합니다. 페이지에서 링크의 비밀 값은 가려져 있지만, "Copy"(복사)를 누르면 전체가 복사됩니다. 이 기능을 끄거나 탭을 닫으면 링크는 만료됩니다.
- 각 AI는 무엇이든 보기 전에 여러분의 수락을 받아야 합니다. 페이지에는 확인 단어 두 개와 AI가 스스로 밝힌 이름이 표시됩니다. AI 쪽에도 단어 두 개가 표시되며, 양쪽 단어가 같을 때만 수락합니다.
- AI가 보는 것은 이 휴대폰의 화면, 앱 속 텍스트, 내 앱의 로그와 크래시입니다. 여러분의 차례인 동안에는 휴대폰의 어떤 것도 보지 못합니다. 패널에는 AI가 수행하는 각 단계가 표시됩니다. "Stop"을 누르거나 직접 터치하면 휴대폰을 되찾습니다. AI가 연 휴대폰이라면 "Let the AI go on"(AI가 계속하게 하기)으로 다시 넘겨줍니다.
- 에이전트 설정 방법은 패널에 있습니다. macOS와 Linux에서는 `curl -fsSL https://wasmdroid.dev/agent.sh | sh`, Windows PowerShell에서는 `irm https://wasmdroid.dev/agent.ps1 | iex`입니다. Claude Code가 아닌 클라이언트에서는 `wasmdroid-relay mcp` 명령이 MCP 서버입니다(stdio).
- AI가 직접 휴대폰을 열게 하려면 릴레이를 `WASMDROID_AGENT=open`으로 시작합니다. macOS와 Linux에서는 `curl -fsSL https://wasmdroid.dev/relay.sh | WASMDROID_AGENT=open sh`, Windows PowerShell에서는 `$env:WASMDROID_AGENT = 'open'; irm https://wasmdroid.dev/relay.ps1 | iex`입니다. 이는 릴레이와 같은 컴퓨터에 있는 AI에만 해당하며, 휴대폰은 기본 브라우저(또는 `WASMDROID_BROWSER`로 지정한 브라우저)의 새 탭에서 열립니다.
- 릴레이 쪽의 자세한 내용은 [relay/README.md](relay/README.md#ai-agents)(영어)에 있습니다.

<a id="saved-several-and-shared-phones"></a>

### 휴대폰 저장, 여러 대 실행, 공유

- "Save my phone"(내 휴대폰 저장)으로 이 브라우저에 휴대폰을 저장해 두고 나중에 이어서 쓰거나, 휴대폰을 파일 하나로 다운로드해 다른 컴퓨터에서 불러옵니다.
- 여러 대의 휴대폰을 실행합니다. 탭마다 한 대씩이며, 같은 Android 버전을 여러 대 실행할 수도 있습니다. 각 휴대폰은 이름이 있고, 따로 저장되며, "Saved phones"에 표시됩니다. 거기서 열기, 이름 바꾸기, 다운로드, 삭제를 할 수 있습니다. 한 브라우저의 휴대폰들은 로컬 네트워크(10.0.2.15, 10.0.2.16, ...)를 공유하므로 LAN 게임이나 주변 기기 검색에 쓸 수 있습니다.
- 새 휴대폰은 모두 고유한 ID를 받습니다. Android ID와 앱이 만드는 ID는 방문자마다 다릅니다.
- 통화 중인 상대에게 휴대폰을 공유합니다(Beta). "Share"(공유)를 누르고 상대에게 링크를 보냅니다. 두 사람 모두 확인 단어 두 개를 보게 되며, 서로에게 읽어 준 다음 "Send"(보내기)를 누릅니다. 휴대폰은 내 브라우저에서 상대의 브라우저로 곧바로 전송되고, 상대는 로그인 상태를 포함한 자신만의 사본으로 이어서 사용합니다. 상대가 휴대폰을 미리 다운로드할 필요는 없습니다.

<a id="and"></a>

### 그 밖에

- 릴리스마다 카드로 정리된 "What's new"를 읽을 수 있고, "Report a problem"(문제 신고), "Delete download"(다운로드 삭제), "Restart Android"(Android 다시 시작)도 있습니다.
- 이전 릴리스는 각자의 주소에 그대로 남아 있습니다: https://wasmdroid.dev/v11/, /v10/, /v9/, /v7/.

</details>

<details>
<summary>스크린샷</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/page-dark.png">
    <img src="docs/screenshots/page-light.png" width="74%" alt="컴퓨터에서 본 wasmdroid.dev: 스테이지에 Android 홈 화면이 있고, 그 옆에 컨트롤과 설정이 있습니다">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/phone.png">
    <img src="docs/screenshots/phone-light.png" width="21%" alt="휴대폰 크기 창에서 본 페이지: 위에는 휴대폰이, 그 아래에는 컨트롤이 두 줄로 있습니다">
  </picture>
</p>
<p align="center"><sub>컴퓨터와 휴대폰 크기 창에서 본 모습. GitHub 테마에 따라 어둡게 또는 밝게 표시됩니다</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
    <img src="docs/screenshots/ai-panel-light.png" width="74%" alt="AI 에이전트가 휴대폰을 사용하는 모습: 스테이지에는 Android 설정이 열려 있고, 그 옆 AI 패널에는 “My agent” uses this phone 문구와 에이전트의 단계가 표시됩니다">
  </picture>
</p>
<p align="center"><sub>AI 에이전트가 휴대폰을 사용하는 모습: AI 패널에 에이전트의 이름, 각 단계, 휴대폰을 되찾는 방법이 표시됩니다</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
    <img src="docs/screenshots/apps-light.png" width="49%" alt="휴대폰 속 Android 앱 서랍: 기본으로 들어 있는 앱들">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/aurora.png">
    <img src="docs/screenshots/aurora-light.png" width="49%" alt="휴대폰 속 Aurora Store: 익명 로그인 후의 홈 화면">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/fennec.png">
    <img src="docs/screenshots/fennec-light.png" width="49%" alt="휴대폰 속 Fennec에서 Wikipedia의 Android 문서를 연 모습. “Internet”에서 “Private relay”가 선택되어 있습니다">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/files.png">
    <img src="docs/screenshots/files-light.png" width="49%" alt="“Add files”: 휴대폰 옆의 포털이 300 MB 파일을 휴대폰의 Download 폴더로 보내는 모습">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/terminal.png">
    <img src="docs/screenshots/terminal-light.png" width="49%" alt="휴대폰 옆의 루트 터미널: uname -a, Android 17, arm64-v8a, CPU 4개">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/relay-guide.png">
    <img src="docs/screenshots/relay-guide-light.png" width="49%" alt="개인 릴레이 안내: 터미널을 열고 명령 하나를 실행한 다음 “Use my relay”를 누릅니다">
  </picture>
</p>
<p align="center"><sub>앱 서랍 · Aurora Store · 개인 릴레이를 거쳐 Fennec에서 연 웹사이트 · "Add files" · 루트 터미널 · 개인 릴레이 안내</sub></p>

</details>

<a id="how-it-works"></a>

## 작동 방식

Pooya Parsa(@pi0)의 [unkernel](https://github.com/pithings/unkernel)을 기반으로 합니다. unkernel은 WebAssembly로 컴파일된 Linux 커널입니다. Android 포팅은 `./unkernel`에 있는 포크(브랜치 `wasmdroid/v12`)에 있습니다.

```mermaid
flowchart LR
  tab["브라우저 탭"] --> kernel["WebAssembly로 컴파일된 Linux 커널"]
  kernel --> emu["arm64 에뮬레이터와 그 JIT, CPU 4개 또는 8개"]
  emu --> android["Android"]
  android -- "OpenGL ES" --> virgl["WebAssembly로 컴파일된 virgl"] --> webgl["WebGL2"]
  android -- "휴대폰의 네트워크" --> wisp["Wisp"] --> relay["릴레이"]
```

unkernel은 실제 Linux 커널을 WebAssembly로 실행합니다. Android용으로는 binder, BPF, 터치스크린을 갖춘 커널 변형이 있습니다. LineageOS의 arm64 코드는 하나의 메모리를 공유하는 CPU 4개 또는 8개 위에서 unkernel의 arm64 에뮬레이터로 실행되며, 에뮬레이터의 JIT가 이 코드를 WebAssembly로 변환합니다.

Android는 Mesa의 virgl 드라이버를 거쳐 OpenGL ES로 화면을 그립니다. WebAssembly로 컴파일된 virglrenderer가 그 그리기 작업을 WebGL2에서 재현합니다.

페이지는 이미 부팅을 마친 휴대폰의 스냅샷을 복원합니다(콜드 부팅에는 약 1분이 걸립니다). "Start"를 누르기 전에 스냅샷과, 시스템 이미지(버전에 따라 약 750~850 MB) 중 복원된 휴대폰이 먼저 읽는 부분을 다운로드합니다(모두 합쳐 약 400 MB). 나머지는 "Start"를 누른 뒤 스트리밍됩니다. 더 작은 화면(720p와 480p)과 Lite는 메모리를 덜 쓰지만, 스냅샷의 다운로드 크기가 더 작지는 않아 각각 약 200 MB입니다. 모든 것이 브라우저(OPFS)에 보관되고 SHA-256으로 검증되므로, 다음 방문 때는 아무것도 다운로드하지 않습니다.

휴대폰은 인터넷을 쓸 수 있습니다. 휴대폰의 네트워크 카드는 설정의 "Internet"에서 고른 릴레이와 Wisp(WebSocket 하나로 TCP와 UDP를 전달)로 통신합니다. wasmdroid 릴레이는 핀란드에 있는 Wisp 서버입니다. 캡차를 통과한 방문자만 받아들이고, 웹 포트로 가는 TCP를 방문자당 최대 3 MB/s로 전달하며, 암호화된 연결을 그대로 넘겨줄 뿐 그 기록을 남기지 않습니다. 개인 릴레이는 방문자가 직접 운영하는 Wisp 서버로, 자신의 컴퓨터에서 실행하는 `relay/`(127.0.0.1, 포트 6001, wasmdroid 페이지 전용)이거나 HTTPS 뒤에 둔 자신의 서버입니다. 이 경우 휴대폰의 트래픽은 UDP를 포함해 그 연결을 통해 나갑니다.

"Add files", "Get files", 터미널은 게스트의 tty 서버를 거쳐 Android에 접근합니다. 파일은 앱이 다운로드할 때와 마찬가지로 Android 자체의 저장소 뷰를 통해 Android의 shell 사용자 권한으로 들어가며, Android의 미디어 색인에도 알려 주므로 Files 앱 목록에 나타납니다.

"Share"는 휴대폰을 저장한 다음, 암호화된 WebRTC 데이터 채널로 한 브라우저에서 다른 브라우저로 곧바로 보냅니다. Worker의 룸은 두 페이지의 연결 설정 메시지와 진행 메시지만 전달합니다. 링크의 비밀 값은 `#` 뒤에 있어 어떤 요청에도 실리지 않으며, 두 페이지는 이 값에서 룸과 확인 단어를 도출합니다.

AI 링크도 같은 방식으로 작동합니다. 페이지는 `https://wasmdroid.dev/ai#ai=...` 형태의 링크를 만들며, 비밀 값은 `#` 뒤에 있습니다. `/ai`는 이 링크가 무엇인지 설명하는 단순한 페이지입니다. 에이전트의 프로그램(`agent.sh`나 `agent.ps1`이 받아서 검증하는 `wasmdroid-relay mcp`)은 Worker에 있는 링크의 룸에 참여하며, 이 룸은 연결 설정 메시지만 전달합니다. 페이지와 프로그램은 비밀 값에서 룸과 확인 단어를 도출하고, 여러분이 "Accept"를 누른 뒤에는 암호화된 WebRTC 데이터 채널로 통신합니다. 채널 하나는 에이전트의 호출, 하나는 설치에 필요한 파일, 또 하나는 휴대폰의 인터넷용이며, 휴대폰의 인터넷은 이때 AI의 컴퓨터를 거쳐 나갑니다. 링크에는 릴레이 서버가 없습니다. "Share"와 마찬가지로 두 컴퓨터가 직접 연결되어야 합니다.

<a id="limits"></a>

## 제한 사항

| | |
| --- | --- |
| **브라우저** | 컴퓨터의 Chrome, Edge, Firefox, Opera 또는 Android 휴대폰의 Chrome. iPhone과 iPad는 아직 지원하지 않습니다. |
| **메모리** | Android에 2 GB가 할당됩니다(Lite: 1.5 GB). 브라우저 탭에는 대략 2.5 GB(Lite)~2.8 GB(1080p의 Full 휴대폰) 정도가 필요합니다. |
| **앱** | arm64 앱만 지원합니다. |
| **인터넷** | wasmdroid 릴레이를 거치면 웹 포트로 가는 TCP만, 방문자당 최대 3 MB/s. 개인 릴레이를 거치면 속도 제한이 없고 UDP도 지원합니다. |

<details>
<summary>전체 제한 사항</summary>

- 컴퓨터의 Chrome, Edge, Firefox, Opera 또는 Android 휴대폰의 Chrome. Brave는 이 사이트에 대해 Shields를 끄면 작동합니다(무엇을 바꿔야 하는지 페이지가 Brave 사용자에게 알려 줍니다). 페이지는 브라우저 이름이 아니라 필요한 기능(JSPI, WebGL2)이 있는지를 확인합니다.
- 휴대폰의 Android에는 메모리 2048 MB(Lite는 1536 MB)와 CPU 4개 또는 8개(Lite: 4개)가 할당됩니다. 브라우저 탭에는 대략 2.5 GB(Lite)~2.8 GB(1080p의 Full 휴대폰) 정도가 필요합니다. 720p와 480p는 1080p보다 메모리를 각각 약 4 %, 7 % 덜 쓰며, 저장된 휴대폰의 다운로드 크기가 더 작지는 않습니다.
- iPhone과 iPad는 아직 지원하지 않습니다.
- 그래픽: WebGL2가 필요합니다. Windows의 NVIDIA와 AMD, 휴대폰의 Mali에서 작동합니다.
- 휴대폰의 인터넷은 wasmdroid 릴레이를 거치면 웹 포트로 가는 TCP만(UDP 없음), 방문자당 최대 3 MB/s입니다. 개인 릴레이를 거치면 속도 제한이 없고 UDP도 지원합니다.
- 개인 릴레이 스크립트는 컴퓨터에서만 실행됩니다. 휴대폰에서는 HTTPS 뒤에 둔 내 Wisp 서버를 사용하면 됩니다.
- Windows용 개인 릴레이(`relay.ps1`과 Windows용 프로그램)는 빌드되어 있지만, 아직 Windows PC에서 시험해 보지 않았습니다.
- "Share"를 쓰려면 두 브라우저가 직접 연결되어야 합니다. 모바일 네트워크, 사무실, 호텔처럼 이를 막는 네트워크도 있습니다. 그럴 때는 사본을 다운로드해 그 파일을 보내면 됩니다.
- AI 링크를 쓰려면 AI의 컴퓨터와 내 브라우저가 직접 연결되어야 합니다(링크용 릴레이 서버는 없습니다). 모바일 네트워크, 사무실, 호텔처럼 이를 막는 네트워크도 있습니다. 링크는 켜진 상태로 유지되므로 AI가 다시 시도할 수 있고, 휴대폰이 실행 중인 컴퓨터에서 에이전트를 실행해도 됩니다.
- AI가 연결되어 있는 동안 휴대폰의 인터넷은 AI의 컴퓨터를 거칩니다. 앱의 보안 연결 내용은 비공개로 유지되지만, 그 컴퓨터는 휴대폰이 어떤 사이트에 연결하는지 볼 수 있고, 내 브라우저와 그 컴퓨터는 서로의 인터넷 주소를 보게 됩니다. AI가 연결될 때 한 번, 떠날 때 한 번, 열려 있던 연결이 끊어집니다.
- 직접 휴대폰을 여는 AI는 내 릴레이와 같은 컴퓨터에서 실행되어야 하며, 이 릴레이는 `WASMDROID_AGENT=open`으로 시작합니다. AI의 프로그램은 페이지보다 오래된 버전이면 안 됩니다. 오래된 경우에는 설정 명령을 다시 실행하라고 페이지가 안내합니다.
- Lite는 Android 17 전용이며 항상 480p에 CPU 4개입니다. 큰 앱은 백그라운드에서 더 빨리 종료됩니다.
- 파일: "Add files"는 폴더가 아닌 파일만 받습니다. "Get files"로 한 번에 저장할 수 있는 크기는 최대 1 GB입니다.
- arm64 앱만 지원합니다.
- 여러 대의 휴대폰: 한 브라우저에서 최대 8대. 휴대폰 사이의 로컬 네트워크는 그 브라우저 안에만 있습니다. 다른 브라우저나 컴퓨터에서는 접근할 수 없으며, IPv6도 없습니다.
- adb는 릴레이를 실행하는 컴퓨터에서만, 그리고 휴대폰의 탭이 열려 있을 때만 작동합니다.
- 이전 릴리스에서 저장한 휴대폰은 그 빌드가 새 페이지와 다르면 해당 릴리스의 주소에서 이어서 실행됩니다. 페이지가 이를 제안합니다.

</details>

<a id="run-it-locally"></a>

## 로컬에서 실행하기

wasmdroid는 GitHub 릴리스의 파일로 내 컴퓨터에서도 실행할 수 있습니다.

Node.js 22 이상, 약 1.4 GB의 여유 디스크 공간(모든 휴대폰을 받으면 2.2 GB), 그리고 Chrome, Edge, Firefox, Opera 중 하나가 필요합니다.

```
git clone https://github.com/Aditya1404Sal/wasmdroid
cd wasmdroid
node local/run.mjs
```

그런 다음 http://127.0.0.1:8497 주소를 엽니다. Ctrl+C로 중지합니다.

- 로컬 실행은 Android 17만 제공합니다.
- 로컬 실행은 이전 릴리스입니다. AI 링크, Lite, 720p와 480p 휴대폰이 없습니다.
- 첫 실행 때 페이지, Android 이미지, 1080·CPU 4개 휴대폰(약 1.3 GB)을 `local-data/`에 다운로드하고, 파일마다 SHA-256을 확인합니다. 이후 실행에서는 아무것도 다운로드하지 않습니다.
- 다른 휴대폰(1440, CPU 8개)은 페이지에서 선택할 때 다운로드됩니다. `node local/run.mjs --all`은 모두 한 번에 다운로드합니다.
- 페이지는 로컬 서버를 실행하는 컴퓨터에서만 열 수 있습니다. 페이지에는 보안 연결이 필요한데, HTTPS가 없으면 브라우저는 127.0.0.1에만 보안 연결을 인정하기 때문입니다. 휴대폰에서는 https://wasmdroid.dev 사이트를 이용하면 됩니다.
- 휴대폰의 인터넷은 속도 제한 없이 내 인터넷 연결을 거칩니다. 로컬 서버가 릴레이(`ws://127.0.0.1:8497/wisp/`) 역할을 하므로 따로 실행할 개인 릴레이가 없습니다. TCP(UDP 제외)를 공인 주소로만 전달하며, 내 로컬 네트워크로는 절대 보내지 않습니다.
- 페이지에는 사람 확인 절차와 "Share"가 없습니다.

페이지, 이미지, 휴대폰을 직접 빌드하려면 [빌드와 배포](CONTRIBUTING.md#build-and-deploy-outline)(영어)를 참고하십시오.

<a id="contributing"></a>

## 기여하기

[기여 가이드](CONTRIBUTING.md)(영어) · [버그 신고](https://github.com/Aditya1404Sal/wasmdroid/issues/new/choose) ·
[보안](SECURITY.md)(영어) · [빌드와 배포](CONTRIBUTING.md#build-and-deploy-outline)(영어) · [행동 강령](CODE_OF_CONDUCT.md)(영어)

<a id="legal-and-license"></a>

## 법적 고지와 라이선스

wasmdroid는 독립적인 오픈 소스 프로젝트입니다. Google LLC, LineageOS 프로젝트, microG와 제휴 관계가 없으며, 이들의 보증이나 후원을 받지 않습니다. Android와 Google Play는 Google LLC의 상표입니다. 자세한 내용은 [법적 고지](https://wasmdroid.dev/legal)를 참고하십시오.

wasmdroid 마스코트 중 Android 로봇을 본뜬 부분에 대하여: Android 로봇은 Google에서 제작하여 공유한 저작물을 복제하거나 수정한 것이며, [크리에이티브 커먼즈 저작자 표시 3.0 라이선스](https://creativecommons.org/licenses/by/3.0/)에 설명된 약관에 따라 사용됩니다.

이 저장소는 MIT 라이선스입니다(`LICENSE` 참고). 릴레이 프로그램에는 Go 표준 라이브러리(BSD-3-Clause), `relay/LICENSES.md`에 나열된 Go 모듈([github.com/coder/websocket](https://github.com/coder/websocket)(ISC), [github.com/pion/webrtc](https://github.com/pion/webrtc)와 그 모듈 대부분(MIT), 그리고 github.com/google/uuid, github.com/wlynxg/anet, golang.org/x/crypto, net, sys, time(BSD-3-Clause)), 그리고 마스코트도 함께 들어 있습니다. `unkernel` 서브모듈은 자체 라이선스를 따릅니다. 파일에 따로 명시되지 않은 한 GPL-2.0-or-later, Linux 커널 패치는 GPL-2.0-only, JavaScript SDK와 페이지(`js/`, `web/`)는 MIT입니다.
사이트가 제공하는 Android 이미지(Android 버전마다 하나)에는 LineageOS, F-Droid 앱 6개(Fossify의 Calculator, Notes, File Manager, 그리고 Etar, Fennec F-Droid, Aurora Store), microG가 들어 있으며, 각각 자체 라이선스를 따릅니다. 각 버전의 소스는 [법적 고지](https://wasmdroid.dev/legal)에 나와 있습니다.
