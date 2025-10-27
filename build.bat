@echo off
chcp 65001 >nul
echo ========================================
echo ROD Analyzer 크로스 플랫폼 빌드
echo ========================================
echo.

REM 빌드 디렉토리 생성
set BUILD_DIR=builds
if not exist "%BUILD_DIR%" mkdir "%BUILD_DIR%"

set APP_NAME=rod-analyzer

echo 📦 빌드 시작...
echo.

REM 1. Linux AMD64
echo 🐧 Linux (AMD64) 빌드 중...
set GOOS=linux
set GOARCH=amd64
go build -o "%BUILD_DIR%\%APP_NAME%-linux-amd64" .
if %ERRORLEVEL% EQU 0 (
    echo    ✅ %BUILD_DIR%\%APP_NAME%-linux-amd64
) else (
    echo    ❌ Linux AMD64 빌드 실패
)
echo.

REM 2. Linux ARM64
echo 🐧 Linux (ARM64) 빌드 중...
set GOOS=linux
set GOARCH=arm64
go build -o "%BUILD_DIR%\%APP_NAME%-linux-arm64" .
if %ERRORLEVEL% EQU 0 (
    echo    ✅ %BUILD_DIR%\%APP_NAME%-linux-arm64
) else (
    echo    ❌ Linux ARM64 빌드 실패
)
echo.

REM 3. macOS Intel
echo 🍎 macOS (Intel) 빌드 중...
set GOOS=darwin
set GOARCH=amd64
go build -o "%BUILD_DIR%\%APP_NAME%-darwin-amd64" .
if %ERRORLEVEL% EQU 0 (
    echo    ✅ %BUILD_DIR%\%APP_NAME%-darwin-amd64
) else (
    echo    ❌ macOS Intel 빌드 실패
)
echo.

REM 4. macOS Apple Silicon
echo 🍎 macOS (Apple Silicon) 빌드 중...
set GOOS=darwin
set GOARCH=arm64
go build -o "%BUILD_DIR%\%APP_NAME%-darwin-arm64" .
if %ERRORLEVEL% EQU 0 (
    echo    ✅ %BUILD_DIR%\%APP_NAME%-darwin-arm64
) else (
    echo    ❌ macOS ARM64 빌드 실패
)
echo.

REM 5. Windows AMD64
echo 🪟 Windows (AMD64) 빌드 중...
set GOOS=windows
set GOARCH=amd64
go build -o "%BUILD_DIR%\%APP_NAME%-windows-amd64.exe" .
if %ERRORLEVEL% EQU 0 (
    echo    ✅ %BUILD_DIR%\%APP_NAME%-windows-amd64.exe
) else (
    echo    ❌ Windows AMD64 빌드 실패
)
echo.

REM 6. Windows ARM64
echo 🪟 Windows (ARM64) 빌드 중...
set GOOS=windows
set GOARCH=arm64
go build -o "%BUILD_DIR%\%APP_NAME%-windows-arm64.exe" .
if %ERRORLEVEL% EQU 0 (
    echo    ✅ %BUILD_DIR%\%APP_NAME%-windows-arm64.exe
) else (
    echo    ❌ Windows ARM64 빌드 실패
)
echo.

echo ========================================
echo ✅ 빌드 완료!
echo ========================================
echo.
echo 📁 빌드된 파일 목록:
dir /B "%BUILD_DIR%"
echo.
echo 💡 사용 방법:
echo    Linux:   ./%APP_NAME%-linux-amd64
echo    macOS:   ./%APP_NAME%-darwin-amd64 (Intel) 또는 ./%APP_NAME%-darwin-arm64 (M1/M2)
echo    Windows: %APP_NAME%-windows-amd64.exe
echo.

pause
