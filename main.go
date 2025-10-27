package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// ResourceInfo 리소스 정보를 저장하는 구조체
type ResourceInfo struct {
	URL          string
	Type         string
	ResourceType string // JS, CSS, Image, Font, XHR, etc.
	IsCDN        bool
	CDNProvider  string
}

// CrawlResult 크롤링 결과를 저장하는 구조체
type CrawlResult struct {
	AllResources []ResourceInfo
	VisitedURLs  map[string]bool
	FailedPages  int // 실패한 페이지 수
	mu           sync.Mutex
}

// ChromeProfile Chrome 프로필 정보
type ChromeProfile struct {
	Name           string // 프로필 표시 이름
	ProfileDir     string // 프로필 디렉토리 이름 (Default, Profile 1 등)
	UserDataDir    string // Chrome User Data 디렉토리 경로
}

// CommonService 일반적인 웹 서비스 도메인
type CommonService struct {
	Name    string
	Domains []string
	Enabled bool
}

// 전역 브라우저 인스턴스 (앱 종료 시 정리)
var (
	globalBrowser      *rod.Browser
	globalBrowserMu    sync.Mutex
	lastAnalysisResult []ResourceInfo
	lastAnalysisMu     sync.Mutex
	analysisCancel     context.CancelFunc
	analysisCancelMu   sync.Mutex
	isAnalyzing        bool
	isAnalyzingMu      sync.Mutex
)

// 일반적으로 사용되는 서비스 도메인 목록
var commonServices = []CommonService{
	{
		Name: "Google OAuth/로그인",
		Domains: []string{
			"accounts.google.com",
			"oauth2.googleapis.com",
			"www.googleapis.com",
		},
	},
	{
		Name: "Facebook 로그인",
		Domains: []string{
			"www.facebook.com",
			"graph.facebook.com",
			"connect.facebook.net",
		},
	},
	{
		Name: "카카오 로그인/결제",
		Domains: []string{
			"kauth.kakao.com",
			"pay.kakao.com",
			"developers.kakao.com",
		},
	},
	{
		Name: "네이버 로그인/결제",
		Domains: []string{
			"nid.naver.com",
			"pay.naver.com",
			"apis.naver.com",
		},
	},
	{
		Name: "Google reCAPTCHA",
		Domains: []string{
			"www.google.com/recaptcha/",
			"www.gstatic.com/recaptcha/",
		},
	},
	{
		Name: "토스페이먼츠",
		Domains: []string{
			"api.tosspayments.com",
			"pay.toss.im",
		},
	},
	{
		Name: "Stripe 결제",
		Domains: []string{
			"api.stripe.com",
			"js.stripe.com",
		},
	},
	{
		Name: "PayPal 결제",
		Domains: []string{
			"www.paypal.com",
			"www.paypalobjects.com",
		},
	},
	{
		Name: "Google Analytics",
		Domains: []string{
			"www.google-analytics.com",
			"analytics.google.com",
		},
	},
	{
		Name: "Google Tag Manager",
		Domains: []string{
			"www.googletagmanager.com",
			"tagmanager.google.com",
		},
	},
}

// PreferencesData Chrome Preferences 파일 구조
type PreferencesData struct {
	Profile struct {
		Name string `json:"name"`
	} `json:"profile"`
}

// getChromeUserDataDir Chrome 사용자 데이터 디렉토리 반환
func getChromeUserDataDir() string {
	var userDataDir string

	switch runtime.GOOS {
	case "darwin": // macOS
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		userDataDir = filepath.Join(homeDir, "Library", "Application Support", "Google", "Chrome")
	case "windows":
		userDataDir = filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "User Data")
	case "linux":
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		userDataDir = filepath.Join(homeDir, ".config", "google-chrome")
	default:
		return ""
	}

	return userDataDir
}

// waitForChromeDevTools Chrome DevTools Protocol이 준비될 때까지 대기
func waitForChromeDevTools(port string, timeout int, updateFunc func(string)) bool {
	deadline := time.Now().Add(time.Duration(timeout) * time.Second)
	client := &http.Client{Timeout: 2 * time.Second}

	attempts := 0
	for time.Now().Before(deadline) {
		attempts++
		// HTTP 엔드포인트 확인
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%s/json/version", port))
		if err == nil && resp.StatusCode == 200 {
			resp.Body.Close()
			updateFunc(fmt.Sprintf("✅ DevTools Protocol 준비 완료! (%d번째 시도)", attempts))

			// /json/list도 확인하여 사용 가능한 페이지 확인
			listResp, listErr := client.Get(fmt.Sprintf("http://127.0.0.1:%s/json/list", port))
			if listErr == nil {
				body, _ := ioutil.ReadAll(listResp.Body)
				listResp.Body.Close()
				updateFunc(fmt.Sprintf("사용 가능한 타겟: %d바이트", len(body)))
			}

			return true
		}
		if resp != nil {
			resp.Body.Close()
		}

		if attempts%5 == 0 {
			updateFunc(fmt.Sprintf("DevTools 대기 중... (%d초 경과)", attempts))
		}

		time.Sleep(1 * time.Second)
	}
	updateFunc(fmt.Sprintf("❌ DevTools 타임아웃 (%d초, %d번 시도)", timeout, attempts))
	return false
}

// waitForPort 포트가 준비될 때까지 대기 (최대 timeout초)
func waitForPort(port string, timeout int) bool {
	deadline := time.Now().Add(time.Duration(timeout) * time.Second)

	for time.Now().Before(deadline) {
		// TCP 포트 체크
		address := fmt.Sprintf("127.0.0.1:%s", port)
		conn, err := net.DialTimeout("tcp", address, 2*time.Second)
		if err == nil {
			conn.Close()
			return true
		}
		time.Sleep(1 * time.Second)
	}
	return false
}

// launchChromeWithProfile Chrome을 사용자 프로파일로 원격 디버깅 모드로 실행
// chrome-debug-start-v2.sh의 로직을 완전히 구현
func launchChromeWithProfile(userDataDir string, profileDir string, debugPort string, updateFunc func(string)) error {
	chromePath := getChromeBinaryPath()
	if chromePath == "" {
		return fmt.Errorf("Chrome 실행 파일을 찾을 수 없습니다")
	}

	// 1. 기존 Chrome 프로세스 완전 종료
	updateFunc("1단계: 기존 Chrome 종료 중...")
	if runtime.GOOS == "darwin" {
		exec.Command("killall", "-9", "Google Chrome").Run()
		exec.Command("killall", "-9", "Google Chrome Helper").Run()
		exec.Command("pkill", "-9", "-f", "Google Chrome").Run()
	} else if runtime.GOOS == "windows" {
		exec.Command("taskkill", "/F", "/IM", "chrome.exe").Run()
	} else if runtime.GOOS == "linux" {
		exec.Command("killall", "-9", "google-chrome").Run()
		exec.Command("killall", "-9", "chrome").Run()
	}
	updateFunc("   ✓ Chrome 프로세스 종료 완료")

	// 2. 종료 확인을 위해 대기 (3초)
	updateFunc("2단계: Chrome 완전 종료 대기 중... (3초)")
	time.Sleep(3 * time.Second)

	// 포트 확인 (lsof 사용 - 스크립트와 동일)
	if runtime.GOOS == "darwin" {
		cmd := exec.Command("lsof", "-i", ":"+debugPort)
		output, err := cmd.CombinedOutput()
		if err == nil && len(output) > 0 {
			return fmt.Errorf("⚠️ 포트 %s가 여전히 사용 중입니다!\n\n%s\n\n수동으로 Chrome을 완전히 종료하고 다시 시도해주세요", debugPort, string(output))
		}
	}
	updateFunc(fmt.Sprintf("   ✓ 포트 %s 사용 가능", debugPort))

	// 3. 임시 프로파일 디렉토리 생성 (프로파일이 지정되지 않은 경우)
	var tempDir string
	if userDataDir == "" {
		// 스크립트와 동일: /tmp/chrome-remote-debug-{PID}
		tempDir = fmt.Sprintf("/tmp/chrome-remote-debug-%d", os.Getpid())
		updateFunc("3단계: 임시 프로파일 디렉토리 생성...")
		err := os.MkdirAll(tempDir, 0755)
		if err != nil {
			return fmt.Errorf("임시 디렉토리 생성 실패: %v", err)
		}
		updateFunc(fmt.Sprintf("   ✓ 임시 디렉토리: %s", tempDir))
		userDataDir = tempDir
	}

	// 4. Chrome 실행 인수 구성
	args := []string{
		fmt.Sprintf("--remote-debugging-port=%s", debugPort),
		fmt.Sprintf("--user-data-dir=%s", userDataDir),
		"--no-first-run",
		"--no-default-browser-check",
		"about:blank",
	}

	// 프로파일 디렉토리 지정 (선택된 경우)
	if profileDir != "" && profileDir != "Default" && tempDir == "" {
		args = append(args, fmt.Sprintf("--profile-directory=%s", profileDir))
		updateFunc(fmt.Sprintf("📁 프로파일: %s/%s", userDataDir, profileDir))
	} else if tempDir != "" {
		updateFunc("   (임시 프로파일 사용 - 로그인 정보 없음)")
	}

	// 5. Chrome을 원격 디버깅 모드로 실행
	updateFunc("4단계: Chrome을 원격 디버깅 모드로 실행 중...")

	cmd := exec.Command(chromePath, args...)
	err := cmd.Start()
	if err != nil {
		return fmt.Errorf("Chrome 실행 실패: %v", err)
	}

	chromePID := cmd.Process.Pid
	updateFunc(fmt.Sprintf("   ✓ Chrome 실행 (PID: %d)", chromePID))

	// 6. 포트가 열릴 때까지 대기 (최대 30초) - 스크립트와 동일
	updateFunc("5단계: 원격 디버깅 포트 준비 대기 중...")

	for i := 1; i <= 30; i++ {
		// 포트 확인 (lsof 사용 - macOS만)
		portOpen := false
		if runtime.GOOS == "darwin" {
			cmd := exec.Command("lsof", "-i", ":"+debugPort)
			output, err := cmd.CombinedOutput()
			if err == nil && len(output) > 0 {
				portOpen = true
			}
		} else {
			// 다른 OS는 HTTP 엔드포인트 확인
			client := &http.Client{Timeout: 500 * time.Millisecond}
			resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%s/json/version", debugPort))
			if err == nil && resp.StatusCode == 200 {
				resp.Body.Close()
				portOpen = true
			}
		}

		if portOpen {
			updateFunc(fmt.Sprintf("   ✓ 포트 %s가 준비되었습니다! (%d초 소요)", debugPort, i))
			updateFunc("✅ Chrome 원격 디버깅 준비 완료!")

			// 임시 프로파일 주의사항
			if tempDir != "" {
				updateFunc("⚠️ 주의사항:")
				updateFunc("   - 임시 프로파일로 실행되었습니다")
				updateFunc("   - 로그인 정보가 없으므로 사이트에 다시 로그인해야 합니다")
			}

			return nil
		}

		// 프로세스가 죽었는지 확인 (스크립트의 kill -0 $CHROME_PID와 동일)
		process, err := os.FindProcess(chromePID)
		if err == nil {
			err = process.Signal(syscall.Signal(0))
			if err != nil {
				return fmt.Errorf("❌ Chrome 프로세스가 예기치 않게 종료되었습니다 (PID: %d)\n\nChrome이 시작 중 오류가 발생했을 수 있습니다", chromePID)
			}
		}

		updateFunc(fmt.Sprintf("   대기 중... (%d/30초)", i))
		time.Sleep(1 * time.Second)
	}

	// 30초 타임아웃
	return fmt.Errorf("❌ 타임아웃: 30초 동안 포트가 열리지 않았습니다.\n\nChrome은 실행 중이지만 원격 디버깅 포트가 준비되지 않았습니다.\n\n해결 방법:\n1. Chrome을 수동으로 종료\n2. 다시 시도")
}

// getChromeBinaryPath Chrome 실행 파일 경로 반환
func getChromeBinaryPath() string {
	var chromePaths []string

	switch runtime.GOOS {
	case "darwin":
		chromePaths = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	case "windows":
		chromePaths = []string{
			filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Google", "Chrome", "Application", "chrome.exe"),
		}
	case "linux":
		chromePaths = []string{
			"/usr/bin/google-chrome",
			"/usr/bin/google-chrome-stable",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/snap/bin/chromium",
		}
	}

	for _, path := range chromePaths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}

	return ""
}

// getAvailableProfiles 사용 가능한 Chrome 프로필 목록 반환
func getAvailableProfiles() []ChromeProfile {
	profiles := []ChromeProfile{}

	userDataDir := getChromeUserDataDir()
	if userDataDir == "" {
		return profiles
	}

	// Chrome이 설치되어 있는지 확인
	if _, err := os.Stat(userDataDir); os.IsNotExist(err) {
		return profiles
	}

	// Default 프로필 확인
	defaultPath := filepath.Join(userDataDir, "Default")
	if _, err := os.Stat(defaultPath); err == nil {
		profileName := getProfileName(defaultPath)
		if profileName == "" {
			profileName = "Default Profile"
		}
		profiles = append(profiles, ChromeProfile{
			Name:        profileName,
			ProfileDir:  "Default",
			UserDataDir: userDataDir,
		})
	}

	// Profile 1, Profile 2, ... 확인
	entries, err := ioutil.ReadDir(userDataDir)
	if err != nil {
		return profiles
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		name := entry.Name()
		if strings.HasPrefix(name, "Profile ") {
			profilePath := filepath.Join(userDataDir, name)
			profileName := getProfileName(profilePath)
			if profileName == "" {
				profileName = name
			}
			profiles = append(profiles, ChromeProfile{
				Name:        profileName,
				ProfileDir:  name,
				UserDataDir: userDataDir,
			})
		}
	}

	return profiles
}

// getProfileName Preferences 파일에서 프로필 이름 읽기
func getProfileName(profilePath string) string {
	prefsPath := filepath.Join(profilePath, "Preferences")

	data, err := ioutil.ReadFile(prefsPath)
	if err != nil {
		return ""
	}

	var prefs PreferencesData
	if err := json.Unmarshal(data, &prefs); err != nil {
		return ""
	}

	return prefs.Profile.Name
}

// 알려진 CDN 도메인들
var cdnDomains = map[string]string{
	"cloudflare.com":     "Cloudflare",
	"cloudflare.net":     "Cloudflare",
	"akamai.net":         "Akamai",
	"akamaihd.net":       "Akamai",
	"fastly.net":         "Fastly",
	"cloudfront.net":     "AWS CloudFront",
	"googleapis.com":     "Google CDN",
	"gstatic.com":        "Google CDN",
	"bootstrapcdn.com":   "Bootstrap CDN",
	"cdnjs.cloudflare.com": "cdnjs",
	"jsdelivr.net":       "jsDelivr",
	"unpkg.com":          "unpkg",
	"maxcdn.com":         "MaxCDN",
	"stackpath.bootstrapcdn.com": "StackPath",
	"cdn77.com":          "CDN77",
	"bunny.net":          "BunnyCDN",
	"azureedge.net":      "Azure CDN",
}

// checkCDN URL이 CDN인지 확인하고 제공자를 반환
func checkCDN(rawURL string) (bool, string) {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return false, ""
	}

	hostname := strings.ToLower(parsedURL.Hostname())

	for domain, provider := range cdnDomains {
		if strings.Contains(hostname, domain) {
			return true, provider
		}
	}

	return false, ""
}

// getResourceType MIME 타입과 URL로부터 리소스 타입을 결정
func getResourceType(mimeType, resourceURL string) string {
	// MIME 타입 기반 분류
	if strings.Contains(mimeType, "javascript") {
		return "JavaScript"
	} else if strings.Contains(mimeType, "css") {
		return "CSS"
	} else if strings.Contains(mimeType, "image") {
		return "Image"
	} else if strings.Contains(mimeType, "font") || strings.Contains(mimeType, "woff") {
		return "Font"
	} else if strings.Contains(mimeType, "video") {
		return "Video"
	} else if strings.Contains(mimeType, "json") || strings.Contains(mimeType, "xml") {
		return "XHR/Fetch"
	}

	// URL 확장자 기반 분류
	lowerURL := strings.ToLower(resourceURL)
	if strings.HasSuffix(lowerURL, ".js") {
		return "JavaScript"
	} else if strings.HasSuffix(lowerURL, ".css") {
		return "CSS"
	} else if strings.HasSuffix(lowerURL, ".png") || strings.HasSuffix(lowerURL, ".jpg") ||
		strings.HasSuffix(lowerURL, ".jpeg") || strings.HasSuffix(lowerURL, ".gif") ||
		strings.HasSuffix(lowerURL, ".svg") || strings.HasSuffix(lowerURL, ".webp") {
		return "Image"
	} else if strings.HasSuffix(lowerURL, ".woff") || strings.HasSuffix(lowerURL, ".woff2") ||
		strings.HasSuffix(lowerURL, ".ttf") || strings.HasSuffix(lowerURL, ".eot") {
		return "Font"
	} else if strings.HasSuffix(lowerURL, ".mp4") || strings.HasSuffix(lowerURL, ".webm") {
		return "Video"
	}

	return "Other"
}

// extractLinks 페이지에서 모든 링크를 추출 (HTML 속성 + JavaScript 파싱)
func extractLinks(page *rod.Page, baseURL string) ([]string, error) {
	linksMap := make(map[string]bool) // 중복 제거용

	baseParsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}

	// 1. HTML에서 <a href> 추출
	aElements, _ := page.Elements("a[href]")
	for _, el := range aElements {
		href, err := el.Attribute("href")
		if err != nil || href == nil {
			continue
		}
		processURL(*href, baseParsed, linksMap)
	}

	// 2. HTML에서 <form action> 추출
	formElements, _ := page.Elements("form[action]")
	for _, el := range formElements {
		action, err := el.Attribute("action")
		if err != nil || action == nil {
			continue
		}
		processURL(*action, baseParsed, linksMap)
	}

	// 3. HTML에서 <iframe src> 추출
	iframeElements, _ := page.Elements("iframe[src]")
	for _, el := range iframeElements {
		src, err := el.Attribute("src")
		if err != nil || src == nil {
			continue
		}
		processURL(*src, baseParsed, linksMap)
	}

	// 4. HTML에서 <area href> 추출 (이미지 맵)
	areaElements, _ := page.Elements("area[href]")
	for _, el := range areaElements {
		href, err := el.Attribute("href")
		if err != nil || href == nil {
			continue
		}
		processURL(*href, baseParsed, linksMap)
	}

	// 5. JavaScript에서 URL 추출
	jsURLs := extractURLsFromPageJS(page, baseURL)
	for _, jsURL := range jsURLs {
		processURL(jsURL, baseParsed, linksMap)
	}

	// Map을 슬라이스로 변환
	links := make([]string, 0, len(linksMap))
	for link := range linksMap {
		links = append(links, link)
	}

	return links, nil
}

// processURL URL을 처리하여 유효하면 맵에 추가
func processURL(rawURL string, baseURL *url.URL, linksMap map[string]bool) {
	link := strings.TrimSpace(rawURL)

	// 무시할 URL 패턴
	if link == "" ||
		strings.HasPrefix(link, "#") ||
		strings.HasPrefix(link, "javascript:") ||
		strings.HasPrefix(link, "mailto:") ||
		strings.HasPrefix(link, "tel:") ||
		strings.HasPrefix(link, "data:") ||
		strings.HasPrefix(link, "blob:") {
		return
	}

	// 상대 경로를 절대 경로로 변환
	linkParsed, err := url.Parse(link)
	if err != nil {
		return
	}

	absoluteURL := baseURL.ResolveReference(linkParsed).String()

	// 유효한 HTTP/HTTPS URL만 추가
	if strings.HasPrefix(absoluteURL, "http://") || strings.HasPrefix(absoluteURL, "https://") {
		linksMap[absoluteURL] = true
	}
}

// extractURLsFromPageJS JavaScript 코드에서 URL 추출
func extractURLsFromPageJS(page *rod.Page, baseURL string) []string {
	urls := []string{}

	// 페이지의 모든 인라인 스크립트 가져오기
	scriptElements, err := page.Elements("script")
	if err != nil {
		return urls
	}

	for _, scriptEl := range scriptElements {
		// 인라인 스크립트 내용 가져오기
		jsCode, err := scriptEl.Text()
		if err != nil || jsCode == "" {
			continue
		}

		// JavaScript 코드에서 URL 추출
		extractedURLs := extractURLsFromJS(jsCode)
		urls = append(urls, extractedURLs...)
	}

	// HTML 속성에 인라인 JS가 있는 경우 (onclick, onload 등)
	inlineJSElements, _ := page.Elements("[onclick], [onload], [onchange], [onsubmit]")
	for _, el := range inlineJSElements {
		for _, attr := range []string{"onclick", "onload", "onchange", "onsubmit"} {
			attrValue, err := el.Attribute(attr)
			if err != nil || attrValue == nil {
				continue
			}
			extractedURLs := extractURLsFromJS(*attrValue)
			urls = append(urls, extractedURLs...)
		}
	}

	return urls
}

// extractURLsFromJS JavaScript 코드 문자열에서 URL 패턴 추출
func extractURLsFromJS(jsCode string) []string {
	urls := []string{}
	urlMap := make(map[string]bool) // 중복 제거

	// 정규표현식 패턴들
	patterns := []string{
		// window.location 관련
		`window\.location\s*=\s*["']([^"']+)["']`,
		`window\.location\.href\s*=\s*["']([^"']+)["']`,
		`location\.href\s*=\s*["']([^"']+)["']`,
		`location\s*=\s*["']([^"']+)["']`,

		// window.open
		`window\.open\s*\(\s*["']([^"']+)["']`,

		// fetch API
		`fetch\s*\(\s*["']([^"']+)["']`,
		`fetch\s*\(\s*\x60([^\x60]+)\x60`, // 백틱 템플릿 리터럴

		// XMLHttpRequest
		`\.open\s*\(\s*["'][^"']*["']\s*,\s*["']([^"']+)["']`,

		// axios
		`axios\s*\.\s*(?:get|post|put|delete|patch)\s*\(\s*["']([^"']+)["']`,
		`axios\s*\(\s*\{\s*url\s*:\s*["']([^"']+)["']`,

		// jQuery ajax
		`\$\.ajax\s*\(\s*\{\s*url\s*:\s*["']([^"']+)["']`,
		`\$\.get\s*\(\s*["']([^"']+)["']`,
		`\$\.post\s*\(\s*["']([^"']+)["']`,

		// 일반 URL 패턴 (문자열 내)
		`["'](https?://[^"'\s]+)["']`,
		`["'](/[^"'\s]+)["']`, // 절대 경로

		// 리다이렉트 관련
		`redirect\s*:\s*["']([^"']+)["']`,
		`redirectUrl\s*:\s*["']([^"']+)["']`,
		`redirectTo\s*:\s*["']([^"']+)["']`,

		// 라우팅 (React Router, Vue Router 등)
		`(?:to|path|href)\s*:\s*["']([^"']+)["']`,
		`navigate\s*\(\s*["']([^"']+)["']`,
		`push\s*\(\s*["']([^"']+)["']`,
		`replace\s*\(\s*["']([^"']+)["']`,

		// API 엔드포인트
		`(?:endpoint|apiUrl|baseURL|url)\s*:\s*["']([^"']+)["']`,
	}

	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindAllStringSubmatch(jsCode, -1)

		for _, match := range matches {
			if len(match) > 1 {
				extractedURL := strings.TrimSpace(match[1])

				// 유효한 URL인지 확인
				if extractedURL == "" {
					continue
				}

				// 변수나 함수 호출은 제외
				if strings.Contains(extractedURL, "${") ||
					strings.Contains(extractedURL, "'+") ||
					strings.Contains(extractedURL, "+") {
					continue
				}

				urlMap[extractedURL] = true
			}
		}
	}

	// Map을 슬라이스로 변환
	for u := range urlMap {
		urls = append(urls, u)
	}

	return urls
}

// analyzeSinglePage 단일 페이지를 분석하여 리소스 정보를 추출
func analyzeSinglePage(ctx context.Context, page *rod.Page, targetURL string, waitTime int, enableScroll bool) ([]ResourceInfo, error) {
	// Context 취소 체크
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	resources := make(map[string]*ResourceInfo)
	var mu sync.Mutex

	// 네트워크 이벤트 활성화
	_ = proto.NetworkEnable{}.Call(page)

	// 요청 시작 이벤트 리스너 (모든 요청을 캡처)
	go page.EachEvent(func(e *proto.NetworkRequestWillBeSent) {
		request := e.Request
		resourceURL := request.URL

		mu.Lock()
		defer mu.Unlock()

		// URL이 이미 존재하지 않으면 추가
		if _, exists := resources[resourceURL]; !exists {
			isCDN, cdnProvider := checkCDN(resourceURL)
			// 요청 타입에서 리소스 타입 추론
			resourceType := "Other"
			if e.Type != "" {
				resourceType = string(e.Type)
			}

			resources[resourceURL] = &ResourceInfo{
				URL:          resourceURL,
				Type:         string(e.Type),
				ResourceType: resourceType,
				IsCDN:        isCDN,
				CDNProvider:  cdnProvider,
			}
		}
	})()

	// 네트워크 응답 이벤트 리스너 (MIME 타입 정보 업데이트)
	go page.EachEvent(func(e *proto.NetworkResponseReceived) {
		response := e.Response
		resourceURL := response.URL
		mimeType := response.MIMEType

		mu.Lock()
		defer mu.Unlock()

		if res, exists := resources[resourceURL]; exists {
			// 기존 리소스 정보 업데이트
			res.Type = mimeType
			if mimeType != "" {
				res.ResourceType = getResourceType(mimeType, resourceURL)
			}
		} else {
			// 새로운 리소스 추가 (RequestWillBeSent를 놓친 경우)
			isCDN, cdnProvider := checkCDN(resourceURL)
			resourceType := getResourceType(mimeType, resourceURL)

			resources[resourceURL] = &ResourceInfo{
				URL:          resourceURL,
				Type:         mimeType,
				ResourceType: resourceType,
				IsCDN:        isCDN,
				CDNProvider:  cdnProvider,
			}
		}
	})()

	// WebSocket 감지
	go page.EachEvent(func(e *proto.NetworkWebSocketCreated) {
		wsURL := e.URL

		mu.Lock()
		defer mu.Unlock()

		if _, exists := resources[wsURL]; !exists {
			// WebSocket URL에서 도메인 추출
			parsedURL, err := url.Parse(wsURL)
			if err == nil {
				// ws:// 또는 wss:// 를 https:// 로 변환하여 저장
				httpURL := strings.Replace(wsURL, "ws://", "http://", 1)
				httpURL = strings.Replace(httpURL, "wss://", "https://", 1)

				isCDN, cdnProvider := checkCDN(httpURL)

				resources[parsedURL.Hostname()] = &ResourceInfo{
					URL:          httpURL,
					Type:         "websocket",
					ResourceType: "WebSocket",
					IsCDN:        isCDN,
					CDNProvider:  cdnProvider,
				}
			}
		}
	})()

	// Context 취소 체크 (Navigation 전)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	// 페이지 로드 (타임아웃 60초)
	page = page.Timeout(60 * time.Second)

	err := page.Navigate(targetURL)
	if err != nil {
		return nil, fmt.Errorf("페이지 로드 실패: %v", err)
	}

	// 페이지가 완전히 로드될 때까지 대기
	err = page.WaitLoad()
	if err != nil {
		return nil, fmt.Errorf("페이지 로드 대기 실패: %v", err)
	}

	// 추가 대기 (페이지가 완전히 렌더링될 시간) - Context 체크
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(3 * time.Second):
	}

	// 자동 스크롤 (lazy loading 트리거)
	if enableScroll {
		page.Mouse.MustScroll(0, 500)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
		}

		page.Mouse.MustScroll(0, 1000)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
		}

		page.Mouse.MustScroll(0, 1500)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
		}

		page.Mouse.MustScroll(0, 2000)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
		}

		// 다시 위로 스크롤
		page.Mouse.MustScroll(0, -5000)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(1 * time.Second):
		}
	}

	// 사용자 지정 대기 시간
	if waitTime > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(waitTime) * time.Second):
		}
	}

	// 네트워크가 idle 상태가 될 때까지 대기 (최대 5초)
	page.Timeout(5 * time.Second).WaitIdle(500 * time.Millisecond)

	// 추가로 2초 더 대기 (비동기 요청 완료를 위해)
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(2 * time.Second):
	}

	// 결과를 슬라이스로 변환
	var result []ResourceInfo
	for _, res := range resources {
		result = append(result, *res)
	}

	return result, nil
}

// crawlRecursive 재귀적으로 페이지를 크롤링
func crawlRecursive(ctx context.Context, browser *rod.Browser, targetURL string, depth int, maxDepth int, baseDomain string, result *CrawlResult, waitTime int, enableScroll bool, updateFunc func(string)) {
	// Context 취소 체크
	select {
	case <-ctx.Done():
		return
	default:
	}

	result.mu.Lock()
	if result.VisitedURLs[targetURL] {
		result.mu.Unlock()
		return
	}
	result.VisitedURLs[targetURL] = true
	result.mu.Unlock()

	updateFunc(fmt.Sprintf("📄 [Depth %d] 페이지 방문 중: %s", depth, targetURL))

	// 새 페이지(탭) 생성
	page, err := browser.Page(proto.TargetCreateTarget{})
	if err != nil {
		updateFunc(fmt.Sprintf("❌ [Depth %d] 페이지 생성 실패: %s - %v (탭 제한 도달 가능성)", depth, targetURL, err))
		result.mu.Lock()
		result.FailedPages++
		result.mu.Unlock()
		return
	}
	defer page.Close()

	// 페이지 분석
	resources, err := analyzeSinglePage(ctx, page, targetURL, waitTime, enableScroll)
	if err != nil {
		updateFunc(fmt.Sprintf("❌ [Depth %d] 페이지 분석 실패: %s - %v", depth, targetURL, err))
		result.mu.Lock()
		result.FailedPages++
		result.mu.Unlock()
		return
	}

	// 결과에 추가
	result.mu.Lock()
	result.AllResources = append(result.AllResources, resources...)
	result.mu.Unlock()

	updateFunc(fmt.Sprintf("✅ [Depth %d] %s → %d개 리소스 발견", depth, targetURL, len(resources)))

	// maxDepth가 -1이면 같은 도메인 내에서 무한 탐색, 아니면 지정된 depth까지만
	if maxDepth != -1 && depth >= maxDepth {
		updateFunc(fmt.Sprintf("⚠️  [Depth %d] 최대 깊이 도달. 하위 링크 탐색 중단", depth))
		return
	}

	// 링크 추출
	links, err := extractLinks(page, targetURL)
	if err != nil {
		updateFunc(fmt.Sprintf("⚠️  [Depth %d] 링크 추출 실패: %v", depth, err))
		return
	}

	updateFunc(fmt.Sprintf("🔗 [Depth %d] %d개의 링크 발견", depth, len(links)))

	// 같은 도메인 링크만 필터링 (maxDepth == -1인 경우)
	var validLinks []string
	for _, link := range links {
		linkParsed, err := url.Parse(link)
		if err != nil {
			continue
		}

		linkDomain := linkParsed.Hostname()

		// depth -1일 때는 같은 도메인만, 아니면 모든 링크 탐색
		if maxDepth == -1 {
			if linkDomain != baseDomain {
				continue // 다른 도메인이면 스킵
			}
		}

		result.mu.Lock()
		alreadyVisited := result.VisitedURLs[link]
		result.mu.Unlock()

		if !alreadyVisited {
			validLinks = append(validLinks, link)
		}
	}

	if len(validLinks) > 0 {
		updateFunc(fmt.Sprintf("🚀 [Depth %d] %d개의 새로운 링크 탐색 시작 (다음 Depth: %d)", depth, len(validLinks), depth+1))
	}

	// 각 링크에 대해 재귀 호출
	for i, link := range validLinks {
		updateFunc(fmt.Sprintf("🔄 [Depth %d→%d] (%d/%d) %s", depth, depth+1, i+1, len(validLinks), link))
		crawlRecursive(ctx, browser, link, depth+1, maxDepth, baseDomain, result, waitTime, enableScroll, updateFunc)
	}
}

// analyzeWebpage 웹페이지를 분석하여 리소스 정보를 추출 (depth 지원)
func analyzeWebpage(ctx context.Context, targetURL string, useHeadless bool, userDataDir string, profileDir string, useRemoteDebug bool, debugPort string, maxDepth int, waitTime int, enableScroll bool, additionalDomains []string, updateFunc func(string)) ([]ResourceInfo, error) {
	// Context 취소 체크
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	default:
	}

	updateFunc("브라우저 시작 중...")

	var browser *rod.Browser
	var err error

	if useRemoteDebug {
		// 원격 디버깅 모드 - 실행 중인 Chrome에 연결
		controlURL := fmt.Sprintf("http://127.0.0.1:%s", debugPort)
		updateFunc(fmt.Sprintf("원격 디버깅 포트 %s에 연결 중...", debugPort))

		// 먼저 포트가 열려있는지 확인
		conn, portErr := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%s", debugPort), 2*time.Second)
		if portErr != nil {
			return nil, fmt.Errorf("❌ 포트 %s에 연결할 수 없습니다.\n\n해결 방법:\n\n1️⃣ 터미널에서 실행:\n./chrome-debug-start-v2.sh\n\n2️⃣ 수동 실행:\nkillall -9 \"Google Chrome\"\nsleep 3\n\"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome\" \\\n  --remote-debugging-port=%s \\\n  --user-data-dir=\"/tmp/chrome-test\" &\n\n에러: %v", debugPort, debugPort, portErr)
		}
		conn.Close()
		updateFunc(fmt.Sprintf("✅ 포트 %s 확인 완료!", debugPort))
		updateFunc("DevTools Protocol 준비 대기 중...")

		// DevTools Protocol이 준비될 때까지 대기 (최대 20초)
		if !waitForChromeDevTools(debugPort, 20, updateFunc) {
			return nil, fmt.Errorf("❌ Chrome DevTools Protocol이 준비되지 않았습니다.\n\nChrome은 실행 중이지만 DevTools가 응답하지 않습니다.\n\n해결 방법:\n\n1️⃣ Chrome을 완전히 종료하고 다시 시작:\n\nkillall -9 \"Google Chrome\"\nsleep 3\n./chrome-debug-start-v2.sh\n\n2️⃣ HTTP 엔드포인트 수동 확인:\ncurl http://127.0.0.1:%s/json/version", debugPort)
		}

		// 짧은 대기 후 연결 (DevTools가 완전히 준비되도록)
		time.Sleep(500 * time.Millisecond)
		updateFunc("WebSocket URL 확인 중...")

		// launcher.ResolveURL을 사용하여 올바른 WebSocket URL 획득
		wsURL, wsErr := launcher.ResolveURL(controlURL)
		if wsErr != nil {
			return nil, fmt.Errorf("❌ WebSocket URL을 가져올 수 없습니다.\n\n에러: %v\n\nChrome DevTools Protocol이 올바르게 응답하지 않습니다.\n\n해결 방법:\n1️⃣ Chrome 재시작:\n   killall -9 \"Google Chrome\"\n   ./chrome-debug-start-v2.sh", wsErr)
		}
		updateFunc(fmt.Sprintf("✅ WebSocket URL: %s", wsURL))

		updateFunc("ROD 브라우저 객체 생성 중...")
		browser = rod.New().ControlURL(wsURL).Trace(true)
		updateFunc("브라우저 연결 시도 중...")

		err = browser.Connect()
		if err != nil {
			// 더 자세한 에러 정보 제공
			return nil, fmt.Errorf("❌ ROD 브라우저 연결 실패\n\nWebSocket URL: %s\n에러 타입: %T\n에러 내용: %v\n\n해결 방법:\n1️⃣ Chrome 재시작:\n   killall -9 \"Google Chrome\"\n   ./chrome-debug-start-v2.sh\n\n2️⃣ HTTP 엔드포인트 테스트:\n   curl http://127.0.0.1:%s/json/version\n   curl http://127.0.0.1:%s/json/list", wsURL, err, err, debugPort, debugPort)
		}
		updateFunc("✅ 원격 디버깅 연결 성공!")
	} else if useHeadless {
		// Headless 모드
		l := launcher.New().Headless(true)
		controlURL, err := l.Launch()
		if err != nil {
			return nil, fmt.Errorf("브라우저 실행 실패: %v", err)
		}
		browser = rod.New().ControlURL(controlURL).MustConnect()
	} else {
		// Profile 모드 - Chrome 브라우저 명시적으로 사용
		l := launcher.New().Headless(false)

		// Chrome 실행 파일 경로 찾기 및 설정
		chromePath := getChromeBinaryPath()
		if chromePath != "" {
			l = l.Bin(chromePath)
			updateFunc(fmt.Sprintf("Chrome 경로: %s", chromePath))
		} else {
			updateFunc("경고: Chrome을 찾을 수 없습니다. 기본 브라우저를 사용합니다.")
		}

		if userDataDir != "" && profileDir != "" {
			l = l.UserDataDir(userDataDir)
			// Chrome의 --profile-directory 플래그 추가
			l = l.Set("profile-directory", profileDir)

			// 프로필 선택 화면 완전 비활성화 (여러 방법 조합)
			l = l.Set("disable-features", "ProfilePicker,ProfilePickerOnStartup,LacrosProfilePickerOnStartup")

			// 추가 우회 플래그
			l = l.Set("no-first-run")                    // 첫 실행 화면 스킵
			l = l.Set("no-default-browser-check")        // 기본 브라우저 확인 스킵
			l = l.Set("disable-session-crashed-bubble")  // 세션 복구 팝업 비활성화
			l = l.Set("disable-infobars")                // 정보 표시줄 비활성화
			l = l.Set("disable-dev-shm-usage")           // /dev/shm 사용 안함

			// 자동화 감지 제거
			l = l.Set("disable-blink-features", "AutomationControlled")

			updateFunc(fmt.Sprintf("프로필 사용: %s", profileDir))
		}

		// 실행 명령어 출력 (디버깅용)
		updateFunc(fmt.Sprintf("Chrome 실행 중... (인수: %v)", l.FormatArgs()))

		controlURL, err := l.Launch()
		if err != nil {
			// 에러 메시지를 더 친절하게 변환
			errMsg := err.Error()
			if strings.Contains(errMsg, "SingletonLock") || strings.Contains(errMsg, "ProcessSingleton") {
				return nil, fmt.Errorf("Chrome이 이미 실행 중입니다.\n\n해결 방법:\n1. Chrome을 완전히 종료하고 다시 시도하세요\n   macOS: killall \"Google Chrome\"\n   Windows: taskkill /F /IM chrome.exe\n\n2. 또는 '원격 디버깅 모드'를 사용하세요")
			}
			return nil, fmt.Errorf("브라우저 실행 실패: %v", err)
		}

		updateFunc(fmt.Sprintf("브라우저 연결 중... (URL: %s)", controlURL))

		browser = rod.New().ControlURL(controlURL)
		err = browser.Connect()
		if err != nil {
			return nil, fmt.Errorf("브라우저 연결 실패: %v", err)
		}

		updateFunc("브라우저 연결 성공!")

		// 브라우저가 완전히 준비될 때까지 잠시 대기
		time.Sleep(2 * time.Second)
	}

	// 브라우저를 전역 변수에 저장 (앱 종료 시 정리)
	globalBrowserMu.Lock()
	if globalBrowser != nil {
		// 기존 브라우저가 있으면 닫기
		_ = globalBrowser.Close()
	}
	globalBrowser = browser
	globalBrowserMu.Unlock()

	// 기본 도메인 추출
	parsedURL, err := url.Parse(targetURL)
	if err != nil {
		return nil, fmt.Errorf("URL 파싱 실패: %v", err)
	}
	baseDomain := parsedURL.Hostname()

	var finalResult []ResourceInfo

	// Depth 0이면 단일 페이지만 분석
	if maxDepth == 0 {
		updateFunc(fmt.Sprintf("페이지 분석 중: %s", targetURL))

		// 새 페이지(탭) 생성
		page, err := browser.Page(proto.TargetCreateTarget{})
		if err != nil {
			return nil, fmt.Errorf("페이지 생성 실패: %v (브라우저가 닫혔거나 리소스 제한)", err)
		}
		defer page.Close()

		resources, err := analyzeSinglePage(ctx, page, targetURL, waitTime, enableScroll)
		if err != nil {
			return nil, err
		}

		finalResult = resources
		updateFunc(fmt.Sprintf("분석 완료! 총 %d개의 리소스 발견", len(resources)))
	} else {
		// Depth > 0 또는 -1이면 재귀 크롤링
		result := &CrawlResult{
			AllResources: []ResourceInfo{},
			VisitedURLs:  make(map[string]bool),
		}

		if maxDepth == -1 {
			updateFunc(fmt.Sprintf("🌐 재귀 크롤링 시작 (같은 도메인 전체 탐색: %s)", baseDomain))
		} else {
			updateFunc(fmt.Sprintf("🌐 재귀 크롤링 시작 (최대 Depth: %d)", maxDepth))
		}

		crawlRecursive(ctx, browser, targetURL, 0, maxDepth, baseDomain, result, waitTime, enableScroll, updateFunc)

		// 중복 제거
		uniqueResources := make(map[string]ResourceInfo)
		for _, res := range result.AllResources {
			uniqueResources[res.URL] = res
		}

		for _, res := range uniqueResources {
			finalResult = append(finalResult, res)
		}

		// 크롤링 통계
		updateFunc("━━━━━━━━━━━━━━━━━━━━━━━━")
		updateFunc(fmt.Sprintf("✅ 크롤링 완료!"))
		successPages := len(result.VisitedURLs) - result.FailedPages
		updateFunc(fmt.Sprintf("📊 방문한 페이지: %d개 (성공: %d, 실패: %d)", len(result.VisitedURLs), successPages, result.FailedPages))
		updateFunc(fmt.Sprintf("📦 수집한 리소스: %d개 (중복 제거 전: %d개)", len(finalResult), len(result.AllResources)))

		if result.FailedPages > 0 {
			updateFunc(fmt.Sprintf("⚠️  일부 페이지 분석 실패: 브라우저 리소스 제한 또는 네트워크 오류"))
		}

		// 방문한 페이지 목록 표시 (최대 10개)
		visitedPages := make([]string, 0, len(result.VisitedURLs))
		for pageURL := range result.VisitedURLs {
			visitedPages = append(visitedPages, pageURL)
		}
		sort.Strings(visitedPages)

		updateFunc("📄 방문한 페이지 목록:")
		maxDisplay := 10
		for i, pageURL := range visitedPages {
			if i >= maxDisplay {
				updateFunc(fmt.Sprintf("   ... 외 %d개 페이지", len(visitedPages)-maxDisplay))
				break
			}
			updateFunc(fmt.Sprintf("   %d. %s", i+1, pageURL))
		}
		updateFunc("━━━━━━━━━━━━━━━━━━━━━━━━")
	}

	// 추가 도메인 포함 (사용자가 선택한 일반 서비스)
	for _, domain := range additionalDomains {
		finalResult = append(finalResult, ResourceInfo{
			URL:          "https://" + domain,
			Type:         "user-selected",
			ResourceType: "CommonService",
			IsCDN:        false,
			CDNProvider:  "",
		})
	}

	// URL 기준으로 정렬
	sort.Slice(finalResult, func(i, j int) bool {
		return finalResult[i].URL < finalResult[j].URL
	})

	return finalResult, nil
}

// extractDomain URL에서 도메인(호스트네임)만 추출
func extractDomain(rawURL string) string {
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return parsedURL.Hostname()
}

// categorizeResources 리소스를 카테고리별로 분류
func categorizeResources(resources []ResourceInfo) map[string][]ResourceInfo {
	categories := make(map[string][]ResourceInfo)

	categories["CDN"] = []ResourceInfo{}
	categories["WebSocket"] = []ResourceInfo{}
	categories["CommonService"] = []ResourceInfo{}
	categories["JavaScript"] = []ResourceInfo{}
	categories["CSS"] = []ResourceInfo{}
	categories["Images"] = []ResourceInfo{}
	categories["Fonts"] = []ResourceInfo{}
	categories["Videos"] = []ResourceInfo{}
	categories["XHR/Fetch"] = []ResourceInfo{}
	categories["Other"] = []ResourceInfo{}

	for _, res := range resources {
		if res.IsCDN {
			categories["CDN"] = append(categories["CDN"], res)
		}

		switch res.ResourceType {
		case "WebSocket":
			categories["WebSocket"] = append(categories["WebSocket"], res)
		case "CommonService":
			categories["CommonService"] = append(categories["CommonService"], res)
		case "JavaScript":
			categories["JavaScript"] = append(categories["JavaScript"], res)
		case "CSS":
			categories["CSS"] = append(categories["CSS"], res)
		case "Image":
			categories["Images"] = append(categories["Images"], res)
		case "Font":
			categories["Fonts"] = append(categories["Fonts"], res)
		case "Video":
			categories["Videos"] = append(categories["Videos"], res)
		case "XHR/Fetch":
			categories["XHR/Fetch"] = append(categories["XHR/Fetch"], res)
		default:
			categories["Other"] = append(categories["Other"], res)
		}
	}

	return categories
}

// getUniqueDomains 리소스 목록에서 중복 제거된 도메인 목록 반환
func getUniqueDomains(resources []ResourceInfo) []string {
	domainMap := make(map[string]bool)
	for _, res := range resources {
		domain := extractDomain(res.URL)
		domainMap[domain] = true
	}

	domains := make([]string, 0, len(domainMap))
	for domain := range domainMap {
		domains = append(domains, domain)
	}
	sort.Strings(domains)
	return domains
}

func main() {
	myApp := app.New()
	myWindow := myApp.NewWindow("웹페이지 리소스 분석기 (ROD)")

	// 화면 크기에 맞게 창 크기 설정 (화면의 80% 크기)
	// Fyne에서 화면 크기를 직접 가져올 수 없으므로 적절한 크기 사용
	myWindow.Resize(fyne.NewSize(1400, 1000))
	myWindow.CenterOnScreen()

	// 앱 종료 시 브라우저 정리
	myWindow.SetOnClosed(func() {
		globalBrowserMu.Lock()
		defer globalBrowserMu.Unlock()
		if globalBrowser != nil {
			_ = globalBrowser.Close()
			globalBrowser = nil
		}
	})

	// UI 컴포넌트
	urlEntry := widget.NewEntry()
	urlEntry.SetPlaceHolder("분석할 URL을 입력하세요 (예: https://example.com)")

	// 테마 전환 체크박스
	darkModeCheck := widget.NewCheck("다크 모드", func(checked bool) {
		if checked {
			myApp.Settings().SetTheme(theme.DarkTheme())
		} else {
			myApp.Settings().SetTheme(theme.LightTheme())
		}
	})
	darkModeCheck.Checked = true // 기본값을 다크모드로 설정
	myApp.Settings().SetTheme(theme.DarkTheme())

	headlessCheck := widget.NewCheck("Headless 모드", func(bool) {})
	headlessCheck.Checked = true

	// 원격 디버깅 모드 체크박스
	remoteDebugCheck := widget.NewCheck("원격 디버깅 모드 (실행 중인 Chrome에 연결)", func(bool) {})
	remoteDebugCheck.Checked = false

	// 자동 Chrome 실행 체크박스
	autoLaunchCheck := widget.NewCheck("Chrome 자동 실행 (세션 유지)", func(bool) {})
	autoLaunchCheck.Checked = true
	autoLaunchCheck.Disable()

	// Chrome 프로필 찾기
	availableProfiles := getAvailableProfiles()
	profileOptions := []string{"프로필 사용 안함"}
	profileMap := map[string]ChromeProfile{}

	for _, profile := range availableProfiles {
		displayName := fmt.Sprintf("%s (%s)", profile.Name, profile.ProfileDir)
		profileOptions = append(profileOptions, displayName)
		profileMap[displayName] = profile
	}

	// 프로필 선택 위젯
	var selectedProfile *ChromeProfile
	profileSelect := widget.NewSelect(profileOptions, func(value string) {
		if value == "프로필 사용 안함" {
			selectedProfile = nil
		} else {
			profile := profileMap[value]
			selectedProfile = &profile
		}
	})
	profileSelect.Selected = "프로필 사용 안함"
	profileSelect.Disable()

	// 원격 디버깅 포트 입력
	debugPortEntry := widget.NewEntry()
	debugPortEntry.SetPlaceHolder("디버깅 포트 (기본: 9222)")
	debugPortEntry.SetText("9222")
	debugPortEntry.Disable()

	headlessCheck.OnChanged = func(checked bool) {
		if checked {
			profileSelect.Disable()
			remoteDebugCheck.Disable()
			debugPortEntry.Disable()
			autoLaunchCheck.Disable()
		} else {
			if !remoteDebugCheck.Checked {
				profileSelect.Enable()
			}
			remoteDebugCheck.Enable()
		}
	}

	remoteDebugCheck.OnChanged = func(checked bool) {
		if checked {
			debugPortEntry.Enable()
			autoLaunchCheck.Enable()
			// 자동 실행이 체크되어 있으면 프로필 선택 가능
			if autoLaunchCheck.Checked {
				profileSelect.Enable()
			} else {
				profileSelect.Disable()
			}
		} else {
			debugPortEntry.Disable()
			autoLaunchCheck.Disable()
			if !headlessCheck.Checked {
				profileSelect.Enable()
			}
		}
	}

	autoLaunchCheck.OnChanged = func(checked bool) {
		if checked && remoteDebugCheck.Checked {
			profileSelect.Enable()
		} else {
			profileSelect.Disable()
		}
	}

	// Depth 입력
	depthEntry := widget.NewEntry()
	depthEntry.SetPlaceHolder("크롤링 깊이 (0=단일페이지, -1=같은도메인전체, 1+=지정깊이)")
	depthEntry.SetText("0")

	// 대기 시간 입력
	waitTimeEntry := widget.NewEntry()
	waitTimeEntry.SetPlaceHolder("페이지 로드 후 대기 시간 (초, 0=대기안함)")
	waitTimeEntry.SetText("3")

	// 자동 스크롤 체크박스
	scrollCheck := widget.NewCheck("자동 스크롤 (Lazy Loading 트리거)", func(bool) {})
	scrollCheck.Checked = true

	// 일반 서비스 체크박스
	var serviceCheckboxes []*widget.Check
	var selectedServices []string

	serviceContainer := container.NewVBox(
		widget.NewLabel("사용하는 서비스를 선택하세요 (선택 시 자동으로 도메인 추가):"),
	)

	for i := range commonServices {
		service := &commonServices[i] // 포인터 캡처 문제 방지
		checkbox := widget.NewCheck(service.Name, func(checked bool) {
			service.Enabled = checked
		})
		serviceCheckboxes = append(serviceCheckboxes, checkbox)
		serviceContainer.Add(checkbox)
	}

	statusLabel := widget.NewLabel("URL을 입력하고 '분석 시작' 버튼을 클릭하세요")

	// 복사 가능한 결과 텍스트 (MultiLineEntry 사용)
	resultText := widget.NewMultiLineEntry()
	resultText.SetPlaceHolder("분석 결과가 여기에 표시됩니다...")
	resultText.Wrapping = fyne.TextWrapWord

	// 버튼을 먼저 선언
	var analyzeButton *widget.Button
	var saveButton *widget.Button

	// 버튼 핸들러 함수 정의
	handleAnalyze := func() {
		// 분석 중인지 확인
		isAnalyzingMu.Lock()
		analyzing := isAnalyzing
		isAnalyzingMu.Unlock()

		if analyzing {
			// 분석 정지
			analysisCancelMu.Lock()
			if analysisCancel != nil {
				analysisCancel()
				analysisCancel = nil
			}
			analysisCancelMu.Unlock()

			statusLabel.SetText("분석 중지 중...")
			analyzeButton.SetText("분석 시작")
			analyzeButton.Disable()
			return
		}

		// 분석 시작
		targetURL := urlEntry.Text
		if targetURL == "" {
			statusLabel.SetText("URL을 입력해주세요")
			return
		}

		// URL 검증
		if !strings.HasPrefix(targetURL, "http://") && !strings.HasPrefix(targetURL, "https://") {
			targetURL = "https://" + targetURL
		}

		// Depth 파싱
		depthStr := depthEntry.Text
		if depthStr == "" {
			depthStr = "0"
		}
		depth, err := strconv.Atoi(depthStr)
		if err != nil {
			statusLabel.SetText("Depth는 숫자여야 합니다 (0, -1, 1, 2, ...)")
			return
		}

		// 대기 시간 파싱
		waitTimeStr := waitTimeEntry.Text
		if waitTimeStr == "" {
			waitTimeStr = "0"
		}
		waitTime, err := strconv.Atoi(waitTimeStr)
		if err != nil {
			statusLabel.SetText("대기 시간은 숫자여야 합니다 (초 단위)")
			return
		}

		// 선택된 서비스의 도메인 수집
		selectedServices = []string{}
		for _, service := range commonServices {
			if service.Enabled {
				selectedServices = append(selectedServices, service.Domains...)
			}
		}

		// 분석 시작 상태로 설정
		isAnalyzingMu.Lock()
		isAnalyzing = true
		isAnalyzingMu.Unlock()

		// Context 생성 (취소 가능)
		ctx, cancel := context.WithCancel(context.Background())
		analysisCancelMu.Lock()
		analysisCancel = cancel
		analysisCancelMu.Unlock()

		analyzeButton.SetText("⏹ 분석 정지")
		resultText.SetText("분석 중...")

		// UI 업데이트 메시지 타입
		type uiUpdateMsg struct {
			updateType string // "status", "result", "enable"
			message    string
		}

		// UI 업데이트 채널
		uiChan := make(chan uiUpdateMsg, 100)

		// UI 업데이트 리스너 (메인 컨텍스트에서 실행)
		go func() {
			for msg := range uiChan {
				switch msg.updateType {
				case "status":
					statusLabel.SetText(msg.message)
				case "result":
					resultText.SetText(msg.message)
				case "enable":
					analyzeButton.Enable()
					saveButton.Enable()
					// 상태 초기화
					isAnalyzingMu.Lock()
					isAnalyzing = false
					isAnalyzingMu.Unlock()
					analyzeButton.SetText("분석 시작")
				}
			}
		}()

		// 워커 고루틴
		go func() {
			defer close(uiChan)
			defer func() {
				// 분석 종료 시 상태 초기화
				isAnalyzingMu.Lock()
				isAnalyzing = false
				isAnalyzingMu.Unlock()
				analysisCancelMu.Lock()
				analysisCancel = nil
				analysisCancelMu.Unlock()
			}()

			updateFunc := func(msg string) {
				select {
				case uiChan <- uiUpdateMsg{updateType: "status", message: msg}:
				default:
					// 채널이 가득 차면 무시
				}
			}

			var userDataDir, profileDir string

			// Chrome 자동 실행 (원격 디버깅 모드 + 자동 실행 체크된 경우)
			if remoteDebugCheck.Checked && autoLaunchCheck.Checked {
				// 디버깅 포트
				debugPort := debugPortEntry.Text
				if debugPort == "" {
					debugPort = "9222"
				}

				// 먼저 이미 Chrome이 올바르게 실행 중인지 확인
				updateFunc("🔍 실행 중인 Chrome 확인 중...")
				alreadyRunning := false

				// DevTools Protocol 체크
				client := &http.Client{Timeout: 1 * time.Second}
				resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%s/json/version", debugPort))
				if err == nil && resp.StatusCode == 200 {
					resp.Body.Close()
					alreadyRunning = true
					updateFunc(fmt.Sprintf("✅ Chrome이 이미 포트 %s에서 실행 중입니다. 재시작하지 않습니다.", debugPort))
				}

				if !alreadyRunning {
					// Chrome이 실행 중이 아니면 자동 실행
					updateFunc("🚀 Chrome 자동 실행 시작...")

					// 프로파일 결정
					if selectedProfile != nil {
						userDataDir = selectedProfile.UserDataDir
						profileDir = selectedProfile.ProfileDir
						updateFunc(fmt.Sprintf("📁 선택된 프로파일: %s", profileDir))
					} else {
						// 프로파일 선택이 없으면 임시 프로파일 사용 (스크립트와 동일)
						// 기본 프로파일을 사용하면 SingletonLock 문제 발생
						userDataDir = ""
						profileDir = ""
						updateFunc("📁 임시 프로파일 사용 (chrome-debug-start-v2.sh와 동일)")
					}

					// Chrome 자동 실행
					err := launchChromeWithProfile(userDataDir, profileDir, debugPort, updateFunc)
					if err != nil {
						uiChan <- uiUpdateMsg{updateType: "status", message: fmt.Sprintf("Chrome 실행 실패: %v", err)}
						uiChan <- uiUpdateMsg{updateType: "result", message: fmt.Sprintf("❌ Chrome 자동 실행 실패:\n\n%v\n\n수동으로 Chrome을 실행해주세요:\n./chrome-debug-start-v2.sh", err)}
						uiChan <- uiUpdateMsg{updateType: "enable", message: ""}
						return
					}
				}
			} else if selectedProfile != nil {
				// 자동 실행 안 함 - 기존 프로파일 모드
				userDataDir = selectedProfile.UserDataDir
				profileDir = selectedProfile.ProfileDir
			}

			resources, err := analyzeWebpage(
				ctx,
				targetURL,
				headlessCheck.Checked,
				userDataDir,
				profileDir,
				remoteDebugCheck.Checked,
				debugPortEntry.Text,
				depth,
				waitTime,
				scrollCheck.Checked,
				selectedServices,
				updateFunc,
			)

			if err != nil {
				// 사용자가 취소한 경우
				if err == context.Canceled {
					uiChan <- uiUpdateMsg{updateType: "status", message: "분석이 사용자에 의해 중지되었습니다"}
					uiChan <- uiUpdateMsg{updateType: "result", message: "⏹ 분석이 중지되었습니다"}
					uiChan <- uiUpdateMsg{updateType: "enable", message: ""}
					return
				}
				uiChan <- uiUpdateMsg{updateType: "status", message: fmt.Sprintf("오류: %v", err)}
				uiChan <- uiUpdateMsg{updateType: "result", message: fmt.Sprintf("분석 중 오류가 발생했습니다:\n%v", err)}
				uiChan <- uiUpdateMsg{updateType: "enable", message: ""}
				return
			}

			// 결과 카테고리별로 분류
			categories := categorizeResources(resources)

			// 결과 텍스트 생성
			var result strings.Builder
			result.WriteString(fmt.Sprintf("=== 분석 결과: %s ===\n", targetURL))
			result.WriteString(fmt.Sprintf("총 리소스 개수: %d\n\n", len(resources)))

			// CDN 리소스 - 도메인만 표시
			result.WriteString(fmt.Sprintf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"))
			result.WriteString(fmt.Sprintf("📦 CDN 도메인 (%d개 리소스)\n", len(categories["CDN"])))
			result.WriteString(fmt.Sprintf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"))

			// CDN 도메인별로 그룹핑
			cdnDomains := make(map[string]map[string]bool) // provider -> domains
			for _, res := range categories["CDN"] {
				domain := extractDomain(res.URL)
				if cdnDomains[res.CDNProvider] == nil {
					cdnDomains[res.CDNProvider] = make(map[string]bool)
				}
				cdnDomains[res.CDNProvider][domain] = true
			}

			// CDN 제공자별로 정렬된 도메인 출력
			providerList := make([]string, 0, len(cdnDomains))
			for provider := range cdnDomains {
				providerList = append(providerList, provider)
			}
			sort.Strings(providerList)

			for _, provider := range providerList {
				domains := make([]string, 0, len(cdnDomains[provider]))
				for domain := range cdnDomains[provider] {
					domains = append(domains, domain)
				}
				sort.Strings(domains)

				result.WriteString(fmt.Sprintf("\n[%s]\n", provider))
				for _, domain := range domains {
					result.WriteString(fmt.Sprintf("  • %s\n", domain))
				}
			}
			result.WriteString("\n")

			// WebSocket 섹션
			if len(categories["WebSocket"]) > 0 {
				result.WriteString(fmt.Sprintf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"))
				result.WriteString(fmt.Sprintf("🔌 WebSocket 연결 (%d개)\n", len(categories["WebSocket"])))
				result.WriteString(fmt.Sprintf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"))
				wsDomains := getUniqueDomains(categories["WebSocket"])
				for _, domain := range wsDomains {
					result.WriteString(fmt.Sprintf("  • %s\n", domain))
				}
				result.WriteString("\n")
			}

			// 일반 서비스 섹션
			if len(categories["CommonService"]) > 0 {
				result.WriteString(fmt.Sprintf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"))
				result.WriteString(fmt.Sprintf("⭐ 사용자가 선택한 일반 서비스 (%d개 도메인)\n", len(categories["CommonService"])))
				result.WriteString(fmt.Sprintf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"))
				serviceDomains := getUniqueDomains(categories["CommonService"])
				for _, domain := range serviceDomains {
					result.WriteString(fmt.Sprintf("  • %s\n", domain))
				}
				result.WriteString("\n")
			}

			// 각 카테고리별 표시 - 도메인만
			categoryOrder := []string{"JavaScript", "CSS", "Images", "Fonts", "Videos", "XHR/Fetch", "Other"}
			categoryIcons := map[string]string{
				"JavaScript": "📜",
				"CSS":        "🎨",
				"Images":     "🖼️",
				"Fonts":      "🔤",
				"Videos":     "🎬",
				"XHR/Fetch":  "📡",
				"Other":      "📄",
			}

			for _, category := range categoryOrder {
				items := categories[category]
				if len(items) == 0 {
					continue
				}

				// 카테고리별 고유 도메인 추출
				uniqueDomains := getUniqueDomains(items)

				result.WriteString(fmt.Sprintf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"))
				result.WriteString(fmt.Sprintf("%s %s (%d개 도메인, %d개 리소스)\n",
					categoryIcons[category], category, len(uniqueDomains), len(items)))
				result.WriteString(fmt.Sprintf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n"))

				for _, domain := range uniqueDomains {
					result.WriteString(fmt.Sprintf("  • %s\n", domain))
				}
				result.WriteString("\n")
			}

			// 분석 결과 저장 (파일 저장 기능을 위해)
			lastAnalysisMu.Lock()
			lastAnalysisResult = resources
			lastAnalysisMu.Unlock()

			uiChan <- uiUpdateMsg{updateType: "result", message: result.String()}
			uiChan <- uiUpdateMsg{updateType: "status", message: fmt.Sprintf("분석 완료! 총 %d개의 리소스", len(resources))}
			uiChan <- uiUpdateMsg{updateType: "enable", message: ""}
		}()
	}

	// 디버깅 정보 확인 버튼
	debugInfoButton := widget.NewButton("🔍 디버깅 정보 확인", func() {
		port := debugPortEntry.Text
		if port == "" {
			port = "9222"
		}

		var info strings.Builder
		info.WriteString("=== 디버깅 정보 ===\n\n")

		// Chrome 프로세스 확인
		if runtime.GOOS == "darwin" {
			cmd := exec.Command("pgrep", "-fl", "Google Chrome")
			output, err := cmd.CombinedOutput()
			if err != nil {
				info.WriteString("✅ Chrome 프로세스: 없음 (정상)\n\n")
			} else {
				info.WriteString(fmt.Sprintf("⚠️  Chrome 프로세스가 실행 중:\n%s\n\n", string(output)))
			}
		}

		// 포트 확인 (lsof 사용)
		var portOpen bool
		if runtime.GOOS == "darwin" {
			cmd := exec.Command("lsof", "-i", ":"+port)
			output, err := cmd.CombinedOutput()
			if err == nil && len(output) > 0 {
				portOpen = true
				info.WriteString(fmt.Sprintf("✅ 포트 %s: 열려있음 (정상)\n", port))
				info.WriteString("   → 원격 디버깅 모드로 실행 중입니다.\n\n")
				info.WriteString("포트 상세 정보:\n")
				info.WriteString(string(output) + "\n")
			} else {
				portOpen = false
				info.WriteString(fmt.Sprintf("❌ 포트 %s: 닫혀있음\n", port))
				info.WriteString("   → Chrome이 포트를 아직 열지 않았습니다.\n")
				info.WriteString("   → Chrome이 완전히 시작될 때까지 5-10초 더 기다려보세요.\n\n")
			}
		} else {
			// 다른 OS는 TCP 연결 시도
			conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%s", port), 2*time.Second)
			if err != nil {
				portOpen = false
				info.WriteString(fmt.Sprintf("❌ 포트 %s: 닫혀있음\n", port))
				info.WriteString("   → Chrome이 포트를 아직 열지 않았습니다.\n\n")
			} else {
				conn.Close()
				portOpen = true
				info.WriteString(fmt.Sprintf("✅ 포트 %s: 열려있음 (정상)\n", port))
				info.WriteString("   → 원격 디버깅 모드로 실행 중입니다.\n\n")
			}
		}

		// 해결 방법
		info.WriteString("━━━━━━━━━━━━━━━━━━━━━━\n")
		if portOpen {
			info.WriteString("✅ 모든 준비 완료!\n\n")
			info.WriteString("다음 단계:\n")
			info.WriteString("1. Chrome에서 원하는 사이트에 로그인\n")
			info.WriteString("2. 원격 디버깅 모드 체크\n")
			info.WriteString("3. URL 입력 후 [분석 시작] 클릭\n")
		} else {
			info.WriteString("💡 해결 방법:\n\n")
			info.WriteString("⏰ Chrome이 실행 중이면 5-10초 더 기다린 후\n")
			info.WriteString("   다시 [🔍 디버깅 정보 확인] 버튼을 클릭하세요.\n\n")
			info.WriteString("또는\n\n")
			info.WriteString("1. [Chrome 원격 디버깅 실행] 버튼 클릭\n\n")
			info.WriteString("2. 터미널에서 수동 실행:\n")
			info.WriteString("   killall -9 \"Google Chrome\"\n")
			info.WriteString("   sleep 2\n")
			info.WriteString("   \"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome\" --remote-debugging-port=" + port + "\n")
		}

		resultText.SetText(info.String())
		statusLabel.SetText("디버깅 정보를 확인하세요 ↑")
	})

	// Chrome 원격 디버깅 실행 버튼
	launchChromeButton := widget.NewButton("Chrome 원격 디버깅 실행 (프로파일 모드)", func() {
		port := debugPortEntry.Text
		if port == "" {
			port = "9222"
		}

		// UI 업데이트 채널
		type statusMsg struct {
			message string
		}
		statusChan := make(chan statusMsg, 10)

		// UI 업데이트 리스너
		go func() {
			for msg := range statusChan {
				statusLabel.SetText(msg.message)
			}
		}()

		go func() {
			defer close(statusChan)

			updateFunc := func(msg string) {
				select {
				case statusChan <- statusMsg{message: msg}:
				default:
				}
			}

			// 프로파일 결정
			var userDataDir, profileDir string
			if selectedProfile != nil {
				userDataDir = selectedProfile.UserDataDir
				profileDir = selectedProfile.ProfileDir
			} else {
				// 임시 프로파일 사용 (스크립트와 동일)
				userDataDir = ""
				profileDir = ""
			}

			// Chrome 자동 실행
			err := launchChromeWithProfile(userDataDir, profileDir, port, updateFunc)
			if err != nil {
				updateFunc(fmt.Sprintf("❌ Chrome 실행 실패:\n%v", err))
				return
			}

			// 자동으로 원격 디버깅 모드 활성화
			headlessCheck.SetChecked(false)
			remoteDebugCheck.SetChecked(true)
			autoLaunchCheck.SetChecked(true)

			updateFunc(fmt.Sprintf("✅ Chrome이 포트 %s에서 준비 완료!\n원격 디버깅 모드가 활성화되었습니다.\n\n다음 단계:\n1. Chrome에서 원하는 사이트에 로그인\n2. URL 입력 후 [분석 시작] 클릭", port))
		}()
	})

	// 결과 저장 버튼
	saveButton = widget.NewButton("💾 Whitelist 도메인 저장", func() {
		lastAnalysisMu.Lock()
		resources := lastAnalysisResult
		lastAnalysisMu.Unlock()

		if len(resources) == 0 {
			statusLabel.SetText("저장할 분석 결과가 없습니다. 먼저 분석을 실행하세요.")
			return
		}

		// 도메인 추출
		domainMap := make(map[string]bool)
		for _, res := range resources {
			domain := extractDomain(res.URL)
			if domain != "" {
				domainMap[domain] = true
			}
		}

		// 도메인 정렬
		domains := make([]string, 0, len(domainMap))
		for domain := range domainMap {
			domains = append(domains, domain)
		}
		sort.Strings(domains)

		// 파일 저장 다이얼로그
		saveDialog := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
			if err != nil {
				statusLabel.SetText(fmt.Sprintf("파일 저장 실패: %v", err))
				return
			}
			if writer == nil {
				// 사용자가 취소한 경우
				return
			}
			defer writer.Close()

			// 도메인을 개행으로 분리하여 저장
			content := strings.Join(domains, "\n")
			_, err = writer.Write([]byte(content))
			if err != nil {
				statusLabel.SetText(fmt.Sprintf("파일 쓰기 실패: %v", err))
				return
			}

			statusLabel.SetText(fmt.Sprintf("✅ %d개의 도메인을 %s 에 저장했습니다", len(domains), writer.URI().Name()))
		}, myWindow)

		// 기본 파일명 설정
		saveDialog.SetFileName("whitelist_domains.txt")
		saveDialog.SetFilter(storage.NewExtensionFileFilter([]string{".txt"}))
		saveDialog.Show()
	})
	saveButton.Disable() // 초기에는 비활성화

	// 버튼 생성
	analyzeButton = widget.NewButton("분석 시작", handleAnalyze)

	// 레이아웃 구성
	// 기본 설정
	basicSettingsBox := container.NewVBox(
		widget.NewLabel("🌐 웹페이지 리소스 분석기"),
		widget.NewLabel("URL:"),
		urlEntry,
		container.NewHBox(
			darkModeCheck,
			headlessCheck,
		),
		widget.NewLabel(""),
		widget.NewLabel("💡 프로필 세션 사용법 (로그인 필요한 사이트):"),
		remoteDebugCheck,
		autoLaunchCheck,
		container.NewHBox(
			widget.NewLabel("디버깅 포트:"),
			debugPortEntry,
		),
		widget.NewLabel("Chrome 프로필 선택:"),
		profileSelect,
		widget.NewLabel(""),
		launchChromeButton,
		debugInfoButton,
	)

	// 고급 설정
	advancedSettingsBox := container.NewVBox(
		widget.NewLabel("📊 크롤링 설정:"),
		container.NewHBox(
			widget.NewLabel("깊이:"),
			depthEntry,
		),
		container.NewHBox(
			widget.NewLabel("대기(초):"),
			waitTimeEntry,
		),
		scrollCheck,
	)

	// 일반 서비스 선택
	serviceScrollBox := container.NewScroll(serviceContainer)
	serviceScrollBox.SetMinSize(fyne.NewSize(400, 200))

	// 탭으로 구성
	tabs := container.NewAppTabs(
		container.NewTabItem("기본 설정", basicSettingsBox),
		container.NewTabItem("고급 설정", advancedSettingsBox),
		container.NewTabItem("일반 서비스", serviceScrollBox),
	)

	inputForm := container.NewVBox(
		tabs,
		container.NewHBox(
			analyzeButton,
			saveButton,
		),
		statusLabel,
	)

	// 결과 표시 영역 - 최소 크기 설정
	resultText.SetMinRowsVisible(15)
	resultScroll := container.NewScroll(resultText)

	// VSplit을 사용하여 사용자가 크기 조절 가능하도록 설정
	// 위쪽: 설정 영역, 아래쪽: 결과 영역
	splitContainer := container.NewVSplit(
		inputForm,
		resultScroll,
	)
	// 초기 분할 비율 설정 (0.4 = 위쪽 40%, 아래쪽 60%)
	splitContainer.Offset = 0.35

	myWindow.SetContent(splitContainer)
	myWindow.ShowAndRun()
}
