package web

import "testing"

func TestSubscriptionFormatForUA(t *testing.T) {
	cases := []struct {
		ua   string
		want string
	}{
		{"Hiddify/2.5.7 (Linux; Android 14)", "hiddify"},
		{"sing-box 1.11.0", "hiddify"},
		{"SFA/1.11.0 (Linux; Android)", "hiddify"},
		{"ClashMetaForAndroid/2.11.1", "clash"},
		{"mihomo/1.19.0", "clash"},
		{"Karing/1.2.0", "clash"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) Safari/604.1", ""},
		{"curl/8.5.0", ""},
	}
	for _, tc := range cases {
		if got := subscriptionFormatForUA(tc.ua); got != tc.want {
			t.Errorf("subscriptionFormatForUA(%q) = %q, want %q", tc.ua, got, tc.want)
		}
	}
}
