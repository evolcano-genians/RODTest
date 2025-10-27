#!/bin/bash

echo "========================================"
echo "ROD Analyzer 크로스 플랫폼 빌드"
echo "(fyne-cross 사용)"
echo "========================================"
echo ""

# fyne-cross 설치 확인
if ! command -v fyne-cross &> /dev/null; then
    echo "⚠️  fyne-cross가 설치되어 있지 않습니다."
    echo ""
    echo "설치 방법:"
    echo "  go install github.com/fyne-io/fyne-cross@latest"
    echo ""
    echo "Docker도 필요합니다:"
    echo "  macOS: https://www.docker.com/products/docker-desktop"
    echo "  Linux: sudo apt-get install docker.io"
    echo ""
    exit 1
fi

# Docker 실행 확인
if ! docker info &> /dev/null; then
    echo "❌ Docker가 실행되고 있지 않습니다."
    echo ""
    echo "Docker Desktop을 실행한 후 다시 시도해주세요."
    echo ""
    exit 1
fi

echo "✅ fyne-cross 설치 확인됨"
echo "✅ Docker 실행 중"
echo ""

APP_NAME="ROD Analyzer"
OUTPUT_DIR="fyne-cross/bin"

echo "📦 크로스 컴파일 시작..."
echo ""

# 빌드할 플랫폼 선택
read -p "모든 플랫폼 빌드? (y/n, 기본: y): " BUILD_ALL
BUILD_ALL=${BUILD_ALL:-y}

if [[ "$BUILD_ALL" == "y" ]]; then
    PLATFORMS=("linux" "darwin" "windows")
else
    echo "빌드할 플랫폼을 선택하세요:"
    echo "1) Linux"
    echo "2) macOS"
    echo "3) Windows"
    read -p "번호 입력 (예: 1 2 3): " SELECTIONS

    PLATFORMS=()
    for SEL in $SELECTIONS; do
        case $SEL in
            1) PLATFORMS+=("linux") ;;
            2) PLATFORMS+=("darwin") ;;
            3) PLATFORMS+=("windows") ;;
        esac
    done
fi

# 각 플랫폼별로 빌드
for PLATFORM in "${PLATFORMS[@]}"; do
    echo "━━━━━━━━━━━━━━━━━━━━━━━━"
    case $PLATFORM in
        linux)
            echo "🐧 Linux 빌드 중..."
            fyne-cross linux -arch=amd64,arm64 .
            ;;
        darwin)
            echo "🍎 macOS 빌드 중..."
            fyne-cross darwin -arch=amd64,arm64 .
            ;;
        windows)
            echo "🪟 Windows 빌드 중..."
            fyne-cross windows -arch=amd64 .
            ;;
    esac

    if [ $? -eq 0 ]; then
        echo "   ✅ $PLATFORM 빌드 성공"
    else
        echo "   ❌ $PLATFORM 빌드 실패"
    fi
    echo ""
done

echo "========================================"
echo "✅ 빌드 완료!"
echo "========================================"
echo ""
echo "📁 빌드된 파일 위치: $OUTPUT_DIR"
echo ""

# 빌드된 파일 목록 표시
if [ -d "$OUTPUT_DIR" ]; then
    find "$OUTPUT_DIR" -type f -exec ls -lh {} \;
else
    echo "⚠️  빌드 디렉토리를 찾을 수 없습니다."
fi

echo ""
echo "💡 사용 방법:"
echo "   Linux:   ./$OUTPUT_DIR/linux-amd64/rod-analyzer"
echo "   macOS:   ./$OUTPUT_DIR/darwin-arm64/rod-analyzer.app"
echo "   Windows: $OUTPUT_DIR/windows-amd64/rod-analyzer.exe"
echo ""
