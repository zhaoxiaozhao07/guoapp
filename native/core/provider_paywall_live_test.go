package core

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLiveHuangdouPaywallInfo(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true to touch live provider APIs")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	d := engine.downloader
	board, found := findRankingBoard("huangdou-all")
	if !found {
		t.Fatal("huangdou board missing")
	}
	page, err := d.loadRankingPage(ctx, board, 1, true)
	if err != nil || len(page.Items) == 0 {
		t.Fatalf("huangdou ranking failed: count=%d err=%v", len(page.Items), err)
	}
	seen := 0
	for _, item := range page.Items {
		if seen >= 8 {
			break
		}
		seen++
		title, chapters, err := d.fetchHuangdouChapters(ctx, item.Drama.SourceID)
		if err != nil || len(chapters) == 0 {
			continue
		}
		for _, chapter := range chapters {
			if !chapter.VIP {
				continue
			}
			t.Logf("huangdou %q chapter price=%d payType=%q bought=%v", title, chapter.Price, chapter.PayType, chapter.Bought)
			if chapter.Price <= 0 && chapter.PayType == "" {
				t.Fatalf("paid chapter %q has no paywall information", title)
			}
			return
		}
	}
	t.Skip("no paid huangdou chapter found in the first page")
}
