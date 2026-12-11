// Package buildinfo holds the version stamped in at release build time:
//
//	go build -ldflags "-X github.com/PeterHenell/EqlyticsParser/internal/buildinfo.Version=v1.2.3"
package buildinfo

import "runtime/debug"

// Version is the release tag, or "dev" for local builds.
var Version = "dev"

// String is the version plus the VCS revision when the binary has one.
func String() string {
	v := Version
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				v += " (" + s.Value[:7] + ")"
			}
		}
	}
	return v
}
