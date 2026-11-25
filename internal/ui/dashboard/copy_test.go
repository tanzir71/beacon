package dashboard

import (
	"regexp"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
)

// reviewedAsset resolves only catalog keys actually called by the shipped scripts.
// Wiring checks therefore continue to require both the action and its copy when
// code is split into lazy files or copy moves out of JavaScript literals.
func reviewedAsset(name string) ([]byte, error) {
	if name == "assets/index.html" {
		return RenderIndex("en", "", "auto")
	}
	data, err := assets.ReadFile(name)
	if err != nil || name != "assets/app.js" {
		return data, err
	}
	for _, module := range []string{"modules/chat.js", "modules/sites.js"} {
		part, readErr := modules.ReadFile(module)
		if readErr != nil {
			return nil, readErr
		}
		data = append(data, part...)
	}
	var boundCopy strings.Builder
	for _, call := range regexp.MustCompile(`text\('([A-Za-z0-9_-]+)'`).FindAllSubmatch(data, -1) {
		boundCopy.WriteString("\n")
		boundCopy.WriteString(i18n.Text("en", string(call[1])))
	}
	return []byte(strings.ReplaceAll(string(data), "&&", " && ") + boundCopy.String()), nil
}
