package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	providerChallengeMarker = "__cdnlah_pow_config"
	providerChallengeMaxPow = 6
	providerChallengeBudget = 64 << 20
	providerChallengeTTL    = 4 * time.Minute
)

var (
	providerChallengeConfig = regexp.MustCompile(`(?is)<script[^>]*id=["']__cdnlah_pow_config["'][^>]*>(.*?)</script>`)
	providerChallengeCookie = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	providerChallengeFPJS   = regexp.MustCompile("/__cdnlah/fp\\.js\\?([^\"']+)")
)

const (
	providerChallengeFPPath = "/__cdnlah/fp"
	providerChallengeFPTTL  = 55 * time.Minute
)

type providerChallenge struct {
	Seed            string `json:"seed"`
	Difficulty      int    `json:"difficulty"`
	VerifyPath      string `json:"verify_path"`
	Redirect        string `json:"redirect"`
	ChallengeCookie string `json:"challenge_cookie"`
}

type providerChallengeGrant struct {
	cookie string
	until  time.Time
}

func parseProviderChallenge(body []byte) (providerChallenge, bool) {
	if !strings.Contains(string(body), providerChallengeMarker) {
		return providerChallenge{}, false
	}
	match := providerChallengeConfig.FindSubmatch(body)
	if len(match) < 2 {
		return providerChallenge{}, false
	}
	var challenge providerChallenge
	decoder := json.NewDecoder(strings.NewReader(string(match[1])))
	if decoder.Decode(&challenge) != nil {
		return providerChallenge{}, false
	}
	challenge.Seed = strings.TrimSpace(challenge.Seed)
	challenge.VerifyPath = strings.TrimSpace(challenge.VerifyPath)
	if len(challenge.Seed) < 8 || len(challenge.Seed) > 512 ||
		challenge.Difficulty < 1 || challenge.Difficulty > providerChallengeMaxPow ||
		!strings.HasPrefix(challenge.VerifyPath, "/") || strings.Contains(challenge.VerifyPath, "://") {
		return providerChallenge{}, false
	}
	if challenge.ChallengeCookie != "" && !providerChallengeCookie.MatchString(challenge.ChallengeCookie) {
		return providerChallenge{}, false
	}
	return challenge, true
}

func providerChallengeNonce(ctx context.Context, seed string, difficulty int) (string, error) {
	prefix := strings.Repeat("0", difficulty)
	for nonce := uint64(0); nonce < providerChallengeBudget; nonce++ {
		if nonce&0x3ff == 0 {
			if err := ctx.Err(); err != nil {
				return "", err
			}
		}
		value := fmt.Sprintf("%016x", nonce)
		sum := sha256.Sum256([]byte(seed + value))
		if strings.HasPrefix(hex.EncodeToString(sum[:]), prefix) {
			return value, nil
		}
	}
	return "", errors.New("工作量验证未在计数上限内求解成功")
}

func (d *Downloader) challengeCookieHeader(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return ""
	}
	d.providerMu.Lock()
	grant, found := d.challengeGrants[host]
	d.providerMu.Unlock()
	if !found || grant.cookie == "" || !time.Now().Before(grant.until) {
		return ""
	}
	return grant.cookie
}

func (d *Downloader) rememberChallengeCookie(host, name, value string, until time.Time) {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || name == "" || value == "" {
		return
	}
	d.providerMu.Lock()
	if d.challengeGrants == nil {
		d.challengeGrants = map[string]providerChallengeGrant{}
	}
	d.challengeGrants[host] = providerChallengeGrant{cookie: name + "=" + value, until: until}
	d.providerMu.Unlock()
}

func (d *Downloader) challengeFPCookie(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return ""
	}
	d.providerMu.Lock()
	grant, found := d.challengeFPs[host]
	d.providerMu.Unlock()
	if !found || !time.Now().Before(grant.until) {
		return ""
	}
	return grant.cookie
}

func (d *Downloader) rememberChallengeFP(host, name, value string, until time.Time) {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" || name == "" || value == "" {
		return
	}
	d.providerMu.Lock()
	if d.challengeFPs == nil {
		d.challengeFPs = map[string]providerChallengeGrant{}
	}
	d.challengeFPs[host] = providerChallengeGrant{cookie: name + "=" + value, until: until}
	d.providerMu.Unlock()
}

func (d *Downloader) solveProviderChallenge(ctx context.Context, pageURL string, body []byte) (string, bool, error) {
	challenge, found := parseProviderChallenge(body)
	if !found {
		return "", false, nil
	}
	target, err := url.Parse(strings.TrimSpace(pageURL))
	if err != nil || target.Hostname() == "" {
		return "", false, nil
	}
	source := providerSourceForURL(pageURL)
	verify := providerChallengeVerifyURL(target, challenge)
	if verify == "" {
		return "", false, errors.New("站点验证地址无效")
	}
	nonce, err := providerChallengeNonce(ctx, challenge.Seed, challenge.Difficulty)
	if err != nil {
		return "", false, err
	}
	agent := firstNonEmpty(providerChallengeUserAgent(ctx), userAgent)
	fpCookie, err := d.collectProviderFingerprint(ctx, target, body, agent)
	if err != nil {
		d.recordDiagnostic(diagnosticEvent{Event: "network.challenge", Level: "warning", Source: source,
			Host: target.Hostname(), Message: "站点环境校验失败：" + publicError(err).Error()})
		return "", false, err
	}
	form := url.Values{
		"seed":             {challenge.Seed},
		"nonce":            {nonce},
		"redirect":         {firstNonEmpty(challenge.Redirect, "/")},
		"challenge_cookie": {challenge.ChallengeCookie},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, verify, strings.NewReader(form.Encode()))
	if err != nil {
		return "", false, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.Header.Set("User-Agent", agent)
	request.Header.Set("Referer", target.Scheme+"://"+target.Host+"/")
	if fpCookie != "" {
		request.Header.Set("Cookie", fpCookie)
	}
	response, err := d.challengeClient().Do(request)
	if err != nil {
		d.recordDiagnostic(diagnosticEvent{Event: "network.challenge", Level: "warning", Source: source,
			Host: target.Hostname(), Message: "站点工作量验证提交失败：" + publicError(err).Error()})
		return "", false, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 400 {
		d.recordDiagnostic(diagnosticEvent{Event: "network.challenge", Level: "warning", Source: source,
			Host: target.Hostname(), HTTPStatus: response.StatusCode, Message: "站点工作量验证被拒绝"})
		return "", false, fmt.Errorf("站点工作量验证失败，HTTP %d", response.StatusCode)
	}
	name, value := providerChallengeSetCookie(response, challenge.ChallengeCookie)
	if name == "" || value == "" {
		d.recordDiagnostic(diagnosticEvent{Event: "network.challenge", Level: "warning", Source: source,
			Host: target.Hostname(), HTTPStatus: response.StatusCode, Message: "站点工作量验证未下发通行凭据"})
		return "", false, errors.New("站点工作量验证未下发通行凭据")
	}
	until := time.Now().Add(providerChallengeTTL)
	if expiry := response.Cookies(); len(expiry) > 0 {
		for _, cookie := range expiry {
			if cookie.Name == name && !cookie.Expires.IsZero() && cookie.Expires.Before(until) {
				until = cookie.Expires
			}
		}
	}
	until = until.Add(-30 * time.Second)
	d.rememberChallengeCookie(target.Hostname(), name, value, until)
	d.recordDiagnostic(diagnosticEvent{Event: "network.challenge", Level: "info", Source: source,
		Host: target.Hostname(), HTTPStatus: response.StatusCode, Message: "站点工作量验证已通过"})
	return name + "=" + value, true, nil
}

func providerChallengeVerifyURL(target *url.URL, challenge providerChallenge) string {
	verify, err := url.Parse(challenge.VerifyPath)
	if err != nil || verify.Hostname() != "" {
		return ""
	}
	return target.Scheme + "://" + target.Host + verify.EscapedPath()
}

func providerChallengeSetCookie(response *http.Response, name string) (string, string) {
	if name == "" {
		return "", ""
	}
	for _, cookie := range response.Cookies() {
		if cookie.Name == name && cookie.Value != "" {
			return cookie.Name, cookie.Value
		}
	}
	return "", ""
}

func providerChallengeUserAgent(ctx context.Context) string {
	if agent, ok := ctx.Value(providerTextUserAgentKey{}).(string); ok && agent != "" {
		return agent
	}
	return ""
}

func (d *Downloader) challengeClient() *http.Client {
	d.providerMu.Lock()
	defer d.providerMu.Unlock()
	if d.challengeHTTP != nil {
		return d.challengeHTTP
	}
	transport := http.RoundTripper(http.DefaultTransport)
	if d.client != nil && d.client.Transport != nil {
		transport = d.client.Transport
	}
	d.challengeHTTP = &http.Client{
		Transport: transport,
		Timeout:   20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return d.challengeHTTP
}

type providerChallengeFingerprint struct {
	UA                  string   `json:"ua"`
	Platform            string   `json:"platform"`
	Language            string   `json:"language"`
	Languages           []string `json:"languages"`
	HardwareConcurrency int      `json:"hardware_concurrency"`
	DeviceMemory        int      `json:"device_memory"`
	MaxTouchPoints      int      `json:"max_touch_points"`
	Webdriver           bool     `json:"webdriver"`
	PluginsCount        int      `json:"plugins_count"`
	ScreenWidth         int      `json:"screen_width"`
	ScreenHeight        int      `json:"screen_height"`
	ColorDepth          int      `json:"color_depth"`
	AvailWidth          int      `json:"avail_width"`
	AvailHeight         int      `json:"avail_height"`
	DevicePixelRatio    int      `json:"device_pixel_ratio"`
	CanvasHash          string   `json:"canvas_hash"`
	WebGLRenderer       string   `json:"webgl_renderer"`
	WebGLVendor         string   `json:"webgl_vendor"`
	AudioHash           string   `json:"audio_hash"`
	FontsCount          int      `json:"fonts_count"`
	CookieEnabled       bool     `json:"cookie_enabled"`
	LocalStorage        bool     `json:"local_storage"`
	SessionStorage      bool     `json:"session_storage"`
	CollectMS           int      `json:"collect_ms"`
	DemoNonce           string   `json:"_n"`
	DemoTick            int64    `json:"_t"`
	DemoSignature       string   `json:"_s"`
}

func providerChallengeFPParams(body []byte) (string, string, int64) {
	match := providerChallengeFPJS.FindSubmatch(body)
	if len(match) < 2 {
		return "", "", 0
	}
	values, err := url.ParseQuery(strings.ReplaceAll(string(match[1]), "&amp;", "&"))
	if err != nil {
		return "", "", 0
	}
	tick, _ := strconv.ParseInt(strings.TrimSpace(values.Get("t")), 10, 64)
	return values.Get("n"), values.Get("s"), tick
}

func (d *Downloader) collectProviderFingerprint(ctx context.Context, target *url.URL, body []byte, agent string) (string, error) {
	if cached := d.challengeFPCookie(target.Hostname()); cached != "" {
		return cached, nil
	}
	nonce, signature, tick := providerChallengeFPParams(body)
	if nonce == "" || signature == "" {
		return "", errors.New("站点环境校验参数缺失")
	}
	payload, err := json.Marshal(providerChallengeFingerprint{
		UA: agent, Platform: "Win32", Language: "zh-CN", Languages: []string{"zh-CN", "zh", "en-US", "en"},
		HardwareConcurrency: 8, DeviceMemory: 8, MaxTouchPoints: 0, Webdriver: false, PluginsCount: 5,
		ScreenWidth: 1920, ScreenHeight: 1080, ColorDepth: 24, AvailWidth: 1920, AvailHeight: 1040,
		DevicePixelRatio: 1, CanvasHash: "-1c2f3a1f",
		WebGLRenderer: "ANGLE (Intel, Intel(R) UHD Graphics 630 Direct3D11 vs_5_0 ps_5_0, D3D11)",
		WebGLVendor:   "Google Inc. (Intel)", AudioHash: "1c9a4b3f", FontsCount: 42,
		CookieEnabled: true, LocalStorage: true, SessionStorage: true, CollectMS: 137,
		DemoNonce: nonce, DemoTick: tick, DemoSignature: signature,
	})
	if err != nil {
		return "", err
	}
	address := target.Scheme + "://" + target.Host + providerChallengeFPPath
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(string(payload)))
	if err != nil {
		return "", err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", agent)
	request.Header.Set("Referer", target.Scheme+"://"+target.Host+"/")
	response, err := d.challengeClient().Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("站点环境校验被拒绝，HTTP %d", response.StatusCode)
	}
	name, value := providerChallengeSetCookie(response, "__cdnlah_fp")
	if name == "" || value == "" {
		return "", errors.New("站点环境校验未下发凭据")
	}
	until := time.Now().Add(providerChallengeFPTTL)
	d.rememberChallengeFP(target.Hostname(), name, value, until)
	return name + "=" + value, nil
}
