package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type huangguoAIPageLimit struct {
	pages     int
	updatedAt time.Time
}

var (
	reHuangguoHeadLinkNext = regexp.MustCompile(`(?is)<link\b[^>]*\brel=["']next["'][^>]*>`)
	reHuangguoPagerJump    = regexp.MustCompile(`(?is)<[^>]+?\bdata-pages=["'](\d+)["'][^>]*>`)
)

type nativeCategory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

var nativeAICategories = []nativeCategory{
	{ID: "original", Name: "黄果原创"},
	{ID: "ai-duanju", Name: "AI 短剧"},
	{ID: "ai-manju", Name: "AI 漫剧"},
}

func nativeCatalogKey(source, category string) string {
	source = canonicalProviderSource(source)
	if category = strings.TrimSpace(category); category != "" {
		return source + "|" + category
	}
	return source
}

func validNativeCategory(source, category string) bool {
	if category == "" {
		return true
	}
	if len(category) > 128 || strings.ContainsAny(category, "|/\\\x00\r\n") {
		return false
	}
	switch source {
	case sourceHongguo:
		for _, genre := range hongguoAppGenres {
			if category == genre.key {
				return true
			}
		}
	case sourceHuangguoAI:
		for _, entry := range nativeAICategories {
			if category == entry.ID {
				return true
			}
		}
		return category == "ai-huanlian" || category == "ai-mogai"
	case sourceHuangju:
		return category == huangjuNewestCategory || validHuangjuID(category) && !strings.HasPrefix(category, "@")
	case sourceYeguo:
		return validYeguoCategory(category)
	case sourceDSD:
		return webProviderNumericID.MatchString(category)
	}
	if isDuanjuProviderSource(source) {
		return validDuanjuCategory(source, category)
	}
	return false
}

func (engine *nativeEngine) nativeCategories(ctx context.Context, source string, force bool) ([]nativeCategory, error) {
	source = canonicalProviderSource(source)
	all := []nativeCategory{{Name: "全部"}}
	switch source {
	case sourceHongguo:
		for _, genre := range hongguoAppGenres {
			all = append(all, nativeCategory{ID: genre.key, Name: genre.name})
		}
		return all, nil
	case sourceHuangguoAI:
		return append(all, nativeAICategories...), nil
	}
	engine.mu.Lock()
	cached := append([]nativeCategory{}, engine.categoryOptions[source]...)
	engine.mu.Unlock()
	if len(cached) > 1 && !force {
		return cached, nil
	}
	d := engine.downloader
	var err error
	switch source {
	case sourceHuangju:
		var categories []nativeCategory
		categories, err = d.fetchHuangjuCategories(ctx)
		if err == nil {
			all = append(all, categories...)
		}
	case sourceYeguo:
		var categories []nativeCategory
		categories, err = d.fetchYeguoCategories(ctx)
		if err == nil {
			all = append(all, categories...)
		}
	case sourceDSD:
		var categories []nativeCategory
		categories, err = d.fetchDSDCategories(ctx, force)
		if err == nil {
			all = append(all, categories...)
		}
	default:
		if isDuanjuProviderSource(source) {
			var categories []nativeCategory
			categories, err = d.fetchDuanjuCategories(ctx, source)
			if err == nil {
				all = append(all, categories...)
			}
			break
		}
		return nil, errors.New("请选择有效站源")
	}
	if err != nil {
		return nil, err
	}
	if len(all) == 1 {
		return nil, errors.New("站源暂未返回内容分类，请稍后重试")
	}
	engine.mu.Lock()
	if engine.categoryOptions == nil {
		engine.categoryOptions = map[string][]nativeCategory{}
	}
	engine.categoryOptions[source] = all
	engine.writeCatalogDiskLocked()
	engine.mu.Unlock()
	return all, nil
}

func (d *Downloader) fetchHuangguoAICatalogPage(ctx context.Context, page int, category string) ([]Drama, bool, error) {
	categories := nativeAICategories
	if category != "" {
		matched := false
		for _, entry := range categories {
			if entry.ID == category {
				categories = []nativeCategory{entry}
				matched = true
				break
			}
		}
		if !matched {
			categories = []nativeCategory{{ID: category, Name: firstNonEmpty(huangguoAITypeNames[category], category)}}
		}
	}
	type categoryResult struct {
		items []Drama
		more  bool
		err   error
	}
	results := make([]categoryResult, len(categories))
	slots := make(chan struct{}, 2)
	var group sync.WaitGroup
	for index, entry := range categories {
		group.Add(1)
		go func(index int, entry nativeCategory) {
			defer group.Done()
			select {
			case slots <- struct{}{}:
				defer func() { <-slots }()
			case <-ctx.Done():
				results[index].err = ctx.Err()
				return
			}
			base := d.huangguoAIContentBaseURL(ctx)
			items, more, err := d.fetchHuangguoAICategoryItems(ctx, base, entry, page)
			results[index] = categoryResult{items: items, more: more, err: err}
		}(index, entry)
	}
	group.Wait()
	var items []Drama
	var failures []error
	more := false
	for _, result := range results {
		items = append(items, result.items...)
		more = more || result.more || result.err != nil
		if result.err != nil {
			failures = append(failures, result.err)
		}
	}
	return items, more, errors.Join(failures...)
}

func (d *Downloader) huangguoAIPageLimitFor(category string) (int, bool) {
	d.providerMu.Lock()
	defer d.providerMu.Unlock()
	limit, found := d.huangguoAIPages[category]
	return limit.pages, found && time.Since(limit.updatedAt) < 15*time.Minute
}

func (d *Downloader) rememberHuangguoAIPageLimit(category string, pages int) {
	if category == "" || pages < 0 {
		return
	}
	d.providerMu.Lock()
	if d.huangguoAIPages == nil {
		d.huangguoAIPages = map[string]huangguoAIPageLimit{}
	}
	d.huangguoAIPages[category] = huangguoAIPageLimit{pages: pages, updatedAt: time.Now()}
	d.providerMu.Unlock()
}

func (d *Downloader) clearHuangguoAIPageLimit(category string) {
	if category == "" {
		return
	}
	d.providerMu.Lock()
	delete(d.huangguoAIPages, category)
	d.providerMu.Unlock()
}

func (d *Downloader) fetchHuangguoAICategoryItems(ctx context.Context, base string, entry nativeCategory, page int) ([]Drama, bool, error) {
	if page > 1 {
		if limit, known := d.huangguoAIPageLimitFor(entry.ID); known && page > limit {
			return []Drama{}, false, nil
		}
	}
	escapedID := url.PathEscape(entry.ID)
	pathPrefix := "/" + escapedID + "/"
	address := fmt.Sprintf("%s/api/videos/category/%s?sort=hot&page=%d&size=24", base, escapedID, page)
	body, apiErr := d.fetchProviderText(ctx, address, base+"/"+entry.ID+"/")
	if apiErr == nil {
		items := parseHuangguoAIJSONCards([]byte(body), address, entry.Name)
		if len(items) > 0 || !huangguoAICategoryAPIError(body) {
			if _, pages, ok := parseHuangguoAIJSONPagination([]byte(body)); ok {
				d.rememberHuangguoAIPageLimit(entry.ID, pages)
				return items, len(items) > 0 && page < pages, nil
			}
			if page > 1 && len(items) == 0 {
				d.rememberHuangguoAIPageLimit(entry.ID, page-1)
			} else if page == 1 {
				d.clearHuangguoAIPageLimit(entry.ID)
			}
			return items, len(items) >= 24, nil
		}
	}
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	pageURL := fmt.Sprintf("%s/%s/", base, escapedID)
	if page > 1 {
		pageURL = fmt.Sprintf("%s/%s/%d/", base, escapedID, page)
	}
	pageBody, pageErr := d.fetchProviderText(ctx, pageURL, base+"/")
	if pageErr != nil {
		if page > 1 && strings.Contains(pageErr.Error(), "HTTP 404") && ctx.Err() == nil {
			firstURL := fmt.Sprintf("%s/%s/", base, escapedID)
			if firstBody, firstErr := d.fetchProviderText(ctx, firstURL, base+"/"); firstErr == nil {
				if firstPages, _ := parseHuangguoAIHTMLPagination(firstBody, pathPrefix, 1); firstPages > 0 {
					d.rememberHuangguoAIPageLimit(entry.ID, firstPages)
					if page > firstPages {
						return []Drama{}, false, nil
					}
				}
			}
		}
		if apiErr != nil {
			return nil, false, fmt.Errorf("%s: %w", entry.Name, apiErr)
		}
		return nil, false, fmt.Errorf("%s: %w", entry.Name, pageErr)
	}
	items := parseHuangguoAIDramaCards(huangguoAIListHTMLForPath(pageBody, pathPrefix), pageURL, entry.Name)
	pages, hasNext := parseHuangguoAIHTMLPagination(pageBody, pathPrefix, page)
	if pages > 0 {
		d.rememberHuangguoAIPageLimit(entry.ID, pages)
	} else if !hasNext && page > 1 && len(items) == 0 {
		d.rememberHuangguoAIPageLimit(entry.ID, page-1)
	} else if page == 1 {
		d.clearHuangguoAIPageLimit(entry.ID)
	}
	return items, len(items) > 0 && hasNext, nil
}

func parseHuangguoAIJSONPagination(body []byte) (int, int, bool) {
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &envelope) != nil || len(envelope.Data) == 0 {
		return 0, 0, false
	}
	var container struct {
		Pagination map[string]any `json:"pagination"`
	}
	if json.Unmarshal(envelope.Data, &container) != nil || len(container.Pagination) == 0 {
		return 0, 0, false
	}
	pages, ok := webProviderInteger(container.Pagination["pages"], 1000000)
	if !ok {
		return 0, 0, false
	}
	page, _ := webProviderInteger(container.Pagination["page"], 1000000)
	return page, pages, true
}

func huangguoAIPathMatches(candidate, target string) bool {
	if candidate == "" || target == "" {
		return false
	}
	if candidate == target {
		return true
	}
	decodedCandidate, errA := url.PathUnescape(candidate)
	decodedTarget, errB := url.PathUnescape(target)
	return errA == nil && errB == nil && decodedCandidate == decodedTarget
}

func parseHuangguoAIHTMLPagination(body, pathPrefix string, page int) (int, bool) {
	matches := reHuangguoPagerJump.FindAllStringSubmatch(body, -1)
	jumpTemplate := pathPrefix + "{page}/"
	fallbackPages := 0
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		total, err := strconv.Atoi(match[1])
		if err != nil || total <= 0 || total > 1000000 {
			continue
		}
		tag := match[0]
		firstURL := extractAttr(tag, "data-first-url")
		template := extractAttr(tag, "data-jump-tpl")
		if huangguoAIPathMatches(firstURL, pathPrefix) || huangguoAIPathMatches(template, jumpTemplate) {
			return total, page < total
		}
		if len(matches) == 1 && firstURL == "" && template == "" {
			fallbackPages = total
		}
	}
	if fallbackPages > 0 {
		return fallbackPages, page < fallbackPages
	}
	if reHuangguoHeadLinkNext.MatchString(body) {
		return 0, true
	}
	nextLink := fmt.Sprintf("%s%d/", pathPrefix, page+1)
	if strings.Contains(body, `href="`+nextLink) || strings.Contains(body, `href='`+nextLink) ||
		strings.Contains(body, nextLink+`"`) || strings.Contains(body, nextLink+`'`) {
		return 0, true
	}
	if decodedPrefix, err := url.PathUnescape(pathPrefix); err == nil && decodedPrefix != pathPrefix {
		decodedNext := fmt.Sprintf("%s%d/", decodedPrefix, page+1)
		if strings.Contains(body, `href="`+decodedNext) || strings.Contains(body, `href='`+decodedNext) ||
			strings.Contains(body, decodedNext+`"`) || strings.Contains(body, decodedNext+`'`) {
			return 0, true
		}
	}
	return 0, false
}

func huangguoAICategoryAPIError(body string) bool {
	var envelope struct {
		Status *int `json:"status"`
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		return true
	}
	return envelope.Status != nil && *envelope.Status == 0
}
