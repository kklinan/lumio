[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | **Español** | [Français](README.fr.md) | [Deutsch](README.de.md)

# Lumio — Organizador multiplataforma de fotos para iPhone y Android (v2.0)

Aplicación de escritorio rápida, ligera y 100 % Go para organizar fotos y vídeos, creada con la **interfaz nativa GPU (`package ui`)** de [github.com/egoist/mygo](https://github.com/egoist/mygo), compatible con **macOS, Windows y Linux** (`CGO_ENABLED=0`, sin WebView).

![Captura de pantalla de Lumio v2.0](screenshots/lumio.png)

## Funciones principales

1. **Tres fuentes de importación y transferencia QR LAN mejorada**
   - **Carpetas locales y arrastrar/soltar**, **lectura directa por USB** (iPhone estrictamente de solo lectura; Android ADB / MTP / tarjetas SD) y **transferencia inalámbrica por código QR**.
   - **Verificación previa antiduplicados (`/preflight`)** en el navegador móvil (SHA-256 en JS puro compatible con HTTP LAN) y **subida por fragmentos reanudable (`/upload-chunk`)** para vídeos > 20 MB con reintentos automáticos y velocidad en vivo (MB/s).

2. **Fecha de captura, modelo de cámara y calibración por lotes**
   - Extrae fechas y `Make`/`Model` de JPEG EXIF, HEIC/HEIF/AVIF, PNG, WebP, RAW/TIFF/DNG y vídeos QuickTime/MP4.
   - **Calibración de fecha y zona horaria**: desplazamientos rápidos (`-12h` a `+12h`), fecha exacta, restauración original y **escritura EXIF `DateTimeOriginal` sin pérdida en JPEG**.

3. **Plantillas personalizadas, perfiles, WebDAV / NAS y conversión HEIC → JPG**
   - Plantillas flexibles con `{YYYY}`, `{MM}`, `{DD}`, `{HH}`, `{mm}`, `{ss}`, `{seq}`, `{orig}`, `{camera}`, `{kind}`.
   - **4 perfiles integrados** (**Predeterminado**, **JPG compatible**, **Cámara y día**, **NAS en casa**) más perfiles personalizados.
   - Índice incremental local (`.lumio-index.json`) y salida remota **WebDAV / NAS** (`PROPFIND`, `MKCOL`, `HEAD`, `PUT`).
   - **Conversión opcional HEIC → JPG** (calidad 50–100 conservando EXIF), emparejamiento universal **Live Photo (`HEIC+MOV+AAE`) y `RAW+JPG+XMP`**, y extracción de vídeo en **Android Motion Photos**.

4. **Deshacer seguro, detección de fotos similares, filtros inteligentes y estadísticas**
   - **Historial y Deshacer en un clic** (hasta 50 lotes con verificación SHA-256 y limpieza de carpetas vacías).
   - **Detección de fotos similares** en Go puro (`dHash` 64-bit + BK-Tree) recomendando conservar el original EXIF de mayor resolución.
   - **Filtros inteligentes**: omisión de paquetes macOS (`.app`/`.photoslibrary`), exclusión TIFF/GIF, **omisión de capturas de pantalla** (atributos del sistema, marcadores EXIF/PNG, carpetas `Screenshots/`, iOS `IMG_*.PNG`), tamaño mínimo y validación estricta de fechas.
   - **Panel de estadísticas del álbum** por tipo de medio, mes, cámara y espacio recuperable en duplicados.

5. **Vista previa integrada, selección múltiple y 8 idiomas**
   - Vista previa de fotos y vídeos, casillas de selección múltiple, atajos de teclado (`↑`/`↓`, `Espacio`, `Supr`) y **8 idiomas integrados**.

## Desarrollo y compilación

```bash
go tool mygo i18n check && go tool mygo generate
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```
