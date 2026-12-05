[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md) | [한국어](README.ko.md) | [Español](README.es.md) | **Français** | [Deutsch](README.de.md)

# Lumio — Organiseur de photos iPhone & Android multiplateforme (v2.0)

Un organiseur de photos et vidéos rapide, léger et 100 % Go, conçu avec l'**interface GPU native (`package ui`)** de [github.com/egoist/mygo](https://github.com/egoist/mygo) pour **macOS, Windows et Linux** (`CGO_ENABLED=0`, sans WebView).

![Capture d'écran de Lumio v2.0](screenshots/lumio.png)

## Fonctionnalités clés

1. **Trois sources d'import et transfert QR LAN avancé**
   - **Dossiers locaux & glisser-déposer**, **lecture USB directe** (iPhone strictement en lecture seule ; Android ADB / MTP / cartes SD) et **transfert sans fil par code QR**.
   - **Pré-vérification anti-doublons (`/preflight`)** côté mobile (SHA-256 en JS pur compatible HTTP LAN) et **envoi par segments résilient (`/upload-chunk`)** pour les vidéos > 20 Mo avec reprises automatiques et vitesse en direct (Mo/s).

2. **Date de prise de vue, appareil photo et ajustement horaire par lot**
   - Lecture EXIF (`Make`/`Model`), HEIC/HEIF/AVIF, PNG, WebP, RAW/TIFF/DNG et vidéos QuickTime/MP4.
   - **Ajustement de l'heure par lot** : décalage horaire (`-12h` à `+12h`), date exacte, restauration d'origine et **écriture EXIF `DateTimeOriginal` sans perte sur JPEG**.

3. **Modèles personnalisés, profils, WebDAV / NAS & conversion HEIC → JPG**
   - Modèles personnalisés avec `{YYYY}`, `{MM}`, `{DD}`, `{HH}`, `{mm}`, `{ss}`, `{seq}`, `{orig}`, `{camera}`, `{kind}`.
   - **4 profils intégrés** (**Par défaut**, **JPG compatible**, **Appareil & jour**, **NAS maison**) + création de profils sur mesure.
   - Index incrémental local (`.lumio-index.json`) et archivage distant **WebDAV / NAS** (`PROPFIND`, `MKCOL`, `HEAD`, `PUT`).
   - **Conversion HEIC → JPG** optionnelle (qualité 50–100 avec EXIF préservé), appairage **Live Photo (`HEIC+MOV+AAE`) & `RAW+JPG+XMP`**, et extraction vidéo des **Android Motion Photos**.

4. **Annulation sûre, doublons visuels, filtres intelligents & tableau de bord**
   - **Historique & Annulation en un clic** (50 derniers lots vérifiés par SHA-256 avec nettoyage des dossiers vides).
   - **Déduplication visuelle** en Go pur (`dHash` 64-bit + BK-Tree) pour rafales et copies compressées.
   - **Filtres avancés** : paquets macOS ignorés par défaut, exclusion TIFF/GIF, **filtrage des captures d'écran** (attributs OS, marqueurs EXIF/PNG, dossiers `Screenshots/`, iOS `IMG_*.PNG`), taille minimale et validation stricte des dates.
   - **Tableau de bord statistique** par type de média, mois, appareil photo et espace récupérable.

5. **Aperçu intégré, sélection multiple & 8 langues**
   - Aperçu photo/vidéo intégré, cases à cocher multi-sélection, raccourcis clavier (`↑`/`↓`, `Espace`, `Suppr`) et **8 langues intégrées**.

## Développement et compilation

```bash
go tool mygo i18n check && go tool mygo generate
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```
