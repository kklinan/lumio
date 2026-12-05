[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | **日本語** | [한국어](README.ko.md) | [Español](README.es.md) | [Français](README.fr.md) | [Deutsch](README.de.md)

# Lumio — iPhone・Android 写真整理デスクトップツール

[github.com/egoist/mygo](https://github.com/egoist/mygo) の **純 Go ネイティブ GPU UI (`package ui`)** で構築されたクロスプラットフォーム写真・動画整理アプリです。**macOS**・**Windows**・**Linux** に対応しています（`CGO_ENABLED=0`、WebView ランタイム不要）。

![Lumio 写真整理スクリーンショット](screenshots/lumio.png)

## 主な機能

1. **3 つのインポート方法**
   - **ローカルフォルダ / ドラッグ＆ドロップ**：フォルダや個別ファイルを選択、またはファイルマネージャから直接ウィンドウへドロップできます。
   - **USB スマホ・SD カード直読**：
     - **Apple iPhone / iPad**：純 Go `usbmuxd` 検出、Windows ポータブルデバイス (WPD/MTP `DCIM`)、macOS/Linux `libimobiledevice` (`afcclient`)、Linux GVFS AFC マウントに対応（iPhone は読み取り専用で元ファイルは削除しません）。
     - **Android スマホ**：Windows MTP/WPD、全プラットフォームの `adb` (`DCIM` / `Pictures` / `Movies`)、Linux GVFS MTP マウント、SD カードに対応。
   - **LAN QR コード無線転送**：純 Go QR コード生成と多言語モバイルアップロードページを内蔵。アップロード前のサムネイル確認・個別削除、言語切替、PC 側の整理完了レポート表示に対応しています。

2. **正確な撮影日時の抽出（純 Go メタデータ解析）**
   - **写真**：JPEG EXIF、iPhone `.HEIC/.HEIF/.AVIF` 内蔵 EXIF、PNG `eXIf`/`tIME`、WebP EXIF、RAW/TIFF/DNG EXIF を解析。
   - **動画**：QuickTime Metadata (`com.apple.quicktime.creationdate`、タイムゾーン保持)、`udta`、MP4/MOV `mvhd` を解析。
   - **スマートフォールバック**：メタデータがない場合はファイル名の日時（`IMG_20261126_094101.jpg` 等）や OS の作成日時（macOS / Windows / Linux `statx` `BirthTime`）・更新日時を使用します。

3. **年/月フォルダ分類・重複排除・安全な削除**
   - 出力先に **`<年>/<月>`** サブフォルダ（例：`2026/01`、`2026/11`）を自動作成。
   - 撮影日時順に昇順ソートし、2 種類の命名規則を選択可能：
     - **年月日時分秒 + 連番**：`20261126094101001.jpg`（同一秒は `001` から連番）
     - **年月日 + 連番**：`20261126001.jpg`（同日は時系列で `001` から連番）
   - **コピー（デフォルト）/ 移動**、**SHA-256 重複スキップ**、**増分インポート時の連番引き継ぎ**、**Apple Live Photos (`HEIC + MOV`) ペアリング**に対応。
   - オプションで **整理完了後にデバイス上の元ファイルを削除** 可能（確認ダイアログ付き。Android ADB と SD カードのみ対応、iPhone は非対応）。

4. **メディアプレビューと小画面向けレイアウト**
   - 写真（EXIF 回転補正、macOS `sips` / Linux `heif-convert` / ImageMagick 補助）およびハードウェア支援動画再生に対応。上下のドラッグ仕切り線でプレビュー領域とファイル情報領域の高さを自由に調整できます。
   - 設定サイドバーとメイン領域の境界に**マウスホバーで現れる三角の開閉ハンドル**を配置。13 インチなど狭い画面では**単一の再利用可能なプレビューウィンドウ**で表示し、別ファイル選択時も同じウィンドウを更新します。

5. **8 言語の多言語対応**
   - **简体中文・繁體中文・English・日本語・한국어・Español・Français・Deutsch** を内蔵し、デスクトップ・スマホアップロード画面ともに即時切替が可能です。

## 開発・ビルドコマンド

```bash
# 開発モード（ホットリロード）
go tool mygo dev

# 翻訳カタログ検証および locales コード生成
go tool mygo i18n check && go tool mygo generate

# 静的解析
go tool mygo vet .

# 全テスト実行（ヘッドレス UI テスト含む）
CGO_ENABLED=0 go test ./...

# macOS (Universal)・Windows (x64)・Linux (amd64 / arm64) クロスビルド
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```

### Linux について
- 純 Go ネイティブ GPU UI（`linux.webview = false`）のため GTK3 のみで動作し、WebKitGTK は不要です。
- `.deb` / `.rpm` / `PKGBUILD` (Arch Linux) / `.tar.gz` + `install.sh` を自動生成します。
