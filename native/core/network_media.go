package core

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

func mediaRequestHeaders(request *http.Request, referer string) {
	request.Header.Set("User-Agent", userAgent)
	request.Header.Set("Referer", referer)
	request.Header.Set("Accept", "*/*")
	request.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	request.Header.Set("Sec-Fetch-Mode", "cors")
	request.Header.Set("Sec-Fetch-Dest", "empty")
	if origin, err := url.Parse(referer); err == nil && origin.Host != "" {
		request.Header.Set("Origin", origin.Scheme+"://"+origin.Host)
	}
}

func (d *Downloader) doMediaRequest(request *http.Request) (*http.Response, error) {
	return d.doMediaRequestWithClient(request, d.client)
}

func (d *Downloader) doMediaRequestWithClient(request *http.Request, client *http.Client) (*http.Response, error) {
	request = request.Clone(request.Context())
	mediaRequestHeaders(request, request.Header.Get("Referer"))
	if credentials, _ := request.Context().Value(providerMediaCredentialsKey{}).(*providerMediaCredentials); credentials != nil {
		if err := credentials.apply(request); err != nil {
			return nil, err
		}
		client = credentials.client(client)
	}
	response, err := client.Do(request)
	if err != nil {
		if response, fallbackErr := d.doHuangguoAIMediaTLSFallback(request, client, err); fallbackErr == nil {
			d.recordDiagnostic(diagnosticEvent{
				Event:   "media.tls_fallback",
				Level:   "warning",
				Source:  sourceHuangguoAI,
				Host:    request.URL.Hostname(),
				Message: "黄果 AI 媒体地址证书校验失败，已使用当前媒体会话兼容连接",
			})
			return response, nil
		}
		return nil, err
	}
	if d.limiter != nil {
		d.limiter.observe(request, response)
	}
	observeSourceResponse(request.Context(), response)
	return response, nil
}

func (d *Downloader) doHuangguoAIMediaTLSFallback(request *http.Request, client *http.Client, original error) (*http.Response, error) {
	if d.providerSourceForURL(request.Header.Get("Referer")) != sourceHuangguoAI || !isCertificateValidationError(original) {
		return nil, original
	}
	insecureClient, ok := insecureTLSClient(client)
	if !ok {
		return nil, original
	}
	return insecureClient.Do(request)
}

func isCertificateValidationError(err error) bool {
	var hostnameErr x509.HostnameError
	var authorityErr x509.UnknownAuthorityError
	var invalidErr x509.CertificateInvalidError
	return errors.As(err, &hostnameErr) || errors.As(err, &authorityErr) || errors.As(err, &invalidErr)
}

func insecureTLSClient(client *http.Client) (*http.Client, bool) {
	if client == nil {
		return nil, false
	}
	transport, ok := insecureTLSRoundTripper(client.Transport)
	if !ok {
		return nil, false
	}
	clone := *client
	clone.Transport = transport
	return &clone, true
}

func insecureTLSRoundTripper(roundTripper http.RoundTripper) (http.RoundTripper, bool) {
	switch transport := roundTripper.(type) {
	case nil:
		base := http.DefaultTransport.(*http.Transport).Clone()
		base.TLSClientConfig = insecureTLSConfig(base.TLSClientConfig)
		return base, true
	case *huangguoBrowserTransport:
		base, ok := insecureTLSRoundTripper(transport.base)
		if !ok {
			return nil, false
		}
		clone := *transport
		clone.base = base
		clone.insecure = true
		clone.mu = sync.Mutex{}
		clone.clients = make(map[string]browserHTTPClient)
		clone.newClient = clone.createClient
		return &clone, true
	case *cdnTransport:
		base, ok := insecureTLSRoundTripper(transport.base)
		if !ok {
			return nil, false
		}
		return newCDNTransport(base.(*http.Transport), transport.resolver), true
	case *http.Transport:
		clone := transport.Clone()
		clone.TLSClientConfig = insecureTLSConfig(clone.TLSClientConfig)
		return clone, true
	default:
		return nil, false
	}
}

func insecureTLSConfig(config *tls.Config) *tls.Config {
	if config == nil {
		config = &tls.Config{}
	} else {
		config = config.Clone()
	}
	config.InsecureSkipVerify = true
	return config
}

func (d *Downloader) fetchMediaPlaylist(ctx context.Context, address, referer string) (string, string, error) {
	if !isProviderHTTPMediaURL(address) {
		return "", "", errors.New("播放列表地址无效")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", "", err
	}
	request.Header.Set("Referer", referer)
	response, err := d.doMediaRequest(request)
	if err != nil {
		return "", "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, (4<<20)+1))
	if err != nil || len(body) > 4<<20 {
		return "", "", errors.New("播放列表过大或读取失败")
	}
	if response.StatusCode != http.StatusOK || catalogResponseBlockReason(response, body) != "" {
		return "", "", d.catalogResponseError(request, response, body)
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(body), "\ufeff"))
	if !strings.HasPrefix(text, "#EXTM3U") {
		return "", "", errors.New("站源未返回有效的播放列表，链接可能已失效")
	}
	finalURL := address
	if response.Request != nil && response.Request.URL != nil {
		finalURL = response.Request.URL.String()
	}
	return text, finalURL, nil
}
