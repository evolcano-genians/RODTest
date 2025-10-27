#!/bin/bash

echo "========================================"
echo "ROD Analyzer 크로스 플랫폼 빌드"
echo "========================================"
echo ""

# 빌드 디렉토리 생성
BUILD_DIR="builds"
mkdir -p "$BUILD_DIR"

# 버전 정보 (선택사항)
VERSION="1.0.0"
APP_NAME="rod-analyzer"

echo "📦 빌드 시작..."
echo ""

# 1. Linux AMD64
echo "🐧 Linux (AMD64) 빌드 중..."
GOOS=linux GOARCH=amd64 go build -o "$BUILD_DIR/${APP_NAME}-linux-amd64" .
if [ $? -eq 0 ]; then
    echo "   ✅ $BUILD_DIR/${APP_NAME}-linux-amd64"
else
    echo "   ❌ Linux AMD64 빌드 실패"
fi
echo ""

# 2. Linux ARM64 (Raspberry Pi 등)
echo "🐧 Linux (ARM64) 빌드 중..."
GOOS=linux GOARCH=arm64 go build -o "$BUILD_DIR/${APP_NAME}-linux-arm64" .
if [ $? -eq 0 ]; then
    echo "   ✅ $BUILD_DIR/${APP_NAME}-linux-arm64"
else
    echo "   ❌ Linux ARM64 빌드 실패"
fi
echo ""

# 3. macOS Intel (AMD64)
echo "🍎 macOS (Intel) 빌드 중..."
GOOS=darwin GOARCH=amd64 go build -o "$BUILD_DIR/${APP_NAME}-darwin-amd64" .
if [ $? -eq 0 ]; then
    echo "   ✅ $BUILD_DIR/${APP_NAME}-darwin-amd64"
else
    echo "   ❌ macOS Intel 빌드 실패"
fi
echo ""

# 4. macOS Apple Silicon (ARM64)
echo "🍎 macOS (Apple Silicon) 빌드 중..."
GOOS=darwin GOARCH=arm64 go build -o "$BUILD_DIR/${APP_NAME}-darwin-arm64" .
if [ $? -eq 0 ]; then
    echo "   ✅ $BUILD_DIR/${APP_NAME}-darwin-arm64"
else
    echo "   ❌ macOS ARM64 빌드 실패"
fi
echo ""

# 5. Windows AMD64
echo "🪟 Windows (AMD64) 빌드 중..."
GOOS=windows GOARCH=amd64 go build -o "$BUILD_DIR/${APP_NAME}-windows-amd64.exe" .
if [ $? -eq 0 ]; then
    echo "   ✅ $BUILD_DIR/${APP_NAME}-windows-amd64.exe"
else
    echo "   ❌ Windows AMD64 빌드 실패"
fi
echo ""

# 6. Windows ARM64 (Windows on ARM)
echo "🪟 Windows (ARM64) 빌드 중..."
GOOS=windows GOARCH=arm64 go build -o "$BUILD_DIR/${APP_NAME}-windows-arm64.exe" .
if [ $? -eq 0 ]; then
    echo "   ✅ $BUILD_DIR/${APP_NAME}-windows-arm64.exe"
else
    echo "   ❌ Windows ARM64 빌드 실패"
fi
echo ""

echo "========================================"
echo "✅ 빌드 완료!"
echo "========================================"
echo ""
echo "📁 빌드된 파일 목록:"
ls -lh "$BUILD_DIR"
echo ""
echo "💡 사용 방법:"
echo "   Linux:   ./${APP_NAME}-linux-amd64"
echo "   macOS:   ./${APP_NAME}-darwin-amd64 (Intel) 또는 ./${APP_NAME}-darwin-arm64 (M1/M2)"
echo "   Windows: ${APP_NAME}-windows-amd64.exe"
echo ""
