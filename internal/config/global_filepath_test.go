package config

import (
	"path/filepath"
	"testing"
)

// Scenario: Sin directorio de configuración no hay ruta, y no hay pánico.
//
// The empty answer is the one Load() and the picker branch on, so it has to be a
// real value rather than an error nobody checks: a stripped environment (a
// container, a service manager that scrubs HOME) has no config directory, and the
// TUI must still start with the .dbx.toml projects alone.
func TestFilePath_IsEmptyWithoutAConfigDirectory(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")

	if got := FilePath(); got != "" {
		t.Errorf("FilePath() = %q with no config directory, want an empty string", got)
	}
}

// Scenario: Con un HOME hay directorio de configuración, y la ruta es la del fichero.
//
// The non-empty answer is what GlobalProjects uses as the shared Path, so it has to
// be the real file and not a bare directory: two of them drifting apart would put
// the picker's exports somewhere other than next to the config that defined them.
func TestFilePath_IsTheConfigFileUnderTheConfigDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", root)

	if got, want := FilePath(), filepath.Join(root, ".config", "dbx", "config.toml"); got != want {
		t.Errorf("FilePath() = %q, want %q", got, want)
	}
}
