package resources

import (
	"strings"
	"testing"
)

func TestInlineThemeKeepsPaletteWithoutAssetRequests(t *testing.T) {
	inline := string(InlineThemeCSS())
	if strings.Contains(inline, "url(") || strings.Contains(inline, "@font-face") {
		t.Fatal("standalone pages must not request protected resources")
	}
	for _, line := range strings.Split(themeCSS, "\n") {
		if strings.Contains(line, "--") && !strings.Contains(inline, line) {
			t.Fatalf("standalone theme lost canonical palette: %s", line)
		}
	}
}
