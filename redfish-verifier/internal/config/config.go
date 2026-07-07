package config

import (
	"encoding/json"
	"fmt"
	"os"
)

// Config mirrors the CLI flags of the verifier, so a run can be fully
// described by a JSON file instead of a long command line.
type Config struct {
	BaseURL    string `json:"base_url"`
	SchemaDir  string `json:"schema_dir"`
	Start      string `json:"start"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	Token      string `json:"token"`
	AuthHeader string `json:"auth_header"`
	Insecure   bool   `json:"insecure"`
	Verbose    bool   `json:"verbose"`
}

// Load reads and parses a JSON config file from path.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parsing config file as JSON: %w", err)
	}
	return &c, nil
}
