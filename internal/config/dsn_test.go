package config

// Scenario: El DSN de una conexión global se resuelve sin tocar la base de datos.
//
// The resolution has three inputs — a url, a set of discrete fields, and the
// password_env indirection — and the rule between them is not symmetric: the url wins,
// the password is only added when the DSN does not already carry one, and an entry with
// nothing usable is an error rather than an empty string handed to pgx.

import (
	"strings"
	"testing"
)

func TestConnectionDSN_ResolvesTheConnectionToAURL(t *testing.T) {
	for _, tc := range []struct {
		name    string
		conn    ConnectionConfig
		env     map[string]string
		want    string
		wantErr string
	}{
		{
			name: "a url is used byte for byte",
			conn: ConnectionConfig{Name: "local", URL: "postgres://u:p@h:5432/db?sslmode=require"},
			want: "postgres://u:p@h:5432/db?sslmode=require",
		},
		{
			name: "host/port/database are assembled when there is no url",
			conn: ConnectionConfig{Name: "local", User: "ada", Host: "localhost", Port: 5433, Database: "shop"},
			want: "postgres://ada@localhost:5433/shop",
		},
		{
			name: "password_env is read and put into a URL with no credentials",
			conn: ConnectionConfig{Name: "prod", URL: "postgres://db.example.com:5432/prod", PasswordEnv: "DBX_TEST_DSN_PW"},
			env:  map[string]string{"DBX_TEST_DSN_PW": "s3cret"},
			want: "postgres://:s3cret@db.example.com:5432/prod",
		},
		{
			name: "password_env is put after a bare user",
			conn: ConnectionConfig{Name: "prod", URL: "postgres://admin@db.example.com/prod", PasswordEnv: "DBX_TEST_DSN_PW"},
			env:  map[string]string{"DBX_TEST_DSN_PW": "s3cret"},
			want: "postgres://admin:s3cret@db.example.com/prod",
		},
		{
			name: "password_env is applied to the assembled host/port form too",
			conn: ConnectionConfig{
				Name: "prod", User: "admin", Host: "localhost", Port: 5433, Database: "prod",
				PasswordEnv: "DBX_TEST_DSN_PW",
			},
			env:  map[string]string{"DBX_TEST_DSN_PW": "s3cret"},
			want: "postgres://admin:s3cret@localhost:5433/prod",
		},
		{
			name: "a URL that already carries a password keeps it",
			conn: ConnectionConfig{
				Name: "prod", URL: "postgres://admin:from-file@db.example.com/prod",
				PasswordEnv: "DBX_TEST_DSN_PW",
			},
			env:  map[string]string{"DBX_TEST_DSN_PW": "from-env"},
			want: "postgres://admin:from-file@db.example.com/prod",
		},
		{
			name: "a password_env naming an unset variable adds nothing",
			conn: ConnectionConfig{Name: "prod", URL: "postgres://admin@h/prod", PasswordEnv: "DBX_TEST_DSN_ABSENT"},
			env:  map[string]string{"DBX_TEST_DSN_ABSENT": ""},
			want: "postgres://admin@h/prod",
		},
		{
			name:    "nothing usable is an error naming the connection",
			conn:    ConnectionConfig{Name: "broken"},
			wantErr: "broken",
		},
		{
			name: "host without port is not enough",
			conn: ConnectionConfig{Name: "partial", Host: "localhost", Database: "shop"},
			// Password alone cannot rescue an entry with no host/port/database.
			env:     map[string]string{"DBX_TEST_DSN_PW": "pw"},
			wantErr: "no url and no host/port/database",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			// The knob is read by name from the environment, so a variable the
			// developer happens to have set cannot leak in.
			t.Setenv("DBX_TEST_DSN_PW", tc.env["DBX_TEST_DSN_PW"])
			t.Setenv("DBX_TEST_DSN_ABSENT", tc.env["DBX_TEST_DSN_ABSENT"])

			got, err := tc.conn.DSN()

			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("DSN() = %q, want an error", got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("error = %q, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("DSN() error: %v", err)
			}
			if got != tc.want {
				t.Errorf("DSN() = %q, want %q", got, tc.want)
			}
		})
	}
}

// Scenario: passwordFromEnv lee la variable NOMBRADA y nada más.
func TestPasswordFromEnv_ReadsOnlyTheNamedVariable(t *testing.T) {
	t.Setenv("DBX_TEST_DSN_PW", "s3cret")

	if got := passwordFromEnv(ConnectionConfig{PasswordEnv: "DBX_TEST_DSN_PW"}); got != "s3cret" {
		t.Errorf("passwordFromEnv = %q, want the variable's value", got)
	}
	if got := passwordFromEnv(ConnectionConfig{}); got != "" {
		t.Errorf("passwordFromEnv with no knob = %q, want empty", got)
	}
	if got := passwordFromEnv(ConnectionConfig{PasswordEnv: "DBX_TEST_DSN_ABSENT"}); got != "" {
		t.Errorf("passwordFromEnv with an unset variable = %q, want empty", got)
	}
}

// Scenario: DSNWithPassword es una FUNCION PURA y se comporta como tal.
//
// Asserted directly rather than only through DSN(), because every branch here is a
// decision about the SHAPE of a string and a shape is much easier to break than a
// config lookup. The empty-DSN case in particular can only be reached by calling this
// directly.
func TestDSNWithPassword_IsPure(t *testing.T) {
	for _, tc := range []struct{ name, dsn, pw, want string }{
		{"no password at all", "postgres://h/d", "", "postgres://h/d"},
		{"an empty DSN", "", "pw", ""},
		{"an empty DSN and no password", "", "", ""},
		{"no scheme at all", "h/d", "pw", "h/d"},
		{"a scheme with nothing after it", "postgres://", "pw", "postgres://:pw@"},
		{"an at sign inside the password", "postgres://u@h/d", "a@b", "postgres://u:a@b@h/d"},
		{"a unix socket DSN has no host to attach to", "postgres:///db?host=/var/run", "pw", "postgres://:pw@/db?host=/var/run"},
		{"a DSN starting with an at sign", "@localhost/db", "pw", ":pw@localhost/db"},
		{"a scheme at byte zero", "://localhost/db", "pw", "://:pw@localhost/db"},
		{"credentials with a scheme at byte zero", "://user@h/d", "x", "://user:x@h/d"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := DSNWithPassword(tc.dsn, tc.pw); got != tc.want {
				t.Errorf("DSNWithPassword(%q, %q) = %q, want %q", tc.dsn, tc.pw, got, tc.want)
			}
		})
	}
}
