package core

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLivePiguoWorkProofChallenge(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true to touch live provider pages")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	dramas, more, err := engine.downloader.fetchDuanjuCatalogPage(ctx, sourcePiguo, 1, "")
	if err != nil {
		t.Fatalf("piguo catalog failed: %v", err)
	}
	if len(dramas) == 0 {
		t.Fatalf("piguo catalog returned no dramas (more=%t)", more)
	}
	t.Logf("piguo catalog parsed %d dramas, more=%t", len(dramas), more)

	search, err := engine.downloader.searchDuanju(ctx, sourcePiguo, "逆袭")
	if err != nil || len(search) == 0 {
		search, err = engine.downloader.searchDuanju(ctx, sourcePiguo, "都市")
	}
	if err != nil {
		t.Fatalf("piguo search failed: %v", err)
	}
	if len(search) == 0 {
		t.Fatalf("piguo search returned no dramas")
	}
	t.Logf("piguo search returned %d dramas", len(search))

	sourceID := strings.TrimSpace(search[0].SourceID)
	if sourceID == "" {
		t.Fatalf("piguo search result has no source id")
	}
	drama, chapters, err := engine.downloader.fetchMaccmsDetail(ctx, sourcePiguo, sourceID)
	if err != nil || len(chapters) == 0 {
		t.Fatalf("piguo detail failed: chapters=%d err=%v", len(chapters), err)
	}
	t.Logf("piguo detail %q chapters=%d", drama.DisplayTitle(), len(chapters))
}
