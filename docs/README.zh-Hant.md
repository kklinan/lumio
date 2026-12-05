[English](../README.md) | [简体中文](README.zh-Hans.md) | **繁體中文** | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md) | [Français](README.fr.md) | [Deutsch](README.de.md)

# Lumio — 跨平台 Apple / Android 相簿整理工具（v2.0）

以 [github.com/egoist/mygo](https://github.com/egoist/mygo) **純 Go 原生 GPU 介面（`package ui`）** 打造的輕量高效桌面照片與影片整理工具，支援 **macOS / Windows / Linux**（`CGO_ENABLED=0`，零 WebView 與 JS 執行期依賴）。

![Lumio v2.0 應用程式截圖](screenshots/lumio.png)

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
