package native

import "runtime/debug"

// Version returns the version Go stamped from the release tag or commit.
func Version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "unknown"
}
