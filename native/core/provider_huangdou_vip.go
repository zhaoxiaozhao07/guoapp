package core

import (
	"fmt"
	"strconv"
	"strings"
)

func huangdouPaidType(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "vip", "money", "coin", "points":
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

func huangdouEpisodeVIP(detail, episode map[string]any, seq int) bool {
	episodeType := strings.ToLower(mapString(episode, "type"))
	if huangdouPaidType(episodeType) {
		return true
	}
	if episodeType == "free" {
		return false
	}
	for _, index := range huangdouVIPEpisodes(detail) {
		if index == seq {
			return true
		}
	}
	if flag := huangdouVIPFlag(episode); flag != nil {
		return *flag
	}
	if huangdouPaidType(mapString(detail, "pay_type")) {
		free, err := strconv.Atoi(mapString(detail, "free_episodes"))
		return err == nil && free >= 0 && seq > free
	}
	return false
}
