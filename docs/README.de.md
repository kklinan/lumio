[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md) | [Français](README.fr.md) | **Deutsch**

# Lumio — Plattformübergreifender iPhone- & Android-Foto-Organizer (v2.0)

Ein schneller, schlanker Desktop-Foto- und Video-Organizer in reinem Go auf Basis der **nativen GPU-UI (`package ui`)** von [github.com/egoist/mygo](https://github.com/egoist/mygo) für **macOS, Windows und Linux** (`CGO_ENABLED=0`, ohne WebView).

![Lumio v2.0 Screenshot](screenshots/lumio.png)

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
