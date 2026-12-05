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
  <strong>Français</strong> &middot;
  <a href="README.de.md">Deutsch</a>
</p>

<h2>Chaque photo et vidéo, classée par date de prise de vue.</h2>

<p>
  Application de bureau GPU native 100 % Go conçue avec <a href="https://github.com/egoist/mygo">MyGo</a> — sans WebView, sans cloud imposé.<br />
  Importez depuis vos dossiers locaux, USB iPhone/Android ou transfert QR LAN. Dédupliquez, convertissez, archivez sur NAS et annulez en un clic.
</p>

<h3>
  <a href="https://github.com/kklinan/lumio/releases/latest">Télécharger Lumio</a>
  &nbsp;&middot;&nbsp;
  <a href="#fonctionnalités-clés">Découvrir les fonctionnalités &rarr;</a>
</h3>

<br />

<img src="screenshots/lumio.png" alt="Capture d'écran de Lumio v2.0" width="100%" />

</div>

---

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
