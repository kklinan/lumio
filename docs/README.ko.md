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
  <strong>한국어</strong> &middot;
  <a href="README.es.md">Español</a> &middot;
  <a href="README.fr.md">Français</a> &middot;
  <a href="README.de.md">Deutsch</a>
</p>

<h2>모든 사진과 동영상을 촬영 날짜별로 깔끔하게 정리하세요.</h2>

<p>
  <a href="https://github.com/egoist/mygo">MyGo</a> 로 만든 순수 Go 네이티브 GPU 데스크톱 앱 — WebView 없음, 클라우드 종속 없음.<br />
  로컬 폴더·USB 휴대폰 직결·LAN QR 전송 지원. 유사 사진 정리, HEIC 변환, NAS 동기화, 원클릭 안전 실행 취소까지.
</p>

<h3>
  <a href="https://github.com/kklinan/lumio/releases/latest">Lumio 다운로드</a>
  &nbsp;&middot;&nbsp;
  <a href="#주요-기능">기능 살펴보기 &rarr;</a>
</h3>

<br />

<img src="screenshots/lumio.png" alt="Lumio v2.0 스크린샷" width="100%" />

</div>

---

## 주요 기능

1. **3가지 가져오기 방식 & 업그레이드된 LAN QR 전송**
   - **로컬 폴더·드래그 앤 드롭**, **USB 휴대폰 직결** (iPhone 원본은 엄격히 읽기 전용, Android ADB / MTP / SD 카드 지원), **LAN QR 무선 전송**.
   - **업로드 전 중복 사전 검사 (`/preflight`)**: 모바일 브라우저에서 빠른 SHA-256 지문을 계산해 이미 정리된 파일은 자동 건너뜀.
   - **대용량 영상 분할 이어올리기 (`/upload-chunk`)**: 20 MB 초과 파일은 4 MB 청크로 자동 분할·최대 3회 재시도, 실시간 전송 속도(MB/s) 및 실패 항목 재시도 지원.

2. **정확한 촬영 시간·카메라 모델 추출 & 일괄 시간 보정**
   - JPEG EXIF (`Make`/`Model` 포함), HEIC/HEIF/AVIF, PNG, WebP, RAW/TIFF/DNG, QuickTime/MP4 메타데이터 파싱.
   - **촬영 시간 일괄 보정**: `-12h ~ +12h` 시차 오프셋 및 정확한 날짜/시간 지정, 원래 시간 복원, **JPEG EXIF `DateTimeOriginal` 무손실 기록** 지원.

3. **사용자 지정 템플릿, 다중 프리셋, WebDAV / NAS & HEIC → JPG 변환**
   - `{YYYY}`, `{MM}`, `{DD}`, `{HH}`, `{mm}`, `{ss}`, `{seq}`, `{orig}`, `{camera}`, `{kind}` 변수로 폴더와 파일명 자유 구성.
   - 기본 내장 프리셋 4종 (**기본값**, **호환 JPG**, **카메라·날짜별**, **홈 NAS**) 제공 및 사용자 프리셋 생성·전환·삭제.
   - 로컬 증분 인덱스 (`.lumio-index.json`) 고속 중복 판별 및 **WebDAV / NAS** 원격 아카이브 (연결 테스트, `MKCOL`, `HEAD`, `PUT`).
   - **HEIC → JPG 변환** (품질 50–100, EXIF 시간 유지), **Live Photo (`HEIC+MOV+AAE`) & `RAW+JPG+XMP` 페어링**, **Android 모션 포토** 영상 추출·재생.

4. **원클릭 안전 실행 취소, 유사 사진 정리, 스마트 필터 & 통계 대시보드**
   - **정리 기록 & 안전 실행 취소**: 최근 50개 작업을 SHA-256 검증과 함께 기록·복원하고 빈 폴더 자동 정리.
   - **유사 사진 스마트 정리**: 순수 Go 64-bit `dHash` + BK-Tree 로 연사 및 압축 복사본 탐지, 고해상도 EXIF 원본 보관 권장.
   - **스마트 스캔 필터**: macOS 번들(`.app`/`.photoslibrary`) 자동 제외, TIFF/GIF 제외, **스크린샷 건너뛰기**(OS 속성, EXIF/PNG 마커, `Screenshots/` 폴더, iOS `IMG_*.PNG`, 주요 캡처 도구 인식), 최소 크기 및 엄격한 날짜 범위 검증.
   - **앨범 통계 대시보드**: 미디어 형식별·월별·카메라별 막대 그래프와 중복 절약 용량 표시.

5. **내장 미리보기, 다중 선택 & 8개 언어 지원**
   - 사진/동영상 미리보기, 다중 선택 체크박스, 단축키(`↑`/`↓`, `Space`, `Delete`), **8개 언어** 완전 지원.

## 개발 및 빌드

```bash
go tool mygo i18n check && go tool mygo generate
go tool mygo vet .
CGO_ENABLED=0 go test ./...
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```
