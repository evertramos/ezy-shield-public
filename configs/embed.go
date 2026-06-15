// Package configs provides embedded example configuration files for ezyshield init.
package configs

import "embed"

// FS contains the embedded example config.yaml and policy.yaml templates.
//
//go:embed config.yaml policy.yaml
var FS embed.FS
