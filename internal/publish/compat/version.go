package compat

import "runtime/debug"

// BuildVersion reports the software revision for binaries built without release flags.
func BuildVersion() string {
	const version = "dev"
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v // installed at a tagged version via the module proxy
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev != "" {
		if len(rev) > 12 {
			rev = rev[:12]
		}
		v := "dev-" + rev
		if dirty {
			v += "-dirty"
		}
		return v
	}
	return version
}
