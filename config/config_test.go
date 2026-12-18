package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.yaml")
	content := `
http_addr: ":9999"
grpc_addr: ":50099"
redis_addr: "localhost:6399"
kafka_broker: "localhost:9192"
backend_grpc_addr: "localhost:50098"
database:
  host: dbhost
  port: 5433
  username: user
  password: pass
  name: testdb
  ssl_mode: require
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.HTTPAddr != ":9999" || cfg.GRPCAddr != ":50099" {
		t.Errorf("unexpected addrs: %+v", cfg)
	}
	if cfg.BackendGRPCAddr != "localhost:50098" {
		t.Errorf("backend grpc addr: %q", cfg.BackendGRPCAddr)
	}
	if cfg.Database.DBName != "testdb" || cfg.Database.Port != 5433 {
		t.Errorf("unexpected database config: %+v", cfg.Database)
	}

	dsn := cfg.Database.DSN()
	want := "postgres://user:pass@dbhost:5433/testdb?sslmode=require"
	if dsn != want {
		t.Errorf("DSN = %q, want %q", dsn, want)
	}
}

func TestLoadConfig_EnvOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.yaml")
	if err := os.WriteFile(path, []byte("http_addr: \":1\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTP_ADDR", ":8080")
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("env override failed: %q", cfg.HTTPAddr)
	}
}

func TestLoadConfig_MissingFile(t *testing.T) {
	if _, err := LoadConfig("nonexistent.yaml"); err == nil {
		t.Error("expected error for missing file")
	}
}
