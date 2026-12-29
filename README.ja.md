<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/wasmdroid-header-dark.svg">
    <img src="docs/wasmdroid-header-light.svg" width="549" alt="wasmdroid">
  </picture>
</h1>

<p align="center">ブラウザーのタブで動く本物の Android。あなたのアプリにも、AI エージェントにも。</p>

<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a> · <b>日本語</b> · <a href="README.ko.md">한국어</a></p>

<p align="center">この文書は<a href="README.md">英語版 README</a> の翻訳です。内容に相違がある場合は、英語版が優先されます。</p>

<p align="center">
  <a href="https://wasmdroid.dev"><img src="https://img.shields.io/badge/Try_it_live-wasmdroid.dev-3DDC84?style=for-the-badge&logo=android&logoColor=white" alt="今すぐ試す：wasmdroid.dev"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/Docs-how_it_works-1f2328?style=for-the-badge&logo=readthedocs&logoColor=white" alt="ドキュメント：仕組み"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/releases"><img src="https://img.shields.io/github/v/release/Aditya1404Sal/wasmdroid?filter=v*&sort=semver&label=Releases&style=for-the-badge&logo=github" alt="リリース"></a>
</p>

<p align="center">
  <a href="https://github.com/Aditya1404Sal/wasmdroid/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Aditya1404Sal/wasmdroid/ci.yml?branch=main&label=CI&style=flat-square" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Aditya1404Sal/wasmdroid?style=flat-square" alt="ライセンス"></a>
  <a href="https://github.com/Aditya1404Sal/wasmdroid/stargazers"><img src="https://img.shields.io/github/stars/Aditya1404Sal/wasmdroid?style=flat-square" alt="スター"></a>
  <a href="#features"><img src="https://img.shields.io/badge/Android-15_%7C_16_%7C_17-3DDC84?style=flat-square&logo=android&logoColor=white" alt="Android 15、16、17"></a>
  <a href="#how-it-works"><img src="https://img.shields.io/badge/runs_on-WebAssembly-654FF0?style=flat-square&logo=webassembly&logoColor=white" alt="WebAssembly で動作"></a>
  <a href="relay/README.md#ai-agents"><img src="https://img.shields.io/badge/agents-MCP-1f2328?style=flat-square" alt="MCP でつながるエージェント"></a>
</p>

<table>
  <tr>
    <td width="50%" valign="top">
      <b>アプリをテスト。</b>APK をドロップし、adb や Android Studio を使って、クラッシュをリアルタイムで確認できます。
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
          <img src="docs/screenshots/apps-light.png" alt="スマホの中の Android のアプリドロワー：最初から入っているアプリ">
        </picture>
      </p>
    </td>
    <td width="50%" valign="top">
      <b>AI エージェントにスマホを。</b>エージェントは MCP で接続してスマホを操作し、あなたはその様子を見守れます。
      <p align="center">
        <picture>
          <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
          <img src="docs/screenshots/ai-panel-light.png" alt="AI エージェントがスマホを使っているところ：ステージには Android の設定アプリ、その横の AI パネルには「“My agent” uses this phone」という表示とエージェントの操作が並んでいます">
        </picture>
      </p>
    </td>
  </tr>
</table>

<a id="quick-start"></a>
## クイックスタート

| アプリをテストする | AI エージェントをつなぐ |
| --- | --- |
| 1. [wasmdroid.dev](https://wasmdroid.dev) を開き、Android 15、16、17 のいずれかを選んで「Start」（開始）を押します。<br>2. `.apk` をスマホにドロップするか、ファイルを選ぶと、インストールされます。<br>3. adb を使うには、`curl -fsSL https://wasmdroid.dev/relay.sh \| sh` を実行し、「Debug」（デバッグ）で「Allow adb」（adb を許可）をオンにしてから、`adb connect 127.0.0.1:15555` を実行します。 | 1. エージェントを動かすコンピューターで `curl -fsSL https://wasmdroid.dev/agent.sh \| sh` を実行します。`claude` がインストールされていれば wasmdroid を Claude Code に追加し、ほかのクライアント向けにはそのためのコマンドを表示します。<br>2. スマホの操作ボタンで「AI」を開き、「Let an AI use this phone」（AI にこのスマホを使わせる）をオンにします。表示されたリンクをエージェントに渡します。<br>3. エージェントがそのリンクを使って `connect_phone` を呼び出します。ページに確認用の単語が 2 つ表示されるので、エージェント側の単語と同じであれば「Accept」（承認）を押します。操作は一つひとつ表示され、「Stop」（停止）を押すか、あなたがスマホに触れると、スマホはあなたの手に戻ります。 |

<details>
<summary>Windows</summary>

PowerShell では、次のコマンドでリレー（adb 用、または自分のインターネット回線を使うため）とエージェントのセットアップを行います：

```
irm https://wasmdroid.dev/relay.ps1 | iex
irm https://wasmdroid.dev/agent.ps1 | iex
```

</details>

<a id="new-in-v12"></a>
## v12 の新機能

- **AI リンク：** 「Debug」の隣にある「AI」から使います。「Let an AI use this phone」をオンにして AI にリンクを渡し、あなたが承認すると、AI がスマホを操作します。「Stop」を押すか、あなたがスマホに触れると、すぐにスマホがあなたの手に戻ります。AI の接続中、スマホのインターネット通信は AI のコンピューターを経由します。
- **エージェントのツール：** `wasmdroid-relay mcp` は MCP クライアントに 21 個のツールを提供します。スマホへの接続やスマホを開くこと、画面の確認（`screenshot`、`snapshot`）、操作（`tap`、`fill`、`type`、`press`、`swipe`、`scroll`、`wait_for`）、アプリの管理（`install_app`、`launch_app`、`stop_app`、`list_apps`、`open_url`）、`logs` と `crashes` の読み取り、そしてパスワード、コード、支払い、CAPTCHA、確認が必要なときに人に頼む `ask_person` です。
- **AI 自身のスマホ：** `WASMDROID_AGENT=open` を付けてリレーを起動すると、AI はリンクなしで、既定のブラウザーの新しいタブにスマホを開けます（別のブラウザーは `WASMDROID_BROWSER` で指定します）。既定では Lite 版の Android 17 スマホが開きます。これらのスマホは保存され、「Saved phones」（保存済みのスマホ）に AI が開いたものとして表示されます。
- **小さいスマホ：** Android 15、16、17 の 720p と 480p。メモリ使用量は 1080p よりそれぞれ約 4 % と 7 % 少なくなります。
- **Android 17 Lite：** Android に 1.5 GB、480p、4 CPU。あなたのアプリも、microG も Aurora Store も動きます。
- **過去のリリース**は、それぞれ専用のアドレスで引き続き使えます。「What's new」（新着情報）には、リリースごとのカードがあります。

<a id="features"></a>
## 機能

| | | |
| --- | --- | --- |
| **アプリ**<br>`.apk` やアプリバンドルのインストール、Google でのログイン（microG）、Aurora Store の利用。 | **デバッグと adb**<br>リアルタイムで確認できるクラッシュ、アプリのライブログ、そして自分のリレー経由の adb と Android Studio。 | **AI エージェント**<br>あなたが承認したリンクを通じて AI が MCP でスマホを使います。AI が自分でスマホを開くこともできます。 |
| **デバイス設定**<br>画面、言語、タイムゾーン、位置情報、ネットワーク速度。 | **スマホの保存と共有**<br>ブラウザーへの保存、ファイルとしてのダウンロード、複数台の実行、通話中の相手とのスマホの共有。 | **インターネット**<br>wasmdroid のリレー、または自分のコンピューターで動かす、速度制限のないプライベートリレー。 |

<details>
<summary>すべての機能</summary>

<a id="start-a-phone"></a>
### スマホを起動する

- Android 15、16、17（LineageOS 22.2、23.2、24）が、ブラウザーのタブの中だけで動きます。
- Android 15、16、17 のいずれかを選び、タブで起動します。「Start」を押してから約 2.6 秒で、スマホを操作できるようになります。
- バージョンごとに、保存済みのスマホとデータが別々に保たれます。「Save and switch」（保存して切り替え）は、スマホを保存してから別のバージョンを開きます。保存している間に、そのバージョンのファイルを取得します。共有されたスマホやスマホのファイルは、それぞれ元のバージョンで開きます。
- スマホはステージに表示され、その横に操作ボタンが並びます。設定は 2 つのグループに分かれています。「Phone」（スマホ）では「Full」（フル）または「Lite」（軽量版）、「CPUs」（CPU 数）の 4 または 8、「Screen」（画面）の 480p から 1440p、「Theme」（テーマ）の「Auto」（自動）、「Dark」（ダーク）、「Light」（ライト）を選べます。「Internet」（インターネット）では、wasmdroid のリレーかプライベートリレーを選べます。Android 15 と 16 には、1440p、720p、480p（いずれも 4 CPU）の保存済みのスマホがあります。Android 17 には、1440p と 1080p（4 CPU と 8 CPU）、720p と 480p（4 CPU）、そして Lite（Android 17 のみ、常に 480p・4 CPU）の保存済みのスマホがあります。

<a id="apps-and-files"></a>
### アプリとファイル

- Google アカウントでログインし（microG による Google Play services）、Aurora Store でアプリをインストールできます。
- 自分のアプリをインストールできます。`.apk` またはアプリバンドル（`.apks`、`.xapk`、`.apkm`）をドロップするか、ファイルを選びます。`.xapk` ファイルのゲームは、ゲームデータもインストールされます。
- スマホとの間でファイルをやり取りできます。「Add files」（ファイルを追加）は、コンピューターのファイルをスマホの Download フォルダーに入れます。「Get files」（ファイルを取得）は、スマホのファイルをコンピューターに保存します。保存できるのは 1 つのファイルか、フォルダー内のファイルをまとめた 1 つの `.zip` です。幅の広いウィンドウでは、スマホの横にあるポータルにファイルをドロップできます。
- スマホの root ターミナルを開けます。スマホの横にある「Terminal」（ターミナル）から使います。スマホや幅の狭いウィンドウでは、行単位のコンソールになります。

<a id="internet"></a>
### インターネット

- スマホの中でインターネットを閲覧できます。
- プライベートリレーを動かせます。すると、スマホのインターネット通信は自分のコンピューターを経由し、速度制限もありません。1 つのコマンドで小さなプログラム（[relay/](relay/README.md)）を取得し、SHA-256 を検証して 127.0.0.1 で実行します。Python も、ほかのインストールも不要です。ページのリレーガイドには、そのコマンドと「Use my relay」（自分のリレーを使う）ボタンがあり、このボタンを押すと Android がそのリレーを使って再起動します。

<a id="debug-and-adb"></a>
### デバッグと adb

- スマホの横にある「Debug」では、アプリのクラッシュを発生したその場で確認でき、1 つのアプリのログをリアルタイムで見られるほか、スマホの画面、言語、タイムゾーン、位置情報、ネットワーク速度（4G、3G、低速、オフライン）を設定できます。タイムゾーンの一覧にはすべてのタイムゾーンが、位置情報の一覧には各タイムゾーンの都市が 1 つずつあり、どちらにも検索欄があります。位置情報は座標で入力することもできます。
- 「Download status」（状態をダウンロード）は、スマホの構成、アプリのクラッシュ、最近のログを 1 つのテキストファイルに保存します。ページがこのファイルに ID、鍵、IP アドレスを加えることはありません。
- 自分のリレーを経由して、スマホで adb と Android Studio を使えます。「Debug」で「Allow adb」をオンにし、リレーを起動してから、そのコンピューターで `adb connect 127.0.0.1:15555` を実行します（詳しくは [relay/](relay/README.md) を参照）。

<a id="ai-agents"></a>
### AI エージェント

- 「Debug」の隣にある AI パネル：「Let an AI use this phone」をオンにすると、リンクが発行されます。それを AI エージェントに貼り付けるか、このスマホを使わせたい AI の持ち主に送ります。リンクはパスワードと同じように扱ってください。リンクを持つ人は誰でも接続を求めることができ、AI ごとにあなたが承認します。リンクの秘密の部分はページ上では隠されています（「Copy」（コピー）で全体をコピーできます）。リンクは、オフにするかタブを閉じると無効になります。
- どの AI も、何かを見る前にあなたの承認が必要です。ページには確認用の単語 2 つと、AI が名乗る名前が表示されます。AI 側にも単語が 2 つ表示されるので、同じ場合にだけ承認します。
- AI が見られるのは、このスマホの画面、アプリ内のテキスト、あなたのアプリのログとクラッシュです。あなたの番の間は、AI にはスマホの様子が何も見えません。パネルには、AI の操作が 1 つずつ表示されます。「Stop」を押すか、あなたがスマホに触れると、スマホはあなたの手に戻ります。AI が開いたスマホでは、「Let the AI go on」（AI に続けさせる）で AI に戻せます。
- エージェントのセットアップ方法はパネルにあります。macOS と Linux では `curl -fsSL https://wasmdroid.dev/agent.sh | sh`、Windows PowerShell では `irm https://wasmdroid.dev/agent.ps1 | iex` です。Claude Code 以外のクライアントでは、MCP サーバーはコマンド `wasmdroid-relay mcp`（stdio）です。
- AI が自分でスマホを開けるようにするには、`WASMDROID_AGENT=open` を付けてリレーを起動します。macOS と Linux では `curl -fsSL https://wasmdroid.dev/relay.sh | WASMDROID_AGENT=open sh`、Windows PowerShell では `$env:WASMDROID_AGENT = 'open'; irm https://wasmdroid.dev/relay.ps1 | iex` です。これはリレーと同じコンピューターで動く AI だけが対象で、スマホは既定のブラウザー（または `WASMDROID_BROWSER` で指定したブラウザー）の新しいタブで開きます。
- リレー側の詳細は [relay/README.md](relay/README.md#ai-agents)（英語）にあります。

<a id="saved-several-and-shared-phones"></a>
### スマホの保存・複数起動・共有

- 「Save my phone」（スマホを保存）でこのブラウザーに保存して後で続きから使うことも、スマホを 1 つのファイルとしてダウンロードして別のコンピューターで読み込むこともできます。
- 複数のスマホを動かせます。1 つのタブに 1 台で、同じ Android バージョンのスマホを複数動かすこともできます。それぞれに名前があり、個別に保存され、「Saved phones」に表示されます。そこからスマホを開いたり、名前を変更したり、ダウンロードしたり、削除したりできます。同じブラウザーのスマホどうしはローカルネットワーク（10.0.2.15、10.0.2.16、...）を共有するので、LAN を使うゲームや周辺デバイスの検索に使えます。
- 新しいスマホには、それぞれ固有の ID が割り当てられます。Android ID やアプリが生成する ID が、訪問者全員で同じになることはありません。
- 通話中の相手とスマホを共有できます。この機能は「Beta」（ベータ版）です。「Share」（共有）を押して、相手にリンクを送ります。2 人の画面に確認用の単語が 2 つずつ表示されるので、互いに読み上げてから「Send」（送信）を押します。スマホはあなたのブラウザーから相手のブラウザーへ直接送られ、相手はログイン状態も含めた自分のコピーで続きを使えます。相手が事前にスマホをダウンロードする必要はありません。

<a id="and"></a>
### その他

- 「What's new」でリリースごとのカードを読めるほか、「Report a problem」（問題を報告）、「Delete download」（ダウンロードを削除）、「Restart Android」（Android を再起動）があります。
- 過去のリリースは、それぞれ専用のアドレスで引き続き使えます。アドレスは <https://wasmdroid.dev/v11/>、/v10/、/v9/、/v7/ です。

</details>

<details>
<summary>スクリーンショット</summary>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/page-dark.png">
    <img src="docs/screenshots/page-light.png" width="74%" alt="パソコンで開いた wasmdroid.dev：ステージに Android のホーム画面があり、その横に操作ボタンと設定が並んでいます">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/phone.png">
    <img src="docs/screenshots/phone-light.png" width="21%" alt="スマホサイズのウィンドウで開いたページ：上にスマホ、その下に操作ボタンが 2 段に並んでいます">
  </picture>
</p>
<p align="center"><sub>パソコンとスマホサイズのウィンドウでの表示。GitHub のテーマに合わせてダークまたはライトで表示されます</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/ai-panel.png">
    <img src="docs/screenshots/ai-panel-light.png" width="74%" alt="AI エージェントがスマホを使っているところ：ステージには Android の設定アプリ、その横の AI パネルには「“My agent” uses this phone」という表示とエージェントの操作が並んでいます">
  </picture>
</p>
<p align="center"><sub>AI エージェントがスマホを使っているところ：AI パネルには、エージェントの名前、一つひとつの操作、スマホを取り戻す方法が表示されます</sub></p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/apps.png">
    <img src="docs/screenshots/apps-light.png" width="49%" alt="スマホの中の Android のアプリドロワー：最初から入っているアプリ">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/aurora.png">
    <img src="docs/screenshots/aurora-light.png" width="49%" alt="スマホの中の Aurora Store：匿名ログイン後のホーム画面">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/fennec.png">
    <img src="docs/screenshots/fennec-light.png" width="49%" alt="スマホの中の Fennec で Wikipedia の Android の記事を表示しているところ。「Internet」では「Private relay」（プライベートリレー）を選んでいます">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/files.png">
    <img src="docs/screenshots/files-light.png" width="49%" alt="「Add files」：スマホの横のポータルから、300 MB のファイルをスマホの Download フォルダーへ送っているところ">
  </picture>
</p>
<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/terminal.png">
    <img src="docs/screenshots/terminal-light.png" width="49%" alt="スマホの横の root ターミナル：uname -a、Android 17、arm64-v8a、4 CPU">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/relay-guide.png">
    <img src="docs/screenshots/relay-guide-light.png" width="49%" alt="プライベートリレーのガイド：ターミナルを開き、コマンドを 1 つ実行して、最後に「Use my relay」">
  </picture>
</p>
<p align="center"><sub>アプリドロワー · Aurora Store · プライベートリレー経由で Fennec に表示したウェブサイト · 「Add files」 · root ターミナル · プライベートリレーのガイド</sub></p>

</details>

<a id="how-it-works"></a>
## 仕組み

Pooya Parsa（@pi0）による [unkernel](https://github.com/pithings/unkernel) をベースにしています。unkernel は、WebAssembly にコンパイルされた Linux カーネルです。Android への移植は、`./unkernel` にあるフォーク（ブランチ `wasmdroid/v12`）にあります。

```mermaid
flowchart LR
  tab["ブラウザーのタブ"] --> kernel["WebAssembly にコンパイルされた Linux カーネル"]
  kernel --> emu["arm64 エミュレーターとその JIT、4 または 8 CPU"]
  emu --> android["Android"]
  android -- "OpenGL ES" --> virgl["WebAssembly 上の virgl"] --> webgl["WebGL2"]
  android -- "スマホのネットワーク" --> wisp["Wisp"] --> relay["リレー"]
```

unkernel は、本物の Linux カーネルを WebAssembly として動かします。Android 向けには、binder、BPF、タッチスクリーンに対応したカーネルのバリアントがあります。LineageOS の arm64 コードは unkernel の arm64 エミュレーター上で動き、その JIT がコードを WebAssembly に変換します。CPU は 4 個または 8 個で、1 つのメモリを共有します。

Android は Mesa の virgl ドライバーを通して OpenGL ES で描画します。WebAssembly にコンパイルされた virglrenderer が、その描画を WebGL2 上で再現します。

ページは、すでに起動済みのスマホのスナップショットを復元します（コールドブートには約 1 分かかります）。「Start」を押す前に、スナップショットと、システムイメージ（バージョンにより約 750〜850 MB）のうち復元したスマホが最初に読み込む部分をダウンロードします（合計で約 400 MB）。残りは「Start」の後にストリーミングで読み込まれます。小さい画面（720p と 480p）と Lite はメモリ使用量が少なくなりますが、スナップショットのダウンロードサイズは小さくなりません。どれも約 200 MB です。すべてブラウザー内（OPFS）に保存され、SHA-256 で検証されるので、次回の訪問では何もダウンロードしません。

スマホはインターネットに接続できます。スマホのネットワークカードは、Wisp（1 本の WebSocket 上の TCP と UDP）でリレーと通信します。使うリレーは、設定の「Internet」で選んだものです。wasmdroid のリレーは、フィンランドにある Wisp サーバーです。CAPTCHA を通過した訪問者だけを受け入れ、Web ポートへの TCP を訪問者ごとに最大 3 MB/s で中継し、暗号化された接続はそのまま転送して、その記録を残しません。プライベートリレーは訪問者自身の Wisp サーバーで、訪問者のコンピューターで動かす `relay/`（127.0.0.1、ポート 6001、wasmdroid のページ専用）か、自分のサーバー上で HTTPS の背後に置いたものです。この場合、スマホの通信はその接続を通って外に出て、UDP も使えます。

「Add files」、「Get files」、ターミナルは、ゲストの tty サーバーを通じて Android にアクセスします。ファイルは、アプリのダウンロードと同じように、Android の shell ユーザーとして Android 自身のストレージビューを通して書き込まれます。Android のメディアインデックスにも通知されるので、Files アプリに表示されます。

「Share」は、スマホを保存してから、WebRTC データチャネルで暗号化して、一方のブラウザーからもう一方へ直接送ります。Worker 上のルームが運ぶのは、2 つのページのセットアップと進行状況のメッセージだけです。リンクの秘密は `#` の後ろにあり、この部分はどのリクエストにも含まれません。両方のページは、この秘密からルームと確認用の単語を導き出します。

AI リンクも同じ仕組みです。ページは `https://wasmdroid.dev/ai#ai=...` という形式のリンクを作り、その秘密は `#` の後ろにあります。`/ai` は、そのリンクが何かを説明するだけのシンプルなページです。エージェントのプログラム（`agent.sh` または `agent.ps1` が取得して検証する `wasmdroid-relay mcp`）は、Worker 上のリンクのルームに参加します。このルームが運ぶのはセットアップのメッセージだけです。ページとプログラムは秘密からルームと確認用の単語を導き出し、あなたが「Accept」を押すと、暗号化された WebRTC データチャネルで通信します。チャネルは、エージェントの呼び出し用、インストールに必要なファイル用、そしてスマホのインターネット通信用に分かれており、インターネット通信はそこから AI のコンピューターを通って外に出ます。リンク用のリレーサーバーはありません。「Share」と同じく、2 台のコンピューターが直接接続できる必要があります。

<a id="limits"></a>
## 制限事項

| | |
| --- | --- |
| **ブラウザー** | パソコンの Chrome、Edge、Firefox、Opera、または Android スマホの Chrome。iPhone と iPad にはまだ対応していません。 |
| **メモリ** | Android には 2 GB（Lite は 1.5 GB）が割り当てられます。ブラウザーのタブには、おおよそ 2.5 GB（Lite）から 2.8 GB（1080p のフル版スマホ）が必要です。 |
| **アプリ** | arm64 アプリのみ。 |
| **インターネット** | wasmdroid のリレー経由：Web ポートへの TCP のみ、訪問者ごとに最大 3 MB/s。プライベートリレー経由：速度制限なし、UDP も使用可。 |

<details>
<summary>すべての制限事項</summary>

- パソコンの Chrome、Edge、Firefox、Opera、または Android スマホの Chrome で動作します。Brave は、このサイトで Shields をオフにすれば動作します（何を変更すればよいかは、ページが Brave のユーザーに案内します）。ページが確認するのは必要な機能（JSPI、WebGL2）であり、ブラウザー名ではありません。
- スマホの Android には 2048 MB（Lite では 1536 MB）のメモリと、4 個または 8 個の CPU（Lite は 4 個）が割り当てられます。ブラウザーのタブには、おおよそ 2.5 GB（Lite）から 2.8 GB（1080p のフル版スマホ）が必要です。720p と 480p のメモリ使用量は 1080p よりそれぞれ約 4 % と 7 % 少なくなりますが、保存済みのスマホのダウンロードサイズは小さくなりません。
- iPhone と iPad にはまだ対応していません。
- グラフィックス：WebGL2 が必要です。Windows の NVIDIA と AMD、スマホの Mali で動作します。
- スマホのインターネット接続は、wasmdroid のリレー経由では Web ポートへの TCP のみ（UDP なし）で、訪問者ごとに最大 3 MB/s です。プライベートリレー経由では速度制限がなく、UDP も使えます。
- プライベートリレーのスクリプトは、パソコンでのみ動作します。スマホでは、HTTPS の背後に置いた自分の Wisp サーバーを使ってください。
- Windows 版のプライベートリレー（`relay.ps1` と Windows 用のプログラム）はビルド済みですが、まだ Windows PC で試していません。
- 「Share」には、2 つのブラウザーが直接接続できる必要があります。モバイル回線、オフィス、ホテルなど、一部のネットワークではこれがブロックされます。その場合は、コピーをダウンロードしてファイルを送ってください。
- AI リンクには、AI のコンピューターとあなたのブラウザーが直接接続できる必要があります（リンク用のリレーサーバーはありません）。モバイル回線、オフィス、ホテルなど、一部のネットワークではこれがブロックされます。リンクは有効なままなので、AI は再試行できます。または、スマホを開いているコンピューターでエージェントを動かしてください。
- AI の接続中、スマホのインターネット通信は AI のコンピューターを経由します。アプリのセキュアな接続の中身は守られますが、そのコンピューターからはスマホがどのサイトに接続しているかが見え、あなたのブラウザーとそのコンピューターには互いの IP アドレスが見えます。開いている接続は、AI が接続したときと離れたときに 1 回ずつ切断されます。
- 自分でスマホを開く AI は、`WASMDROID_AGENT=open` を付けて起動したリレーと同じコンピューターで動かす必要があります。AI のプログラムはページより古くてはいけません。古い場合は、セットアップのコマンドをもう一度実行するよう、ページが求めます。
- Lite は Android 17 のみで、常に 480p・4 CPU です。大きなアプリは、バックグラウンドで早めに終了されます。
- ファイル：「Add files」で送れるのはファイルだけで、フォルダーは送れません。「Get files」で 1 回に保存できるのは最大 1 GB です。
- arm64 アプリのみ対応しています。
- 複数のスマホ：1 つのブラウザーで最大 8 台です。スマホ間のローカルネットワークはそのブラウザーの中だけにあり、ほかのブラウザーやコンピューターからはアクセスできず、IPv6 にも対応していません。
- adb は、リレーを動かしているコンピューターからのみ、スマホのタブを開いている間だけ使えます。
- 古いリリースで保存したスマホは、そのビルドが新しいページのものと異なる場合、そのリリース専用のアドレスで続きから使えます。ページがそれを案内します。

</details>

<a id="run-it-locally"></a>
## ローカルで動かす

wasmdroid は、GitHub リリースのファイルを使って、自分のコンピューターでも動かせます。

必要なもの：Node.js 22 以降、約 1.4 GB の空きディスク容量（すべてのスマホを含めると 2.2 GB）、そして Chrome、Edge、Firefox、Opera のいずれか。

```
git clone https://github.com/Aditya1404Sal/wasmdroid
cd wasmdroid
node local/run.mjs
```

そのあと http://127.0.0.1:8497 を開きます。Ctrl+C で停止します。

- ローカル実行で提供されるのは Android 17 だけです。
- ローカル実行は以前のリリースです。AI リンク、Lite、720p と 480p のスマホはありません。
- 初回の実行では、ページ、Android イメージ、1080・4 CPU のスマホ（約 1.3 GB）を `local-data/` にダウンロードし、各ファイルの SHA-256 を検証します。2 回目以降は何もダウンロードしません。
- ほかのスマホ（1440、8 CPU）は、ページで選んだときにダウンロードされます。`node local/run.mjs --all` を使うと、すべてを一度にダウンロードします。
- ページを開けるのは、それを動かしているコンピューターだけです。ページにはセキュアな接続が必要で、HTTPS がない場合、ブラウザーがそれを認めるのは 127.0.0.1 だけだからです。スマホでは https://wasmdroid.dev を使ってください。
- スマホのインターネット通信は、速度制限なしで自分の回線を通ります。ローカルサーバーがリレー（`ws://127.0.0.1:8497/wisp/`）を兼ねるので、プライベートリレーを動かす必要はありません。中継するのはパブリックなアドレスへの TCP（UDP なし）だけで、自分のネットワークには決して接続しません。
- このページには、人間かどうかの確認も「Share」もありません。

ページ、イメージ、スマホを自分でビルドするには、[ビルドとデプロイ](CONTRIBUTING.md#build-and-deploy-outline)（英語）を参照してください。

<a id="contributing"></a>
## コントリビューション

[コントリビューションガイド](CONTRIBUTING.md) · [バグを報告](https://github.com/Aditya1404Sal/wasmdroid/issues/new/choose) ·
[セキュリティ](SECURITY.md) · [ビルドとデプロイ](CONTRIBUTING.md#build-and-deploy-outline) · [行動規範](CODE_OF_CONDUCT.md)（リンク先はいずれも英語）

<a id="legal-and-license"></a>
## 法的事項とライセンス

wasmdroid は独立したオープンソースプロジェクトです。Google LLC、LineageOS プロジェクト、microG とは提携関係になく、これらによる承認や後援を受けたものでもありません。Android および Google Play は Google LLC の商標です。詳しくは [法的情報](https://wasmdroid.dev/legal)（英語）を参照してください。

wasmdroid のマスコットのうち、Android ロボットをモデルにしている部分について：Android ロボットは、Google が作成および提供している作品から複製または変更したものであり、[クリエイティブ・コモンズ 表示 3.0 ライセンス](https://creativecommons.org/licenses/by/3.0/)に記載された条件に従って使用しています。

このリポジトリは MIT ライセンスです（`LICENSE` を参照）。リレーのプログラムには、Go の標準ライブラリ（BSD-3-Clause）、`relay/LICENSES.md` に記載の Go モジュール（[github.com/coder/websocket](https://github.com/coder/websocket)（ISC）、[github.com/pion/webrtc](https://github.com/pion/webrtc) とその大半のモジュール（MIT）、および github.com/google/uuid、github.com/wlynxg/anet、golang.org/x/crypto、net、sys、time（BSD-3-Clause））、そしてマスコットも含まれています。`unkernel` サブモジュールは独自のライセンスを保持しています。ファイルに別途記載がない限り GPL-2.0-or-later、Linux カーネルのパッチは GPL-2.0-only、JavaScript SDK とページ（`js/`、`web/`）は MIT です。サイトが配信する Android イメージ（Android のバージョンごとに 1 つ）には、LineageOS、6 つの F-Droid アプリ（Fossify の Calculator、Notes、File Manager と、Etar、Fennec F-Droid、Aurora Store）、microG が含まれ、それぞれ独自のライセンスに従います。各バージョンのソースは [法的情報](https://wasmdroid.dev/legal)（英語）に掲載されています。
