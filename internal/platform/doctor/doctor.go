// Package doctor builds Beacon's complete, read-only support report.
package doctor

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/platform/autostart"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/state"
	"github.com/tanzir71/beacon/internal/sites/app"
	"github.com/tanzir71/beacon/internal/sites/scanner"
)

const diagnosticTimeout = 10 * time.Second

type severity int

const (
	severityOK severity = iota
	severityWarning
	severityFailure
)

// Options names the local files and build identity inspected by Diagnose.
type Options struct{ ConfigPath, StatePath, LogDirectory, Version, Commit string }

// ServiceStatus is lifecycle evidence returned by the existing local services API.
// Running does not establish readiness or network reachability.
type ServiceStatus struct {
	Enabled   bool
	State     string
	LastError string
}

// Probes supplies platform boundaries. Zero platform fields use production probes.
// Services is optional; nil reports unavailable facts without opening a connection.
type Probes struct {
	OS               string
	LookPath         func(string) (string, error)
	RunCommand       func(string, ...string) ([]byte, error)
	ProbeMDNS        func() error
	AutostartEnabled func() (bool, error)
	Services         func() (map[string]ServiceStatus, error)
}

type check struct {
	severity      severity
	label, detail reportText
	required      bool
}

// Report is the ordered diagnostic snapshot and its required-failure state.
type Report struct{ checks []check }

// Diagnose inspects the local Beacon setup without changing it.
func Diagnose(options Options, probes Probes) Report {
	probes = completeProbes(probes)
	report := Report{}
	report.add(severityOK, message("version"), message("versionDetail", options.Version, options.Commit), false)
	configuration, configErr := config.Load(options.ConfigPath)
	if configErr != nil {
		report.add(severityFailure, message("configuration"), data(configErr), true)
		configuration = config.Default()
	} else {
		report.add(severityOK, message("configuration"), data(options.ConfigPath), false)
	}
	if options.StatePath == "" {
		var err error
		options.StatePath, err = state.DefaultPath()
		if err != nil {
			report.add(severityFailure, message("port"), message("stateUnavailable", err), true)
		}
	}
	snapshot, stateErr := state.Load(options.StatePath)
	if stateErr != nil {
		report.add(severityFailure, message("port"), data(stateErr), true)
	} else {
		report.addCheck(portCheck(configuration, snapshot))
	}
	addIdentityChecks(&report, configuration, options.StatePath)
	addServiceChecks(&report, probes)
	addWindowsChecks(&report, probes)
	addRootChecks(&report, configuration)
	scan, scanErr := scanner.Scan(scanner.Options{Roots: configuration.Server.AppsRoots, Registered: configuration.Server.RegisteredApps})
	if scanErr != nil {
		report.add(severityFailure, message("sites"), data(scanErr), true)
	} else {
		addAppChecks(&report, scan)
	}
	addRuntimeChecks(&report, scan.Apps, probes)
	addMDNSCheck(&report, probes)
	addTailscaleCheck(&report, probes)
	addAutostartCheck(&report, probes)
	if options.LogDirectory == "" && options.StatePath != "" {
		options.LogDirectory = filepath.Join(filepath.Dir(options.StatePath), "logs")
	}
	addLogChecks(&report, options.LogDirectory)
	return report
}

// RequiredFailure reports whether configured installation requirements failed.
func (report Report) RequiredFailure() bool {
	for _, item := range report.checks {
		if item.required && item.severity == severityFailure {
			return true
		}
	}
	return false
}

// Write renders the captured facts in the selected language, defaulting to English.
// It performs no probes, reads or writes beyond the supplied output writer.
func (report Report) Write(output io.Writer, languages ...string) error {
	language := "en"
	if len(languages) > 0 {
		language = languages[0]
	}
	for _, item := range report.checks {
		status := "ok"
		switch item.severity {
		case severityWarning:
			status = "warn"
		case severityFailure:
			status = "fail"
		}
		line := i18n.Text(language, "doctor.line", message(status), item.label, item.detail)
		if _, err := io.WriteString(output, line); err != nil {
			return err
		}
	}
	return nil
}

func (report *Report) add(itemSeverity severity, label, detail reportText, required bool) {
	report.checks = append(report.checks, check{severity: itemSeverity, label: label, detail: detail, required: required})
}
func (report *Report) addCheck(item check) { report.checks = append(report.checks, item) }

func completeProbes(probes Probes) Probes {
	if probes.OS == "" {
		probes.OS = runtime.GOOS
	}
	if probes.LookPath == nil {
		probes.LookPath = exec.LookPath
	}
	if probes.RunCommand == nil {
		probes.RunCommand = runCommand
	}
	if probes.ProbeMDNS == nil {
		probes.ProbeMDNS = probeMDNS
	}
	if probes.AutostartEnabled == nil {
		probes.AutostartEnabled = autostart.Enabled
	}
	return probes
}

func portCheck(configuration config.Config, snapshot state.State) check {
	port := snapshot.HTTPPort
	if port == 0 {
		port = configuration.Server.HTTPPort
	}
	if port == 0 {
		return check{severity: severityWarning, label: message("port"), detail: message("portNotSelected")}
	}
	reason := message("portPreferred")
	if port != 80 {
		reason = message("portExplicit")
		if configuration.Server.HTTPPort == 0 {
			reason = message("portAutomatic")
			for _, warning := range snapshot.Warnings {
				if warning.Code == "port_fallback" && warning.Message != "" {
					reason = data(warning)
					break
				}
			}
		}
	}
	return check{severity: severityOK, label: message("port"), detail: message("portDetail", port, reason)}
}

func addIdentityChecks(report *Report, configuration config.Config, statePath string) {
	configured := configuration.People.DisplayName != ""
	if configured {
		report.add(severityOK, message("profile"), data(configuration.People.DisplayName), false)
	} else {
		report.add(severityWarning, message("profile"), message("setupIncomplete"), false)
	}
	if statePath == "" {
		report.add(severityWarning, message("identity"), message("identityPathUnavailable"), false)
		return
	}
	keyPath := filepath.Join(filepath.Dir(statePath), "identity.key")
	info, err := os.Lstat(keyPath) // #nosec G703 -- read-only metadata inspection in the explicit local state directory, never an identity initializer.
	if err != nil {
		itemSeverity := severityWarning
		if configured {
			itemSeverity = severityFailure
		}
		report.add(itemSeverity, message("identity"), message("identityUnavailable", err), configured)
		return
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		report.add(severityFailure, message("identity"), message("identityNotRegular"), configured)
		return
	}
	report.add(severityOK, message("identity"), message("identityPresent", keyPath), false)
}

func addServiceChecks(report *Report, probes Probes) {
	report.add(severityOK, message("services"), message("lifecycleOnly"), false)
	var statuses map[string]ServiceStatus
	var err error
	if probes.Services != nil {
		statuses, err = probes.Services()
	}
	for _, name := range []string{"sites", "links", "events", "ui"} {
		label := message("service" + strings.ToUpper(name[:1]) + name[1:])
		if err != nil {
			report.add(severityWarning, label, message("servicesUnavailable", err), false)
			continue
		}
		item, exists := statuses[name]
		if !exists {
			report.add(severityWarning, label, message("serviceNotReported"), false)
			continue
		}
		itemSeverity := severityWarning
		if item.Enabled && item.State == "running" {
			itemSeverity = severityOK
		}
		detail := message("serviceUnknown", item.State)
		switch item.State {
		case "running", "stopped", "stopping", "backoff":
			detail = message("serviceState" + strings.ToUpper(item.State[:1]) + item.State[1:])
		}
		if !item.Enabled {
			detail = message("serviceDisabled", detail)
		}
		if item.LastError != "" {
			detail = message("serviceLastError", detail, item.LastError)
		}
		report.add(itemSeverity, label, detail, false)
	}
}

func addWindowsChecks(report *Report, probes Probes) {
	if probes.OS != "windows" {
		report.add(severityOK, message("windowsExcluded"), message("notApplicable", probes.OS), false)
		report.add(severityOK, message("windowsFirewall"), message("notApplicable", probes.OS), false)
		return
	}
	output, err := probes.RunCommand("netsh.exe", "interface", "ipv4", "show", "excludedportrange", "protocol=tcp")
	if err != nil {
		report.add(severityWarning, message("windowsExcluded"), data(err), false)
	} else {
		report.add(severityOK, message("windowsExcluded"), summarize(output), false)
	}
	output, err = probes.RunCommand("netsh.exe", "advfirewall", "firewall", "show", "rule", "name=Beacon")
	if err != nil {
		report.add(severityWarning, message("windowsFirewall"), message("notFoundOrUnreadable", err), false)
	} else {
		report.add(severityOK, message("windowsFirewall"), summarize(output), false)
	}
}

func addRootChecks(report *Report, configuration config.Config) {
	if len(configuration.Server.AppsRoots) == 0 && len(configuration.Server.RegisteredApps) == 0 {
		report.add(severityOK, message("sitesFolder"), message("noSites"), false)
	}
	for _, root := range configuration.Server.AppsRoots {
		if err := readableDirectory(root); err != nil {
			report.add(severityFailure, message("sitesFolder"), message("pathError", root, err), true)
		} else {
			report.add(severityOK, message("sitesFolder"), message("readable", root), false)
		}
	}
	for _, registered := range configuration.Server.RegisteredApps {
		if err := readableDirectory(registered); err != nil {
			report.add(severityFailure, message("registeredFolder"), message("pathError", registered, err), true)
		} else {
			report.add(severityOK, message("registeredFolder"), message("readable", registered), false)
		}
	}
}

func readableDirectory(path string) error {
	directory, err := os.Open(path) // #nosec G304 -- paths come from the user's local Beacon configuration.
	if err != nil {
		return err
	}
	defer func() { _ = directory.Close() }()
	info, err := directory.Stat()
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return i18n.Errorf("doctor.errorNotDirectory")
	}
	_, err = directory.Readdirnames(1)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func addAppChecks(report *Report, result scanner.Result) {
	if len(result.Apps) == 0 {
		report.add(severityWarning, message("sites"), message("noneDetected"), false)
	}
	for _, application := range result.Apps {
		detail := message("siteDetected", application.Kind, application.Path, application.DetectionNotice())
		if application.Runtime != "" {
			detail = message("siteRuntime", detail, application.Runtime)
		}
		report.add(severityOK, message("site", application.Slug), detail, false)
	}
	warningSeverity := severityOK
	if len(result.Warnings) != 0 {
		warningSeverity = severityWarning
	}
	report.add(warningSeverity, message("siteWarnings"), data(len(result.Warnings)), false)
	for _, warning := range result.Warnings {
		report.add(severityWarning, message("siteWarning"), data(warning.Notice()), false)
	}
}

func addRuntimeChecks(report *Report, applications []app.App, probes Probes) {
	needed := make(map[string]bool)
	for _, application := range applications {
		needed[application.Runtime] = true
	}
	runtimes := []struct {
		name       string
		candidates []string
	}{{name: "node", candidates: []string{"node"}}, {name: "python", candidates: []string{"python", "python3"}}, {name: "php", candidates: []string{"php"}}}
	for _, item := range runtimes {
		found := ""
		for _, candidate := range item.candidates {
			path, err := probes.LookPath(candidate)
			if err == nil {
				found = path
				break
			}
		}
		if found != "" {
			report.add(severityOK, message("runtime", item.name), data(found), false)
			continue
		}
		if needed[item.name] {
			report.add(severityFailure, message("runtime", item.name), message("runtimeRequired"), true)
		} else {
			report.add(severityWarning, message("runtime", item.name), message("runtimeOptional"), false)
		}
	}
}

func addMDNSCheck(report *Report, probes Probes) {
	if err := probes.ProbeMDNS(); err != nil {
		report.add(severityWarning, message("mdns"), message("mdnsUnavailable", err), false)
	} else {
		report.add(severityOK, message("mdns"), message("mdnsAvailable"), false)
	}
}
func addTailscaleCheck(report *Report, probes Probes) {
	path, err := probes.LookPath("tailscale")
	if err != nil {
		report.add(severityWarning, message("tailscale"), message("tailscaleMissing"), false)
		return
	}
	output, err := probes.RunCommand(path, "status")
	if err != nil {
		report.add(severityWarning, message("tailscale"), message("tailscaleFailed", err), false)
		return
	}
	report.add(severityOK, message("tailscale"), summarize(output), false)
}
func addAutostartCheck(report *Report, probes Probes) {
	enabled, err := probes.AutostartEnabled()
	if err != nil {
		report.add(severityWarning, message("autostart"), message("autostartUnavailable", err), false)
		return
	}
	if enabled {
		report.add(severityOK, message("autostart"), message("autostartEnabled"), false)
	} else {
		report.add(severityWarning, message("autostart"), message("autostartDisabled"), false)
	}
}
func addLogChecks(report *Report, directory string) {
	lines, err := lastErrorLines(directory)
	if err != nil {
		report.add(severityWarning, message("errorLogs"), data(err), false)
		return
	}
	report.add(severityOK, message("errorLogs"), message("errorCount", len(lines)), false)
	for _, line := range lines {
		report.add(severityWarning, message("errorLog"), data(line), false)
	}
}

func lastErrorLines(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) || directory == "" {
		return nil, nil
	}
	if err != nil {
		return nil, i18n.Errorf("doctor.errorReadLogs", err)
	}
	type logFile struct {
		name     string
		modified time.Time
	}
	files := make([]logFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.Contains(entry.Name(), ".log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, i18n.Errorf("doctor.errorInspectLog", entry.Name(), err)
		}
		files = append(files, logFile{name: entry.Name(), modified: info.ModTime()})
	}
	sort.Slice(files, func(left, right int) bool {
		if files[left].modified.Equal(files[right].modified) {
			return files[left].name < files[right].name
		}
		return files[left].modified.Before(files[right].modified)
	})
	lines := make([]string, 0, 20)
	for _, log := range files {
		path := filepath.Join(directory, log.name)
		// #nosec G304 -- directory is Beacon's machine-owned log directory and names come from ReadDir.
		file, err := os.Open(path)
		if err != nil {
			return nil, i18n.Errorf("doctor.errorOpenLog", log.name, err)
		}
		content, readErr := io.ReadAll(io.LimitReader(file, 1<<20))
		closeErr := file.Close()
		if readErr != nil {
			return nil, i18n.Errorf("doctor.errorReadLog", log.name, readErr)
		}
		if closeErr != nil {
			return nil, i18n.Errorf("doctor.errorCloseLog", log.name, closeErr)
		}
		for _, line := range strings.Split(string(content), "\n") {
			if errorLevelLine(line) {
				lines = append(lines, strings.TrimSpace(line))
				if len(lines) > 20 {
					lines = lines[len(lines)-20:]
				}
			}
		}
	}
	return lines, nil
}

func errorLevelLine(line string) bool {
	lower := strings.ToLower(line)
	for _, marker := range []string{"error", "fatal", "panic", "failed", "crash"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func probeMDNS() error {
	var listenConfig net.ListenConfig
	listener, err := listenConfig.ListenPacket(context.Background(), "udp4", "0.0.0.0:5353")
	if err != nil {
		return err
	}
	return listener.Close()
}

func runCommand(name string, arguments ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), diagnosticTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, name, arguments...) // #nosec G204 -- names and arguments are fixed local diagnostic commands.
	output, err := command.CombinedOutput()
	if ctx.Err() != nil {
		return output, ctx.Err()
	}
	return output, err
}

func summarize(output []byte) reportText {
	text := strings.Join(strings.Fields(string(output)), " ")
	if text == "" {
		return message("noDetails")
	}
	const limit = 500
	if len(text) > limit {
		return data(text[:limit] + "…")
	}
	return data(text)
}
