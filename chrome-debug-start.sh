#!/bin/bash

echo "======================================"
echo "Chrome 원격 디버깅 자동 실행 스크립트"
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
echo "   ✓ 대기 완료"
echo ""

# 3. 포트 9222가 사용 중인지 확인
echo "3단계: 포트 9222 상태 확인 중..."
if lsof -i :9222 >/dev/null 2>&1; then
    echo "   ⚠️  포트 9222가 이미 사용 중입니다!"
    echo "   사용 중인 프로세스:"
    lsof -i :9222
    echo ""
    echo "   포트를 강제로 해제하려면 위 PID를 확인하고:"
    echo "   kill -9 [PID]"
    exit 1
else
    echo "   ✓ 포트 9222 사용 가능"
fi
echo ""

# 4. Chrome을 원격 디버깅 모드로 실행
echo "4단계: Chrome을 원격 디버깅 모드로 실행 중..."
"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome" \
    --remote-debugging-port=9222 \
    --new-window \
    >/dev/null 2>&1 &

CHROME_PID=$!
echo "   ✓ Chrome 실행 (PID: $CHROME_PID)"
echo ""

# 5. 포트가 열릴 때까지 대기 (최대 20초)
echo "5단계: 원격 디버깅 포트 준비 대기 중..."
for i in {1..20}; do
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
        echo "다음 단계:"
        echo "1. Chrome에서 원하는 사이트에 로그인"
        echo "2. 분석기에서 '원격 디버깅 모드' 체크"
        echo "3. URL 입력 후 [분석 시작] 클릭"
        echo ""
        exit 0
    fi
    echo "   대기 중... (${i}/20초)"
    sleep 1
done

# 20초 후에도 포트가 안 열렸으면 실패
echo ""
echo "❌ 타임아웃: 20초 동안 포트가 열리지 않았습니다."
echo ""
echo "Chrome 프로세스 확인:"
ps aux | grep "Google Chrome" | grep -v grep
echo ""
echo "문제 해결:"
echo "1. Chrome을 수동으로 완전 종료 (Cmd+Q)"
echo "2. 이 스크립트를 다시 실행"
echo ""

exit 1
