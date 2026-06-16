package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/evertramos/ezy-shield/configs"
)

func newInitCmd() *cobra.Command {
	var configDir string

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create initial configuration files",
		Long: `Create /etc/ezyshield/config.yaml and policy.yaml from embedded examples.

Use --config-dir to write to an alternate location (useful for testing).
Existing files are never overwritten; delete them manually to regenerate.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runInit(cmd, configDir)
		},
	}

	cmd.Flags().StringVar(&configDir, "config-dir", "/etc/ezyshield",
		"directory to write configuration files")

	return cmd
}

type initAction struct {
	Path   string `json:"path"`
	Action string `json:"action"` // "created" | "skipped"
}

func runInit(cmd *cobra.Command, configDir string) error {
	if err := os.MkdirAll(configDir, 0o750); err != nil {
		return fmt.Errorf("creating config dir %s: %w", configDir, err)
	}

	files := []string{"config.yaml", "policy.yaml"}
	actions := make([]initAction, 0, len(files))

	for _, name := range files {
		dst := filepath.Join(configDir, name)
		act, err := writeConfigFile(dst, name)
		if err != nil {
			return err
		}
		actions = append(actions, act)
	}

	if jsonOutput {
		return writeJSON(cmd.OutOrStdout(), map[string]any{"actions": actions})
	}

	for _, a := range actions {
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", a.Action, a.Path); err != nil {
			return fmt.Errorf("writing output: %w", err)
		}
	}
	return nil
}

// writeConfigFile copies the named embedded template to dst.
// Returns the action taken ("created" or "skipped" if dst already exists).
func writeConfigFile(dst, name string) (initAction, error) {
	if _, err := os.Stat(dst); err == nil {
		return initAction{Path: dst, Action: "skipped"}, nil
	}

	data, err := configs.FS.ReadFile(name)
	if err != nil {
		return initAction{}, fmt.Errorf("reading embedded template %s: %w", name, err)
	}

	// 0o640: group-readable so the ezyshield system group can read config files.
	// No secrets appear in these files (templates use env: references per policy).
	if err := os.WriteFile(dst, data, 0o640); err != nil { //nolint:gosec // intentional 0640: no secrets in config templates
		return initAction{}, fmt.Errorf("writing %s: %w", dst, err)
	}

	return initAction{Path: dst, Action: "created"}, nil
}
