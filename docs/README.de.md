[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md) | [Français](README.fr.md) | **Deutsch**

# Lumio — Foto-Organizer für iPhone & Android

Eine plattformübergreifende Desktop-App in reinem Go mit [github.com/egoist/mygo](https://github.com/egoist/mygo) **nativer GPU-UI (`package ui`)** für **macOS**, **Windows** und **Linux** (`CGO_ENABLED=0`, ohne WebView- oder JS-Runtime).

![Lumio Foto-Organizer Screenshot](screenshots/lumio.png)

## Hauptfunktionen

1. **Drei Importquellen**
   - **Lokale Ordner & Drag-and-Drop**: Ordner/Dateien auswählen oder direkt aus dem Dateimanager ins Fenster ziehen.
   - **USB-Handy & SD-Karten Direktzugriff**:
     - **Apple iPhone / iPad**: `usbmuxd`-Erkennung in reinem Go, Windows Portable Devices (WPD/MTP `DCIM`), `libimobiledevice` (`afcclient`) unter macOS/Linux sowie Linux-GVFS-AFC-Mounts (streng schreibgeschützt auf iPhone, Originale werden nie gelöscht).
     - **Android**: Windows MTP/WPD, plattformübergreifendes `adb` (`DCIM` / `Pictures` / `Movies`), Linux-GVFS-MTP-Mounts und SD-Karten.
   - **Kabelloser LAN-QR-Transfer**: Integrierter QR-Code-Generator und mehrsprachige mobile Upload-Seite mit Sprachauswahl, Vorschau-Warteschlange zum Entfernen einzelner Dateien und Archivierungsbestätigung inkl. Datumsbereich.

2. **Präzise Aufnahmedatum-Erkennung (Reines Go)**
   - **Fotos**: JPEG-EXIF, iPhone-`.HEIC/.HEIF/.AVIF`-EXIF, PNG `eXIf`/`tIME`, WebP-EXIF und RAW/TIFF/DNG.
   - **Videos**: QuickTime Metadata (`com.apple.quicktime.creationdate` inkl. Zeitzone), `udta` und MP4/MOV `mvhd`.
   - **Intelligenter Fallback**: Zeitstempel aus Dateinamen (`IMG_20261126_094101.jpg` usw.), danach Erstellungszeit des Dateisystems (macOS / Windows / Linux `statx` `BirthTime`) oder Änderungszeit.

3. **JJJJ/MM-Archivierung, Deduplizierung & sicheres Löschen**
   - Erstellt automatisch **`<JJJJ>/<MM>`**-Ordner (z. B. `2026/01`, `2026/11`) mit zwei Namensformaten:
     - **JJJJMMTTSSmmss + Nr.**: `20261126094101001.jpg`
     - **JJJJMMTT + Nr.**: `20261126001.jpg`
   - **Kopieren (Standard) / Verschieben**, **SHA-256-Duplikatserkennung**, **inkrementelle Fortführung der Nummern** und **Apple-Live-Photo-Kopplung (`HEIC + MOV`)**.
   - Optionales **Löschen von Geräte-Originalen nach geprüfter Archivierung** (mit Bestätigung; nur Android ADB & SD-Karten, niemals iPhone).

4. **Integrierte Medienvorschau & Layout für kleine Bildschirme**
   - Foto-Vorschau (automatische EXIF-Ausrichtung, Fallback über `sips` unter macOS bzw. `heif-convert` / ImageMagick unter Linux) und hardwarebeschleunigte Videowiedergabe mit **ziehbarem vertikalen Trenner** zur Größenanpassung.
   - **Dreieck-Griff beim Überfahren der Trennlinie** zum Ein-/Ausblenden der Einstellungen; auf kleinen Displays (z. B. 13"-Laptops) öffnet sich ein **einzelnes wiederverwendbares Vorschaufenster**, das bei Dateiewechsel direkt aktualisiert wird.

5. **8 integrierte Sprachen**
   - **简体中文, 繁體中文, English, 日本語, 한국어, Español, Français, Deutsch** — sowohl auf dem Desktop als auch auf der mobilen Upload-Seite.

## Entwicklungs- & Build-Befehle

```bash
# Entwicklungsmodus mit Hot Reload
go tool mygo dev

# Sprachkataloge prüfen und locales neu generieren
go tool mygo i18n check && go tool mygo generate

# Statische Prüfung
go tool mygo vet .

# Alle Unit- und Headless-UI-Tests ausführen
CGO_ENABLED=0 go test ./...

# Cross-Build für macOS (Universal), Windows (x64) und Linux (amd64 / arm64)
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```

### Hinweise für Linux
- Nutzt native GPU-UI (`linux.webview = false`) und benötigt nur GTK3, kein WebKitGTK.
- Erzeugt `.deb`, `.rpm`, `PKGBUILD` (Arch Linux) sowie `.tar.gz` + `install.sh`.
