package core

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLiveDSDMemberEpisodePlaysWithoutAccount(t *testing.T) {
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
	probed := 0
	for _, drama := range fetchLiveDSDCatalogDramas(ctx, engine.downloader, t) {
		if probed >= 3 {
			break
		}
		_, sourceID, valid := splitProviderDramaID(drama.ID)
		if !valid {
			continue
		}
		if drama.VIP == nil || !*drama.VIP {
			continue
		}
		_, chapters, err := engine.downloader.GetHuangguoChapters(ctx, sourceDSD, sourceID)
		if err != nil || len(chapters) == 0 {
			t.Fatalf("dsd %s chapters failed: count=%d err=%v", sourceID, len(chapters), err)
		}
		media, err := engine.downloader.resolveDSDMedia(ctx, Task{DramaID: drama.ID, Chapter: chapters[0], Index: 1})
		if err != nil {
			t.Fatalf("dsd %s member episode resolve failed: %v", sourceID, err)
		}
		if !strings.Contains(media.URL, "sign=") {
			t.Fatalf("dsd %s expected signed playback address, got %s", sourceID, media.URL)
		}
		key, segment, err := engine.downloader.sourceProbeResources(ctx, media)
		if err != nil {
			t.Fatalf("dsd %s probe resources failed: %v", sourceID, err)
		}
		keyBytes, err := engine.downloader.sourceProbeBytes(ctx, key, media.Referer, true)
		if err != nil || len(keyBytes) == 0 {
			t.Fatalf("dsd %s key fetch failed: bytes=%d err=%v", sourceID, len(keyBytes), err)
		}
		segmentBytes, err := engine.downloader.sourceProbeBytes(ctx, segment, media.Referer, false)
		if err != nil || len(segmentBytes) == 0 {
			t.Fatalf("dsd %s segment fetch failed: bytes=%d err=%v", sourceID, len(segmentBytes), err)
		}
		t.Logf("dsd %s 会员分集免登录可播：切片 %d 个，密钥 %d 字节", sourceID, strings.Count(media.Playlist, "#EXTINF"), len(keyBytes))
		probed++
	}
	if probed == 0 {
		t.Fatal("no VIP dsd drama probed")
	}
}

func fetchLiveDSDCatalogDramas(ctx context.Context, downloader *Downloader, t *testing.T) []Drama {
	t.Helper()
	items, _, err := downloader.fetchDSDCatalogPage(ctx, 1, "", "")
	if err != nil || len(items) == 0 {
		t.Fatalf("dsd catalog failed: count=%d err=%v", len(items), err)
	}
	return items
}
