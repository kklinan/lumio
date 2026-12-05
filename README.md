# Lumio — 苹果与安卓手机相册整理桌面工具

基于 [github.com/egoist/mygo](https://github.com/egoist/mygo) **纯 Go 原生 GPU UI (`package ui`)** 开发的跨平台手机相册（照片和视频）归档整理桌面应用，支持 **Windows** 与 **macOS**（`CGO_ENABLED=0`，零前端运行时依赖）。

## 核心功能

1. **三种相册导入来源**
   - **本地文件夹 / 拖拽导入**：支持选择任意文件夹或多个媒体文件，也可直接从 Finder / 资源管理器拖拽相册目录进入窗口。
   - **USB 手机数据线直连**：
     - **Apple iPhone / iPad**：支持纯 Go `usbmuxd` 连接检测、Windows 原生便携设备 (WPD/MTP `DCIM`) 直读、以及 `libimobiledevice` (`afcclient`) 原图读取。
     - **Android 手机**：支持 Windows 原生便携设备 (MTP) 直读、`adb` (`DCIM` / `Pictures` / `Movies`) 高速扫描拉取、以及外置存储卡挂载卷。
   - **局域网扫码无线传图**：内置纯 Go 二维码生成与局域网 HTTP 上传页面，无需安装驱动即可用手机相机/浏览器扫码多选上传无压缩原图、实况照片与 4K 视频。

2. **精准拍摄日期提取（纯 Go 元数据解析）**
   - **照片**：解析 JPEG EXIF (`DateTimeOriginal` + `SubSecTimeOriginal` + `OffsetTimeOriginal`)、iPhone `.HEIC/.HEIF/.AVIF` ISOBMFF 内嵌 EXIF、PNG `eXIf`/`tIME`、WebP EXIF、RAW/TIFF/DNG EXIF。
   - **视频**：解析 QuickTime Metadata (`com.apple.quicktime.creationdate`，保留时区)、`udta`、MP4/MOV `mvhd` 创建时间。
   - **智能回退**：无内嵌元数据时自动识别常见手机/截图文件名时间戳（如 `IMG_20261126_094101.jpg`、`mmexport...`），最终回退至系统文件创建时间 (`BirthTime`) / 修改时间。

3. **按年/月目录归档与可选重命名格式**
   - 自动在所选目标目录下创建 **`<年>/<月>`** 二级目录（如 `2026/01`、`2026/11`）。
   - 月份目录内严格按拍摄/创建时间升序排列，支持自由切换两种命名格式：
     - **年月日时分秒 + 序号**：如 `20261126094101001.jpg`（同一秒内从 `001` 递增）
     - **年月日 + 序号**：如 `20261126001.jpg`（同一天内按拍摄时间排序从 `001` 递增）
   - 支持 **复制（默认，保留原文件）** 与 **移动** 两种模式。
   - 支持 **SHA-256 重复文件自动跳过**、**增量归档自动顺延序号**、以及 **Apple 实况照片 (`HEIC + MOV`) 同名配对**。

4. **国际化多语言支持（8 种语言）**
   - 内置 **简体中文 (`zh-Hans`)、繁體中文 (`zh-Hant`)、English (`en`)、日本語 (`ja`)、한국어 (`ko`)、Español (`es`)、Français (`fr`)、Deutsch (`de`)**。
   - 默认跟随系统语言，也可在顶部工具栏随时切换并自动持久化；局域网扫码上传网页也会根据手机浏览器 `Accept-Language` 自动适配语言。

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

# 打包当前系统桌面安装包（macOS 生成 .app + .dmg，Windows 生成 .exe）
go tool mygo build

# 同时交叉编译打包 macOS (Universal) 与 Windows (x64)
go tool mygo build -platform darwin/universal,windows/amd64
```
