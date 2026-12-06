package bootstrap

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"shadmin/ent"
	"shadmin/internal/conf"
	"shadmin/internal/entdb"
)

func TestAdditiveMigrationPreservesLegacyData(t *testing.T) {
	t.Chdir(t.TempDir())
	env := &conf.Env{AppEnv: conf.AppEnvProd, DBType: conf.DbTypeSqlite}
	if err := MigrateDatabase(env); err != nil {
		t.Fatal(err)
	}
	db, err := entdb.OpenSQLiteDB("./.database/data.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		DROP TABLE authz_states;
		ALTER TABLE users ADD COLUMN legacy_data TEXT;
		INSERT INTO users (id, username, created_at, updated_at, legacy_data)
		VALUES ('legacy', 'legacy', CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 'keep');
	`); err != nil {
		t.Fatal(err)
	}
	env.DBAutoMigrate = true
	client, err := NewEntDatabase(env)
	if err != nil {
		t.Fatal(err)
	}
	client.Close()
	var value string
	if err := db.QueryRow("SELECT legacy_data FROM users WHERE id='legacy'").Scan(&value); err != nil || value != "keep" {
		t.Fatalf("legacy data = %q, %v", value, err)
	}
}

func TestStartupAutoMigrate(t *testing.T) {
	for _, test := range []struct {
		name, mode, override string
		wantSchema           bool
	}{
		{name: "no configuration", wantSchema: true},
		{name: "production default", mode: conf.AppEnvProd, wantSchema: true},
		{name: "production opt-out", mode: conf.AppEnvProd, override: "false"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("APP_ENV", test.mode)
			t.Setenv("DB_TYPE", "")
			t.Setenv("DB_AUTO_MIGRATE", test.override)
			if test.mode == conf.AppEnvProd {
				t.Setenv("ACCESS_TOKEN_SECRET", "configured-access-secret-for-test")
				t.Setenv("REFRESH_TOKEN_SECRET", "configured-refresh-secret-for-test")
			}
			env, err := conf.NewEnv()
			if err != nil {
				t.Fatal(err)
			}
			client, err := NewEntDatabase(env)
			if client != nil {
				client.Close()
			}
			if (err == nil) != test.wantSchema {
				t.Fatalf("NewEntDatabase error = %v, want schema = %t", err, test.wantSchema)
			}
		})
	}
}

func TestDatabaseConnectionLogsExcludeCredentials(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	defer slog.SetDefault(previous)
	for _, test := range []struct {
		name    string
		connect func(*conf.Env) (*ent.Client, error)
		dsn     string
	}{
		{"mysql", connectMySQL, "user:private-password@tcp(localhost:3306)/shadmin"},
		{"postgres", connectPostgreSQL, "postgres://user:private-password@localhost/shadmin"},
		{"invalid mysql", connectMySQL, "private-password"},
	} {
		client, err := test.connect(&conf.Env{DBDSN: test.dsn})
		if client != nil {
			client.Close()
		}
		if err != nil && strings.Contains(err.Error(), "private-password") {
			t.Fatalf("%s error exposed credentials", test.name)
		}
	}
	if strings.Contains(logs.String(), "private-password") {
		t.Fatal("connection logs exposed credentials")
	}
}
