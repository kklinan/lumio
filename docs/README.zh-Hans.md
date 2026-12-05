[English](../README.md) | **简体中文** | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md) | [Français](README.fr.md) | [Deutsch](README.de.md)

# Lumio — 苹果与安卓手机相册整理桌面工具

基于 [github.com/egoist/mygo](https://github.com/egoist/mygo) **纯 Go 原生 GPU UI (`package ui`)** 开发的跨平台手机相册（照片和视频）归档整理桌面应用，支持 **macOS**、**Windows** 与 **Linux**（`CGO_ENABLED=0`，零 WebView / 前端运行时依赖）。

![Lumio 相册整理应用截图](screenshots/lumio.png)

## 核心功能

1. **三种相册导入来源**
   - **本地文件夹 / 拖拽导入**：支持选择任意文件夹或多个媒体文件，也可直接从 Finder / 资源管理器 / Linux 文件管理器拖拽相册目录进入窗口。
   - **USB 手机数据线与存储卡直连**：
     - **Apple iPhone / iPad**：支持纯 Go `usbmuxd` 连接检测、Windows 原生便携设备 (WPD/MTP `DCIM`) 直读、macOS/Linux `libimobiledevice` (`afcclient`) 原图读取，以及 Linux GVFS AFC 挂载卷（iPhone 保持只读导入，绝不误删设备原图）。
     - **Android 手机**：支持 Windows 原生便携设备 (MTP) 直读、全平台 `adb` (`DCIM` / `Pictures` / `Movies`) 高速扫描拉取、Linux GVFS MTP 挂载以及外置 SD 卡/移动存储卷。
   - **局域网扫码无线传图**：内置纯 Go 二维码生成与局域网 HTTP 多语言上传页面，手机端支持上传前预览队列与单项移除、多语言切换，以及电脑端安全归档完成回执。

2. **精准拍摄日期提取（纯 Go 元数据解析）**
   - **照片**：解析 JPEG EXIF (`DateTimeOriginal` + `SubSecTimeOriginal` + `OffsetTimeOriginal`)、iPhone `.HEIC/.HEIF/.AVIF` ISOBMFF 内嵌 EXIF、PNG `eXIf`/`tIME`、WebP EXIF、RAW/TIFF/DNG EXIF。
   - **视频**：解析 QuickTime Metadata (`com.apple.quicktime.creationdate`，保留时区)、`udta`、MP4/MOV `mvhd` 创建时间。
   - **智能回退**：无内嵌元数据时自动识别常见手机/截图/微信文件名时间戳（如 `IMG_20261126_094101.jpg`、`mmexport...`），最终回退至系统文件创建时间（macOS / Windows / Linux `statx` `BirthTime`）或修改时间。

3. **按年/月目录归档、去重与安全删除**
   - 自动在目标目录下创建 **`<年>/<月>`** 二级目录（如 `2026/01`、`2026/11`）。
   - 月份目录内按拍摄/创建时间升序排列，支持自由切换两种命名格式：
     - **年月日时分秒 + 序号**：如 `20261126094101001.jpg`（同秒内从 `001` 递增）
     - **年月日 + 序号**：如 `20261126001.jpg`（同日内按时间升序从 `001` 递增）
   - 支持 **复制（默认，保留原件）** 与 **移动** 模式、**SHA-256 重复文件自动跳过**、**增量归档自动顺延序号**、**Apple 实况照片 (`HEIC + MOV`) 同名配对**。
   - 可选开启 **整理成功后删除设备原文件**（带危险操作二次确认；仅支持 Android ADB 与外置存储卡，不支持删除 iPhone 原图）。

4. **桌面端媒体预览与小屏自适应布局**
   - 内置图片（含自动 EXIF 方向校正、macOS `sips` / Linux `heif-convert` / ImageMagick 辅助）与硬件加速视频预览，支持上下拖拽分隔线自由调整媒体预览区与文件信息区高度。
   - 左侧设置区与主体区之间提供**鼠标划过自动浮现的三角收起/展开手柄**；在小屏（如 13 寸笔记本）无法完整展开内嵌预览区时，自动弹出**单一可复用的预览窗口**，切换新文件原地刷新同一个预览框。
   - 列表与预览区均支持单条「移出列表」、移至系统废纸篓/回收站删除本地原文件或已归档文件。

5. **国际化多语言支持（8 种语言）**
   - 内置 **English (`en`)、简体中文 (`zh-Hans`)、繁體中文 (`zh-Hant`)、日本語 (`ja`)、한국어 (`ko`)、Español (`es`)、Français (`fr`)、Deutsch (`de`)**。
   - 桌面端默认跟随系统语言，支持顶部栏实时切换并持久化；手机扫码上传网页同样支持自动识别与页内手动切换。

## 开发与构建命令

```bash
# 开发模式（实时热重载）
go tool mygo dev

# 校验多语言目录并重新生成类型安全的 locales 代码
go tool mygo i18n check && go tool mygo generate

# 静态检查（包含 MyGo UI 生命周期与协程捕获检查）
go tool mygo vet .

# 运行全部单元测试与无头原生 UI 测试
CGO_ENABLED=0 go test ./...

# 打包当前系统桌面安装包
go tool mygo build

# 交叉编译打包 macOS (Universal)、Windows (x64) 与 Linux (amd64 / arm64: .deb / .rpm / PKGBUILD / .tar.gz)
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```

### Linux 运行说明
- 应用采用纯 Go 原生 GPU UI（`linux.webview = false`），仅依赖基础 GTK3 运行时，无需安装 WebKitGTK。
- 构建输出包含 `.deb`（Debian/Ubuntu）、`.rpm`（Fedora/openSUSE）、`PKGBUILD`（Arch Linux）以及免包管理的 `.tar.gz` + `install.sh`。
- 如需通过 USB 直连手机，可按发行版安装 `android-tools-adb`（Android ADB）或 `libimobiledevice` / `gvfs-backends`（iPhone AFC / MTP），或直接使用「扫码快传」无线导入。
