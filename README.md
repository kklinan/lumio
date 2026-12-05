**English** | [简体中文](docs/README.zh-Hans.md) | [繁體中文](docs/README.zh-Hant.md) | [日本語](docs/README.ja.md) | [한국어](docs/README.ko.md) | [Español](docs/README.es.md) | [Français](docs/README.fr.md) | [Deutsch](docs/README.de.md)

# Lumio — Cross-Platform iPhone & Android Photo Organizer

A fast, pure-Go desktop photo & video organizer built with [github.com/egoist/mygo](https://github.com/egoist/mygo) **native GPU UI (`package ui`)**, supporting **macOS**, **Windows**, and **Linux** (`CGO_ENABLED=0`, zero WebView / JS runtime dependencies).

![Lumio Photo Organizer Screenshot](docs/screenshots/lumio.png)

## Key Features

1. **Three Import Sources**
   - **Local Folders & Drag-and-Drop**: Pick folders or individual files, or drag directories straight from Finder, Windows Explorer, or Linux file managers.
   - **USB Phone & Removable Storage Direct Read**:
     - **Apple iPhone / iPad**: Pure-Go `usbmuxd` detection, Windows Portable Devices (WPD/MTP `DCIM`), macOS/Linux `libimobiledevice` (`afcclient`), and Linux GVFS AFC mounts (iPhone originals are strictly read-only and never deleted).
     - **Android Phones**: Windows MTP/WPD, cross-platform `adb` (`DCIM` / `Pictures` / `Movies`), Linux GVFS MTP mounts, and mounted SD cards / OTG drives.
   - **LAN QR Wireless Transfer**: Built-in pure-Go QR code generator and local HTTP mobile upload page with in-page language selector, pre-upload preview queue with per-file removal, and a desktop archival receipt showing safely archived counts and capture date range.

2. **Accurate Capture Date Extraction (Pure Go)**
   - **Photos**: JPEG EXIF (`DateTimeOriginal`, `SubSecTimeOriginal`, `OffsetTimeOriginal`), iPhone `.HEIC/.HEIF/.AVIF` ISOBMFF EXIF, PNG `eXIf`/`tIME`, WebP EXIF, and RAW/TIFF/DNG EXIF.
   - **Videos**: QuickTime Metadata (`com.apple.quicktime.creationdate` with timezone), `udta`, and MP4/MOV `mvhd`.
   - **Smart Fallback**: Recognizes common camera/screenshot/messenger timestamped filenames (e.g. `IMG_20261126_094101.jpg`, `mmexport...`), then falls back to OS creation time (macOS / Windows / Linux `statx` `BirthTime`) or modification time.

3. **YYYY/MM Archiving, Deduplication & Safe Deletion**
   - Automatically organizes media into **`<YYYY>/<MM>`** folders (e.g. `2026/01`, `2026/11`).
   - Sorts chronologically inside each month with two naming formats:
     - **YYYYMMDDHHmmss + Seq**: e.g. `20261126094101001.jpg` (increments from `001` per second)
     - **YYYYMMDD + Seq**: e.g. `20261126001.jpg` (increments from `001` per day)
   - Supports **Copy (default)** & **Move**, **SHA-256 duplicate skipping**, **incremental sequence continuation**, and **Apple Live Photo (`HEIC + MOV`) pairing**.
   - Optional **delete device originals after verified archiving** (with explicit confirmation; supported on Android ADB and SD cards only — iPhone deletion is strictly disabled).

4. **Built-in Media Preview & Adaptive Small-Screen Layout**
   - Built-in photo preview (EXIF auto-orientation, macOS `sips` / Linux `heif-convert` / ImageMagick fallback) and hardware-accelerated video playback with a **draggable vertical splitter** to resize the media canvas vs. metadata area.
   - **Hover-triggered triangle seam handle** between the settings sidebar and workspace to collapse/expand settings effortlessly; on compact screens (e.g. 13" laptops) where the inline preview cannot fit completely, opens a **single reusable popup preview window** that updates in place when selecting new files.
   - Supports removing items from the pending list or trashing local originals / archived files with confirmation.

5. **8 Built-in Languages**
   - **English (`en`), Simplified Chinese (`zh-Hans`), Traditional Chinese (`zh-Hant`), Japanese (`ja`), Korean (`ko`), Spanish (`es`), French (`fr`), and German (`de`)**.
   - Follows the system locale by default with instant runtime switching on both desktop and the mobile upload web page.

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
