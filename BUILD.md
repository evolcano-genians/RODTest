# 크로스 플랫폼 빌드 가이드

ROD Analyzer를 다양한 플랫폼에서 빌드하는 방법을 설명합니다.

## 목차
- [빠른 시작](#빠른-시작)
- [방법 1: 네이티브 빌드 (권장)](#방법-1-네이티브-빌드-권장)
- [방법 2: fyne-cross (크로스 컴파일)](#방법-2-fyne-cross-크로스-컴파일)
- [지원 플랫폼](#지원-플랫폼)
- [의존성](#의존성)
- [문제 해결](#문제-해결)

---

## 중요: Fyne GUI 앱의 크로스 컴파일

⚠️ **ROD Analyzer는 Fyne GUI 프레임워크를 사용하므로, OpenGL/CGO 의존성이 있습니다.**

이로 인해:
- ❌ 일반적인 `GOOS=linux go build` 방식으로는 크로스 컴파일이 불가능합니다
- ✅ **네이티브 빌드** (해당 OS에서 직접 빌드) 또는
- ✅ **fyne-cross** (Docker 기반 크로스 컴파일 도구) 사용이 필요합니다

---

## 빠른 시작

### 방법 1: 네이티브 빌드 (가장 간단)

현재 운영체제에서 바로 실행 가능한 바이너리를 빌드합니다.

#### macOS / Linux

```bash
# 자동 빌드 (현재 OS/아키텍처 자동 감지)
./build-native.sh

# 빌드된 파일 확인
ls -lh builds/
```

#### Windows

```cmd
# PowerShell 또는 CMD
go build -o builds\rod-analyzer-windows.exe .
```

### 방법 2: fyne-cross (모든 플랫폼 동시 빌드)

Docker를 사용하여 한 번에 모든 플랫폼용 빌드를 생성합니다.

```bash
# 1. fyne-cross 설치 (최초 1회)
go install github.com/fyne-io/fyne-cross@latest

# 2. Docker Desktop 실행 확인

# 3. 크로스 컴파일 실행
./build-fyne-cross.sh
```

---

## 방법 1: 네이티브 빌드 (권장)

각 운영체제에서 해당 OS용 바이너리를 직접 빌드하는 방법입니다.

### macOS (Intel / Apple Silicon)

```bash
# 자동 빌드 (아키텍처 자동 감지)
./build-native.sh

# 또는 수동 빌드
go build -o rod-analyzer .
```

### Linux (Ubuntu, Debian, Fedora 등)

```bash
# 자동 빌드
./build-native.sh

# 또는 수동 빌드
go build -o rod-analyzer .

# CGO 요구사항 (Ubuntu/Debian)
sudo apt-get install libgl1-mesa-dev xorg-dev
```

### Windows

```cmd
REM PowerShell 또는 CMD에서
go build -o rod-analyzer.exe .

REM 또는 빌드 스크립트 실행
build-native.bat
```

---

## 방법 2: fyne-cross (크로스 컴파일)

Docker를 사용하여 한 머신에서 모든 플랫폼용 빌드를 생성합니다.

### 사전 요구사항

1. **fyne-cross 설치**
   ```bash
   go install github.com/fyne-io/fyne-cross@latest
   ```

2. **Docker Desktop 설치 및 실행**
   - macOS: https://www.docker.com/products/docker-desktop
   - Windows: https://www.docker.com/products/docker-desktop
   - Linux: `sudo apt-get install docker.io` 또는 `sudo yum install docker`

### 특정 플랫폼만 빌드

#### Linux 빌드 (AMD64 + ARM64)

```bash
fyne-cross linux -arch=amd64,arm64 .
```

#### macOS 빌드 (Intel + Apple Silicon)

```bash
fyne-cross darwin -arch=amd64,arm64 .
```

#### Windows 빌드

```bash
fyne-cross windows -arch=amd64 .
```

### 모든 플랫폼 동시 빌드

```bash
# 대화형 스크립트
./build-fyne-cross.sh

# 또는 직접 실행
fyne-cross linux darwin windows
```

빌드 결과는 `fyne-cross/bin/` 디렉토리에 생성됩니다.

---

## 지원 플랫폼

| 플랫폼 | 아키텍처 | 파일명 | 비고 |
|--------|----------|--------|------|
| Linux | AMD64 | `rod-analyzer-linux-amd64` | Ubuntu, Debian, Fedora 등 |
| Linux | ARM64 | `rod-analyzer-linux-arm64` | Raspberry Pi 4/5, ARM 서버 |
| macOS | AMD64 | `rod-analyzer-darwin-amd64` | Intel Mac |
| macOS | ARM64 | `rod-analyzer-darwin-arm64` | M1/M2/M3 Mac |
| Windows | AMD64 | `rod-analyzer-windows-amd64.exe` | Windows 10/11 64비트 |
| Windows | ARM64 | `rod-analyzer-windows-arm64.exe` | Surface Pro X 등 |

---

## 의존성

### 빌드 시 필요한 것

1. **Go 1.21 이상**
   ```bash
   go version
   ```

2. **필요한 Go 모듈**
   ```bash
   go mod download
   go mod tidy
   ```

### 실행 시 필요한 것

플랫폼별로 Chrome/Chromium이 설치되어 있어야 합니다:

- **macOS**: `/Applications/Google Chrome.app`
- **Windows**: `C:\Program Files\Google\Chrome\Application\chrome.exe`
- **Linux**: `/usr/bin/google-chrome` 또는 `/usr/bin/chromium`

---

## 실행 방법

### macOS / Linux

```bash
# 실행 권한 부여 (최초 1회)
chmod +x builds/rod-analyzer-linux-amd64

# 실행
./builds/rod-analyzer-linux-amd64
```

### Windows

```cmd
# CMD 또는 PowerShell에서
builds\rod-analyzer-windows-amd64.exe
```

또는 탐색기에서 더블클릭

---

## 빌드 최적화

### 바이너리 크기 줄이기

```bash
# UPX 압축 (선택사항)
go build -ldflags="-s -w" -o rod-analyzer
upx --best rod-analyzer
```

### 빌드 태그 사용

```bash
# CGO 비활성화 (순수 Go 빌드)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o rod-analyzer
```

---

## 문제 해결

### Q: "permission denied" 오류

**A:** 실행 권한 부여:
```bash
chmod +x rod-analyzer-*
```

### Q: macOS에서 "damaged and can't be opened" 오류

**A:** Gatekeeper 우회:
```bash
xattr -cr rod-analyzer-darwin-*
```

또는
```bash
sudo spctl --master-disable
```

### Q: Linux에서 GUI가 실행되지 않음

**A:** X11 디스플레이 환경 필요:
```bash
# X11 설치 (Ubuntu/Debian)
sudo apt-get install xorg

# WSL에서는 XServer 필요 (VcXsrv 등)
export DISPLAY=:0
```

### Q: Windows에서 "VCRUNTIME140.dll이 없습니다" 오류

**A:** Visual C++ Redistributable 설치:
- [Microsoft Visual C++ 재배포 패키지](https://learn.microsoft.com/ko-kr/cpp/windows/latest-supported-vc-redist)

### Q: 크로스 컴파일 시 CGO 오류

**A:** CGO 비활성화:
```bash
CGO_ENABLED=0 go build
```

---

## 배포용 아카이브 생성

### macOS / Linux

```bash
# tar.gz 생성
cd builds
tar -czf rod-analyzer-linux-amd64.tar.gz rod-analyzer-linux-amd64
tar -czf rod-analyzer-darwin-arm64.tar.gz rod-analyzer-darwin-arm64
```

### Windows

```cmd
# ZIP 생성 (PowerShell)
Compress-Archive -Path builds\rod-analyzer-windows-amd64.exe -DestinationPath builds\rod-analyzer-windows-amd64.zip
```

---

## 자동화된 릴리스 (GitHub Actions 예제)

`.github/workflows/release.yml`:

```yaml
name: Release

on:
  push:
    tags:
      - 'v*'

jobs:
  build:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3

      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.21'

      - name: Build
        run: ./build.sh

      - name: Create Release
        uses: softprops/action-gh-release@v1
        with:
          files: builds/*
```

---

## 추가 정보

- 프로젝트 홈: [RODTest](.)
- 사용법: [프로필_모드_사용법.md](프로필_모드_사용법.md)
- 버그 제보: GitHub Issues

---

**빌드에 성공하셨나요?** 🎉

다음 단계:
1. `./rod-analyzer-[platform]` 실행
2. Chrome 원격 디버깅 모드 활성화
3. URL 입력 후 분석 시작!
