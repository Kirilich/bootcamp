package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_ValidConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
		"base_url": "http://localhost:8080",
		"schema_dir": "/schemas",
		"start": "/redfish/v1/Storage",
		"username": "admin",
		"password": "admin",
		"auth_header": "X-Auth-Token",
		"insecure": true,
		"verbose": true
	}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.BaseURL != "http://localhost:8080" {
		t.Errorf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.SchemaDir != "/schemas" {
		t.Errorf("SchemaDir = %q", cfg.SchemaDir)
	}
	if cfg.Start != "/redfish/v1/Storage" {
		t.Errorf("Start = %q", cfg.Start)
	}
	if cfg.AuthHeader != "X-Auth-Token" {
		t.Errorf("AuthHeader = %q", cfg.AuthHeader)
	}
	if !cfg.Insecure || !cfg.Verbose {
		t.Error("Insecure and Verbose should both be true")
	}
}

func TestLoad_MissingFile(t *testing.T) {
	_, err := Load("/nonexistent/path/config.json")
	if err == nil {
		t.Fatal("expected an error for a nonexistent config file")
	}
}

func TestLoad_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("{not valid json"), 0o644); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	_, err := Load(path)
	if err == nil {
		t.Fatal("expected an error for malformed JSON")
	}
}
