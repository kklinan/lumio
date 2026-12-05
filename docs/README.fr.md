[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md) | **Français** | [Deutsch](README.de.md)

# Lumio — Organiseur photo iPhone & Android

Application de bureau multiplateforme en Go pur utilisant l'**interface GPU native (`package ui`)** de [github.com/egoist/mygo](https://github.com/egoist/mygo), compatible avec **macOS**, **Windows** et **Linux** (`CGO_ENABLED=0`, sans WebView ni runtime JavaScript).

![Capture d'écran de Lumio](screenshots/lumio.png)

## Fonctionnalités clés

1. **Trois sources d'importation**
   - **Dossiers locaux et glisser-déposer** : sélectionnez des dossiers/fichiers ou glissez-les directement dans la fenêtre.
   - **Lecture directe USB et cartes SD** :
     - **Apple iPhone / iPad** : détection `usbmuxd` en Go pur, Windows Portable Devices (WPD/MTP `DCIM`), `libimobiledevice` (`afcclient`) sur macOS/Linux et montages GVFS AFC sur Linux (lecture seule stricte sur iPhone, aucune suppression des originaux).
     - **Android** : MTP/WPD sur Windows, `adb` multiplateforme (`DCIM` / `Pictures` / `Movies`), montages GVFS MTP sur Linux et cartes SD.
   - **Transfert sans fil par QR LAN** : générateur de QR code intégré et page web mobile multilingue avec sélecteur de langue, file d'attente avec aperçus/suppression individuelle et accusé d'archivage avec plage de dates.

2. **Extraction précise de la date de prise de vue (Go pur)**
   - **Photos** : EXIF JPEG, EXIF intégré `.HEIC/.HEIF/.AVIF`, PNG `eXIf`/`tIME`, WebP EXIF et RAW/TIFF/DNG.
   - **Vidéos** : QuickTime Metadata (`com.apple.quicktime.creationdate` avec fuseau horaire), `udta` et MP4/MOV `mvhd`.
   - **Secours intelligent** : dates dans les noms de fichiers (`IMG_20261126_094101.jpg`, etc.), puis date de création système (macOS / Windows / Linux `statx` `BirthTime`) ou de modification.

3. **Archivage AAAA/MM, déduplication et suppression sécurisée**
   - Crée automatiquement les sous-dossiers **`<AAAA>/<MM>`** (ex. `2026/01`, `2026/11`) avec deux formats de nommage :
     - **AAAAMMJJhhmmss + Séq.** : `20261126094101001.jpg`
     - **AAAAMMJJ + Séq.** : `20261126001.jpg`
   - **Copie (par défaut) / Déplacement**, **déduplication SHA-256**, **numérotation incrémentale** et **association des Live Photos Apple (`HEIC + MOV`)**.
   - Option de **suppression des originaux sur l'appareil après archivage vérifié** (avec confirmation ; Android ADB et cartes SD uniquement, jamais iPhone).

4. **Aperçu média intégré et mise en page adaptative**
   - Aperçu photo (orientation EXIF auto, fallback `sips` sur macOS et `heif-convert` / ImageMagick sur Linux) et lecture vidéo matérielle avec **séparateur vertical redimensionnable** par glisser-déposer.
   - **Poignée triangulaire au survol** entre le panneau de réglages et l'espace principal pour replier/déplier les réglages ; sur petit écran (ex. portable 13"), ouvre une **fenêtre d'aperçu unique réutilisable** mise à jour sur place lors du changement de fichier.

5. **8 langues intégrées**
   - **简体中文, 繁體中文, English, 日本語, 한국어, Español, Français, Deutsch**, sur bureau et sur la page d'envoi mobile.

## Commandes de développement et de build

```bash
# Mode développement avec rechargement à chaud
go tool mygo dev

# Vérifier les catalogues i18n et régénérer locales
go tool mygo i18n check && go tool mygo generate

# Analyse statique
go tool mygo vet .

# Exécuter tous les tests unitaires et UI
CGO_ENABLED=0 go test ./...

# Compilation croisée pour macOS (Universal), Windows (x64) et Linux (amd64 / arm64)
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```

### Notes Linux
- Utilise l'UI native GPU (`linux.webview = false`) : seul GTK3 est requis, sans WebKitGTK.
- Génère `.deb`, `.rpm`, `PKGBUILD` (Arch Linux) et `.tar.gz` + `install.sh`.
