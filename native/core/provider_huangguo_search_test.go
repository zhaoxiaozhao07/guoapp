package core

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func huangguoSearchFixture(title, id string) string {
	return `<div class="hg-search-suggest__guess"><div class="hg-drama-card" data-track-id="999" data-track-title="干扰推荐"><a href="/video/999/">干扰推荐</a></div></div>
<section class="hg-list-page hg-search-page"><div class="hg-search-results"><div class="hg-card-grid">
<div class="hg-drama-card" data-track-id="` + id + `" data-track-title="` + title + `" data-track-type-name="AI成人短剧">
<div class="hg-drama-card__cover"><a href="/video/` + id + `/"><img data-src="https://pic.example.test/` + id + `.jpg" alt="` + title + `"><span class="hg-drama-card__episode" data-ep-base="更新至5集">更新至5集</span></a></div>
<h3 class="hg-drama-card__title"><a href="/video/` + id + `/">` + title + `</a></h3>
</div></div></div></section><link rel="next" href="/search/video/sample/2/">`
}

func TestHuangguoDynamicRoutesAndSearchParsing(t *testing.T) {
	entryURL := huangguoAIBaseURL
	t.Cleanup(func() { huangguoAIBaseURL = entryURL })
	huangguoAIBaseURL = "https://huangguoai.ai"
	var requested []string
	d := sourceFixtureDownloader(t, func(request *http.Request) (*http.Response, error) {
		requested = append(requested, request.URL.String())
		switch request.URL.Host {
		case "huangguoai.ai":
			return sourceFixtureResponse(request, http.StatusOK, `<article data-url="https://line-a.kmexvuoz.cc"></article><a href="https://line-b.kmexvuoz.cc">备用</a><a href="https://huangguoai.com">旧域名</a>`), nil
		case "line-a.kmexvuoz.cc":
			if request.URL.EscapedPath() != "/search/video/AI%E6%9E%81%E5%93%81%E5%AE%B6%E4%B8%81/" {
				t.Fatalf("unexpected huangguo search path: %s", request.URL.String())
			}
			return sourceFixtureResponse(request, http.StatusOK, huangguoSearchFixture("AI极品家丁", "365")), nil
		default:
			t.Fatalf("unexpected host: %s", request.URL.Host)
		}
		return nil, nil
	})
	items, more, err := d.searchHuangguoAI(context.Background(), "AI极品家丁", 1)
	if err != nil || len(items) != 1 || !more {
		t.Fatalf("huangguo search failed: %+v more=%t err=%v requests=%v", items, more, err, requested)
	}
	if items[0].ID != "huangguoai:365" || items[0].DisplayTitle() != "AI极品家丁" || nativeText(items[0].EpisodeCount) != "5" {
		t.Fatalf("wrong search item: %+v", items[0])
	}
}

func TestHuangguoSearchRediscoversRouteAfterStaleRoute404(t *testing.T) {
	var requests []string
	d := sourceFixtureDownloader(t, func(request *http.Request) (*http.Response, error) {
		requests = append(requests, request.URL.Host+request.URL.Path)
		switch request.URL.Host {
		case "stale.kmexvuoz.cc":
			return sourceFixtureResponse(request, http.StatusNotFound, "missing"), nil
		case "huangguoai.ai":
			if request.URL.Path != "/" {
				t.Fatalf("unexpected navigation path: %s", request.URL.String())
			}
			return sourceFixtureResponse(request, http.StatusOK, `<a data-url="https://fresh.kmexvuoz.cc">当前线路</a>`), nil
		case "fresh.kmexvuoz.cc":
			if request.URL.Path != "/search/video/一个乖乖女/" {
				t.Fatalf("unexpected search path: %s", request.URL.String())
			}
			return sourceFixtureResponse(request, http.StatusOK, huangguoSearchFixture("一个乖乖女", "6139")), nil
		default:
			t.Fatalf("unexpected host: %s", request.URL.Host)
		}
		return nil, nil
	})
	d.huangguoAIRoutes = []string{"https://stale.kmexvuoz.cc"}
	d.huangguoAIRouteChecked = true
	d.providerHosts[sourceHuangguoAI] = "https://stale.kmexvuoz.cc"

	items, _, err := d.searchHuangguoAI(context.Background(), "一个乖乖女", 1)
	if err != nil || len(items) != 1 || items[0].ID != "huangguoai:6139" {
		t.Fatalf("stale route was not recovered: items=%+v err=%v requests=%v", items, err, requests)
	}
	if strings.Contains(strings.Join(requests, ","), "huangguoai.ai/search/video") {
		t.Fatalf("navigation page was used as content search: %v", requests)
	}
}

func TestHuangguoRouteRecognitionRejectsDeprecatedDomain(t *testing.T) {
	routes := parseHuangguoAIRoutes(`<a data-url="https://first.kmexvuoz.cc"></a><a href="https://second.hwqlgzvsk.cc"></a><a href="https://huangguoai.com"></a>`)
	if fmt.Sprint(routes) != "[https://first.kmexvuoz.cc https://second.hwqlgzvsk.cc]" {
		t.Fatalf("wrong dynamic routes: %v", routes)
	}
	for _, address := range []string{"https://first.kmexvuoz.cc", "https://second.hwqlgzvsk.cc/video/1/"} {
		if !huangguoAIIsContentRoute(address) || providerSourceForURL(address) != sourceHuangguoAI {
			t.Fatalf("current route was not accepted: %s", address)
		}
	}
	if huangguoAIIsContentRoute("https://huangguoai.com") || providerSourceForURL("https://huangguoai.com") == sourceHuangguoAI || strings.Contains(strings.Join(routes, ","), "huangguoai.com") {
		t.Fatal("deprecated huangguoai.com was accepted")
	}
	if detailIDFromString("https://first.kmexvuoz.cc/video/6139/ep-2/") != "6139" {
		t.Fatal("video detail id was not parsed")
	}
}

func TestHuangguoNativeCatalogUsesOnlineSearch(t *testing.T) {
	engine := sourceFixtureEngine(t, func(request *http.Request) (*http.Response, error) {
		if request.URL.Host == "huangguoai.ai" {
			return sourceFixtureResponse(request, http.StatusOK, `<a data-url="https://search.kmexvuoz.cc"></a>`), nil
		}
		if request.URL.Host != "search.kmexvuoz.cc" || !strings.HasPrefix(request.URL.Path, "/search/video/") {
			t.Fatalf("unexpected request: %s", request.URL.String())
		}
		query, _ := url.PathUnescape(strings.Trim(strings.TrimPrefix(request.URL.Path, "/search/video/"), "/"))
		if query != "一个乖乖女" {
			t.Fatalf("search keyword was not encoded in path: %q", query)
		}
		return sourceFixtureResponse(request, http.StatusOK, huangguoSearchFixture("一个乖乖女", "6139")), nil
	})
	page, err := engine.nativeCatalog(context.Background(), nativeInput{Source: sourceHuangguoAI, Query: "一个乖乖女", Page: 1})
	if err != nil || len(page.Items) != 1 || page.LocalSearch {
		t.Fatalf("native catalog did not use huangguo online search: %+v err=%v", page, err)
	}
	if page.Items[0].ID != "huangguoai:6139" || page.Items[0].Title != "一个乖乖女" {
		t.Fatalf("wrong native search result: %+v", page.Items[0])
	}
}

func TestHuangguoSearchAcceptsArbitraryRotatedDataURLRoute(t *testing.T) {
	entryURL := huangguoAIBaseURL
	t.Cleanup(func() { huangguoAIBaseURL = entryURL })
	huangguoAIBaseURL = "https://huangguoai.ai"
	d := sourceFixtureDownloader(t, func(request *http.Request) (*http.Response, error) {
		switch request.URL.Host {
		case "huangguoai.ai":
			return sourceFixtureResponse(request, http.StatusOK, `<a data-url="https://edge9.rotated-future.test"></a>`), nil
		case "edge9.rotated-future.test":
			if request.URL.Path != "/search/video/合成新剧/" {
				t.Fatalf("unexpected rotated search path: %s", request.URL.String())
			}
			return sourceFixtureResponse(request, http.StatusOK, huangguoSearchFixture("合成新剧", "6233")), nil
		default:
			t.Fatalf("unexpected host: %s", request.URL.Host)
		}
		return nil, nil
	})
	items, more, err := d.searchHuangguoAI(context.Background(), "合成新剧", 1)
	if err != nil || len(items) != 1 || !more || items[0].ID != "huangguoai:6233" {
		t.Fatalf("rotated data-url route search failed: items=%+v more=%t err=%v", items, more, err)
	}
}

func TestHuangguoAICatalogFallsBackToHTMLWhenCategoryAPIFails(t *testing.T) {
	d := sourceFixtureDownloader(t, func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/api/videos/category/ai-duanju":
			return sourceFixtureResponse(request, http.StatusOK, `{"data":[],"status":0,"msg":"获取视频列表失败"}`), nil
		case "/ai-duanju/2/":
			body := `<div class="hg-search-suggest"><div class="hg-drama-card" data-track-id="999" data-track-title="干扰推荐"><a href="/video/999/">干扰推荐</a></div></div>
<section class="hg-list-page"><div class="hg-card-grid">
<div class="hg-drama-card" data-track-id="6233" data-track-title="合成第一季"><a href="/video/6233/">合成第一季</a></div>
<div class="hg-drama-card" data-track-id="16394" data-track-title="合成第二季"><a href="/video/16394/">合成第二季</a></div>
</div></section><link rel="next" href="/ai-duanju/3/">`
			return sourceFixtureResponse(request, http.StatusOK, body), nil
		default:
			t.Fatalf("unexpected catalog path: %s", request.URL.String())
		}
		return nil, nil
	})
	d.huangguoAIRoutes = []string{"https://edge9.rotated-future.test"}
	d.huangguoAIRouteChecked = true
	items, more, err := d.fetchHuangguoAICatalogPage(context.Background(), 2, "ai-duanju")
	if err != nil || !more || len(items) != 2 {
		t.Fatalf("html fallback catalog failed: items=%+v more=%t err=%v", items, more, err)
	}
	if items[0].ID != "huangguoai:6233" || items[1].ID != "huangguoai:16394" {
		t.Fatalf("wrong html fallback items: %+v", items)
	}
}

func TestHuangguoAIPlaybackUsesDynamicEndpointAndCDNHeader(t *testing.T) {
	var sawCDNHeader bool
	d := sourceFixtureDownloader(t, func(request *http.Request) (*http.Response, error) {
		switch {
		case request.URL.Host == "edge9.rotated-future.test" && request.Method == http.MethodGet && request.URL.Path == "/video/6233/":
			body := `<script id="videoInitialData" type="application/json">{"id":"6233","title":"合成短剧","ep":1,"videoSrc":"","epPlaySrcs":{},"tracking":{"total_episode":25},"trackingEpisodes":{"1":{"episode":1},"25":{"episode":25}}}</script>`
			return sourceFixtureResponse(request, http.StatusOK, body), nil
		case request.URL.Host == "edge9.rotated-future.test" && request.Method == http.MethodGet && request.URL.Path == "/video/6233/ep-25/":
			body := `<script id="videoInitialData" type="application/json">{"id":"6233","title":"合成短剧","ep":25,"videoSrc":"","epPlaySrcs":{}}</script>`
			return sourceFixtureResponse(request, http.StatusOK, body), nil
		case request.URL.Host == "edge9.rotated-future.test" && request.Method == http.MethodPost && request.URL.Path == "/api/videos/6233/episodes/25/playback":
			return sourceFixtureResponse(request, http.StatusOK, `{"status":1,"data":{"id":"6233","ep":25,"timestamp":4102444800,"streams":{"main":"https://cdn.example.test/6233/25.m3u8","hevc":"https://cdn.example.test/6233/25-hevc.m3u8"},"cdn":{"m3u8Enabled":true,"otherEnabled":false,"authKey":"x-cdn-auth","authValue":"fixture-cdn-token"}}}`), nil
		case request.URL.Host == "cdn.example.test" && request.URL.Path == "/6233/25.m3u8":
			if request.Header.Get("x-cdn-auth") == "fixture-cdn-token" {
				sawCDNHeader = true
			}
			return sourceFixtureResponse(request, http.StatusOK, "#EXTM3U\n#EXT-X-VERSION:3\n#EXTINF:5.0,\nseg0.ts\n#EXT-X-ENDLIST\n"), nil
		default:
			t.Fatalf("unexpected playback request: %s %s", request.Method, request.URL.String())
		}
		return nil, nil
	})
	d.huangguoAIRoutes = []string{"https://edge9.rotated-future.test"}
	d.huangguoAIRouteChecked = true
	drama, chapters, err := d.fetchHuangguoAIDetail(context.Background(), "6233")
	if err != nil || len(chapters) != 25 || nativeText(drama.TotalEpisode) != "25" {
		t.Fatalf("detail failed: drama=%+v chapters=%d err=%v", drama, len(chapters), err)
	}
	media, err := d.resolveProviderMedia(context.Background(), Task{DramaID: "huangguoai:6233", Chapter: chapters[24], Index: 25})
	if err != nil || media.URL != "https://cdn.example.test/6233/25.m3u8" || !sawCDNHeader {
		t.Fatalf("dynamic playback failed: media=%+v sawCDNHeader=%t err=%v", media, sawCDNHeader, err)
	}
	if len(media.Variants) != 1 || media.Variants[0].URL != "https://cdn.example.test/6233/25-hevc.m3u8" {
		t.Fatalf("expected hevc fallback variant: %+v", media.Variants)
	}
}

func TestHuangguoAICatalogPaginationHonorsJSONPagesAndSkipsExhaustedSubcategories(t *testing.T) {
	originalRequests := map[string]int{}
	manjuRequests := map[string]int{}
	htmlCards := func(prefix string, count int) string {
		var b strings.Builder
		b.WriteString(`<section class="hg-list-page"><div class="hg-card-grid is-active" data-channel-panel="drama">`)
		for i := 1; i <= count; i++ {
			id := fmt.Sprintf("%s%d", prefix, i)
			fmt.Fprintf(&b, `<div class="hg-drama-card" data-track-id="%s" data-track-title="合成%s"><a href="/video/%s/">合成%s</a></div>`, id, id, id, id)
		}
		b.WriteString(`</div><div class="hg-channel-pager" data-channel-panel="drama"><span class="hg-pager__jump" data-jump-tpl="/original/{page}/" data-first-url="/original/" data-pages="2"></span></div></section>`)
		return b.String()
	}
	jsonItems := func(prefix string, page, count, pages int) string {
		var rows []string
		for i := 1; i <= count; i++ {
			id := fmt.Sprintf("%s%d", prefix, (page-1)*24+i)
			rows = append(rows, fmt.Sprintf(`{"id":"%s","title":"合成%s","episode_count":10}`, id, id))
		}
		return fmt.Sprintf(`{"status":1,"data":{"items":[%s],"pagination":{"page":%d,"pages":%d,"size":24,"total":%d}}}`, strings.Join(rows, ","), page, pages, pages*24)
	}
	d := sourceFixtureDownloader(t, func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/api/videos/category/original":
			return sourceFixtureResponse(request, http.StatusOK, `{"data":[],"status":0,"msg":"分类不存在"}`), nil
		case "/original/":
			originalRequests["1"]++
			return sourceFixtureResponse(request, http.StatusOK, htmlCards("100", 39)), nil
		case "/original/2/":
			originalRequests["2"]++
			return sourceFixtureResponse(request, http.StatusOK, htmlCards("200", 25)), nil
		case "/original/3/":
			originalRequests["3"]++
			return sourceFixtureResponse(request, http.StatusNotFound, "not found"), nil
		case "/api/videos/category/ai-manju":
			page := request.URL.Query().Get("page")
			manjuRequests[page]++
			if page == "1" {
				return sourceFixtureResponse(request, http.StatusOK, jsonItems("300", 1, 24, 1)), nil
			}
			t.Fatalf("exhausted ai-manju should not be requested for page %s", page)
		case "/api/videos/category/ai-duanju":
			page := request.URL.Query().Get("page")
			switch page {
			case "1":
				return sourceFixtureResponse(request, http.StatusOK, jsonItems("400", 1, 24, 3)), nil
			case "2":
				return sourceFixtureResponse(request, http.StatusOK, jsonItems("400", 2, 24, 3)), nil
			case "3":
				return sourceFixtureResponse(request, http.StatusOK, jsonItems("400", 3, 24, 3)), nil
			}
		}
		t.Fatalf("unexpected request: %s", request.URL.String())
		return nil, nil
	})
	d.huangguoAIRoutes = []string{"https://edge9.rotated-future.test"}
	d.huangguoAIRouteChecked = true

	if items, more, err := d.fetchHuangguoAICatalogPage(context.Background(), 1, ""); err != nil || !more || len(items) == 0 {
		t.Fatalf("page 1 failed: count=%d more=%t err=%v", len(items), more, err)
	}
	if items, more, err := d.fetchHuangguoAICatalogPage(context.Background(), 2, ""); err != nil || !more || len(items) != 49 {
		t.Fatalf("page 2 failed: count=%d more=%t err=%v", len(items), more, err)
	}
	if items, more, err := d.fetchHuangguoAICatalogPage(context.Background(), 3, ""); err != nil || more || len(items) != 24 {
		t.Fatalf("page 3 should finish cleanly without 404 warning: count=%d more=%t err=%v", len(items), more, err)
	}
	if originalRequests["3"] != 0 || manjuRequests["2"] != 0 {
		t.Fatalf("exhausted subcategories were fetched past limit: original=%v manju=%v", originalRequests, manjuRequests)
	}

	d.clearHuangguoAIPageLimit("original")
	items, more, err := d.fetchHuangguoAICatalogPage(context.Background(), 3, "original")
	if err != nil || more || len(items) != 0 {
		t.Fatalf("out-of-range 404 after restart was not resolved via page 1 limit: items=%d more=%t err=%v", len(items), more, err)
	}
	if originalRequests["3"] != 1 {
		t.Fatalf("expected one 404 probe for original page 3, got %v", originalRequests)
	}
}

func TestHuangguoAIHTMLFallbackIsolatesMatchingChannelPanelAndPagination(t *testing.T) {
	d := sourceFixtureDownloader(t, func(request *http.Request) (*http.Response, error) {
		switch request.URL.Path {
		case "/api/videos/category/ai-duanju":
			return sourceFixtureResponse(request, http.StatusOK, `{"data":[],"status":0,"msg":"获取视频列表失败"}`), nil
		case "/ai-duanju/45/":
			body := `<section class="hg-list-page hg-channel-page">
<div class="hg-card-grid is-active" data-channel-panel="latest">
<div class="hg-drama-card" data-track-id="4501" data-track-title="末页剧集"><a href="/video/4501/">末页剧集</a></div>
</div>
<div class="hg-channel-pager" data-channel-panel="latest"><nav class="hg-pager"><button class="hg-pager__arrow" title="下一页" disabled></button><span class="hg-pager__jump" data-jump-tpl="/ai-duanju/{page}/" data-first-url="/ai-duanju/" data-pages="45"></span></nav></div>
<div class="hg-card-grid" data-channel-panel="hot" hidden>
<div class="hg-drama-card" data-track-id="9999" data-track-title="隐藏热门重复剧"><a href="/video/9999/">隐藏热门重复剧</a></div>
</div>
<div class="hg-channel-pager" data-channel-panel="hot" hidden><nav class="hg-pager"><a class="hg-pager__arrow" href="/ai-duanju/hot/2/" rel="next" title="下一页"></a><span class="hg-pager__jump" data-jump-tpl="/ai-duanju/hot/{page}/" data-first-url="/ai-duanju/hot/" data-pages="50"></span></nav></div>
</section>`
			return sourceFixtureResponse(request, http.StatusOK, body), nil
		default:
			t.Fatalf("unexpected request: %s", request.URL.String())
		}
		return nil, nil
	})
	d.huangguoAIRoutes = []string{"https://edge9.rotated-future.test"}
	d.huangguoAIRouteChecked = true
	items, more, err := d.fetchHuangguoAICatalogPage(context.Background(), 45, "ai-duanju")
	if err != nil || more || len(items) != 1 || items[0].ID != "huangguoai:4501" {
		t.Fatalf("html fallback leaked hidden panel or false next page: items=%+v more=%t err=%v", items, more, err)
	}
}

func TestHuangguoAISearchLastPageStopsWithoutFalseNext(t *testing.T) {
	var cards strings.Builder
	cards.WriteString(`<section class="hg-list-page"><div class="hg-search-results"><div class="hg-card-grid">`)
	for i := 1; i <= 25; i++ {
		fmt.Fprintf(&cards, `<div class="hg-drama-card" data-track-id="%d" data-track-title="结果%d"><a href="/video/%d/">结果%d</a></div>`, i, i, i, i)
	}
	cards.WriteString(`</div><span class="hg-pager__jump" data-jump-tpl="/search/video/AI/{page}/" data-first-url="/search/video/AI/" data-pages="3"></span></div></section>`)
	d := sourceFixtureDownloader(t, func(request *http.Request) (*http.Response, error) {
		if request.URL.Path != "/search/video/AI/3/" {
			t.Fatalf("unexpected search path: %s", request.URL.String())
		}
		return sourceFixtureResponse(request, http.StatusOK, cards.String()), nil
	})
	d.huangguoAIRoutes = []string{"https://edge9.rotated-future.test"}
	d.huangguoAIRouteChecked = true
	items, more, err := d.searchHuangguoAI(context.Background(), "AI", 3)
	if err != nil || more || len(items) != 25 {
		t.Fatalf("search last page falsely reported more: count=%d more=%t err=%v", len(items), more, err)
	}
}
