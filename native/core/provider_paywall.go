package core

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	payTypeFree = "free"
	payTypeVIP  = "vip"
)

type providerPaywall struct {
	PayType      string
	Price        int
	FreeEpisodes int
	VIPWatchable *bool
	Required     bool
	Bought       bool
}

func providerPayType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "vip":
		return payTypeVIP
	case "money", "coin", "coins", "points", "gold":
		return "money"
	case "free", "":
		return payTypeFree
	default:
		return payTypeFree
	}
}

func providerBool(raw any) (bool, bool) {
	switch value := raw.(type) {
	case bool:
		return value, true
	case string:
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "true", "1", "y", "yes":
			return true, true
		case "false", "0", "n", "no":
			return false, true
		}
	case float64:
		return value != 0, true
	case int:
		return value != 0, true
	}
	return false, false
}

func providerPaywallLabel(paywall providerPaywall) string {
	switch {
	case paywall.PayType == payTypeVIP:
		return "VIP 专享"
	case paywall.Price > 0:
		return fmt.Sprintf("%d 金币/集", paywall.Price)
	case paywall.PayType == "money":
		return "付费解锁"
	default:
		return ""
	}
}

func providerInt(raw any) int {
	if number, err := strconv.Atoi(strings.TrimSpace(nativeText(raw))); err == nil && number >= 0 && number <= 1_000_000 {
		return number
	}
	return 0
}
