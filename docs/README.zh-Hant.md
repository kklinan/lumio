[English](../README.md) | [简体中文](README.zh-Hans.md) | **繁體中文** | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md) | [Français](README.fr.md) | [Deutsch](README.de.md)

# Lumio — 蘋果與安卓手機相簿整理桌面工具

基於 [github.com/egoist/mygo](https://github.com/egoist/mygo) **純 Go 原生 GPU UI (`package ui`)** 開發的跨平台手機相簿（照片與影片）歸檔整理桌面應用程式，支援 **macOS**、**Windows** 與 **Linux**（`CGO_ENABLED=0`，零 WebView / 前端執行期依賴）。

![Lumio 相簿整理應用程式截圖](screenshots/lumio.png)

## 核心功能

1. **三種相簿匯入來源**
   - **本機資料夾 / 拖曳匯入**：支援選擇任意資料夾或多個媒體檔案，也可直接從 Finder / 檔案總管 / Linux 檔案管理員拖曳資料夾進入視窗。
   - **USB 手機傳輸線與記憶卡直連**：
     - **Apple iPhone / iPad**：支援純 Go `usbmuxd` 連線偵測、Windows 原生可攜式裝置 (WPD/MTP `DCIM`) 直讀、macOS/Linux `libimobiledevice` (`afcclient`) 原圖讀取，以及 Linux GVFS AFC 掛載磁碟區（iPhone 維持唯讀匯入，絕不誤刪裝置原圖）。
     - **Android 手機**：支援 Windows 原生可攜式裝置 (MTP) 直讀、全平台 `adb` (`DCIM` / `Pictures` / `Movies`) 高速掃描拉取、Linux GVFS MTP 掛載以及外接 SD 卡/行動儲存裝置。
   - **區域網路掃碼無線傳圖**：內建純 Go QR Code 產生器與多語言局域網 HTTP 上傳網頁，手機端支援上傳前縮圖佇列與單項移除、多語言切換，以及電腦端安全歸檔完成回執。

2. **精準拍攝日期擷取（純 Go 中繼資料解析）**
   - **照片**：解析 JPEG EXIF (`DateTimeOriginal` + `SubSecTimeOriginal` + `OffsetTimeOriginal`)、iPhone `.HEIC/.HEIF/.AVIF` ISOBMFF 內嵌 EXIF、PNG `eXIf`/`tIME`、WebP EXIF、RAW/TIFF/DNG EXIF。
   - **影片**：解析 QuickTime Metadata (`com.apple.quicktime.creationdate`，保留時區)、`udta`、MP4/MOV `mvhd` 建立時間。
   - **智慧回退**：無內嵌中繼資料時自動辨識常見手機/截圖檔名時間戳記，最終回退至系統檔案建立時間（macOS / Windows / Linux `statx` `BirthTime`）或修改時間。

3. **依年/月目錄歸檔、去重與安全刪除**
   - 自動在目標目錄下建立 **`<年>/<月>`** 二級目錄（如 `2026/01`、`2026/11`）。
   - 月份目錄內依拍攝/建立時間升序排列，支援兩種命名格式：
     - **年月日時分秒 + 序號**：如 `20261126094101001.jpg`（同秒內從 `001` 遞增）
     - **年月日 + 序號**：如 `20261126001.jpg`（同日內依時間從 `001` 遞增）
   - 支援 **複製（預設，保留原檔）** 與 **移動** 模式、**SHA-256 重複檔案自動略過**、**增量歸檔自動順延序號**、**Apple 原況照片 (`HEIC + MOV`) 同名配對**。
   - 可選擇開啟 **整理成功後刪除裝置原檔**（具危險操作二次確認；僅支援 Android ADB 與外接記憶卡，不支援刪除 iPhone 原圖）。

4. **桌面端媒體預覽與小螢幕自適應版面**
   - 內建照片（自動 EXIF 轉正、macOS `sips` / Linux `heif-convert` / ImageMagick 輔助）與硬體加速影片預覽，並支援上下拖曳分隔線調整媒體預覽區高度。
   - 左側設定區與主體區之間提供**滑鼠移過自動浮現的三角收合/展開手柄**；在 13 吋等小螢幕無法完整展開內嵌預覽區時，自動開啟**單一可重複使用的預覽彈窗**，切換新檔案原地更新同一視窗。

5. **國際化多語言支援（8 種語言）**
   - 內建 **简体中文 (`zh-Hans`)、繁體中文 (`zh-Hant`)、English (`en`)、日本語 (`ja`)、한국어 (`ko`)、Español (`es`)、Français (`fr`)、Deutsch (`de`)**。

## 開發與建置指令

```bash
# 開發模式（即時熱重載）
go tool mygo dev

# 驗證多語言目錄並重新產生型別安全的 locales 程式碼
go tool mygo i18n check && go tool mygo generate

# 靜態檢查
go tool mygo vet .

# 執行全部單元測試與無頭原生 UI 測試
CGO_ENABLED=0 go test ./...

# 交叉編譯打包 macOS (Universal)、Windows (x64) 與 Linux (amd64 / arm64)
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```

### Linux 執行說明
- 採用純 Go 原生 GPU UI（`linux.webview = false`），僅依賴基礎 GTK3，無需安裝 WebKitGTK。
- 建置產物包含 `.deb`、`.rpm`、`PKGBUILD`（Arch Linux）以及 `.tar.gz` + `install.sh`。
