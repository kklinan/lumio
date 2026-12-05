<div align="center">

<h1>
  <img src="../resources/icon.png" alt="Lumio" width="48" align="absmiddle" />
  &nbsp;Lumio
</h1>

<p>
  <a href="https://github.com/kklinan/lumio/stargazers">
    <img src="https://img.shields.io/github/stars/kklinan/lumio?style=flat&logo=github&label=%E2%98%85&color=2563eb" alt="GitHub Stars" />
  </a>
  <a href="https://github.com/kklinan/lumio/releases/latest">
    <img src="https://img.shields.io/github/v/release/kklinan/lumio?style=flat&color=22c55e" alt="Latest Release" />
  </a>
  <a href="https://github.com/kklinan/lumio/releases">
    <img src="https://img.shields.io/github/downloads/kklinan/lumio/total?style=flat&color=16a34a" alt="Downloads" />
  </a>
  <img src="https://img.shields.io/badge/Go-Pure%20Go%20Native%20UI-00ADD8?style=flat&logo=go&logoColor=white" alt="Pure Go Native UI" />
  <img src="https://img.shields.io/badge/macOS%20%7C%20Windows%20%7C%20Linux-3b82f6?style=flat" alt="macOS | Windows | Linux" />
</p>

<p>
  <a href="../README.md">English</a> &middot;
  <a href="README.zh-Hans.md">简体中文</a> &middot;
  <strong>繁體中文</strong> &middot;
  <a href="README.ja.md">日本語</a> &middot;
  <a href="README.ko.md">한국어</a> &middot;
  <a href="README.es.md">Español</a> &middot;
  <a href="README.fr.md">Français</a> &middot;
  <a href="README.de.md">Deutsch</a>
</p>

<h2>每一張照片與影片，依拍攝時間井然有序。</h2>

<p>
  以 <a href="https://github.com/egoist/mygo">MyGo</a> 打造的純 Go 原生 GPU 桌面相簿整理工具 —— 零 WebView，無雲端鎖定。<br />
  支援本機資料夾、USB 直連 iPhone/Android、區網掃碼快傳；智慧去重、格式轉換、直傳 NAS 與一鍵安全復原。
</p>

<h3>
  <a href="https://github.com/kklinan/lumio/releases/latest">下載 Lumio</a>
  &nbsp;&middot;&nbsp;
  <a href="#核心功能">探索功能 &rarr;</a>
</h3>

<br />

<img src="screenshots/lumio.png" alt="Lumio v2.0 應用程式截圖" width="100%" />

</div>

---

## 核心功能

1. **三種來源匯入與升級版區網掃碼快傳**
   - **本機資料夾與拖放**：支援選取資料夾、檔案或直接拖放匯入。
   - **USB 手機與記憶卡直連**：支援 Apple iPhone/iPad（嚴格唯讀，絕不刪除原圖）與 Android ADB / MTP / 記憶卡。
   - **區網掃碼無線快傳**：內建純 Go QR Code 與手機上傳網頁，支援 **傳前預檢去重（`/preflight`）**、**大影片 4 MB 分片續傳與重試（`/upload-chunk`）**、即時傳輸速率（MB/s）、待傳預覽佇列、網頁內切換語言與電腦端歸檔回執。

2. **精準拍攝時間、相機機型解析與批次時間校準**
   - 支援 JPEG EXIF（含 `Make`/`Model`）、iPhone `.HEIC/.HEIF/.AVIF`、PNG、WebP、RAW/TIFF/DNG 與 QuickTime/MP4 影片中繼資料解析。
   - **批次時間校準**：支援 `-12h ~ +12h` 時區偏移、自訂偏移或指定精準日期時間，提供一鍵還原原始時間與選用**無損寫回 JPEG EXIF `DateTimeOriginal`**。

3. **自訂範本、多設定預設、WebDAV / NAS 與 HEIC 轉 JPG**
   - **目錄與檔名範本**：內建預設格式與**自訂範本**（`{YYYY}` `{MM}` `{DD}` `{HH}` `{mm}` `{ss}` `{seq}` `{orig}` `{camera}` `{kind}`）及即時路徑預覽。
   - **多設定預設（Profiles）**：開箱內建 4 套預設（**預設**、**相容 JPG**、**依日與機型**、**家用 NAS**），可自由新增、切換與管理。
   - **增量指紋索引與 WebDAV / NAS 輸出**：本機維護 `.lumio-index.json` 加速增量比對；支援直連遠端 **WebDAV / NAS**（連線測試、`MKCOL`、`HEAD` 判重、`PUT` 串流上傳）。
   - **選用 HEIC → JPG 轉換**：歸檔時轉為通用 JPEG（品質 50–100）並保留 EXIF 拍攝時間。
   - **通用伴生檔配對與 Android 動態照片**：支援 **Live Photo（`HEIC+MOV+AAE`）** 與 **`RAW+JPG+XMP`** 同號歸檔，並支援 **Android Motion Photo** 一鍵擷取播放內嵌短片。

4. **一鍵安全復原、相似圖去重、智慧過濾與統計看板**
   - **歷史紀錄與一鍵復原**：原子記錄最近 50 批次並以 SHA-256 驗證安全還原複製/移動與清理空資料夾。
   - **相似圖智慧去重**：純 Go 64-bit `dHash` + BK-Tree 聚類演算法辨識連拍與壓縮副本，自動推薦保留高解析度 EXIF 原片。
   - **智慧掃描過濾**：預設跳過 macOS 套件目錄（`.app`/`.photoslibrary`），支援排除 TIFF/GIF、**跳過螢幕截圖**（識別系統屬性、EXIF/PNG 標記、截圖資料夾、iOS `IMG_*.PNG` 與常見截圖工具）、最小容量與嚴格校驗的日期範圍。
   - **相簿統計看板**：視覺化呈現媒體類型、熱門月份、相機機型分布與重複檔案可節省空間。

5. **內建媒體預覽、批次選片與 8 國語言**
   - 支援圖片/影片預覽、可拖曳垂直分隔條、小螢幕單一複用預覽彈窗、批次勾選與鍵盤快捷鍵（`↑`/`↓`、`Space`、`Delete`），完整支援 8 種語言。

## 開發與建置

```bash
go tool mygo i18n check && go tool mygo generate
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```
