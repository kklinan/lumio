[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | **Español** | [Français](README.fr.md) | [Deutsch](README.de.md)

# Lumio — Organizador de fotos para iPhone y Android

Aplicación de escritorio multiplataforma en Go puro basada en [github.com/egoist/mygo](https://github.com/egoist/mygo) **UI nativa acelerada por GPU (`package ui`)**, compatible con **macOS**, **Windows** y **Linux** (`CGO_ENABLED=0`, sin WebView ni dependencias de runtime JS).

![Captura de pantalla de Lumio](screenshots/lumio.png)

## Características principales

1. **Tres fuentes de importación**
   - **Carpetas locales y arrastrar/soltar**: selecciona carpetas o archivos individuales o arrástralos directamente desde el explorador.
   - **Lectura directa USB y tarjetas SD**:
     - **Apple iPhone / iPad**: detección `usbmuxd` en Go puro, Windows Portable Devices (WPD/MTP `DCIM`), `libimobiledevice` (`afcclient`) en macOS/Linux y montajes GVFS AFC en Linux (los originales de iPhone son estrictamente de solo lectura y nunca se eliminan).
     - **Android**: MTP/WPD en Windows, `adb` multiplataforma (`DCIM` / `Pictures` / `Movies`), montajes GVFS MTP en Linux y tarjetas SD.
   - **Transferencia inalámbrica QR por LAN**: generador QR integrado y página móvil multilingüe con selector de idioma, cola previa con miniaturas/eliminación individual y recibo de archivado con rango de fechas.

2. **Extracción precisa de fecha de captura (Go puro)**
   - **Fotos**: EXIF JPEG, EXIF incrustado en `.HEIC/.HEIF/.AVIF`, PNG `eXIf`/`tIME`, WebP EXIF y RAW/TIFF/DNG.
   - **Vídeos**: QuickTime Metadata (`com.apple.quicktime.creationdate` con zona horaria), `udta` y MP4/MOV `mvhd`.
   - **Respaldo inteligente**: reconoce fechas en nombres de archivo (`IMG_20261126_094101.jpg`, etc.) y recurre a la fecha de creación del sistema (macOS / Windows / Linux `statx` `BirthTime`) o de modificación.

3. **Archivado AAAA/MM, deduplicación y eliminación segura**
   - Crea automáticamente subcarpetas **`<AAAA>/<MM>`** (p. ej. `2026/01`, `2026/11`) con orden cronológico y dos formatos:
     - **AAAAMMDDhhmmss + Sec.**: `20261126094101001.jpg`
     - **AAAAMMDD + Sec.**: `20261126001.jpg`
   - Soporta **Copiar (predeterminado) / Mover**, **omisión de duplicados por SHA-256**, **continuación incremental de secuencias** y **emparejamiento de Apple Live Photos (`HEIC + MOV`)**.
   - Opción para **eliminar originales del dispositivo tras verificar el archivado** (con confirmación; solo Android ADB y tarjetas SD, nunca iPhone).

4. **Vista previa integrada y diseño adaptable**
   - Vista previa de fotos (orientación EXIF automática, soporte auxiliar con `sips` en macOS y `heif-convert` / ImageMagick en Linux) y vídeo con aceleración por hardware, además de un **divisor vertical arrastrable** para ajustar el tamaño del área multimedia.
   - **Tirador triangular al pasar el ratón** entre el panel de ajustes y el área principal para ocultar/mostrar ajustes; en pantallas pequeñas (como portátiles de 13"), abre una **única ventana emergente reutilizable** que se actualiza al cambiar de archivo.

5. **8 idiomas integrados**
   - **简体中文, 繁體中文, English, 日本語, 한국어, Español, Français, Deutsch**, tanto en escritorio como en la página web móvil.

## Comandos de desarrollo y compilación

```bash
# Modo desarrollo con recarga en vivo
go tool mygo dev

# Comprobar catálogos i18n y generar locales
go tool mygo i18n check && go tool mygo generate

# Análisis estático
go tool mygo vet .

# Ejecutar pruebas unitarias y de UI sin cabeza
CGO_ENABLED=0 go test ./...

# Compilación cruzada para macOS (Universal), Windows (x64) y Linux (amd64 / arm64)
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```

### Notas para Linux
- Utiliza UI nativa acelerada por GPU (`linux.webview = false`), por lo que solo requiere GTK3 (sin WebKitGTK).
- Genera `.deb`, `.rpm`, `PKGBUILD` (Arch Linux) y `.tar.gz` + `install.sh`.
