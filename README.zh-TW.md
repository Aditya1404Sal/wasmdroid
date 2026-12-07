# wasmdroid

本譯本依據 [英文版 README.md](README.md) 的 commit [`66ed93b`](https://github.com/Aditya1404Sal/wasmdroid/commit/66ed93bc0b2d341eb57ae063f7465ad0d0d9b475) 翻譯；請以英文版為準。

在瀏覽器分頁中完整執行 Android 17（LineageOS 24）：https://wasmdroid.dev

<p align="center">
  <img src="docs/screenshots/1-captcha.png" width="24%" alt="手機下載時顯示的驗證碼">
  <img src="docs/screenshots/2-start.png" width="24%" alt="下載完成後顯示的開始按鈕">
  <img src="docs/screenshots/3-home.png" width="24%" alt="分頁中的 Android 主畫面">
  <img src="docs/screenshots/4-apps.png" width="24%" alt="應用程式清單">
</p>
<p align="center"><sub>手機下載時的驗證碼 → 開始 → Android 主畫面 → 應用程式</sub></p>

本專案以 Pooya Parsa（@pi0）的 [unkernel](https://github.com/pithings/unkernel) 為基礎：將 Linux 核心編譯為 WebAssembly。Android 移植版位於 `./unkernel` fork（`wasmdroid/v3` 分支）。

## 運作方式

unkernel 會以 WebAssembly 執行真正的 Linux 核心。Android 使用的核心變體支援 binder、BPF 和觸控螢幕。LineageOS 24 的 arm64 程式碼會在 unkernel 的 arm64 模擬器上執行；模擬器的 JIT 會將其轉譯為 WebAssembly，並使用 4 或 8 顆共用同一份記憶體的 CPU。

Android 透過 Mesa 的 virgl 驅動程式使用 OpenGL ES 繪圖。編譯為 WebAssembly 的 virglrenderer 會在 WebGL2 上重播這些繪圖指令。

頁面會還原一份已完成開機的手機快照（冷開機約需一分鐘）。按下「開始」之前，頁面會下載快照，以及 900 MB 系統映像中還原後的手機會優先讀取的部分（合計約 620 MB）；按下「開始」後，其餘部分會以串流方式載入。所有資料都保存在瀏覽器（OPFS）中，並以 SHA-256 驗證，因此下次造訪時不必重新下載。

## 限制

- 電腦上的 Chrome 或 Edge，或 Android 手機上的 Chrome（需要 JSPI）。
- 使用 4 顆 CPU 時，分頁約需 3 GB 記憶體。
- 尚未支援 iPhone 或 iPad。
- 手機內無法連上網際網路。
- 僅支援 arm64 應用程式。

## 儲存庫結構

```
unkernel/   git 子模組：unkernel 的 Android 移植版（wasmdroid/v3 分支）
worker/     提供私有儲存桶服務的 Cloudflare Worker（worker.mjs、其測試、file-bucket.mjs、wrangler.jsonc）
site/       build-site.sh 會從 ./unkernel 建置頁面；assemble-site.mjs 會將檔案整理至 site/dist（由 git 忽略）
local/      local.sh 和 serve-local.mjs：Worker、儲存桶與 Turnstile 的本機替代實作
deploy/     r2-put.mjs（上傳至 R2）、wr.sh（附帶權杖執行 wrangler）、secrets.sh、upload.sh、smoke.sh
```

## 建置與部署（概要）

請使用 `git clone --recurse-submodules` 複製儲存庫。網站需要使用 fork 中 `guest/` 和 `kernel/` 的工具建置相關輸入檔（請參閱 `unkernel/guest/README.md` 的「The android image」）：Android 核心套件、映像檔目錄（`android.erofs` 和 `android.id`）、預設核心、發行版目錄，以及 GL 建置檔。腳本會透過環境變數讀取這些檔案：

| 變數 | 說明 | 預設值 |
| --- | --- | --- |
| `WASMDROID_ANDROID_KERNEL` | 已建置的 Android 核心套件（`android-wasmdroid.wasm`） | 必填 |
| `WASMDROID_ANDROID_KERNEL_SHA256` | 該套件必須符合的 SHA-256 | `site/android-kernel.sha256` 中的值 |
| `WASMDROID_IMAGE_DIR` | 存放 `android.erofs` 和 `android.id` 的目錄 | 必填（本機伺服器：`./image`） |
| `KW_KERNEL` | 預設核心套件（`default.wasm`） | 必填 |
| `KW_DISTROS` | 發行版目錄 | 必填 |
| `KW_GL` | GL 建置目錄 | 必填 |
| `WASMDROID_UNKERNEL` | unkernel 原始碼樹 | `./unkernel` |
| `TURNSTILE_KEY` | 部署建置使用的公開 Turnstile 網站金鑰 | Cloudflare 測試金鑰 |
| `DISTRO_URL` | 網站上映像檔的路徑（部署時會以映像檔 ID 命名） | `/files/distros/android.erofs` |
| `SITE_DIR` | 網站組裝輸出目錄 | `site/dist` |
| `BUILD_LOG` | 建置記錄檔 | `logs/build-site.log` |
| `SET_DIR` | 快照組（`<resolution>/<look>/home.kwsnap.gz` 和 `data.kwsparse.gz`） | `./set` |
| `IMAGE_FILE` | 本機伺服器使用的映像檔 | `$WASMDROID_IMAGE_DIR/android.erofs` |
| `PORT` | 本機伺服器連接埠 | `8497` |
| `STOP`、`DELAY_MS`、`COOKIE_MAX_AGE`、`READ_LOG` | 本機伺服器測試參數（模擬 Cloudflare 流量超限頁面、延遲時間、Cookie 有效期、讀取記錄檔路徑） | 關閉 |
| `WRANGLER_BIN` | wrangler 可執行檔 | PATH 上的 `wrangler` |

1. `site/build-site.sh` 會建置頁面並組裝 `site/dist`。
2. 設定 `SET_DIR` 和 `WASMDROID_IMAGE_DIR` 後，執行 `local/local.sh up`，在 `127.0.0.1` 啟動本機伺服器。
3. `deploy/upload.sh` 會將映像檔與快照組上傳至 R2。
4. `deploy/secrets.sh worker/wrangler.jsonc` 會設定 Worker 的機密資料，接著執行 `deploy/wr.sh deploy`。
5. `deploy/smoke.sh <base URL> <image path>` 會從外部檢查已部署的網站。

部署腳本會從 `~/.config/wasmdroid/cloudflare.env` 讀取 Cloudflare 權杖、帳戶 ID、R2 金鑰與 Turnstile 密鑰，且不會輸出這些機密資料。快照組是使用目前尚未納入此儲存庫的測試工具製作。

## 授權條款

本儲存庫採用 MIT 授權（請參閱 `LICENSE`）。`unkernel` 子模組沿用各自的授權條款：除非個別檔案另有說明，否則為 GPL-2.0-or-later；Linux 核心修補程式為 GPL-2.0-only；JavaScript SDK 與頁面（`js/`、`web/`）則為 MIT。網站提供的 Android 映像檔包含 LineageOS 與七個 F-Droid 應用程式，各自依其授權條款發布。
