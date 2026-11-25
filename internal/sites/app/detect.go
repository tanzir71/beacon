package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/tanzir71/beacon/internal/i18n"
)

// Detection is the first matching rule for one app directory.
type Detection struct {
	Kind             Kind
	Command          []string
	Runtime          string
	Reason           string
	ReasonCopy       i18n.Copy `json:"-"`
	reasonNotice     i18n.Notice
	Name             string
	Description      string
	Icon             string
	Tags             []string
	Environment      map[string]string
	HealthPath       string
	PortEnv          string
	Index            *string
	SPA              bool
	DirectoryListing *bool
	BaseHref         string
	Autostart        bool
	Visibility       string
	Pinned           bool
	Hidden           bool
	Warnings         []ManifestWarning
}

// ManifestWarning is a non-fatal problem in a site manifest. Detection remains
// available so one bad optional setting never makes an app disappear.
type ManifestWarning struct {
	Code    string
	Message string
	Copy    i18n.Copy
}

// Detect applies the ordered app-detection rules implemented so far.
func Detect(root string) (Detection, error) {
	settings, err := readManifestSettings(root)
	if err != nil {
		return Detection{}, err
	}
	switch strings.ToLower(strings.TrimSpace(settings.Type)) {
	case "static":
		return withManifestSettings(Detection{Kind: KindStatic, Autostart: true}, settings), nil
	case "php":
		return withManifestSettings(Detection{Kind: KindPHP, Runtime: "php", Autostart: true}, settings), nil
	case "command":
		if command, commandErr := splitCommandLine(settings.Command); commandErr == nil && len(command) != 0 {
			return withManifestSettings(Detection{Kind: KindCommand, Command: command, Runtime: commandRuntime(command[0]), Autostart: true}, settings), nil
		}
	}
	procfileDetection, found, err := detectProcfile(root)
	if err != nil {
		return Detection{}, err
	}
	if found {
		return withManifestSettings(procfileDetection, settings), nil
	}
	packagePath := filepath.Join(root, "package.json")
	// #nosec G304 -- root is an app path from the read-only scanner.
	content, err := os.ReadFile(packagePath)
	if err == nil {
		var manifest struct {
			Main    string `json:"main"`
			Scripts struct {
				Start string `json:"start"`
			} `json:"scripts"`
		}
		if err := json.Unmarshal(content, &manifest); err != nil {
			return Detection{}, i18n.Errorf("inspection.errorParse", packagePath, err)
		}
		if manifest.Scripts.Start != "" {
			return withManifestSettings(Detection{
				Kind:         KindCommand,
				Command:      packageStartCommand(root),
				Runtime:      "node",
				reasonNotice: i18n.NewNotice("inspection.detectNodeStart"),
				Autostart:    true,
			}, settings), nil
		}
		if entry, reason := packageNodeEntry(root, manifest.Main); entry != "" {
			return withManifestSettings(Detection{
				Kind:         KindCommand,
				Command:      []string{"node", entry},
				Runtime:      "node",
				reasonNotice: reason,
				Autostart:    true,
			}, settings), nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Detection{}, i18n.Errorf("inspection.errorRead", packagePath, err)
	}
	php, err := detectPHP(root)
	if err != nil {
		return Detection{}, err
	}
	if php {
		return withManifestSettings(Detection{
			Kind:         KindPHP,
			Runtime:      "php",
			reasonNotice: i18n.NewNotice("inspection.detectPHP"),
			Autostart:    true,
		}, settings), nil
	}
	for _, candidate := range []string{"app.py", "main.py", "server.py", "wsgi.py"} {
		info, statErr := os.Stat(filepath.Join(root, candidate))
		if statErr == nil && info.Mode().IsRegular() {
			return withManifestSettings(Detection{
				Kind:         KindCommand,
				Command:      []string{"python", candidate},
				Runtime:      "python",
				reasonNotice: i18n.NewNotice("inspection.detectPython", candidate),
				Autostart:    true,
			}, settings), nil
		}
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return Detection{}, i18n.Errorf("inspection.errorInspect", filepath.Join(root, candidate), statErr)
		}
	}
	if executable, found, executableErr := singleExecutable(root); executableErr != nil {
		return Detection{}, executableErr
	} else if found {
		return withManifestSettings(Detection{
			Kind:         KindCommand,
			Command:      []string{executable},
			reasonNotice: i18n.NewNotice("inspection.detectExecutable", filepath.Base(executable)),
			Autostart:    true,
		}, settings), nil
	}

	return withManifestSettings(Detection{Kind: KindStatic, Autostart: true}, settings), nil
}

func detectPHP(root string) (bool, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return false, i18n.Errorf("inspection.errorInspectPHPApp", root, err)
	}
	hasPHP := false
	hasHTMLIndex := false
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := strings.ToLower(entry.Name())
		if name == "index.php" {
			return true, nil
		}
		if name == "index.html" || name == "index.htm" {
			hasHTMLIndex = true
		}
		if filepath.Ext(name) == ".php" {
			hasPHP = true
		}
	}
	return hasPHP && !hasHTMLIndex, nil
}

func detectProcfile(root string) (Detection, bool, error) {
	procfilePath := filepath.Join(root, "Procfile")
	// #nosec G304 -- root is an app path from the read-only scanner.
	file, err := os.Open(procfilePath)
	if errors.Is(err, os.ErrNotExist) {
		return Detection{}, false, nil
	}
	if err != nil {
		return Detection{}, false, i18n.Errorf("inspection.errorRead", procfilePath, err)
	}
	defer func() {
		_ = file.Close()
	}()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		kind, commandLine, found := strings.Cut(scanner.Text(), ":")
		if !found || strings.TrimSpace(kind) != "web" {
			continue
		}
		command := strings.Fields(strings.TrimSpace(commandLine))
		if len(command) == 0 {
			continue
		}
		return Detection{
			Kind:         KindCommand,
			Command:      command,
			Runtime:      commandRuntime(command[0]),
			reasonNotice: i18n.NewNotice("inspection.detectProcfile"),
			Autostart:    true,
		}, true, nil
	}
	if err := scanner.Err(); err != nil {
		return Detection{}, false, i18n.Errorf("inspection.errorScan", procfilePath, err)
	}
	return Detection{}, false, nil
}

func packageNodeEntry(root, mainEntry string) (string, i18n.Notice) {
	if mainEntry != "" {
		entry := filepath.Clean(filepath.FromSlash(mainEntry))
		if isRegularFile(filepath.Join(root, entry)) {
			return entry, i18n.NewNotice("inspection.detectNodeMain")
		}
	}
	for _, candidate := range []string{"index.js", "server.js"} {
		if isRegularFile(filepath.Join(root, candidate)) {
			return candidate, i18n.NewNotice("inspection.detectNodeFile", candidate)
		}
	}
	return "", i18n.Notice{}
}

func singleExecutable(root string) (string, bool, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false, i18n.Errorf("inspection.errorInspectExecutableApp", root, err)
	}
	var candidate os.DirEntry
	for _, entry := range entries {
		if IsManifestFile(entry.Name()) {
			continue
		}
		if candidate != nil {
			return "", false, nil
		}
		candidate = entry
	}
	if candidate == nil {
		return "", false, nil
	}
	info, err := candidate.Info()
	if err != nil {
		return "", false, i18n.Errorf("inspection.errorInspectExecutable", filepath.Join(root, candidate.Name()), err)
	}
	if !info.Mode().IsRegular() {
		return "", false, nil
	}
	isExecutable := runtime.GOOS == "windows" && strings.EqualFold(filepath.Ext(candidate.Name()), ".exe")
	if runtime.GOOS != "windows" {
		isExecutable = info.Mode().Perm()&0o111 != 0
	}
	if !isExecutable {
		return "", false, nil
	}
	return filepath.Join(root, candidate.Name()), true, nil
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func commandRuntime(command string) string {
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(command)), ".exe")
	switch name {
	case "node", "npm", "npx", "pnpm", "yarn", "bun":
		return "node"
	case "python", "python3", "py":
		return "python"
	default:
		return name
	}
}

type manifestSettings struct {
	Name             string            `json:"name"`
	Description      string            `json:"description"`
	Icon             string            `json:"icon"`
	Tags             []string          `json:"tags"`
	Type             string            `json:"type"`
	Command          string            `json:"command"`
	PortEnv          string            `json:"port_env"`
	Environment      map[string]string `json:"env"`
	HealthPath       string            `json:"health_path"`
	Autostart        *bool             `json:"autostart"`
	Index            *string           `json:"index"`
	SPA              bool              `json:"spa"`
	DirectoryListing *bool             `json:"directory_listing"`
	BaseHref         string            `json:"base_href"`
	Visibility       string            `json:"visibility"`
	Pinned           bool              `json:"pinned"`
	Hidden           bool              `json:"hidden"`
	Warnings         []ManifestWarning `json:"-"`
}

func readManifestSettings(root string) (manifestSettings, error) {
	manifestPath := filepath.Join(root, manifestName)
	// #nosec G304 -- root is an app path from the read-only scanner.
	content, err := os.ReadFile(manifestPath)
	if errors.Is(err, os.ErrNotExist) {
		manifestPath = filepath.Join(root, legacyManifestName)
		content, err = os.ReadFile(manifestPath) // #nosec G304 -- read-only legacy manifest in the same selected site.
	}
	if errors.Is(err, os.ErrNotExist) {
		return manifestSettings{}, nil
	}
	if err != nil {
		// The compatibility filename is an input detail, not product copy. Keep
		// the real site location and filesystem cause without leaking that name
		// through os.PathError's formatted path.
		var pathError *os.PathError
		if errors.As(err, &pathError) {
			err = pathError.Err
		}
		return manifestSettings{}, i18n.Errorf("inspection.errorReadSiteManifestIn", root, err)
	}
	var settings manifestSettings
	if err := json.Unmarshal(content, &settings); err != nil {
		return manifestSettings{Warnings: []ManifestWarning{manifestWarning("manifest_parse", "manifestParse", err.Error())}}, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(content, &fields); err == nil {
		known := map[string]struct{}{
			"name": {}, "description": {}, "icon": {}, "tags": {}, "type": {}, "command": {},
			"port_env": {}, "env": {}, "health_path": {}, "autostart": {}, "index": {}, "spa": {},
			"directory_listing": {}, "base_href": {}, "visibility": {}, "pinned": {}, "hidden": {},
		}
		for key := range fields {
			if _, ok := known[key]; !ok {
				settings.Warnings = append(settings.Warnings, manifestWarning("manifest_unknown_key", "manifestUnknownKey", strconv.Quote(key)))
			}
		}
	}
	return settings, nil
}

func withManifestSettings(detection Detection, settings manifestSettings) Detection {
	detection.Warnings = append(detection.Warnings, settings.Warnings...)
	detection.Name = strings.TrimSpace(settings.Name)
	detection.Description = strings.TrimSpace(settings.Description)
	if icon := strings.TrimSpace(settings.Icon); icon != "" {
		if validManifestRelativePath(icon) {
			detection.Icon = filepath.ToSlash(icon)
		} else {
			detection.Warnings = append(detection.Warnings, manifestWarning("manifest_icon", "manifestIcon", strconv.Quote(settings.Icon)))
		}
	}
	detection.Tags = cleanManifestTags(settings.Tags)
	if settings.Autostart != nil {
		detection.Autostart = *settings.Autostart
	}
	if settings.Environment != nil {
		detection.Environment = make(map[string]string, len(settings.Environment))
		for name, value := range settings.Environment {
			detection.Environment[name] = value
		}
	}
	if healthPath := strings.TrimSpace(settings.HealthPath); healthPath != "" {
		if strings.HasPrefix(healthPath, "/") {
			detection.HealthPath = healthPath
		} else {
			detection.Warnings = append(detection.Warnings, manifestWarning("manifest_health_path", "manifestHealthPath"))
		}
	}
	if portEnv := strings.TrimSpace(settings.PortEnv); portEnv != "" {
		if validEnvironmentName(portEnv) {
			detection.PortEnv = portEnv
		} else {
			detection.Warnings = append(detection.Warnings, manifestWarning("manifest_port_env", "manifestPortEnv", strconv.Quote(portEnv)))
		}
	}
	if settings.Index != nil {
		index := filepath.ToSlash(strings.TrimSpace(*settings.Index))
		if validManifestRelativePath(index) {
			detection.Index = &index
		} else {
			detection.Warnings = append(detection.Warnings, manifestWarning("manifest_index", "manifestIndex", strconv.Quote(*settings.Index)))
		}
	}
	detection.SPA = settings.SPA
	detection.DirectoryListing = settings.DirectoryListing
	switch strings.ToLower(strings.TrimSpace(settings.BaseHref)) {
	case "always":
		detection.BaseHref = "always"
	case "never":
		detection.BaseHref = "never"
	case "", "auto":
		detection.BaseHref = "auto"
	default:
		detection.BaseHref = "auto"
		detection.Warnings = append(detection.Warnings, manifestWarning("manifest_base_href", "manifestBaseHref", strconv.Quote(settings.BaseHref)))
	}
	switch visibility := strings.ToLower(strings.TrimSpace(settings.Visibility)); visibility {
	case "", "lan":
		detection.Visibility = "lan"
	case "local", "tailnet", "public":
		detection.Visibility = visibility
	default:
		detection.Visibility = "lan"
		detection.Warnings = append(detection.Warnings, manifestWarning("manifest_visibility", "manifestVisibility", strconv.Quote(settings.Visibility)))
	}
	detection.Pinned = settings.Pinned
	detection.Hidden = settings.Hidden

	manifestType := strings.ToLower(strings.TrimSpace(settings.Type))
	manifestCommand, commandErr := splitCommandLine(settings.Command)
	if commandErr != nil {
		detection.Warnings = append(detection.Warnings, manifestWarning("manifest_command", "manifestCommandQuotes"))
		manifestCommand = nil
	}
	if manifestType != "" {
		switch Kind(manifestType) {
		case KindStatic:
			detection.Kind = KindStatic
			detection.Command = nil
			detection.Runtime = ""
			detection.reasonNotice = i18n.NewNotice("inspection.detectStaticOverride")
		case KindPHP:
			detection.Kind = KindPHP
			detection.Command = nil
			detection.Runtime = "php"
			detection.reasonNotice = i18n.NewNotice("inspection.detectPHPOverride")
		case KindCommand:
			command := manifestCommand
			if len(command) == 0 && detection.Kind != KindCommand {
				detection.Warnings = append(detection.Warnings, manifestWarning("manifest_command", "manifestCommandEmpty"))
			} else {
				detection.Kind = KindCommand
				if len(command) != 0 {
					detection.Command = command
					detection.Runtime = commandRuntime(command[0])
				}
				detection.reasonNotice = i18n.NewNotice("inspection.detectCommandOverride")
			}
		default:
			detection.Warnings = append(detection.Warnings, manifestWarning("manifest_type", "manifestType", strconv.Quote(settings.Type)))
		}
	} else if command := manifestCommand; len(command) != 0 && detection.Kind == KindCommand {
		detection.Command = command
		detection.Runtime = commandRuntime(command[0])
		detection.reasonNotice = i18n.NewNotice("inspection.detectCommandSetting")
	}
	if detection.reasonNotice.Message != "" {
		detection.Reason = detection.reasonNotice.Message
		detection.ReasonCopy = detection.reasonNotice.Copy.Clone()
	}
	return detection
}

func splitCommandLine(value string) ([]string, error) {
	var arguments []string
	var current strings.Builder
	var quote rune
	started := false
	flush := func() {
		if started {
			arguments = append(arguments, current.String())
			current.Reset()
			started = false
		}
	}
	characters := []rune(strings.TrimSpace(value))
	for index := 0; index < len(characters); index++ {
		character := characters[index]
		if character == '\\' && quote != '\'' {
			if index+1 < len(characters) {
				next := characters[index+1]
				if next == '\\' || next == quote || (quote == 0 && strings.ContainsRune(" \t\r\n", next)) {
					current.WriteRune(next)
					index++
					started = true
					continue
				}
			}
			current.WriteRune(character)
			started = true
			continue
		}
		if quote != 0 {
			if character == quote {
				quote = 0
			} else {
				current.WriteRune(character)
			}
			started = true
			continue
		}
		switch character {
		case '\'', '"':
			quote = character
			started = true
		case ' ', '\t', '\r', '\n':
			flush()
		default:
			current.WriteRune(character)
			started = true
		}
	}
	if quote != 0 {
		return nil, i18n.Errorf("inspection.errorUnmatchedCommandQuoting")
	}
	flush()
	return arguments, nil
}

func cleanManifestTags(tags []string) []string {
	cleaned := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		key := strings.ToLower(tag)
		if tag == "" {
			continue
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		cleaned = append(cleaned, tag)
	}
	return cleaned
}

func validEnvironmentName(name string) bool {
	for index, character := range name {
		if (character >= 'A' && character <= 'Z') || (character >= 'a' && character <= 'z') || character == '_' || (index > 0 && character >= '0' && character <= '9') {
			continue
		}
		return false
	}
	return name != ""
}

func validManifestRelativePath(value string) bool {
	if value == "" || filepath.IsAbs(value) || strings.HasPrefix(value, "/") || strings.Contains(value, `\`) {
		return false
	}
	cleaned := path.Clean(value)
	return cleaned != "." && cleaned != ".." && !strings.HasPrefix(cleaned, "../")
}

func packageStartCommand(root string) []string {
	for _, candidate := range []struct {
		name    string
		command []string
	}{
		{name: "pnpm-lock.yaml", command: []string{"pnpm", "start"}},
		{name: "yarn.lock", command: []string{"yarn", "start"}},
		{name: "bun.lock", command: []string{"bun", "run", "start"}},
		{name: "bun.lockb", command: []string{"bun", "run", "start"}},
	} {
		if _, err := os.Stat(filepath.Join(root, candidate.name)); err == nil {
			return candidate.command
		}
	}
	return []string{"npm", "start"}
}

func manifestWarning(code, key string, arguments ...string) ManifestWarning {
	notice := i18n.NewNotice("notice."+key, arguments...)
	return ManifestWarning{Code: code, Message: notice.Message, Copy: notice.Copy}
}
