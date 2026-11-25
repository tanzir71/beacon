package doctor

import (
	"fmt"

	"github.com/tanzir71/beacon/internal/i18n"
)

// Report facts retain their copy key until rendering, so one read-only snapshot
// can be written in either language without repeating probes or changing data.
type reportText struct {
	key       string
	arguments []any
	value     any
}

func message(key string, arguments ...any) reportText {
	return reportText{key: "doctor." + key, arguments: append([]any(nil), arguments...)}
}

func data(value any) reportText { return reportText{value: value} }

func (text reportText) Localize(language string) string {
	if text.key != "" {
		return i18n.Text(language, text.key, text.arguments...)
	}
	if localized, ok := text.value.(i18n.Localized); ok {
		return localized.Localize(language)
	}
	if err, ok := text.value.(error); ok {
		return i18n.ErrorText(language, err)
	}
	return fmt.Sprint(text.value)
}
