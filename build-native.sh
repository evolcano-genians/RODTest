#!/bin/bash

echo "========================================"
echo "ROD Analyzer 네이티브 빌드"
echo "========================================"
echo ""

# 현재 OS 감지
OS=$(uname -s)
ARCH=$(uname -m)

echo "🖥️  감지된 시스템: $OS ($ARCH)"
echo ""

# 빌드 디렉토리 생성
BUILD_DIR="builds"
mkdir -p "$BUILD_DIR"

# OS별 출력 파일명 설정
case "$OS" in
    Darwin)
        if [ "$ARCH" = "arm64" ]; then
            OUTPUT="$BUILD_DIR/rod-analyzer-macos-m1"
            PLATFORM="macOS (Apple Silicon)"
        else
            OUTPUT="$BUILD_DIR/rod-analyzer-macos-intel"
            PLATFORM="macOS (Intel)"
        fi
        ;;
    Linux)
        if [ "$ARCH" = "aarch64" ] || [ "$ARCH" = "arm64" ]; then
            OUTPUT="$BUILD_DIR/rod-analyzer-linux-arm64"
            PLATFORM="Linux (ARM64)"
        else
            OUTPUT="$BUILD_DIR/rod-analyzer-linux-amd64"
            PLATFORM="Linux (AMD64)"
        fi
        ;;
    MINGW* | MSYS* | CYGWIN*)
        OUTPUT="$BUILD_DIR/rod-analyzer-windows.exe"
        PLATFORM="Windows"
        ;;
    *)
        echo "❌ 지원하지 않는 운영체제: $OS"
        exit 1
        ;;
esac

echo "🔨 빌드 시작: $PLATFORM"
echo "📦 출력 파일: $OUTPUT"
echo ""

# Go 빌드
go build -o "$OUTPUT" .

if [ $? -eq 0 ]; then
    echo ""
    echo "========================================"
    echo "✅ 빌드 성공!"
    echo "========================================"
    echo ""
    ls -lh "$OUTPUT"
    echo ""
    echo "💡 실행 방법:"
    echo "   $OUTPUT"
    echo ""
else
    echo ""
    echo "========================================"
    echo "❌ 빌드 실패!"
    echo "========================================"
    echo ""
    echo "문제 해결:"
    echo "1. Go가 설치되어 있는지 확인: go version"
    echo "2. 의존성 다운로드: go mod download"
    echo "3. CGO 요구사항 확인 (Fyne GUI)"
    echo ""
    exit 1
fi
