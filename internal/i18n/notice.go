package i18n

import (
	"regexp"
	"strconv"
	"strings"
)

// Copy retains owned notice copy across storage and publication. Arguments are
// data, never format strings. A zero or unrecognised descriptor uses its fallback.
type Copy struct {
	Key       string   `json:"key"`
	Arguments []string `json:"arguments,omitempty"`
}

var noticeArgument = regexp.MustCompile(`\{(\d+)\}`)

// Text accepts complete notice and app-detection descriptors. Old state
// and descriptors from a newer binary keep their original human-readable text.
func (descriptor Copy) Text(locale, fallback string) string {
	if !strings.HasPrefix(descriptor.Key, "notice.") && !strings.HasPrefix(descriptor.Key, "inspection.detect") {
		return fallback
	}
	english, ok := tables["en"][descriptor.Key]
	if !ok {
		return fallback
	}
	count := 0
	for _, match := range noticeArgument.FindAllStringSubmatch(english, -1) {
		index, err := strconv.Atoi(match[1])
		if err != nil {
			return fallback
		}
		count = max(count, index+1)
	}
	if len(descriptor.Arguments) != count {
		return fallback
	}
	arguments := make([]any, len(descriptor.Arguments))
	for index, value := range descriptor.Arguments {
		arguments[index] = value
	}
	return Text(locale, descriptor.Key, arguments...)
}

// Clone gives a consumer its own argument collection.
func (descriptor Copy) Clone() Copy {
	descriptor.Arguments = append([]string(nil), descriptor.Arguments...)
	return descriptor
}

// Notice carries an English fallback alongside optional localized copy.
type Notice struct {
	Message    string `json:"message"`
	Copy       Copy   `json:"copy,omitzero"`
	diagnostic error  // Live error chain; serialization retains only its fallback.
}

// ErrorNotice carries a live diagnostic through warning publication. Serializing
// it intentionally retains the English fallback without encoding private causes.
func ErrorNotice(diagnostic error) Notice {
	if diagnostic == nil {
		return Notice{}
	}
	return Notice{Message: diagnostic.Error(), diagnostic: diagnostic}
}

// NewNotice captures arguments before the producer's caller can mutate them.
func NewNotice(key string, arguments ...string) Notice {
	descriptor := Copy{Key: key, Arguments: append([]string(nil), arguments...)}
	return Notice{Message: descriptor.Text("en", key), Copy: descriptor}
}

// Localize renders a notice at its user-facing language boundary.
func (notice Notice) Localize(locale string) string {
	if notice.diagnostic != nil {
		return ErrorText(locale, notice.diagnostic)
	}
	return notice.Copy.Text(locale, notice.Message)
}
func (notice Notice) String() string { return notice.Message }

// CloneNotices gives a consumer exclusive ownership of every mutable argument.
func CloneNotices(source []Notice) []Notice {
	if source == nil {
		return nil
	}
	result := make([]Notice, len(source))
	for index, notice := range source {
		notice.Copy = notice.Copy.Clone()
		result[index] = notice
	}
	return result
}

// NoticeTexts renders a snapshot without modifying its stored language-neutral descriptor.
func NoticeTexts(source []Notice, locale string) []string {
	result := make([]string, len(source))
	for index, notice := range source {
		result[index] = notice.Localize(locale)
	}
	return result
}
