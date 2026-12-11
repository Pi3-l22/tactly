// Package version holds build metadata injected with -ldflags:
//
//	-X github.com/Pi3-l22/tactly/internal/version.Version=1.0.0
package version

var (
	// Version is the semantic version of the build.
	Version = "dev"
	// Commit is the git commit the build was made from.
	Commit = ""
	// Date is the build date (RFC 3339).
	Date = ""
)

// String returns a human readable version string.
func String() string {
	value := Version
	if Commit != "" {
		short := Commit
		if len(short) > 7 {
			short = short[:7]
		}
		value += " (" + short + ")"
	}
	return value
}
