// Package version holds build metadata injected at link time with -ldflags.
//
// The -X linker flag can only set string variables, so every field is a plain
// string set from the build environment. The Makefile and Dockerfile pass these;
// a bare "go build" falls back to the defaults below. The import path in the
// -X flag must match the module path in go.mod.
package version

var (
	// Version is the semantic version, e.g. "v2.0.0".
	Version = "dev"

	// Commit is the full git SHA the binary was built from.
	Commit = "unknown"

	// BuildTime is an RFC3339 timestamp of when the build ran.
	BuildTime = "unknown"

	// Flavour is the visible differentiator between v1 and v2: a colour or
	// label shown on the home page. A blue-green or canary rollout is observable
	// in a browser purely because this value differs between the two builds.
	Flavour = "green"
)
