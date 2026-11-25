package i18n

import "fmt"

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
