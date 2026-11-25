package main

import (
	"flag"
	"io"
	"net/http"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/config"
)

// Writers carry immutable command-local language metadata. Their Write method
// delegates unchanged, so JSON, message bodies and raw logs are never translated.
type commandOutput struct {
	io.Writer
	language string
	explicit bool
}

type commandLanguageTransport struct {
	base      http.RoundTripper
	authority string
	language  string
}

func (transport commandLanguageTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.URL.Scheme != "http" || request.URL.Host != transport.authority {
		return nil, i18n.Errorf("cli.localAuthorityOnly")
	}
	owned := request.Clone(request.Context())
	owned.Header.Set("Accept-Language", transport.language)
	return transport.base.RoundTrip(owned)
}

func (transport commandLanguageTransport) CloseIdleConnections() {
	if closer, ok := transport.base.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

func commandLocale(writer io.Writer) string {
	if output, ok := writer.(commandOutput); ok {
		return output.language
	}
	return "en"
}

// The desktop boundary adopts the just-completed setup choice. An explicit
// command language remains authoritative; existing writers are copied, not mutated.
func setupCommandOutputs(stdout, stderr io.Writer, configPath string) (io.Writer, io.Writer) {
	if output, ok := stderr.(commandOutput); ok && output.explicit {
		return stdout, stderr
	}
	configuration, err := config.Load(configPath)
	if err != nil {
		return stdout, stderr
	}
	language := i18n.Normalize(configuration.People.Language)
	if language == "" {
		return stdout, stderr
	}
	wrap := func(writer io.Writer) io.Writer {
		if output, ok := writer.(commandOutput); ok {
			output.language = language
			return output
		}
		return commandOutput{Writer: writer, language: language}
	}
	return wrap(stdout), wrap(stderr)
}

func commandText(writer io.Writer, key string) string {
	return i18n.Text(commandLocale(writer), key)
}

func commandPrintf(writer io.Writer, key string, arguments ...any) (int, error) {
	return io.WriteString(writer, i18n.Format(commandLocale(writer), key, arguments...))
}

func commandLanguage(arguments []string, configPath string) (string, []string, error) {
	language := "en"
	if configPath == "" {
		configPath, _ = config.DefaultPath()
	}
	if configPath != "" {
		if configuration, err := config.Load(configPath); err == nil {
			if saved := i18n.Normalize(configuration.People.Language); saved != "" {
				language = saved
			}
		}
	}
	selected := false
	for len(arguments) > 0 && (arguments[0] == "--lang" || strings.HasPrefix(arguments[0], "--lang=")) {
		if selected {
			return language, nil, i18n.Errorf("cli.duplicateLanguage")
		}
		_, value, inline := strings.Cut(arguments[0], "=")
		arguments = arguments[1:]
		if !inline {
			if len(arguments) == 0 {
				return language, nil, i18n.Errorf("cli.languageNeedsValue")
			}
			value, arguments = arguments[0], arguments[1:]
		}
		normalized := i18n.Normalize(value)
		if normalized == "" {
			return language, nil, i18n.Errorf("cli.unsupportedLanguage", value)
		}
		language, selected = normalized, true
	}
	return language, arguments, nil
}

func commandFlags(name string, output io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		_, _ = commandPrintf(output, "cli.flagUsage", name)
		flags.PrintDefaults()
	}
	return flags
}
