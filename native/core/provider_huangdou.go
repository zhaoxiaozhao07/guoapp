package core

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	huangdouBaseURL           = "https://lozmglzt.cc"
	huangdouVersion           = "2.0.0"
	huangdouDeviceType        = "web"
	huangdouPlatformKey       = "7961beb44246e3012ce228d6b5ced05a"
	huangdouRouteConfigKeyHex = "7127fe3cb8ef5bea708306ee7ae109f3c121aad09590f27e3bcdc07e1b255b54"
)

var (
	huangdouFallbackHosts = []string{
		"https://lozmglzt.cc",
		"https://w536xs6mj.cc",
		"https://jfcwtmyp.cc",
		"https://u6mvev63ap.cc",
		"https://qwyyalez.cc",
	}
	huangdouRouteConfigURLs = []string{
		"https://gitlab.com/api/v4/projects/kle-group3%2Fassets/repository/files/d.txt/raw?ref=main",
		"https://cdn.jsdelivr.net/gh/npskle/assets@c64314c8897f97a663c3b549c809eacdc4611343/d.txt",
	}
)

func huangdouIsDeprecatedHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	return host == "tideember.cc" || host == "xqjurgek.top"
}

func huangdouIsDeprecatedRoute(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Hostname() == "" {
		return false
	}
	return huangdouIsDeprecatedHost(parsed.Hostname())
}

func huangdouIsKnownHost(host string) bool {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return false
	}
	if huangdouIsDeprecatedHost(host) {
		return true
	}
	for _, route := range huangdouFallbackHosts {
		if parsed, err := url.Parse(route); err == nil && strings.EqualFold(parsed.Hostname(), host) {
			return true
		}
	}
	return false
}

func normalizeHuangdouRoute(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return ""
	}
	if huangdouIsDeprecatedHost(parsed.Hostname()) {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}

func parseHuangdouRouteConfig(encoded string) ([]string, error) {
	key, err := hex.DecodeString(huangdouRouteConfigKeyHex)
	if err != nil {
		return nil, err
	}
	compact := strings.Map(func(r rune) rune {
		if r == ' ' || r == '\n' || r == '\r' || r == '\t' {
			return -1
		}
		return r
	}, encoded)
	raw, err := base64.StdEncoding.DecodeString(compact)
	if err != nil || len(raw) < 28 {
		return nil, errors.New("黄豆线路配置格式无效")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := gcm.Open(nil, raw[:12], raw[12:], nil)
	if err != nil {
		return nil, errors.New("黄豆线路配置解密失败")
	}
	var payload struct {
		DL []string `json:"dl"`
	}
	if err := json.Unmarshal(plain, &payload); err != nil {
		return nil, errors.New("黄豆线路列表格式无效")
	}
	seen := map[string]bool{}
	routes := make([]string, 0, len(payload.DL))
	for _, entry := range payload.DL {
		route := normalizeHuangdouRoute(entry)
		if route == "" || seen[route] {
			continue
		}
		seen[route] = true
		routes = append(routes, route)
		if len(routes) >= 20 {
			break
		}
	}
	if len(routes) == 0 {
		return nil, errors.New("黄豆线路列表为空")
	}
	return routes, nil
}

func (d *Downloader) discoverHuangdouRoutes(ctx context.Context, force bool) []string {
	d.providerMu.Lock()
	cached := append([]string(nil), d.huangdouRoutes...)
	checked := d.huangdouRouteChecked
	d.providerMu.Unlock()
	if !force && len(cached) > 0 {
		return cached
	}
	if !force && checked {
		return nil
	}
	var routes []string
	for _, configURL := range huangdouRouteConfigURLs {
		if ctx.Err() != nil {
			break
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, configURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := d.doCatalogRequestWithTimeout(req, 8*time.Second)
		if err != nil {
			continue
		}
		blob, readErr := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
		if readErr != nil || resp.StatusCode < 200 || resp.StatusCode >= 300 {
			continue
		}
		parsed, parseErr := parseHuangdouRouteConfig(string(blob))
		if parseErr == nil && len(parsed) > 0 {
			routes = parsed
			break
		}
	}
	d.providerMu.Lock()
	d.huangdouRouteChecked = true
	if len(routes) > 0 {
		d.huangdouRoutes = append([]string(nil), routes...)
		if d.providerHosts == nil {
			d.providerHosts = map[string]string{}
		}
		d.providerHosts[sourceHuangdou] = routes[0]
	}
	d.providerMu.Unlock()
	return routes
}

func (d *Downloader) isHuangdouKnownURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if huangdouIsKnownHost(host) {
		return true
	}
	d.providerMu.Lock()
	routes := append([]string(nil), d.huangdouRoutes...)
	if preferred := strings.TrimSpace(d.providerHosts[sourceHuangdou]); preferred != "" {
		routes = append(routes, preferred)
	}
	d.providerMu.Unlock()
	for _, route := range routes {
		if candidate, parseErr := url.Parse(strings.TrimSpace(route)); parseErr == nil && strings.EqualFold(candidate.Hostname(), host) {
			return true
		}
	}
	if configured := strings.TrimSpace(d.cfg.HuangdouURL); configured != "" {
		if candidate, parseErr := url.Parse(configured); parseErr == nil && strings.EqualFold(candidate.Hostname(), host) {
			return true
		}
	}
	return false
}

func (d *Downloader) huangdouCandidateHosts(initial string) []string {
	seen := map[string]bool{}
	var hosts []string
	add := func(raw string) {
		route := normalizeHuangdouRoute(raw)
		if route == "" || seen[route] {
			return
		}
		seen[route] = true
		hosts = append(hosts, route)
	}
	add(initial)
	d.providerMu.Lock()
	add(d.providerHosts[sourceHuangdou])
	for _, route := range d.huangdouRoutes {
		add(route)
	}
	d.providerMu.Unlock()
	for _, route := range huangdouFallbackHosts {
		add(route)
	}
	return hosts
}

type huangdouAPIClient struct {
	d         *Downloader
	host      string
	sessionID string
	deviceID  string
}

func newHuangdouAPIClient(d *Downloader) *huangdouAPIClient {
	id := randomHex(16)
	if id == "" {
		id = strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	host := d.providerBaseURL(sourceHuangdou)
	d.providerMu.Lock()
	if preferred := normalizeHuangdouRoute(d.providerHosts[sourceHuangdou]); preferred != "" {
		host = preferred
	}
	d.providerMu.Unlock()
	return &huangdouAPIClient{d: d, host: host, sessionID: id, deviceID: id}
}

func (d *Downloader) fetchHuangdouChapters(ctx context.Context, sourceID string) (string, []Chapter, error) {
	sourceID = strings.TrimPrefix(strings.TrimSpace(sourceID), "rp_")
	data, err := d.huangdouDetail(ctx, sourceID)
	if err != nil {
		return "", nil, err
	}
	title := firstNonEmpty(mapString(data, "name", "title", "t"), sourceID)
	episodes := huangdouList(data["episodes"])
	count := atoiDefault(firstNonEmpty(mapString(data, "episode_count"), mapString(data, "free_episodes")), len(episodes))
	if count <= 0 {
		count = len(episodes)
	}
	if count <= 0 || count > 10000 {
		return title, nil, fmt.Errorf("黄豆返回了无效集数: %d", count)
	}
	chapters := make([]Chapter, 0, count)
	if len(episodes) > 0 {
		for i, ep := range episodes {
			seq := atoiDefault(firstNonEmpty(mapString(ep, "seq"), mapString(ep, "episode"), mapString(ep, "ep")), i+1)
			if seq <= 0 {
				seq = i + 1
			}
			titleText := firstNonEmpty(mapString(ep, "name", "title"), fmt.Sprintf("第%d集", seq))
			paywall := huangdouEpisodePaywall(data, ep, seq)
			chapters = append(chapters, Chapter{VIP: paywall.Required, Price: paywall.Price, PayType: paywall.PayType,
				Bought: paywall.Bought,
				ID:     providerChapterID(sourceHuangdou, sourceID, strconv.Itoa(seq)), Source: sourceHuangdou, Title: titleText, CurrentEpisode: rawEpisode(seq)})
		}
	} else {
		for i := 1; i <= count; i++ {
			paywall := huangdouEpisodePaywall(data, nil, i)
			chapters = append(chapters, Chapter{VIP: paywall.Required, Price: paywall.Price, PayType: paywall.PayType,
				ID: providerChapterID(sourceHuangdou, sourceID, strconv.Itoa(i)), Source: sourceHuangdou, Title: fmt.Sprintf("第%d集", i), CurrentEpisode: rawEpisode(i)})
		}
	}
	sortProviderChapters(chapters)
	return title, uniqueChapters(chapters), nil
}

func (d *Downloader) resolveHuangdouPlayback(ctx context.Context, client *huangdouAPIClient, sourceID string, seq int) (providerMedia, error) {
	var decoded any
	if err := client.call(ctx, "/drama/play", map[string]any{"id": sourceID, "seq": strconv.Itoa(seq)}, &decoded); err != nil {
		return providerMedia{}, err
	}
	data := huangdouDataMap(decoded)
	media := firstNonEmpty(mapString(data, "m3u8"), mapString(data, "url"), mapString(data, "play_url"), mapString(data, "playUrl"))
	if huangdouPreviewOnly(data, media, client.host) {
		return d.huangdouPreviewMedia(ctx, data, client, sourceID, seq)
	}
	if media == "" {
		media = fmt.Sprintf("%s/api/drama/hls/%s/%d/play.m3u8?line=free", client.host, url.PathEscape(sourceID), seq)
		playlist, err := d.fetchProviderText(ctx, media, client.host+"/home")
		if err != nil || !strings.HasPrefix(strings.TrimSpace(playlist), "#EXTM3U") {
			return providerMedia{}, errors.New("黄豆未提供有效的播放地址，备用播放列表也不可用")
		}
	}
	media = resolveProviderURL(client.host+"/", media)
	if !isProviderHTTPMediaURL(media) {
		return providerMedia{}, errors.New("黄豆播放地址不是 HTTP/HTTPS URL")
	}
	result := providerMedia{URL: media, Referer: client.host + "/home"}
	if rawKey := mapString(data, "hls_key"); rawKey != "" {
		key, err := hex.DecodeString(rawKey)
		if err != nil || len(key) != aes.BlockSize {
			return providerMedia{}, errors.New("黄豆返回了无效的 HLS 密钥")
		}
		result.HLSKey = key
	}
	if duration, err := strconv.ParseFloat(mapString(data, "duration"), 64); err == nil && duration > 0 {
		result.Duration = time.Duration(duration * float64(time.Second))
	}
	return result, nil
}

func (c *huangdouAPIClient) call(ctx context.Context, path string, data map[string]any, out *any) error {
	configured := strings.TrimSpace(c.d.cfg.HuangdouURL)
	if configured != "" && !huangdouIsDeprecatedRoute(configured) {
		retries := c.d.cfg.Retries
		if retries < 1 {
			retries = 1
		}
		var lastErr error
		for attempt := 0; attempt < retries; attempt++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			if attempt > 0 {
				select {
				case <-time.After(time.Duration(attempt) * time.Second):
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			lastErr = c.callOnce(ctx, path, data, out)
			if lastErr == nil {
				return nil
			}
			var apiErr *huangdouAPIError
			if errors.As(lastErr, &apiErr) {
				return lastErr
			}
		}
		return lastErr
	}
	tried := map[string]bool{}
	var lastErr error
	tryHosts := func(hosts []string) (bool, error) {
		for _, host := range hosts {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			if host == "" || tried[host] {
				continue
			}
			tried[host] = true
			c.host = host
			err := c.callOnce(ctx, path, data, out)
			if err == nil {
				return true, nil
			}
			lastErr = err
			var apiErr *huangdouAPIError
			if errors.As(err, &apiErr) {
				return false, err
			}
		}
		return false, nil
	}
	if ok, err := tryHosts(c.d.huangdouCandidateHosts(c.host)); ok || err != nil {
		return err
	}
	if discovered := c.d.discoverHuangdouRoutes(ctx, true); len(discovered) > 0 {
		if ok, err := tryHosts(discovered); ok || err != nil {
			return err
		}
	}
	return lastErr
}

type huangdouAPIError struct {
	code    string
	message string
}

func (failure *huangdouAPIError) Error() string {
	if failure.code != "preview" && isHuangdouAccessError(failure) {
		return failure.message + "（站点权限限制，已停止自动重试；切换代理不会解锁）"
	}
	return failure.message
}

func isHuangdouAccessError(err error) bool {
	var failure *huangdouAPIError
	if !errors.As(err, &failure) {
		return false
	}
	switch failure.code {
	case "813004", "813005", "813006", "813103", "preview":
		return true
	default:
		return false
	}
}

func (d *Downloader) huangdouPreviewMedia(ctx context.Context, data map[string]any, client *huangdouAPIClient, sourceID string, seq int) (providerMedia, error) {
	address := firstNonEmpty(mapString(data, "preview_m3u8", "preview_url"), mapString(data, "m3u8"))
	if address == "" {
		for _, line := range huangdouList(data["lines"]) {
			candidate := mapString(line, "url")
			if candidate != "" && strings.Contains(strings.ToLower(candidate), "preview") {
				address = candidate
				break
			}
		}
	}
	if address == "" {
		return providerMedia{}, &huangdouAPIError{code: "preview", message: "黄豆仅提供试看，未取得该集正片；不会把试看内容当作完整分集"}
	}
	address = resolveProviderURL(client.host+"/", address)
	if !isProviderHTTPMediaURL(address) {
		return providerMedia{}, errors.New("黄豆试看片段地址无效")
	}
	seconds := atoiDefault(mapString(data, "preview_seconds", "previewSeconds"), 10)
	if seconds < 1 {
		seconds = 10
	}
	notice := d.huangdouPreviewMessage(ctx, sourceID, seq)
	if strings.HasPrefix(notice, "黄豆仅提供试看") {
		notice = fmt.Sprintf("黄豆该集为付费内容，源站只开放 %d 秒试看片段", seconds)
	} else {
		notice = strings.TrimSuffix(notice, "，请在黄豆站内购买后再播放") +
			fmt.Sprintf("，本集只播放源站公开的 %d 秒试看片段", seconds)
	}
	return providerMedia{URL: address, Referer: client.host + "/home",
		Duration: time.Duration(seconds) * time.Second, Preview: true, Notice: notice}, nil
}

func huangdouPreviewOnly(data map[string]any, media, host string) bool {
	switch strings.ToLower(mapString(data, "is_preview", "isPreview")) {
	case "true", "1", "y":
		return true
	}
	if preview := mapString(data, "preview_m3u8", "preview_url"); preview != "" &&
		(media == "" || resolveProviderURL(host+"/", media) == resolveProviderURL(host+"/", preview)) {
		return true
	}
	parsed, err := url.Parse(media)
	if err != nil {
		return false
	}
	path := strings.ToLower(parsed.Path)
	return path == "preview.mp4" || path == "preview.m3u8" || strings.HasSuffix(path, "/preview.mp4") || strings.HasSuffix(path, "/preview.m3u8")
}

func (c *huangdouAPIClient) callOnce(ctx context.Context, path string, data map[string]any, out *any) error {
	path = "/" + strings.TrimLeft(path, "/")
	rid := uuidLike()
	key, err := huangdouKey(rid)
	if err != nil {
		return err
	}
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return err
	}
	plain, err := json.Marshal(map[string]any{"token": "", "deviceId": c.deviceID, "data": data})
	if err != nil {
		return err
	}
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(plain); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	cipherText, err := aesCBCEncrypt(gz.Bytes(), key, iv)
	if err != nil {
		return err
	}
	body := append(append([]byte{}, iv...), cipherText...)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.host, "/")+"/api"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120 Safari/537.36")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Origin", c.host)
	req.Header.Set("Referer", c.host+"/home")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("version", huangdouVersion)
	req.Header.Set("deviceType", huangdouDeviceType)
	req.Header.Set("requestId", rid)
	req.Header.Set("sessionId", c.sessionID)
	resp, err := c.d.doPreparedCatalogRequest(req, 20*time.Second, func(prepared *http.Request) {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		signRaw := "Dart|" + c.sessionID + "|" + rid + "|" + timestamp + "|" + path
		signSum := sha256.Sum256([]byte(signRaw))
		prepared.Header.Set("time", timestamp)
		prepared.Header.Set("sign", hex.EncodeToString(signSum[:])+"-"+timestamp)
	})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	blob, err := io.ReadAll(io.LimitReader(resp.Body, providerMaxBodyBytes+1))
	if err != nil {
		return err
	}
	if len(blob) > providerMaxBodyBytes {
		return fmt.Errorf("huangdou response exceeds %d bytes", providerMaxBodyBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("huangdou HTTP %d: %s", resp.StatusCode, truncate(string(blob), 200))
	}
	decoded, err := huangdouDecode(blob, key)
	if err != nil {
		return err
	}
	if envelope, ok := decoded.(map[string]any); ok {
		if status := mapString(envelope, "status"); status != "" && status != "y" {
			return &huangdouAPIError{code: mapString(envelope, "errorCode", "error_code", "code"), message: "黄豆接口拒绝请求: " + firstNonEmpty(mapString(envelope, "msg", "message", "error"), status)}
		}
	}
	c.d.providerMu.Lock()
	if c.d.providerHosts == nil {
		c.d.providerHosts = map[string]string{}
	}
	c.d.providerHosts[sourceHuangdou] = c.host
	c.d.providerMu.Unlock()
	if out != nil {
		*out = decoded
	}
	return nil
}

func huangdouKey(rid string) ([]byte, error) {
	clean := strings.ReplaceAll(rid, "-", "")
	b, err := hex.DecodeString(clean)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, []byte(huangdouPlatformKey))
	_, _ = mac.Write(b)
	return mac.Sum(nil), nil
}

func huangdouDecode(blob, key []byte) (any, error) {
	if len(blob) > providerMaxBodyBytes {
		return nil, errors.New("黄豆响应过大")
	}
	if json.Valid(blob) {
		var direct any
		decoder := json.NewDecoder(bytes.NewReader(blob))
		decoder.UseNumber()
		if err := decoder.Decode(&direct); err != nil {
			return nil, err
		}
		return direct, nil
	}
	if len(blob) < aes.BlockSize*2 {
		return nil, fmt.Errorf("huangdou response too short")
	}
	plain, err := aesCBCDecrypt(blob[aes.BlockSize:], key, blob[:aes.BlockSize])
	if err != nil {
		return nil, err
	}
	if len(plain) >= 2 && plain[0] == 0x1f && plain[1] == 0x8b {
		zr, err := gzip.NewReader(bytes.NewReader(plain))
		if err != nil {
			return nil, err
		}
		plain, err = io.ReadAll(io.LimitReader(zr, providerMaxBodyBytes+1))
		_ = zr.Close()
		if err != nil {
			return nil, err
		}
		if len(plain) > providerMaxBodyBytes {
			return nil, errors.New("黄豆解压后响应过大")
		}
	}
	var decoded any
	if !json.Valid(plain) {
		return nil, errors.New("黄豆响应格式异常")
	}
	decoder := json.NewDecoder(bytes.NewReader(plain))
	decoder.UseNumber()
	if err := decoder.Decode(&decoded); err != nil {
		return nil, err
	}
	return decoded, nil
}

func aesCBCEncrypt(plain, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	padded := pkcs7Pad(plain, block.BlockSize())
	out := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out, padded)
	return out, nil
}

func aesCBCDecrypt(cipherText, key, iv []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	if len(cipherText)%block.BlockSize() != 0 {
		return nil, fmt.Errorf("huangdou ciphertext is not block aligned")
	}
	out := make([]byte, len(cipherText))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, cipherText)
	return pkcs7Unpad(out, block.BlockSize())
}

func huangdouDramaFromMap(item map[string]any) Drama {
	sourceID := strings.TrimPrefix(firstNonEmpty(mapString(item, "id"), mapString(item, "drama_id")), "rp_")
	if sourceID == "" {
		return Drama{}
	}
	title := firstNonEmpty(mapString(item, "name", "title", "t"), sourceID)
	cover := firstNonEmpty(mapString(item, "img_y", "img_x", "img", "cover", "pic"))
	remark := firstNonEmpty(mapString(item, "update_label"), mapString(item, "corner"))
	releaseStatus := releaseStatusFromRemark(remark)
	if remark == "" {
		if eps := mapString(item, "episode_count"); eps != "" {
			remark = "全" + eps + "集"
		}
	}
	category := firstNonEmpty(mapString(item, "category", "category_name", "categoryName"), "未分类")
	paywall := huangdouDramaPaywall(item)
	if remark == "" {
		remark = providerPaywallLabel(paywall)
	}
	return Drama{VIP: huangdouVIPFlag(item), PayType: paywall.PayType, EpisodePrice: paywall.Price,
		FreeEpisodes: paywall.FreeEpisodes, VIPWatchable: paywall.VIPWatchable,
		ID: providerDramaID(sourceHuangdou, sourceID), Source: sourceHuangdou, SourceID: sourceID, Title: title, Name: title, Desc: firstNonEmpty(mapString(item, "description"), mapString(item, "summary")), Intro: firstNonEmpty(mapString(item, "description"), mapString(item, "summary")), Cover: cover, CoverURL: cover, CategoryName: category, ChannelName: "黄豆", Remark: remark, TotalEpisode: mapString(item, "episode_count"), EpisodeCount: mapString(item, "episode_count"), Tags: mapStringSlice(item, "tags"), ReleaseStatus: releaseStatus, Heat: mapString(item, "hot_rate"), Views: normalizeViews(mapString(item, "click")), OnlineDate: providerReleaseDate(mapString(item, "issue_date"))}
}

func huangdouDataMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	if data, ok := m["data"].(map[string]any); ok {
		return data
	}
	return m
}

func huangdouList(v any) []map[string]any {
	switch x := v.(type) {
	case []any:
		out := make([]map[string]any, 0, len(x))
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				out = append(out, m)
			}
		}
		return out
	case []map[string]any:
		return x
	case map[string]any:
		for _, key := range []string{"list", "items", "data"} {
			if list := huangdouList(x[key]); len(list) > 0 {
				return list
			}
		}
	}
	return nil
}

func atoiDefault(s string, fallback int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return n
	}
	return fallback
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ""
	}
	return hex.EncodeToString(b)
}

func uuidLike() string {
	raw := randomHex(16)
	if len(raw) != 32 {
		return raw
	}
	return raw[:8] + "-" + raw[8:12] + "-" + raw[12:16] + "-" + raw[16:20] + "-" + raw[20:]
}
