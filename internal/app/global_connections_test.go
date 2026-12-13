package app

// Scenario: El picker lista los proyectos .dbx.toml Y las conexiones de la config global.
//
// The picker used to list only what the scanner found under ~/dev, so a user whose
// databases live in ~/.config/dbx/config.toml saw an empty picker and could not
// connect from the TUI at all — the CLI read the same file without trouble. The
// scan now appends the global [[connections]] as ordinary entries.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/buble/dbx/internal/config"
	"github.com/buble/dbx/internal/ui/components/picker"
)

// Scenario: El resultado del escaneo lleva las dos fuentes, cada una con su origen.
func TestScanProjectListKeepsBothSources(t *testing.T) {
	// The model first: routerModel redirects HOME on its own, and a HOME set
	// before it would be replaced by that — the fixture would be written into a
	// directory the scan never looks at.
	m := routerModel(t)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))

	projectDir := filepath.Join(home, "dev", "shop")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	projectFile := "[connections.shop]\ndriver = \"postgres\"\ndsn = \"postgres://u@localhost:5432/shop\"\n"
	if err := os.WriteFile(filepath.Join(projectDir, ".dbx.toml"), []byte(projectFile), 0o644); err != nil {
		t.Fatalf("write .dbx.toml: %v", err)
	}

	m.config = &config.Config{Connections: []config.ConnectionConfig{
		{Name: "staging", URL: "postgres://u@staging.example.com:5432/stg"},
		{Name: "broken"}, // no url, no host/port/database: skipped
	}}

	projects := m.scanProjectList()

	byName := make(map[string]config.FoundProject, len(projects))
	for _, p := range projects {
		byName[p.Name] = p
	}

	if _, ok := byName["shop"]; !ok {
		t.Errorf("the scanned .dbx.toml project is missing from %v", projectNames(projects))
	} else if byName["shop"].Origin != config.OriginProject {
		t.Errorf("the scanned project has origin %q, want %q", byName["shop"].Origin, config.OriginProject)
	}

	global, ok := byName["staging"]
	if !ok {
		t.Fatalf("the global connection is missing from %v", projectNames(projects))
	}
	if global.Origin != config.OriginGlobal {
		t.Errorf("the global connection has origin %q, want %q", global.Origin, config.OriginGlobal)
	}
	if global.Connection.Driver != "postgres" {
		t.Errorf("the global connection has driver %q, want the default postgres", global.Connection.Driver)
	}
	if global.Connection.GetDSN() != "postgres://u@staging.example.com:5432/stg" {
		t.Errorf("the global connection has DSN %q", global.Connection.GetDSN())
	}
	if !global.Active {
		t.Error("a global connection with no persisted state starts inactive")
	}

	if _, ok := byName["broken"]; ok {
		t.Errorf("an entry with no usable DSN was listed: %v", projectNames(projects))
	}
}

// Scenario: Apagar una conexión global NO apaga las demás.
//
// Every global connection shares the config directory, so a state keyed on the
// path would flip the whole file at once. The toggle has to go through StateKey.
func TestTogglingAGlobalConnectionFlipsOnlyThatOne(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))

	configPath := filepath.Join(home, ".config", "dbx", "config.toml")
	projects := config.GlobalProjects([]config.ConnectionConfig{
		{Name: "one", URL: "postgres://h/one"},
		{Name: "two", URL: "postgres://h/two"},
	}, configPath)
	if len(projects) != 2 {
		t.Fatalf("fixture built %d global entries, want 2", len(projects))
	}

	m := routerModelLoaded(t)
	if _, cmd := fold(m, picker.ProjectToggledMsg{Project: projects[0], Active: false}); cmd != nil {
		t.Error("toggling a connection issued a command")
	}

	state, err := config.LoadProjectState()
	if err != nil {
		t.Fatalf("LoadProjectState: %v", err)
	}
	if state.IsActive(projects[0].StateKey()) {
		t.Error("the toggled connection is still active")
	}
	if !state.IsActive(projects[1].StateKey()) {
		t.Error("disabling one global connection disabled the other")
	}
}

func projectNames(projects []config.FoundProject) []string {
	names := make([]string, 0, len(projects))
	for _, p := range projects {
		names = append(names, p.Name+"("+p.Origin+")")
	}
	return names
}

// Scenario: El mensaje de "no hay nada que listar" nombra las dos fuentes.
func TestTheEmptyScanErrorNamesBothSources(t *testing.T) {
	m := routerModel(t)

	out, _ := fold(m, projectsScannedMsg{})

	if out.err == nil {
		t.Fatal("an empty scan produced no error")
	}
	for _, want := range []string{".dbx.toml", "[[connections]]"} {
		if !strings.Contains(out.err.Error(), want) {
			t.Errorf("the error is %q, want it to name %q", out.err, want)
		}
	}
}
