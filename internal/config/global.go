package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Where a FoundProject came from. The distinction is visible in the picker and,
// more importantly, decides the state key: every global connection shares one
// directory, so the path alone cannot tell two of them apart.
const (
	OriginProject = "project"
	OriginGlobal  = "global"
)

// FilePath returns the global config file, <user config dir>/dbx/config.toml, or
// "" when the user config directory cannot be resolved.
func FilePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "dbx", "config.toml")
}

// GlobalProjects turns the `[[connections]]` of the global config into picker
// entries.
//
// They are entries like any other, so the picker, the toggle and the export path
// need no second code path. Two details are theirs alone:
//
//   - Path is the config file's directory, because a global connection has no
//     project directory. It is also what the export writer appends a filename to,
//     so "next to the config" is a real place rather than a guess.
//   - An entry with no usable DSN is skipped. It cannot be connected to, and
//     listing it would only offer the user a row that fails when chosen.
func GlobalProjects(conns []ConnectionConfig, configPath string) []FoundProject {
	state, _ := LoadProjectState()

	projects := make([]FoundProject, 0, len(conns))
	for i, conn := range conns {
		dsn, err := conn.DSN()
		if err != nil || dsn == "" {
			continue
		}

		name := conn.Name
		if name == "" {
			name = fmt.Sprintf("connection-%d", i+1)
		}

		driver := conn.Provider
		if driver == "" {
			driver = "postgres"
		}

		p := FoundProject{
			Name: name,
			Path: filepath.Dir(configPath),
			Connection: ProjectConnection{
				Driver: driver,
				DSN:    dsn,
			},
			Origin: OriginGlobal,
		}
		p.Active = state.IsActive(p.StateKey())
		projects = append(projects, p)
	}

	return projects
}

// StateKey is the identity the persisted active/inactive state uses.
//
// A project's directory is its identity, which is what the state file has always
// stored. A global connection has no directory of its own — all of them share the
// config file's — so keying on the path would make toggling one toggle every one
// of them. The name disambiguates, and the "global:" prefix keeps the key from
// colliding with a real directory.
func (p FoundProject) StateKey() string {
	if p.Origin == OriginGlobal {
		return filepath.Join(p.Path, "global:"+p.Name)
	}
	return p.Path
}
