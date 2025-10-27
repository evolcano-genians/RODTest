#!/bin/bash

echo "======================================"
echo "Chrome 원격 디버깅 v2 (임시 프로파일)"
echo "======================================"
echo ""

# 1. 기존 Chrome 완전 종료
echo "1단계: 기존 Chrome 종료 중..."
killall -9 "Google Chrome" 2>/dev/null
killall -9 "Google Chrome Helper" 2>/dev/null
pkill -9 -f "Google Chrome" 2>/dev/null
echo "   ✓ Chrome 프로세스 종료 완료"
echo ""

# 2. 종료 확인을 위해 대기
echo "2단계: Chrome 완전 종료 대기 중... (3초)"
sleep 3

# 포트 확인
if lsof -i :9222 >/dev/null 2>&1; then
    echo "   ⚠️  포트 9222가 여전히 사용 중!"
    lsof -i :9222
    exit 1
fi
echo "   ✓ 포트 9222 사용 가능"
echo ""

# 3. 임시 사용자 데이터 디렉토리 생성
TEMP_DIR="/tmp/chrome-remote-debug-$$"
echo "3단계: 임시 프로파일 디렉토리 생성..."
mkdir -p "$TEMP_DIR"
echo "   ✓ 임시 디렉토리: $TEMP_DIR"
echo ""

# 4. Chrome을 원격 디버깅 모드로 실행 (임시 프로파일 사용)
echo "4단계: Chrome을 원격 디버깅 모드로 실행 중..."
echo "   (임시 프로파일 사용 - 로그인 정보 없음)"
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    --remote-debugging-port=9222 \
    --user-data-dir="$TEMP_DIR" \
    --no-first-run \
    --no-default-browser-check \
    about:blank \
    >/tmp/chrome-debug-output.log 2>&1 &

CHROME_PID=$!
echo "   ✓ Chrome 실행 (PID: $CHROME_PID)"
echo ""

# 5. 포트가 열릴 때까지 대기 (최대 30초)
echo "5단계: 원격 디버깅 포트 준비 대기 중..."
for i in {1..30}; do
    if lsof -i :9222 >/dev/null 2>&1; then
        echo "   ✓ 포트 9222가 준비되었습니다! (${i}초 소요)"
        echo ""
        echo "======================================"
        echo "✅ Chrome 원격 디버깅 준비 완료!"
        echo "======================================"
        echo ""
        echo "포트 상세 정보:"
        lsof -i :9222
        echo ""
        echo "⚠️  주의사항:"
        echo "   - 임시 프로파일로 실행되었습니다"
        echo "   - 로그인 정보가 없으므로 사이트에 다시 로그인해야 합니다"
        echo "   - Chrome을 종료하면 임시 프로파일이 삭제됩니다"
        echo ""
        echo "다음 단계:"
        echo "1. Chrome에서 원하는 사이트에 로그인"
        echo "2. 분석기에서 '원격 디버깅 모드' 체크"
        echo "3. URL 입력 후 [분석 시작] 클릭"
        echo ""
        echo "Chrome 출력 로그: /tmp/chrome-debug-output.log"
        echo ""
        exit 0
    fi

    # 프로세스가 죽었는지 확인
    if ! kill -0 $CHROME_PID 2>/dev/null; then
        echo ""
        echo "❌ Chrome 프로세스가 종료되었습니다!"
        echo ""
        echo "Chrome 출력 로그:"
        cat /tmp/chrome-debug-output.log
        echo ""
        exit 1
    fi

    echo "   대기 중... (${i}/30초)"
    sleep 1
done

# 30초 후에도 포트가 안 열렸으면 실패
echo ""
echo "❌ 타임아웃: 30초 동안 포트가 열리지 않았습니다."
echo ""
echo "Chrome 출력 로그:"
cat /tmp/chrome-debug-output.log
echo ""
echo "포트 확인:"
lsof -i :9222
echo ""
echo "netstat 확인:"
netstat -an | grep 9222
echo ""

exit 1
