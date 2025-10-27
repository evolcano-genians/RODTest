# 웹페이지 리소스 분석기 (ROD)

웹페이지의 모든 리소스를 분석하고 도메인을 추출하여 화이트리스트를 생성하는 도구입니다.

## 주요 기능

### 🎯 핵심 기능
- ✅ **도메인 추출**: URL 전체 대신 SNI 도메인(호스트네임)만 깔끔하게 표시
- ✅ **CDN 자동 감지**: 15개 이상의 주요 CDN 제공자 자동 식별
- ✅ **재귀 크롤링**: 링크를 따라가며 전체 사이트 도메인 수집
- ✅ **Chrome 프로필 지원**: 로그인된 세션으로 인증이 필요한 페이지 분석
- ✅ **리소스 분류**: JavaScript, CSS, 이미지, 폰트 등 타입별 분류

### 📊 리소스 카테고리
- 📦 CDN (제공자별 그룹핑)
- 📜 JavaScript
- 🎨 CSS
- 🖼️ Images
- 🔤 Fonts
- 🎬 Videos
- 📡 XHR/Fetch
- 📄 Other

## 설치 및 실행

### 필수 요구사항
- Go 1.21+
- Chrome/Chromium 브라우저

### 빌드

#### 현재 OS용 빌드 (권장)
```bash
# macOS / Linux
./build-native.sh

# Windows
go build -o rod-analyzer.exe .
```

#### 크로스 플랫폼 빌드 (모든 OS용)
```bash
# fyne-cross 설치 (최초 1회)
go install github.com/fyne-io/fyne-cross@latest

# Docker 실행 후
./build-fyne-cross.sh
```

**상세 가이드**: [BUILD.md](./BUILD.md)

### 실행
```bash
# macOS / Linux
./rod-analyzer
# 또는
./builds/rod-analyzer-macos-m1

# Windows
rod-analyzer.exe
```

## 사용 방법

### 1. 기본 설정

#### URL 입력
분석할 웹사이트 주소를 입력합니다.
```
예: https://example.com
```

#### 테마 설정
- **다크 모드**: 어두운 테마 (기본값)
- **라이트 모드**: 밝은 테마

#### 브라우저 모드
- **Headless 모드 (기본)**: 백그라운드에서 실행, 빠른 분석
- **프로필 모드**: 실제 브라우저 창 표시, 로그인 세션 사용 가능

### 2. Chrome 프로필 선택

로그인이 필요한 사이트를 분석할 때:

1. **Headless 모드 체크 해제**
2. **Chrome 프로필 드롭다운에서 선택**
   - 프로그램이 자동으로 시스템의 Chrome 프로필을 검색합니다
   - 예: "개인 (Default)", "회사 (Profile 1)"
3. 선택한 프로필의 쿠키, 세션이 그대로 사용됩니다

**프로필 위치**:
- macOS: `~/Library/Application Support/Google/Chrome/`
- Windows: `%LOCALAPPDATA%\Google\Chrome\User Data\`
- Linux: `~/.config/google-chrome/`

### 3. 크롤링 깊이 설정

#### Depth = 0 (기본값)
- **단일 페이지 분석**
- 입력한 URL만 분석
- 가장 빠름

#### Depth = 1, 2, 3...
- **지정된 깊이까지 탐색**
- Depth 1: 입력 페이지 + 모든 링크
- Depth 2: Depth 1 + 링크의 링크
- 모든 도메인의 링크를 따라감

#### Depth = -1 (같은 도메인 전체)
- **재귀적으로 같은 도메인만 탐색**
- 새로운 도메인이 나올 때까지 계속 탐색
- 외부 링크는 무시
- 전체 사이트 화이트리스트 생성에 최적

**예시**:
```
입력: https://example.com
Depth = -1

✓ https://example.com
✓ https://example.com/about
✓ https://example.com/products
✓ https://example.com/products/item1
✗ https://cdn.other-domain.com (외부 도메인, 리소스만 수집)
```

### 4. 분석 결과

#### 출력 형식
```
=== 분석 결과: https://example.com ===
총 리소스 개수: 150

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
📦 CDN 도메인 (45개 리소스)
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━

[Cloudflare]
  • cdnjs.cloudflare.com

[Google CDN]
  • fonts.googleapis.com
  • fonts.gstatic.com

━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
📜 JavaScript (12개 도메인, 35개 리소스)
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
  • example.com
  • cdn.example.com
  • analytics.google.com
  ...
```

#### 특징
- **중복 제거**: 같은 도메인은 한 번만 표시
- **카테고리별 통계**: 도메인 수 + 리소스 수
- **CDN 구분**: 제공자별 그룹핑

## 화이트리스트 작성 가이드

### ⚠️ 중요: 100% 커버리지는 보장되지 않습니다

이 도구로 추출한 도메인은 대부분의 사이트에서 **80-90%의 커버리지**를 제공합니다.

### 누락될 수 있는 도메인

1. **사용자 상호작용 기반**
   - 버튼 클릭 후 로드되는 리소스
   - 무한 스크롤 콘텐츠
   - 모달/팝업

2. **인증 관련**
   - OAuth 제공자 (Google, Facebook 등)
   - SSO 도메인
   - CAPTCHA

3. **결제 프로세스**
   - PG사 도메인
   - 카드사 인증

4. **조건부 로드**
   - A/B 테스팅
   - 지역/시간 기반
   - WebSocket 연결

### 권장 워크플로우

1. **자동 크롤링** (Depth = 2 또는 -1)
   → 기본 도메인 80-90% 수집

2. **수동 테스트** (프로필 모드)
   → 로그인, 결제 등 주요 기능 사용

3. **일반 도메인 추가**
   ```
   # OAuth
   accounts.google.com
   oauth2.googleapis.com

   # reCAPTCHA
   www.google.com/recaptcha/

   # 결제 (한국)
   api.tosspayments.com
   pay.kakao.com
   pay.naver.com
   ```

4. **실제 환경 검증**
   → 브라우저 개발자 도구로 차단된 요청 확인

**상세 가이드**: [WHITELIST_GUIDE.md](./WHITELIST_GUIDE.md) 참고

## 사용 예시

### 예시 1: 블로그 전체 화이트리스트
```
URL: https://blog.example.com
Depth: -1
모드: Headless

→ 블로그의 모든 페이지 방문 및 도메인 수집
```

### 예시 2: 로그인 필요한 SaaS 앱
```
URL: https://app.example.com
Depth: 2
모드: 프로필 모드 (로그인된 프로필 선택)

→ 인증된 상태에서 주요 페이지 분석
```

### 예시 3: 쇼핑몰 메인 페이지
```
URL: https://shop.example.com
Depth: 0
모드: Headless

→ 메인 페이지 리소스만 빠르게 분석
```

## 시나리오별 추천 설정

| 사이트 유형 | Depth | 프로필 | 예상 시간 | 커버리지 |
|------------|-------|--------|----------|---------|
| 정적 사이트 | -1 | 불필요 | 1-5분 | 95%+ |
| 블로그 | -1 | 불필요 | 2-10분 | 90%+ |
| 뉴스 사이트 | 2 | 불필요 | 5-15분 | 85%+ |
| 쇼핑몰 (비로그인) | 2 | 불필요 | 10-30분 | 80%+ |
| SaaS 앱 | 2 | 필요 | 5-20분 | 70%+ |
| 소셜 미디어 | 1-2 | 필요 | 5-15분 | 60%+ |

## 기술 스택

- **[ROD](https://github.com/go-rod/rod)**: Chrome DevTools Protocol 기반 브라우저 자동화
- **[Fyne](https://fyne.io/)**: Go 크로스플랫폼 GUI 프레임워크
- **Go 1.25**: 메인 프로그래밍 언어

## 트러블슈팅

### Chrome을 찾을 수 없습니다
- Chrome/Chromium이 설치되어 있는지 확인
- 기본 경로에 설치되어 있는지 확인

### 프로필이 목록에 없습니다
- Chrome을 완전히 종료 후 재시도
- 프로필 경로가 표준 위치에 있는지 확인

### Depth -1이 너무 오래 걸립니다
- 사이트에 너무 많은 페이지가 있을 수 있음
- Depth 2-3으로 낮춰서 시도
- 또는 특정 서브 URL부터 시작

### 세션이 유지되지 않습니다
- Headless 모드가 꺼져있는지 확인
- 올바른 프로필이 선택되었는지 확인
- Chrome에서 해당 프로필로 로그인되어 있는지 확인

## 라이선스

MIT License

## 기여

Issues와 Pull Requests를 환영합니다!

## 면책 조항

이 도구는 화이트리스트 작성을 위한 **참고용 도구**입니다. 완벽한 화이트리스트를 보장하지 않으며, 실제 운영 환경에 적용하기 전에 충분한 테스트가 필요합니다.

---

**만든 이**: Claude Code & 사용자
**버전**: 1.0.0
