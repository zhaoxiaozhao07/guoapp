package core

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLiveHuangdouPaidEpisodeFallsBackToPreview(t *testing.T) {
	if os.Getenv("CHECK_LIVE_PROVIDERS") != "true" {
		t.Skip("set CHECK_LIVE_PROVIDERS=true to touch live provider text APIs")
	}
	engine, err := newNativeEngine(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(engine.downloads.close)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	client := newHuangdouAPIClient(engine.downloader)
	var decoded any
	if err := client.call(ctx, "/drama/list", map[string]any{"page": "1", "page_size": "30"}, &decoded); err != nil {
		t.Fatalf("huangdou catalog failed: %v", err)
	}
	probed := 0
	for _, row := range huangdouList(decoded) {
		if probed >= 3 {
			break
		}
		drama := huangdouDramaFromMap(row)
		if drama.ID == "" {
			continue
		}
		_, sourceID, _ := splitProviderDramaID(drama.ID)
		_, chapters, err := engine.downloader.GetHuangguoChapters(ctx, sourceHuangdou, sourceID)
		if err != nil {
			continue
		}
		var paid *Chapter
		for i := range chapters {
			if chapters[i].VIP {
				paid = &chapters[i]
				break
			}
		}
		if paid == nil {
			continue
		}
		media, err := engine.downloader.resolveProviderMedia(ctx, Task{DramaID: drama.ID, Chapter: *paid, Index: 1})
		if err != nil {
			t.Fatalf("huangdou %s paid episode failed: %v", sourceID, err)
		}
		if !media.Preview || media.Notice == "" {
			t.Fatalf("huangdou %s expected preview fallback, got preview=%t notice=%q", sourceID, media.Preview, media.Notice)
		}
		_, segment, err := engine.downloader.sourceProbeResources(ctx, media)
		if err != nil {
			t.Fatalf("huangdou %s preview resource failed: %v", sourceID, err)
		}
		body, err := engine.downloader.sourceProbeBytes(ctx, segment, media.Referer, false)
		if err != nil || len(body) == 0 {
			t.Fatalf("huangdou %s preview bytes failed: bytes=%d err=%v", sourceID, len(body), err)
		}
		t.Logf("huangdou %s 付费集返回试看：%s", sourceID, media.Notice)
		probed++
	}
	if probed == 0 {
		t.Fatal("no paid huangdou episode probed")
	}
}
