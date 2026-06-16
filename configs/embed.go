// Package configs provides embedded example configuration files for ezyshield init.
package configs

import "embed"

// FS contains the embedded example config.yaml, policy.yaml, and rules.yaml templates.
//
//go:embed config.yaml policy.yaml rules.yaml
var FS embed.FS
