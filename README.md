<div align="center">

<h1>
  <img src="resources/icon.png" alt="Lumio" width="48" align="absmiddle" />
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
  <strong>English</strong> &middot;
  <a href="docs/README.zh-Hans.md">简体中文</a> &middot;
  <a href="docs/README.zh-Hant.md">繁體中文</a> &middot;
  <a href="docs/README.ja.md">日本語</a> &middot;
  <a href="docs/README.ko.md">한국어</a> &middot;
  <a href="docs/README.es.md">Español</a> &middot;
  <a href="docs/README.fr.md">Français</a> &middot;
  <a href="docs/README.de.md">Deutsch</a>
</p>

<h2>Every photo &amp; video, cleanly organized by capture date.</h2>

<p>
  Pure Go native GPU desktop app built with <a href="https://github.com/egoist/mygo">MyGo</a> — zero WebView, zero cloud lock-in.<br />
  Import from local folders, USB iPhone &amp; Android, or LAN QR transfer. Dedup, convert, sync to NAS, and undo with one click.
</p>

<h3>
  <a href="https://github.com/kklinan/lumio/releases/latest">Download Lumio</a>
  &nbsp;&middot;&nbsp;
  <a href="#key-features">Explore features &rarr;</a>
</h3>

<br />

<img src="docs/screenshots/lumio.png" alt="Lumio v2.0 Photo Organizer Screenshot" width="100%" />

</div>

---

## Key Features

1. **Three Import Sources & Upgraded LAN QR Transfer**
   - **Local Folders & Drag-and-Drop**: Pick folders or individual files, or drag directories straight from Finder, Windows Explorer, or Linux file managers.
   - **USB Phone & Removable Storage Direct Read**:
     - **Apple iPhone / iPad**: Pure-Go `usbmuxd` detection, Windows Portable Devices (WPD/MTP `DCIM`), macOS/Linux `libimobiledevice` (`afcclient`), and Linux GVFS AFC mounts (iPhone originals are strictly read-only and never deleted).
     - **Android Phones**: Windows MTP/WPD, cross-platform `adb` (`DCIM` / `Pictures` / `Movies`), Linux GVFS MTP mounts, and mounted SD cards / OTG drives.
   - **LAN QR Wireless Transfer**: Built-in pure-Go QR code generator and local mobile web upload page featuring:
     - **Pre-Upload Dedup Preflight (`/preflight`)**: Fast browser-side SHA-256 fingerprinting skips already-archived files before uploading (works over plain HTTP LAN).
     - **Resumable Chunked Uploads (`/upload-chunk`)**: Large 4K videos (> 20 MB) auto-split into 4 MB chunks with 3× per-chunk retry, live transfer speed (`MB/s`), and a **Retry Failed** button.
     - **Pre-Upload Queue, In-Page Language Switcher, & Desktop Archival Receipt**.

2. **Accurate Capture Date, Camera Model & Batch Time Calibration**
   - **Photos & Videos**: Parses JPEG EXIF (`DateTimeOriginal`, `SubSecTimeOriginal`, `OffsetTimeOriginal`, camera `Make`/`Model`), iPhone `.HEIC/.HEIF/.AVIF` ISOBMFF EXIF, PNG `eXIf`/`tIME`, WebP EXIF, RAW/TIFF/DNG EXIF, and QuickTime / MP4 metadata, with smart filename & OS `BirthTime` fallbacks.
   - **Batch Capture Time Calibration**: Fix timezone offsets (`-12h` to `+12h`), custom hour/minute shifts, or exact dates for selected files, with live before/after preview, **Restore Original**, and optional **lossless JPEG EXIF `DateTimeOriginal` write-back** (no pixel re-encoding).

3. **Custom Templates, Multi-Profile Presets, WebDAV / NAS & HEIC → JPG**
   - **Naming & Directory Rules**: One-click presets (`YYYYMMDDHHmmss + Seq`, `YYYYMMDD + Seq`) plus **Custom Templates** (`{YYYY}`, `{MM}`, `{DD}`, `{HH}`, `{mm}`, `{ss}`, `{seq}`, `{orig}`, `{camera}`, `{kind}`) with clickable variable chips and live path preview.
   - **Multi-Profile Presets**: Ships with 4 built-in presets (**Default**, **Shareable JPG**, **Camera & Day**, **Home NAS**) and lets you create, switch, and manage custom presets freely.
   - **Local Incremental Index & WebDAV / NAS Output**: Maintains `.lumio-index.json` for instant incremental deduplication on large local libraries, or archives directly to remote **WebDAV / NAS** servers (with Test Connection, `MKCOL`, `HEAD` dedup, and streaming `PUT`).
   - **Optional HEIC → JPG Conversion**: Transcode Apple HEIC/HEIF photos to compatible JPEG (quality 50–100) while preserving EXIF capture dates.
   - **Universal Companion Pairing & Android Motion Photos**: Keeps **Apple Live Photos (`HEIC+MOV+AAE`)** and **Camera `RAW+JPG+XMP`** groups synchronized under matching prefixes, and detects **Android Motion Photos** with one-click embedded MP4 extraction/playback.

4. **One-Click Safe Undo, Similar Photo Dedup, Smart Filters & Statistics**
   - **Transaction History & Safe Undo**: Logs up to 50 recent batches with SHA-256 integrity checks; safely reverts Copy or Move runs and prunes empty folders while protecting externally modified files and temporary/deleted-device originals.
   - **Similar Photo Deduplication**: Pure-Go 64-bit `dHash` + BK-Tree clustering finds burst shots and compressed copies (e.g., messaging forwards), automatically recommending the highest-resolution EXIF original to keep.
   - **Smart Scan Filters**: Automatically skips macOS package bundles (`.app`, `.photoslibrary`, `.bundle`, etc.), plus live filters for Exclude TIFF/GIF, **Skip Screenshots** (detecting OS attributes, EXIF/PNG markers, `Screenshots/` folders, iOS `IMG_*.PNG`, and common capture tools), minimum size (KB), and strictly validated date ranges.
   - **Album Statistics Dashboard**: Visual bar charts showing breakdown by media type (Photos / RAW / Videos / Sidecars), top months, camera models, and reclaimable duplicate space.

5. **Built-in Preview, Multi-Select Culling & 8 Built-in Languages**
   - In-app photo & video preview with a draggable vertical splitter, adaptive single reusable popup window on smaller screens, and hover-triggered sidebar collapse seam handle.
   - Multi-select checkboxes, batch Remove / Trash Local Originals (iPhone originals strictly protected), and keyboard shortcuts (`↑`/`↓` navigate, `Space` toggle preview, `Delete`/`Backspace` remove).
   - **8 Built-in Languages**: **English (`en`), Simplified Chinese (`zh-Hans`), Traditional Chinese (`zh-Hant`), Japanese (`ja`), Korean (`ko`), Spanish (`es`), French (`fr`), and German (`de`)**.

## Development & Build Commands

```bash
# Development mode with hot reload
go tool mygo dev

# Check translation catalogs and regenerate typed locales package
go tool mygo i18n check && go tool mygo generate

# Static analysis (including MyGo UI lifecycle & goroutine checks)
go tool mygo vet .

# Run all unit tests and headless native UI tests
CGO_ENABLED=0 go test ./...

# Build for the current OS
go tool mygo build

# Cross-compile for macOS (Universal), Windows (x64), and Linux (amd64 / arm64: .deb / .rpm / PKGBUILD / .tar.gz)
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```

### Linux Notes
- Uses pure-Go native GPU UI (`linux.webview = false`), requiring only GTK3 — no WebKitGTK needed.
- Produces `.deb` (Debian/Ubuntu), `.rpm` (Fedora/openSUSE), `PKGBUILD` (Arch Linux), and `.tar.gz` + `install.sh`.
- For USB phone access, install `adb` (Android) or `libimobiledevice` / `gvfs-backends` (iPhone AFC / MTP), or use **QR Transfer** wirelessly with zero drivers.
