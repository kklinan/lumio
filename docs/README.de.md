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
  <a href="README.ja.md">日本語</a> &middot;
  <a href="README.ko.md">한국어</a> &middot;
  <a href="README.es.md">Español</a> &middot;
  <a href="README.fr.md">Français</a> &middot;
  <strong>Deutsch</strong>
</p>

<h2>Jedes Foto &amp; Video sauber nach Aufnahmedatum sortiert.</h2>

<p>
  Native GPU-Desktop-App in reinem Go mit <a href="https://github.com/egoist/mygo">MyGo</a> — ohne WebView, ohne Cloud-Zwang.<br />
  Import aus lokalen Ordnern, USB-iPhone/Android oder WLAN-QR-Transfer. Duplikate entfernen, konvertieren, auf NAS sichern und mit einem Klick rückgängig machen.
</p>

<h3>
  <a href="https://github.com/kklinan/lumio/releases/latest">Lumio herunterladen</a>
  &nbsp;&middot;&nbsp;
  <a href="#hauptfunktionen">Funktionen entdecken &rarr;</a>
</h3>

<br />

<img src="screenshots/lumio.png" alt="Lumio v2.0 Screenshot" width="100%" />

</div>

---

## Hauptfunktionen

1. **Drei Importquellen & erweiterter WLAN-QR-Transfer**
   - **Lokale Ordner & Drag-and-Drop**, **USB-Direktzugriff** (iPhone strikt schreibgeschützt; Android ADB / MTP / SD-Karten) und **drahtloser QR-Transfer**.
   - **Vorab-Duplikatprüfung (`/preflight`)** direkt im mobilen Browser (reines JS-SHA-256 für HTTP-LAN) sowie **fortsetzbarer Chunk-Upload (`/upload-chunk`)** für Videos > 20 MB mit automatischen Wiederholungen und Live-Geschwindigkeit (MB/s).

2. **Aufnahmedatum, Kameramodell & Stapel-Zeitkorrektur**
   - Liest EXIF (`Make`/`Model`), HEIC/HEIF/AVIF, PNG, WebP, RAW/TIFF/DNG sowie QuickTime/MP4-Metadaten.
   - **Stapel-Zeitkorrektur**: Zeitzonen-Versatz (`-12h` bis `+12h`), exakte Zeitangabe, Wiederherstellung und optionales **verlustfreies Zurückschreiben von JPEG-EXIF `DateTimeOriginal`**.

3. **Eigene Vorlagen, Multi-Profile, WebDAV / NAS & HEIC → JPG**
   - Flexible Ordner- und Dateinamenvorlagen mit `{YYYY}`, `{MM}`, `{DD}`, `{HH}`, `{mm}`, `{ss}`, `{seq}`, `{orig}`, `{camera}`, `{kind}`.
   - **4 integrierte Profile** (**Standard**, **JPG-Export**, **Kamera & Tag**, **Heim-NAS**) plus eigene Profile.
   - Lokaler Inkremental-Index (`.lumio-index.json`) und **WebDAV / NAS**-Zielspeicher (`PROPFIND`, `MKCOL`, `HEAD`, `PUT`).
   - Optionale **HEIC → JPG-Konvertierung** (Qualität 50–100 mit EXIF-Erhalt), **Live-Photo- (`HEIC+MOV+AAE`) & `RAW+JPG+XMP`-Paarung** sowie **Android Motion Photo**-Videoextraktion.

4. **Sicheres Rückgängigmachen, Ähnliche-Fotos-Bereinigung, Filter & Statistik**
   - **Verlauf & 1-Klick-Undo** (bis zu 50 Durchläufe mit SHA-256-Prüfung und automatischem Entfernen leerer Ordner).
   - **Ähnliche Fotos erkennen** in reinem Go (64-Bit-`dHash` + BK-Tree) mit automatischer Original-Empfehlung.
   - **Intelligente Scan-Filter**: überspringt macOS-Pakete (`.app`/`.photoslibrary`), schließt TIFF/GIF aus, **überspringt Screenshots** (OS-Attribute, EXIF/PNG-Marker, `Screenshots/`-Ordner, iOS `IMG_*.PNG`, gängige Screenshot-Tools), Mindestgröße und strikt validierte Datumsbereiche.
   - **Album-Statistik-Dashboard** nach Medientyp, Monat, Kameramodell und einsparbarem Duplikat-Speicher.

5. **Integrierte Vorschau, Mehrfachauswahl & 8 Sprachen**
   - Foto-/Videovorschau, Mehrfachauswahl-Checkboxen, Tastenkürzel (`↑`/`↓`, `Leertaste`, `Entf`) und **8 integrierte Sprachen**.

## Entwicklung & Build

```bash
go tool mygo i18n check && go tool mygo generate
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```
