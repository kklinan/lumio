[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | **日本語** | [한국어](README.ko.md) | [Español](README.es.md) | [Français](README.fr.md) | [Deutsch](README.de.md)

# Lumio — クロスプラットフォーム iPhone & Android 写真整理ツール（v2.0）

[github.com/egoist/mygo](https://github.com/egoist/mygo) の **純 Go ネイティブ GPU UI（`package ui`）** で構築された軽量・高速な写真・動画整理アプリです。**macOS / Windows / Linux** に対応し、`CGO_ENABLED=0`・WebView 不要で動作します。

![Lumio v2.0 スクリーンショット](screenshots/lumio.png)

## 主な機能

1. **3つの取り込み方法と高速 LAN QR 転送**
   - **ローカルフォルダ・ドラッグ＆ドロップ**、**USB スマホ直結**（iPhone は読み取り専用で元データを保護、Android ADB / MTP / SD カード対応）、**LAN QR ワイヤレス転送**。
   - **事前重複チェック（`/preflight`）**：スマホ側ブラウザで高速 SHA-256 指紋を計算し、整理済みファイルの再送信を自動スキップ。
   - **大容量動画の分割レジューム転送（`/upload-chunk`）**：20 MB 超の動画は 4 MB チャンクで自動分割・最大3回リトライ、転送速度（MB/s）表示と失敗分再試行に対応。

2. **正確な撮影日時・カメラ機種解析と一括日時補正**
   - JPEG EXIF（`Make`/`Model` 含む）、HEIC/HEIF/AVIF、PNG、WebP、RAW/TIFF/DNG、QuickTime/MP4 から撮影日時を取得。
   - **一括日時補正**：時差オフセット（`-12h` 〜 `+12h`）や日時指定に対応し、元の日時への復元および **JPEG EXIF `DateTimeOriginal` の無劣化書き戻し** をサポート。

3. **カスタムテンプレート・複数プリセット・WebDAV / NAS・HEIC→JPG 変換**
   - `{YYYY}`, `{MM}`, `{DD}`, `{HH}`, `{mm}`, `{ss}`, `{seq}`, `{orig}`, `{camera}`, `{kind}` による自由なフォルダ・ファイル名設定。
   - 4つの標準プリセット（**デフォルト**、**共有用 JPG**、**カメラ・日別**、**自宅 NAS**）を搭載し、独自プリセットの作成・切替も可能。
   - ローカル増分インデックス（`.lumio-index.json`）による高速重複判定、および **WebDAV / NAS** リモート出力（接続テスト、`MKCOL`、`HEAD` 重複確認、`PUT` アップロード）。
   - **HEIC → JPG 変換**（品質 50–100、EXIF 日時維持）、**Live Photo（`HEIC+MOV+AAE`）＆ `RAW+JPG+XMP` 関連ファイルペアリング**、**Android モーション写真**の動画抽出・再生。

4. **ワンクリック安全取り消し・類似写真整理・スマートフィルタ・統計ダッシュボード**
   - **履歴＆安全 Undo**：直近50バッチを記録し、SHA-256 検証付きでコピー／移動を安全に元に戻し、空フォルダも自動整理。
   - **類似写真検出**：純 Go 64-bit `dHash` + BK-Tree により連写や圧縮コピーを検出し、高解像度 EXIF オリジナルの保持を推奨。
   - **スマートフィルタ**：macOS パッケージ（`.app` / `.photoslibrary`）自動除外、TIFF/GIF 除外、**スクリーンショット除外**（OS 属性・EXIF/PNG マーカー・フォルダ名・iOS `IMG_*.PNG` 対応）、最小サイズ、厳密検証付き日付範囲。
   - **アルバム統計ダッシュボード**：形式別・月別・カメラ別グラフと重複削減容量を可視化。

5. **内蔵プレビュー・一括選別・8言語対応**
   - 写真／動画プレビュー、複数選択チェックボックス、キーボード操作（`↑`/`↓`・`Space`・`Delete`）、**8言語**（EN / 简 / 繁 / JA / KO / ES / FR / DE）対応。

## 開発・ビルド

```bash
go tool mygo i18n check && go tool mygo generate
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```
