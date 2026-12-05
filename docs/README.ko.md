[English](../README.md) | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md) | **한국어** | [Español](README.es.md) | [Français](README.fr.md) | [Deutsch](README.de.md)

# Lumio — iPhone 및 Android 사진 정리 데스크톱 도구

[github.com/egoist/mygo](https://github.com/egoist/mygo) **순수 Go 네이티브 GPU UI (`package ui`)**로 제작된 크로스 플랫폼 사진·동영상 정리 도구입니다. **macOS**, **Windows**, **Linux**를 모두 지원합니다 (`CGO_ENABLED=0`, WebView 런타임 불필요).

![Lumio 사진 정리 스크린샷](screenshots/lumio.png)

## 주요 기능

1. **3가지 앨범 가져오기 방식**
   - **로컬 폴더 / 드래그 앤 드롭**: 폴더나 개별 파일을 선택하거나 파일 탐색기에서 창으로 직접 끌어다 놓을 수 있습니다.
   - **USB 휴대폰 및 외장 저장소 직접 읽기**:
     - **Apple iPhone / iPad**: 순수 Go `usbmuxd` 감지, Windows 휴대용 장치 (WPD/MTP `DCIM`), macOS/Linux `libimobiledevice` (`afcclient`), Linux GVFS AFC 마운트 지원 (iPhone 원본은 읽기 전용이며 절대 삭제되지 않습니다).
     - **Android 휴대폰**: Windows MTP/WPD, 전 플랫폼 `adb` (`DCIM` / `Pictures` / `Movies`), Linux GVFS MTP 마운트 및 외장 SD 카드 지원.
   - **LAN QR 무선 전송**: 내장 QR 코드 및 다국어 모바일 업로드 웹 페이지 제공. 업로드 전 썸네일 대기 목록·개별 제거, 언어 전환, PC 정리 완료 영수증 표시를 지원합니다.

2. **정확한 촬영 날짜 추출 (순수 Go 메타데이터 파서)**
   - **사진**: JPEG EXIF, iPhone `.HEIC/.HEIF/.AVIF` 내장 EXIF, PNG `eXIf`/`tIME`, WebP EXIF, RAW/TIFF/DNG EXIF 파싱.
   - **동영상**: QuickTime Metadata (`com.apple.quicktime.creationdate`, 시간대 유지), `udta`, MP4/MOV `mvhd` 파싱.
   - **스마트 폴백**: 메타데이터가 없는 경우 파일명 날짜(`IMG_20261126_094101.jpg` 등) 또는 OS 파일 생성 시간(macOS / Windows / Linux `statx` `BirthTime`) 및 수정 시간을 사용합니다.

3. **연/월 폴더 분류, 중복 제거 및 안전한 삭제**
   - 대상 폴더 아래 **`<연도>/<월>`** 하위 폴더(예: `2026/01`, `2026/11`)를 자동 생성합니다.
   - 월별 폴더 내 촬영 시간순으로 정렬하며 두 가지 이름 형식을 지원합니다:
     - **년월일시분초 + 순번**: `20261126094101001.jpg` (같은 초는 `001`부터 증가)
     - **년월일 + 순번**: `20261126001.jpg` (같은 날 시간순으로 `001`부터 증가)
   - **복사(기본) / 이동**, **SHA-256 중복 건너뛰기**, **증분 가져오기 순번 이어받기**, **Apple Live Photo (`HEIC + MOV`) 페어링** 지원.
   - 선택 옵션으로 **정리 완료 후 기기 원본 삭제** 지원 (확인 대화상자 포함 · Android ADB 및 SD 카드만 지원, iPhone 삭제 불가).

4. **내장 미디어 미리보기 및 작은 화면 적응형 레이아웃**
   - 사진(EXIF 자동 회전, macOS `sips` / Linux `heif-convert` / ImageMagick 보조)과 하드웨어 가속 동영상 재생을 지원하며, 상하 드래그 구분선으로 미리보기 영역 크기를 자유롭게 조절할 수 있습니다.
   - 왼쪽 설정 패널 경계에 **마우스를 올리면 나타나는 삼각형 접기/펼치기 핸들**을 제공합니다. 13인치 노트북 등 공간이 부족한 환경에서는 **하나의 재사용 가능한 미리보기 팝업 창**으로 열리며, 다른 파일 선택 시 같은 창이 즉시 업데이트됩니다.

5. **8개 언어 다국어 지원**
   - **简体中文, 繁體中文, English, 日本語, 한국어, Español, Français, Deutsch** 지원 (데스크톱 및 모바일 업로드 페이지 모두 즉시 전환 가능).

## 개발 및 빌드 명령어

```bash
# 개발 모드 (실시간 리로드)
go tool mygo dev

# 다국어 카탈로그 검사 및 locales 코드 생성
go tool mygo i18n check && go tool mygo generate

# 정적 분석
go tool mygo vet .

# 전체 단위 테스트 및 헤드리스 UI 테스트 실행
CGO_ENABLED=0 go test ./...

# macOS (Universal), Windows (x64), Linux (amd64 / arm64) 크로스 빌드
go tool mygo build -platform darwin/universal,windows/amd64,linux/amd64,linux/arm64
```

### Linux 안내
- 순수 Go 네이티브 GPU UI (`linux.webview = false`)를 사용하여 GTK3만으로 동작하며 WebKitGTK가 필요하지 않습니다.
- `.deb`, `.rpm`, `PKGBUILD` (Arch Linux), `.tar.gz` + `install.sh` 패키지를 자동 생성합니다.
