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
  <strong>简体中文</strong> &middot;
  <a href="README.zh-Hant.md">繁體中文</a> &middot;
  <a href="README.ja.md">日本語</a> &middot;
  <a href="README.ko.md">한국어</a> &middot;
  <a href="README.es.md">Español</a> &middot;
  <a href="README.fr.md">Français</a> &middot;
  <a href="README.de.md">Deutsch</a>
</p>

<h2>每一张照片与视频，按拍摄时间井井有条。</h2>

<p>
  基于 <a href="https://github.com/egoist/mygo">MyGo</a> 构建的纯 Go 原生 GPU 桌面相册整理工具 —— 零 WebView，无云端绑定。<br />
  支持本地目录、USB 直连苹果/安卓手机、局域网扫码快传；智能去重、格式转换、直传 NAS 与一键安全撤销。
</p>

<h3>
  <a href="https://github.com/kklinan/lumio/releases/latest">下载 Lumio</a>
  &nbsp;&middot;&nbsp;
  <a href="#核心功能">探索功能 &rarr;</a>
</h3>

<br />

<img src="screenshots/lumio.png" alt="Lumio v2.0 应用界面截图" width="100%" />

</div>

---

## 核心功能

1. **三种来源导入 + 局域网扫码快传升级**
   - **本地目录与拖拽**：支持选择文件夹、选择文件，以及直接从系统文件管理器拖入照片/视频目录。
   - **USB 手机与存储设备直连**：
     - **苹果 iPhone / iPad**：纯 Go `usbmuxd` 检测、Windows 便携设备（WPD/MTP `DCIM`）、macOS/Linux `libimobiledevice`（`afcclient`）与 Linux GVFS AFC 挂载（严格只读，绝不删除 iPhone 原图）。
     - **安卓手机与存储卡**：Windows MTP/WPD、跨平台 `adb`（`DCIM` / `Pictures` / `Movies`）、Linux GVFS MTP 与可移动磁盘 / SD 卡。
   - **局域网扫码无线快传**：内置纯 Go 二维码与手机上传网页，支持：
     - **传前预检去重（`/preflight`）**：手机浏览器端纯 JS SHA-256 快速指纹校验，已归档文件直接跳过上传（普通 HTTP 局域网同样可用）。
     - **大视频分片续传（`/upload-chunk`）**：超过 20 MB 自动按 4 MB 分片上传，单片自动重试 3 次，实时显示传输速率（MB/s）并提供「重试失败项」。
     - **上传前预览队列、页面内语言切换与电脑端归档回执**。

2. **精准拍摄时间、相机机型解析与批量时间校准**
   - 原生解析 JPEG EXIF（含 `Make`/`Model` 机型）、iPhone `.HEIC/.HEIF/.AVIF`、PNG `eXIf`/`tIME`、WebP、RAW/TIFF/DNG 及 QuickTime/MP4 视频元数据，自动回退文件名日期与系统创建时间。
   - **拍摄时间批量校准**：支持 `-12h ~ +12h` 快捷时区偏移、自定义小时/分钟偏移或指定精确时间，提供前后对比预览、一键恢复原始时间，并可选**无损写回 JPEG EXIF `DateTimeOriginal`**（不重编码像素）。

3. **自定义模板、多配置预设、WebDAV / NAS 与 HEIC 转 JPG**
   - **目录与命名模板**：内置两套经典规则（`YYYYMMDDHHmmss + 序号`、`YYYYMMDD + 序号`）与**自定义模板**（`{YYYY}` `{MM}` `{DD}` `{HH}` `{mm}` `{ss}` `{seq}` `{orig}` `{camera}` `{kind}`），支持变量点击插入与实时路径预览。
   - **多配置预设（Profiles）**：开箱内置 4 套实用预设（**默认**、**兼容 JPG**、**按天与机型**、**家庭 NAS**），支持自由新建、切换、修改与删除。
   - **增量指纹索引与 WebDAV / NAS 远程输出**：本地归档维护 `.lumio-index.json` 避免重复全量算哈希；支持直连远程 **WebDAV / NAS**（连接测试、递归 `MKCOL`、`HEAD` 判重与流式重试 `PUT`）。
   - **可选 HEIC → JPG 转换**：按需将苹果 HEIC/HEIF 转为通用 JPEG（质量 50–100 可调），完整保留 EXIF 拍摄时间。
   - **通用伴生文件配对与安卓动态照片**：自动配对 **Apple 实况照片（`HEIC+MOV+AAE`）** 与 **相机 `RAW+JPG+XMP`** 同号归档；识别 **Android 动态照片（Motion Photo）** 并支持一键提取播放内嵌短视频。

4. **一键安全撤销、相似图去重、智能过滤与统计看板**
   - **事务历史与一键撤销**：原子记录最近 50 次整理批次，带目标 SHA-256 校验安全回滚复制/移动并回收空目录，自动保护被外部修改的文件及临时/已删设备原图。
   - **相似图智能去重**：纯 Go 64-bit `dHash` + BK-Tree 聚类引擎，快速识别连拍照片与微信转发压缩副本，自动推荐保留高分辨率 EXIF 原片。
   - **智能扫描过滤**：默认跳过 `.app`/`.photoslibrary` 等 macOS 包目录；支持排除 TIFF/GIF、**跳过截图**（综合识别 macOS 扩展属性、EXIF/PNG 标记、`Screenshots/` 截屏目录、iOS `IMG_*.PNG` 及主流截图工具）、最小体积（KB）与严格校验的起止日期区间。
   - **相册统计看板**：按媒体类型（普通照片 / RAW / 视频 / 附属文件）、热门月份、相机机型展示分布柱状图，并高亮重复文件可节省空间。

5. **内置媒体预览、批量选片与 8 国语言**
   - 内置照片/视频预览（支持拖拽分隔条缩放、小屏自适应单一复用弹窗、中缝悬浮三角折叠设置栏）。
   - 支持列表多选勾选、批量移出 / 移至废纸篓（严格保护 iPhone 原图）及快捷键选片（`↑`/`↓` 切换、`Space` 开关预览、`Delete`/`Backspace` 移出）。
   - 内置 **8 种界面语言**：English、简体中文、繁體中文、日本語、한국어、Español、Français、Deutsch。

## 开发与构建命令

```bash
# 热重载开发调试
go tool mygo dev

# 校验多语言目录并生成强类型 locales 代码
go tool mygo i18n check && go tool mygo generate

# 静态检查（含 MyGo UI 生命周期与并发规则）
go tool mygo vet .

# 运行全部单元测试与无头原生 UI 测试
CGO_ENABLED=0 go test ./...

# 全平台编译打包（macOS Universal、Windows x64、Linux amd64/arm64）
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```
