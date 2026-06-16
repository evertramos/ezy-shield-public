// Package config provides YAML loading and strict validation for ezyshield
// configuration files. No secret values may appear in config files; use
// SecretRef for any credential field so the loader rejects inline values.
package config

import (
	"fmt"
	"io"
	"os"
)

// Config holds the main runtime configuration loaded from config.yaml.
// No secrets appear here; credential fields use SecretRef.
type Config struct {
	DataDir    string         `yaml:"data_dir"`
	SocketPath string         `yaml:"socket_path"`
	Log        LogConfig      `yaml:"log"`
	Collectors []CollectorCfg `yaml:"collectors"`
	Enforce    *EnforceCfg    `yaml:"enforce"`
	AI         *AICfg         `yaml:"ai"`
}

// LogConfig holds structured-logging settings.
type LogConfig struct {
	Level string `yaml:"level"` // debug | info | warn | error
}

// CollectorCfg configures a single log collector.
type CollectorCfg struct {
	Kind string `yaml:"kind"` // "file" | "journald"
	Path string `yaml:"path"` // required for kind: file
	Unit string `yaml:"unit"` // required for kind: journald
}

// EnforceCfg configures local enforcement backends.
type EnforceCfg struct {
	NFTables *NFTablesCfg `yaml:"nftables"`
}

// NFTablesCfg holds nftables enforcer settings.
type NFTablesCfg struct {
	Table string `yaml:"table"`
	Set   string `yaml:"set"`
}

// AICfg holds AI provider settings.
// APIKey must be an "env:VARNAME" reference; inline values are rejected at load time.
type AICfg struct {
	Provider         string    `yaml:"provider"`
	APIKey           SecretRef `yaml:"api_key"`
	AmbiguousBand    [2]int    `yaml:"ambiguous_band"`
	TokenBudgetDaily int       `yaml:"token_budget_daily"`
}

// LoadConfig reads and strictly validates the config.yaml at path.
// Unknown YAML keys are rejected and error messages include line numbers.
func LoadConfig(path string) (*Config, error) {
	f, err := os.Open(path) //nolint:gosec // path is the admin-controlled config location
	if err != nil {
		return nil, fmt.Errorf("opening config %s: %w", path, err)
	}
	defer f.Close() //nolint:errcheck // read-only close; error irrelevant
	return LoadConfigReader(f, path)
}

// LoadConfigReader reads and strictly validates Config from r.
// name is used only for error messages.
func LoadConfigReader(r io.Reader, name string) (*Config, error) {
	var cfg Config
	if err := decodeStrict(r, name, &cfg); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validating %s: %w", name, err)
	}
	return &cfg, nil
}

var validLogLevels = map[string]bool{
	"debug": true, "info": true, "warn": true, "error": true,
}

// Validate checks field constraints; it is called automatically by LoadConfigReader.
func (c *Config) Validate() error {
	if c.Log.Level != "" && !validLogLevels[c.Log.Level] {
		return fmt.Errorf("log.level: %q is not one of debug|info|warn|error", c.Log.Level)
	}
	for i, col := range c.Collectors {
		if err := validateCollector(col, i); err != nil {
			return err
		}
	}
	if c.Enforce != nil && c.Enforce.NFTables != nil {
		if err := validateNFTables(*c.Enforce.NFTables); err != nil {
			return fmt.Errorf("enforce.nftables: %w", err)
		}
	}
	return nil
}

func validateCollector(col CollectorCfg, idx int) error {
	switch col.Kind {
	case "file":
		if col.Path == "" {
			return fmt.Errorf("collectors[%d]: kind 'file' requires 'path'", idx)
		}
	case "journald":
		if col.Unit == "" {
			return fmt.Errorf("collectors[%d]: kind 'journald' requires 'unit'", idx)
		}
	case "":
		return fmt.Errorf("collectors[%d]: 'kind' is required", idx)
	default:
		return fmt.Errorf("collectors[%d]: invalid kind %q (must be file|journald)", idx, col.Kind)
	}
	return nil
}

func validateNFTables(n NFTablesCfg) error {
	if n.Table == "" {
		return fmt.Errorf("'table' is required")
	}
	if n.Set == "" {
		return fmt.Errorf("'set' is required")
	}
	return nil
}
