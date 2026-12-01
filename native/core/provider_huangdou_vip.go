package core

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

func huangdouPaidType(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "vip", "money", "coin", "coins", "points", "point", "gold":
		return true
	default:
		return false
	}
}

func huangdouVIPFlag(item map[string]any) *bool {
	var known *bool
	for _, key := range []string{"is_vip", "isVip"} {
		value := strings.ToLower(mapString(item, key))
		if value == "true" || value == "1" || value == "y" {
			result := true
			return &result
		}
		if value == "false" || value == "0" || value == "n" {
			result := false
			known = &result
		}
	}
	payType := strings.ToLower(mapString(item, "pay_type"))
	if huangdouPaidType(payType) {
		result := true
		return &result
	}
	if payType == "free" {
		result := false
		known = &result
	}
	for _, episode := range huangdouVIPEpisodes(item) {
		if episode > 0 {
			result := true
			return &result
		}
	}
	for _, episode := range huangdouList(item["episodes"]) {
		if huangdouPaidType(mapString(episode, "type")) {
			result := true
			return &result
		}
	}
	return known
}

func huangdouVIPEpisodes(item map[string]any) []int {
	var result []int
	for _, key := range []string{"vip_episodes", "coin_episodes", "points_episodes"} {
		if values, ok := item[key].([]any); ok {
			for _, value := range values {
				if index, err := strconv.Atoi(fmt.Sprint(value)); err == nil && index > 0 && index <= 10000 {
					result = append(result, index)
				}
			}
		}
	}
	return result
}

func huangdouDramaPaywall(item map[string]any) providerPaywall {
	paywall := providerPaywall{PayType: providerPayType(mapString(item, "pay_type"))}
	if price := providerInt(item["episode_price"]); price > 0 {
		paywall.Price = price
	}
	if free := providerInt(item["free_episodes"]); free > 0 {
		paywall.FreeEpisodes = free
	}
	if watchable, known := providerBool(item["can_vip_watch"]); known {
		value := watchable
		paywall.VIPWatchable = &value
	}
	for _, episode := range huangdouList(item["episodes"]) {
		if episodeType := mapString(episode, "type"); huangdouPaidType(episodeType) {
			paywall.Required = true
			if paywall.Price == 0 {
				paywall.Price = providerInt(episode["price"])
			}
			if strings.EqualFold(episodeType, "vip") {
				paywall.PayType = payTypeVIP
			}
			break
		}
	}
	if flag := huangdouVIPFlag(item); flag != nil && *flag {
		paywall.Required = true
		if paywall.PayType == payTypeFree {
			paywall.PayType = "money"
		}
	}
	return paywall
}

func huangdouEpisodePaywall(detail, episode map[string]any, seq int) providerPaywall {
	paywall := providerPaywall{PayType: payTypeFree}
	episodeType := strings.ToLower(strings.TrimSpace(mapString(episode, "type")))
	if episode != nil {
		if bought, known := providerBool(episode["bought"]); known && bought {
			paywall.PayType = providerPayType(episodeType)
			paywall.Price = providerInt(episode["price"])
			paywall.Bought = true
			return paywall
		}
		if isBuy, known := providerBool(episode["is_buy"]); known && isBuy {
			paywall.PayType = providerPayType(episodeType)
			paywall.Price = providerInt(episode["price"])
			paywall.Bought = true
			return paywall
		}
	}
	if huangdouPaidType(episodeType) {
		paywall.Required = true
		paywall.PayType = providerPayType(episodeType)
		paywall.Price = providerInt(episode["price"])
		return paywall
	}
	if episodeType == "free" {
		return paywall
	}
	for _, index := range huangdouVIPEpisodes(detail) {
		if index == seq {
			paywall.Required = true
			paywall.PayType = "money"
			paywall.Price = providerInt(detail["episode_price"])
			return paywall
		}
	}
	if flag := huangdouVIPFlag(episode); flag != nil && *flag {
		paywall.Required = true
		paywall.PayType = providerPayType(firstNonEmpty(mapString(episode, "type"), mapString(detail, "pay_type")))
		paywall.Price = providerInt(firstNonEmptyValue(episode["price"], detail["episode_price"]))
		return paywall
	}
	if huangdouPaidType(mapString(detail, "pay_type")) {
		free := providerInt(detail["free_episodes"])
		if seq > free {
			paywall.Required = true
			paywall.PayType = providerPayType(mapString(detail, "pay_type"))
			paywall.Price = providerInt(detail["episode_price"])
		}
	}
	return paywall
}

func huangdouEpisodeVIP(detail, episode map[string]any, seq int) bool {
	return huangdouEpisodePaywall(detail, episode, seq).Required
}

func firstNonEmptyValue(values ...any) any {
	for _, value := range values {
		if text := strings.TrimSpace(nativeText(value)); text != "" && text != "0" {
			return value
		}
	}
	return nil
}

func huangdouPaywallMessage(paywall providerPaywall, seq int) string {
	label := providerPaywallLabel(paywall)
	if label == "" {
		label = "付费"
	}
	if paywall.FreeEpisodes > 0 && seq > paywall.FreeEpisodes {
		return fmt.Sprintf("黄豆第 %d 集需要付费解锁（%s，前 %d 集免费），请在黄豆站内购买后再播放", seq, label, paywall.FreeEpisodes)
	}
	return fmt.Sprintf("黄豆第 %d 集需要付费解锁（%s），请在黄豆站内购买后再播放", seq, label)
}

func huangdouEpisodeRow(detail map[string]any, seq int) map[string]any {
	for index, episode := range huangdouList(detail["episodes"]) {
		value := atoiDefault(firstNonEmpty(mapString(episode, "seq"), mapString(episode, "episode"), mapString(episode, "ep")), index+1)
		if value == seq {
			return episode
		}
	}
	return nil
}

func (d *Downloader) huangdouPreviewMessage(ctx context.Context, sourceID string, seq int) string {
	defaultMessage := "黄豆仅提供试看，未取得该集正片；不会把试看内容当作完整分集"
	detail, err := d.huangdouDetail(ctx, sourceID)
	if err != nil || detail == nil {
		return defaultMessage
	}
	paywall := huangdouEpisodePaywall(detail, huangdouEpisodeRow(detail, seq), seq)
	if !paywall.Required && paywall.Price == 0 {
		return defaultMessage
	}
	return huangdouPaywallMessage(paywall, seq)
}
