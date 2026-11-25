package doctor

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/tanzir71/beacon/internal/i18n"
	"github.com/tanzir71/beacon/internal/identity"
	"github.com/tanzir71/beacon/internal/platform/config"
	"github.com/tanzir71/beacon/internal/platform/state"
)

type fileRecord struct {
	bytes []byte
	mode  fs.FileMode
	time  int64
}

func TestDoctorCopyBindingsResolveInBothLanguages(t *testing.T) {
	t.Parallel()
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "doctor.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		function, ok := call.Fun.(*ast.Ident)
		if !ok || function.Name != "message" {
			return true
		}
		literal, ok := call.Args[0].(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return true // Dynamic service/state keys are covered by report tests.
		}
		key, err := strconv.Unquote(literal.Value)
		if err != nil {
			t.Error(err)
			return true
		}
		for _, language := range []string{"en", "bn"} {
			if _, ok := i18n.Table(language)["doctor."+key]; !ok {
				t.Errorf("%s lacks %s copy for %q", set.Position(literal.Pos()), language, key)
			}
		}
		return true
	})
}

func snapshotFiles(t *testing.T, directory string) map[string]fileRecord {
	t.Helper()
	result := make(map[string]fileRecord)
	root, err := os.OpenRoot(directory)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		content, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		result[filepath.Join(directory, path)] = fileRecord{content, info.Mode(), info.ModTime().UnixNano()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func isolatedProbes() Probes {
	return Probes{
		OS:               "linux",
		LookPath:         func(string) (string, error) { return "", errors.New("test tool unavailable") },
		RunCommand:       func(string, ...string) ([]byte, error) { return nil, nil },
		ProbeMDNS:        func() error { return nil },
		AutostartEnabled: func() (bool, error) { return false, nil },
	}
}

func TestIdentityOnlyInstallDoesNotRequireSites(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	configuration := config.Default()
	configuration.People.DisplayName = "Rafi"
	configPath, statePath := filepath.Join(directory, "config.toml"), filepath.Join(directory, "state.json")
	if err := config.Save(configPath, configuration); err != nil {
		t.Fatal(err)
	}
	if err := state.Save(statePath, state.State{}); err != nil {
		t.Fatal(err)
	}
	if _, err := identity.Open(filepath.Join(directory, "identity.key")); err != nil {
		t.Fatal(err)
	}
	report := Diagnose(Options{ConfigPath: configPath, StatePath: statePath, Version: "test", Commit: "test"}, isolatedProbes())
	if report.RequiredFailure() {
		t.Fatal("a complete identity-only installation must not fail because no optional site folder was selected")
	}
}

func TestReportRendersCapturedFactsInBothLanguagesWithoutSideEffects(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	root := filepath.Join(directory, "raw %v {0} বাংলা", "sample")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("<h1>user data</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "beacon.json"), []byte(`{"future%{0}বাংলা":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	configuration := config.Default()
	configuration.People.DisplayName = "রাফি %v {0}"
	configuration.Server.RegisteredApps = []string{root}
	configPath, statePath := filepath.Join(directory, "config.toml"), filepath.Join(directory, "state.json")
	if err := config.Save(configPath, configuration); err != nil {
		t.Fatal(err)
	}
	portNotice := i18n.NewNotice("notice.port80Fallback", "8000")
	if err := state.Save(statePath, state.State{HTTPPort: 8000, Warnings: []state.Warning{{Code: "port_fallback", Message: portNotice.Message, Copy: portNotice.Copy}}}); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(directory, "identity.key")
	if _, err := identity.Open(keyPath); err != nil {
		t.Fatal(err)
	}
	logs := filepath.Join(directory, "logs")
	if err := os.Mkdir(logs, 0700); err != nil {
		t.Fatal(err)
	}
	const raw = "raw %v {0} বাংলা"
	if err := os.WriteFile(filepath.Join(logs, "sample.log"), []byte("ERROR "+raw+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshotFiles(t, directory)
	serviceCalls, commandCalls := 0, 0
	probes := isolatedProbes()
	probes.LookPath = func(name string) (string, error) { return "/tools/" + name, nil }
	probes.RunCommand = func(string, ...string) ([]byte, error) { commandCalls++; return []byte(raw), nil }
	probes.Services = func() (map[string]ServiceStatus, error) {
		serviceCalls++
		return map[string]ServiceStatus{
			"sites": {Enabled: true, State: "running"}, "links": {Enabled: true, State: "backoff", LastError: raw},
			"events": {State: "stopped"}, "ui": {Enabled: true, State: "unexpected"},
		}, nil
	}
	report := Diagnose(Options{ConfigPath: configPath, StatePath: statePath, Version: raw, Commit: "test"}, probes)
	if report.RequiredFailure() {
		t.Fatal("registered-only site or nonrunning optional service became an installation failure")
	}
	for _, language := range []string{"en", "bn-Latn"} {
		var output bytes.Buffer
		if err := report.Write(&output, language); err != nil {
			t.Fatal(err)
		}
		text := output.String()
		for _, unchanged := range []string{raw, root, configuration.People.DisplayName, "ERROR " + raw} {
			if !strings.Contains(text, unchanged) {
				t.Errorf("%s report changed or lost diagnostic/user data", language)
			}
		}
		if bytes.Contains(output.Bytes(), before[keyPath].bytes) {
			t.Fatal("doctor exposed private key contents")
		}
		if language == "en" {
			if !strings.Contains(text, "Site manifest ignores unknown key") || !strings.Contains(text, portNotice.Message) {
				t.Fatal("English warning copy was lost")
			}
			for _, required := range []string{"[OK] Sites service: running", "[WARN] Links service: waiting to restart", "[WARN] Events service: disabled", "[WARN] Interface service: unrecognized state: unexpected"} {
				if !strings.Contains(text, required) {
					t.Errorf("missing lifecycle fact %q", required)
				}
			}
		} else if !strings.Contains(text, "Site manifest ochena key") || !strings.Contains(text, "Onno program port 80 babohar korche") || !strings.Contains(text, "[THIK] Site-er service: cholchhe") || !strings.Contains(text, "[DEKHUN] Jogajoger service: abar chalu howar opekkhay") || strings.Contains(text, "doctor.") {
			t.Fatal("Banglish report did not resolve its copy/state words")
		}
	}
	if serviceCalls != 1 || commandCalls != 1 {
		t.Fatalf("rendering repeated diagnostic probes: services=%d commands=%d", serviceCalls, commandCalls)
	}
	if !reflect.DeepEqual(before, snapshotFiles(t, directory)) {
		t.Fatal("doctor changed fixture contents, permissions, timestamps or files")
	}
}

func TestDoctorReportsMissingIdentityWithoutRecreatingIt(t *testing.T) {
	t.Parallel()
	directory := t.TempDir()
	configuration := config.Default()
	configuration.People.DisplayName = "Rafi"
	path := filepath.Join(directory, "config.toml")
	if err := config.Save(path, configuration); err != nil {
		t.Fatal(err)
	}
	before := snapshotFiles(t, directory)
	report := Diagnose(Options{ConfigPath: path, StatePath: filepath.Join(directory, "state.json")}, isolatedProbes())
	if !report.RequiredFailure() || !reflect.DeepEqual(before, snapshotFiles(t, directory)) {
		t.Fatal("missing configured identity was hidden or recreated")
	}
}

func TestDoctorKeepsNestedInspectionLanguageAndFailureFacts(t *testing.T) {
	directory := t.TempDir()
	rootPath := filepath.Join(directory, "raw %v {0} বাংলা")
	if err := os.WriteFile(rootPath, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	configuration := config.Default()
	configuration.Server.AppsRoots = []string{rootPath}
	configPath := filepath.Join(directory, "config.toml")
	if err := config.Save(configPath, configuration); err != nil {
		t.Fatal(err)
	}
	before := snapshotFiles(t, directory)
	report := Diagnose(Options{ConfigPath: configPath, StatePath: filepath.Join(directory, "state.json")}, isolatedProbes())
	if !report.RequiredFailure() {
		t.Fatal("an unreadable explicitly configured root lost its required failure")
	}
	for _, language := range []string{"bn", "en", "bn"} {
		var output bytes.Buffer
		if err := report.Write(&output, language); err != nil {
			t.Fatal(err)
		}
		want := "configured Apps folder is not a directory"
		if language == "bn" {
			want = "Apps-er folder hisebe deoa path-ti folder noy"
		}
		if !strings.Contains(output.String(), want) || !strings.Contains(output.String(), rootPath) {
			t.Fatalf("doctor lost nested copy/data: %s", &output)
		}
	}
	if !reflect.DeepEqual(before, snapshotFiles(t, directory)) {
		t.Fatal("doctor repaired or changed configured root/state")
	}
}
