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
  <a href="README.zh-Hant.md">繁體中文</a> &middot;
  <strong>日本語</strong> &middot;
  <a href="README.ko.md">한국어</a> &middot;
  <a href="README.es.md">Español</a> &middot;
  <a href="README.fr.md">Français</a> &middot;
  <a href="README.de.md">Deutsch</a>
</p>

<h2>すべての写真・動画を、撮影日ごとに美しく整理。</h2>

<p>
  <a href="https://github.com/egoist/mygo">MyGo</a> で構築された純 Go ネイティブ GPU デスクトップアプリ — WebView 不要・クラウド依存なし。<br />
  ローカル・USB スマホ直結・LAN QR 転送に対応。類似写真整理、HEIC 変換、NAS 同期、ワンクリック安全 Undo まで完備。
</p>

<h3>
  <a href="https://github.com/kklinan/lumio/releases/latest">Lumio をダウンロード</a>
  &nbsp;&middot;&nbsp;
  <a href="#主な機能">機能を見る &rarr;</a>
</h3>

<br />

<img src="screenshots/lumio.png" alt="Lumio v2.0 スクリーンショット" width="100%" />

</div>

---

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
