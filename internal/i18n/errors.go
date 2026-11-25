package i18n

import (
	"errors"
	"fmt"
	"strings"
)

// Localized is implemented by diagnostics that retain their catalog key until
// they reach a user's language boundary. OS errors and user data remain intact.
type Localized interface {
	Localize(locale string) string
}

// ErrorText resolves a structured diagnostic at a user-facing boundary. Raw
// errors remain diagnostic data; they are never translated by matching strings.
func ErrorText(locale string, err error) string {
	if err == nil {
		return ""
	}
	if localized, ok := err.(Localized); ok {
		return localized.Localize(locale)
	}
	return err.Error()
}

func localizedArgument(locale string, value any) any {
	if diagnostic, ok := value.(Localized); ok {
		return renderedDiagnostic{value: diagnostic.Localize(locale)}
	}
	return value
}

type renderedDiagnostic struct{ value string }

func (diagnostic renderedDiagnostic) Error() string { return diagnostic.value }

// Format renders catalog printf copy, localizing structured diagnostic arguments
// once. It never interprets user arguments as another format string.
func Format(locale, key string, arguments ...any) string {
	owned := make([]any, len(arguments))
	for index, value := range arguments {
		owned[index] = localizedArgument(locale, value)
	}
	return fmt.Sprintf(Text(locale, key), owned...)
}

type diagnostic struct {
	key       string
	arguments []any
	wrapped   error
}

// Errorf retains a printf catalog key and the original error chain. Error()
// defaults to English for logs; interface boundaries call Localize explicitly.
func Errorf(key string, arguments ...any) error {
	return &diagnostic{key: key, arguments: append([]any(nil), arguments...), wrapped: fmt.Errorf(Text("en", key), arguments...)}
}

func (diagnostic *diagnostic) Error() string { return diagnostic.wrapped.Error() }
func (diagnostic *diagnostic) Unwrap() error { return diagnostic.wrapped }
func (diagnostic *diagnostic) Localize(locale string) string {
	owned := make([]any, len(diagnostic.arguments))
	for index, value := range diagnostic.arguments {
		owned[index] = localizedArgument(locale, value)
	}
	return fmt.Errorf(Text(locale, diagnostic.key), owned...).Error()
}

type joinedDiagnostic struct {
	causes []error
	joined error
}

// Join preserves errors.Join's ordering, English text and error chains while
// retaining each owned diagnostic's language binding for the final boundary.
func Join(causes ...error) error {
	joined := errors.Join(causes...)
	if joined == nil {
		return nil
	}
	owned := make([]error, 0, len(causes))
	for _, cause := range causes {
		if cause != nil {
			owned = append(owned, cause)
		}
	}
	return &joinedDiagnostic{causes: owned, joined: joined}
}

func (diagnostic *joinedDiagnostic) Error() string { return diagnostic.joined.Error() }
func (diagnostic *joinedDiagnostic) Unwrap() []error {
	return append([]error(nil), diagnostic.causes...)
}
func (diagnostic *joinedDiagnostic) Localize(locale string) string {
	parts := make([]string, len(diagnostic.causes))
	for index, cause := range diagnostic.causes {
		parts[index] = ErrorText(locale, cause)
	}
	return strings.Join(parts, "\n")
}
