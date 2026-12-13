package config

import (
	"fmt"
	"os"
	"strings"
)

// passwordFromEnv returns the password named by a connection's `password_env`, or ""
// when there is none.
//
// It exists because that knob was declared, given no default and read by nothing at
// all: the documented way to keep a password out of config.toml did nothing, and a
// user who set it and dropped the password from the URL simply failed to connect with
// nothing saying the knob was unsupported. The sibling mechanism already worked —
// project .dbx.toml files expand `${env:NAME}` in their DSN — so this is the global
// config learning the convention the project files already had.
func passwordFromEnv(conn ConnectionConfig) string {
	if conn.PasswordEnv == "" {
		return ""
	}
	return os.Getenv(conn.PasswordEnv)
}

// DSNWithPassword puts a password into a DSN that has no password in it.
//
// A DSN that ALREADY carries a password is left alone: the file is the more explicit
// statement, and overwriting it would make `password_env` silently discard what the user
// wrote. Every form is handled — url form and keyword form, with or without a port —
// because the DSN in the file is whichever of them the user happened to write, and
// "does this DSN have a password" has more than one answer if you only check for '@'.
func DSNWithPassword(dsn, password string) string {
	if password == "" || dsn == "" {
		return dsn
	}
	at := strings.LastIndex(dsn, "@")
	if at < 0 {
		// No credentials section at all: postgres://host/db. Splice one in
		// before the host, which is where a userinfo goes.
		if i := strings.Index(dsn, "://"); i >= 0 {
			return dsn[:i+3] + ":" + password + "@" + dsn[i+3:]
		}
		return dsn
	}

	creds := dsn[:at]
	scheme := ""
	if i := strings.Index(creds, "://"); i >= 0 {
		scheme = creds[:i+3]
		creds = creds[i+3:]
	}
	if strings.Contains(creds, ":") {
		// Already has user:password.
		return dsn
	}
	return scheme + creds + ":" + password + dsn[at:]
}

// DSN resolves the connection to a libpq URL, with `password_env` applied.
//
// A configured `url` wins outright: a user who pasted a full URL means it, and
// rebuilding one from the discrete fields would quietly drop the sslmode or the
// password. Only an entry with no URL is assembled from host/port/database, and only
// when all three are there — otherwise the connection has nothing usable to connect to
// and saying so is better than handing pgx an empty string.
func (c ConnectionConfig) DSN() (string, error) {
	password := passwordFromEnv(c)

	if c.URL != "" {
		return DSNWithPassword(c.URL, password), nil
	}

	dsn := ""
	if c.Host != "" && c.Port != 0 && c.Database != "" {
		dsn = fmt.Sprintf("postgres://%s@%s:%d/%s", c.User, c.Host, c.Port, c.Database)
	}
	dsn = DSNWithPassword(dsn, password)
	if dsn == "" {
		return "", fmt.Errorf("connection %s has no url and no host/port/database", c.Name)
	}
	return dsn, nil
}
