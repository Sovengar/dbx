package config

// Scenario: Las conexiones de la config global aparecen en el picker como proyectos.
//
// The picker listed only .dbx.toml projects found under ~/dev, so a user whose
// databases live in `~/.config/dbx/config.toml` got an empty list and no way to
// connect from the TUI at all — even though the CLI read the same file happily.
//
// These entries have to behave like every other one (same rendering, same toggle,
// same export path) while keeping two things straight: an entry with no usable DSN
// is skipped rather than offered, and all of them share ONE directory, so the
// persisted active/inactive state cannot be keyed on the path.

import (
	"path/filepath"
	"testing"
)

func TestGlobalProjects_BuildsPickerEntries(t *testing.T) {
	configPath := filepath.Join("/home/u", ".config", "dbx", "config.toml")

	projects := GlobalProjects([]ConnectionConfig{
		{Name: "local-dev", Provider: "postgres", URL: "postgres://u:p@localhost:5432/myapp"},
		{URL: "postgres://h/db"},
	}, configPath)

	if len(projects) != 2 {
		t.Fatalf("GlobalProjects returned %d entries, want both", len(projects))
	}

	for _, tc := range []struct {
		i      int
		name   string
		driver string
	}{
		{0, "local-dev", "postgres"},
		// An entry with no name still needs a label, and a positional one is the
		// only thing that tells it apart from its siblings.
		{1, "connection-2", "postgres"},
	} {
		got := projects[tc.i]
		if got.Name != tc.name {
			t.Errorf("entry %d is named %q, want %q", tc.i, got.Name, tc.name)
		}
		if got.Connection.Driver != tc.driver {
			t.Errorf("entry %q has driver %q, want %q", tc.name, got.Connection.Driver, tc.driver)
		}
		if got.Origin != OriginGlobal {
			t.Errorf("entry %q has origin %q, want %q", tc.name, got.Origin, OriginGlobal)
		}
		// The config directory is the entry's home: it is what the export writer
		// needs and the prefix of the state key.
		if want := filepath.Dir(configPath); got.Path != want {
			t.Errorf("entry %q has path %q, want %q", tc.name, got.Path, want)
		}
		if got.Connection.GetDSN() == "" {
			t.Errorf("entry %q has no DSN", tc.name)
		}
		if !got.Active {
			t.Errorf("entry %q starts inactive, want active by default", tc.name)
		}
	}

	if projects[0].Connection.Driver != "postgres" {
		t.Errorf("the explicit provider was lost: %q", projects[0].Connection.Driver)
	}
}

// Scenario: Un entry sin DSN usable no se lista.
func TestGlobalProjects_SkipsEntriesWithNoUsableDSN(t *testing.T) {
	projects := GlobalProjects([]ConnectionConfig{
		{Name: "broken"},
		{Name: "ok", URL: "postgres://h/db"},
		{Name: "half", Host: "localhost"},
	}, "/cfg/config.toml")

	if len(projects) != 1 {
		t.Fatalf("GlobalProjects returned %d entries, want only the usable one", len(projects))
	}
	if projects[0].Name != "ok" {
		t.Errorf("the surviving entry is %q, want ok", projects[0].Name)
	}
}

// Scenario: El estado persistido se aplica por StateKey, no por Path.
func TestGlobalProjects_AppliesPersistedState(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	configPath := filepath.Join("/cfg", "config.toml")

	state, err := LoadProjectState()
	if err != nil {
		t.Fatalf("LoadProjectState: %v", err)
	}
	off := FoundProject{Name: "off", Path: filepath.Dir(configPath), Origin: OriginGlobal}
	state.SetInactive(off.StateKey())
	if err := state.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	projects := GlobalProjects([]ConnectionConfig{
		{Name: "on", URL: "postgres://h/on"},
		{Name: "off", URL: "postgres://h/off"},
	}, configPath)

	for _, p := range projects {
		want := p.Name != "off"
		if p.Active != want {
			t.Errorf("entry %q is active=%v, want %v", p.Name, p.Active, want)
		}
	}
}

// Scenario: Dos conexiones globales comparten Path pero NO StateKey.
//
// This is the bug the key exists for: the state is a map keyed by string, so
// keying global entries on their shared directory would make disabling one
// disable every connection in config.toml.
func TestGlobalProjects_TwoEntriesWithOnePathHaveDistinctStateKeys(t *testing.T) {
	configPath := filepath.Join("/cfg", "config.toml")
	projects := GlobalProjects([]ConnectionConfig{
		{Name: "one", URL: "postgres://h/one"},
		{Name: "two", URL: "postgres://h/two"},
	}, configPath)

	if len(projects) != 2 {
		t.Fatalf("GlobalProjects returned %d entries, want 2", len(projects))
	}
	if projects[0].Path != projects[1].Path {
		t.Fatalf("the fixture is wrong: paths differ (%q, %q)", projects[0].Path, projects[1].Path)
	}

	keyOne := projects[0].StateKey()
	keyTwo := projects[1].StateKey()
	if keyOne == keyTwo {
		t.Fatalf("both global entries have the state key %q, so toggling one toggles both", keyOne)
	}

	state, err := LoadProjectState()
	if err != nil {
		t.Fatalf("LoadProjectState: %v", err)
	}
	state.SetInactive(keyOne)

	if state.IsActive(keyOne) {
		t.Error("the disabled entry is still active")
	}
	if !state.IsActive(keyTwo) {
		t.Error("disabling one global entry disabled the other")
	}
}

// Scenario: La clave de un proyecto sigue siendo su Path, sin prefijo.
//
// Changing it would orphan every user's existing project_state.json silently:
// the file would parse, the entries would simply stop matching, and every
// previously disabled project would come back on.
func TestFoundProject_StateKeyOfAProjectIsItsPath(t *testing.T) {
	p := FoundProject{Name: "shop", Path: "/home/u/dev/shop", Origin: OriginProject}
	if got := p.StateKey(); got != "/home/u/dev/shop" {
		t.Errorf("StateKey() = %q, want the plain path", got)
	}

	// The zero value predates the field and means a project.
	legacy := FoundProject{Name: "shop", Path: "/home/u/dev/shop"}
	if got := legacy.StateKey(); got != "/home/u/dev/shop" {
		t.Errorf("StateKey() of an entry with no Origin = %q, want the plain path", got)
	}
}
