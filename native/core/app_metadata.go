package core

import (
	"context"
	"errors"
	"net/url"
	"time"
)

func nativeNeedsExtraMetadata(drama nativeDrama) bool {
	if !isHuangguoProviderSource(drama.Source) {
		return false
	}
	return drama.Episodes <= 0 || drama.Source == sourceHongguo && drama.OnlineDate == ""
}

func (engine *nativeEngine) nativeExtraMetadata(ctx context.Context, drama nativeDrama) (nativeDrama, error) {
	source, id, valid := splitProviderDramaID(drama.ID)
	if !valid {
		return drama, errors.New("剧集信息无效")
	}
	if drama.Source == "" {
		drama.Source, drama.SourceID = source, id
	}
	if !nativeNeedsExtraMetadata(drama) {
		return drama, nil
	}
	if drama.Episodes <= 0 {
		if cached, ok := engine.cachedDramaMetadata(drama.ID); ok && cached.Episodes > 0 {
			drama = mergeNativeDrama(drama, cached)
			if !nativeNeedsExtraMetadata(drama) {
				return drama, nil
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.WithValue(ctx, backgroundCatalogKey{}, true), 15*time.Second)
	defer cancel()
	var raw Drama
	var chapters []Chapter
	var err error
	switch source {
	case sourceHongguo:
		if !hongguoNumericID.MatchString(id) {
			return drama, errors.New("红果剧集 ID 无效")
		}
		if drama.Episodes <= 0 {
			cached := engine.downloader.hongguoCachedDrama(Drama{ID: drama.ID, Title: drama.Title, Source: source})
			if cached.ID == drama.ID {
				drama = mergeNativeDrama(drama, nativeNormalize(cached))
			}
		}
		if drama.OnlineDate == "" || drama.Episodes <= 0 {
			body, fetchErr := engine.downloader.fetchProviderText(ctx, hongguoBaseURL+"/detail?series_id="+url.QueryEscape(id), hongguoBaseURL+"/")
			if fetchErr == nil {
				if parsed, parseErr := parseHongguoSortDetail(body, id); parseErr == nil {
					raw = parsed
				} else if drama.Episodes > 0 {
					return drama, parseErr
				}
			} else if drama.Episodes > 0 {
				return drama, fetchErr
			}
		}
		if raw.ID == drama.ID {
			drama = mergeNativeDrama(drama, nativeNormalize(raw))
		}
		if drama.Episodes <= 0 {
			_, chapters, err = engine.downloader.fetchHongguoChapters(ctx, id)
			if err != nil {
				return drama, err
			}
			if len(chapters) > 0 {
				drama.Episodes = len(chapters)
			}
		}
		return drama, ctx.Err()
	case sourceHuangguoAI:
		raw, chapters, err = engine.downloader.fetchHuangguoAIDetail(ctx, id)
	case sourceHuangju:
		raw, chapters, err = engine.downloader.fetchHuangjuDetail(ctx, id)
	case sourceYeguo:
		raw, chapters, err = engine.downloader.fetchYeguoDetail(ctx, id)
	case sourceDSD:
		raw, chapters, err = engine.downloader.fetchDSDDetail(ctx, id)
	default:
		if isDuanjuProviderSource(source) {
			raw, chapters, err = engine.downloader.fetchDuanjuDetail(ctx, source, id)
		}
	}
	if err != nil {
		return drama, err
	}
	if raw.ID == drama.ID {
		drama = mergeNativeDrama(drama, nativeNormalize(raw))
	}
	if len(chapters) > 0 {
		if source == sourceHuangju || source == sourceYeguo {
			drama.Episodes = max(drama.Episodes, len(chapters))
		} else {
			drama.Episodes = len(chapters)
		}
	}
	return drama, ctx.Err()
}

func (engine *nativeEngine) nativeMetadata(ctx context.Context, drama nativeDrama) (any, error) {
	fresh, err := engine.nativeExtraMetadata(ctx, drama)
	if err != nil {
		return nil, err
	}
	warning := ""
	if err := engine.saveDetailMetadata(fresh); err != nil {
		warning = err.Error()
	}
	return map[string]any{"drama": fresh, "warning": warning}, nil
}
