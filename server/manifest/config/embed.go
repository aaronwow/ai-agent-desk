// Package configassets exposes the default configuration shipped with the AgentDesk
// binary.
package configassets

import _ "embed"

// Default is manifest/config/config.yaml compiled into the executable. It is
// the fallback used only when no configuration file is found on disk, so a
// container image runs without copying this file next to the binary.
//
//go:embed config.yaml
var Default string
