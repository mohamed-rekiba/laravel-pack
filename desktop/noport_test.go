package desktop

import (
	"testing"

	"github.com/mohamed-rekiba/laravel-pack/internal/config"
)

func TestADeepLinkOpensItsPathInTheApp(t *testing.T) {
	cfg := config.Config{DeepLink: &config.DeepLink{Scheme: "notes"}}
	for link, want := range map[string]string{
		"notes://auth/callback?code=1&state=s": "/auth/callback?code=1&state=s",
		"NOTES://notes/7":                      "/notes/7",
		"notes:///settings":                    "/settings",
		"notes:inbox":                          "/inbox",
		"notes://":                             "/",
		"other://auth/callback":                "",
		"https://example.com/":                 "",
		"--flag":                               "",
	} {
		if got := deepLinkPath(cfg, link); got != want {
			t.Errorf("deepLinkPath(%q) = %q, want %q", link, got, want)
		}
	}
	if got := deepLinkPath(config.Config{}, "notes://x"); got != "" {
		t.Errorf("with no deepLink, deepLinkPath = %q, want none", got)
	}
}
