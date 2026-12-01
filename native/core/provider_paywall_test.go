package core

import (
	"context"
	"testing"
)

func TestProviderChallengeConfigParsing(t *testing.T) {
	body := `<!doctype html><html><body><script id="__cdnlah_pow_config" type="application/json">` +
		`{"seed":"6b0e27ff.940cdc078a736e7e.40eeb39f","difficulty":4,"verify_path":"/__cdnlah/pow/verify","redirect":"/p/66","challenge_cookie":"_chg_ab","metadata_field":"challenge_metadata"}` +
		`</script></body></html>`
	challenge, found := parseProviderChallenge([]byte(body))
	if !found {
		t.Fatal("challenge config not recognised")
	}
	if challenge.Difficulty != 4 || challenge.ChallengeCookie != "_chg_ab" || challenge.Redirect != "/p/66" {
		t.Fatalf("unexpected challenge config: %+v", challenge)
	}
	if _, found := parseProviderChallenge([]byte("<html>normal</html>")); found {
		t.Fatal("plain page treated as challenge")
	}
	nonce, err := providerChallengeNonce(context.Background(), challenge.Seed, challenge.Difficulty)
	if err != nil {
		t.Fatal(err)
	}
	if len(nonce) != 16 {
		t.Fatalf("nonce %q is not 16 hex digits", nonce)
	}
}

func TestProviderPaywallLabels(t *testing.T) {
	cases := []struct {
		paywall providerPaywall
		label   string
	}{
		{providerPaywall{PayType: payTypeVIP}, "VIP 专享"},
		{providerPaywall{PayType: "money", Price: 48}, "48 金币/集"},
		{providerPaywall{PayType: "money"}, "付费解锁"},
		{providerPaywall{PayType: payTypeFree}, ""},
	}
	for _, item := range cases {
		if label := providerPaywallLabel(item.paywall); label != item.label {
			t.Fatalf("label %q != %q for %+v", label, item.label, item.paywall)
		}
	}
}

func TestHuangdouEpisodePaywall(t *testing.T) {
	detail := map[string]any{
		"pay_type":      "money",
		"episode_price": "48",
		"free_episodes": "0",
	}
	paid := huangdouEpisodePaywall(detail, map[string]any{"seq": "1", "type": "coin", "price": "48"}, 1)
	if !paid.Required || paid.Price != 48 || paid.PayType != "money" {
		t.Fatalf("paid episode not detected: %+v", paid)
	}
	bought := huangdouEpisodePaywall(detail, map[string]any{"seq": "1", "type": "coin", "price": "48", "bought": true}, 1)
	if bought.Required || !bought.Bought {
		t.Fatalf("purchased episode marked as locked: %+v", bought)
	}
	free := huangdouEpisodePaywall(detail, map[string]any{"seq": "2", "type": "free"}, 2)
	if free.Required {
		t.Fatalf("free episode marked as paid: %+v", free)
	}
	vipOnly := huangdouEpisodePaywall(map[string]any{"pay_type": "vip", "free_episodes": "2"}, nil, 3)
	if !vipOnly.Required || vipOnly.PayType != payTypeVIP {
		t.Fatalf("vip episode not detected: %+v", vipOnly)
	}
	if huangdouEpisodePaywall(map[string]any{"pay_type": "vip", "free_episodes": "2"}, nil, 1).Required {
		t.Fatal("episode inside the free window marked as paid")
	}
}
