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
  <strong>Español</strong> &middot;
  <a href="README.fr.md">Français</a> &middot;
  <a href="README.de.md">Deutsch</a>
</p>

<h2>Cada foto y vídeo, organizado por fecha de captura.</h2>

<p>
  Aplicación de escritorio nativa GPU en Go puro con <a href="https://github.com/egoist/mygo">MyGo</a> — sin WebView y sin nube obligatoria.<br />
  Importa desde carpetas locales, USB iPhone/Android o transferencia QR LAN. Deduplica, convierte, sincroniza con NAS y deshaz en un clic.
</p>

<h3>
  <a href="https://github.com/kklinan/lumio/releases/latest">Descargar Lumio</a>
  &nbsp;&middot;&nbsp;
  <a href="#funciones-principales">Explorar funciones &rarr;</a>
</h3>

<br />

<img src="screenshots/lumio.png" alt="Captura de pantalla de Lumio v2.0" width="100%" />

</div>

---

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
