// Package paths resolves where Tactly keeps its data.
package paths

import (
	"os"
	"path/filepath"
	"runtime"
)

// DesktopDataDir returns the data directory for the desktop app:
//
//  1. $TACTLY_DATA_DIR when set;
//  2. a "data" folder next to the executable when it exists (portable mode);
//  3. the per-user configuration directory, e.g. %AppData%\Tactly on
//     Windows, ~/Library/Application Support/Tactly on macOS and
//     ~/.config/tactly on Linux.
func DesktopDataDir() string {
	if dir := os.Getenv("TACTLY_DATA_DIR"); dir != "" {
		return dir
	}
	if exe, err := os.Executable(); err == nil {
		portable := filepath.Join(filepath.Dir(exe), "data")
		if info, err := os.Stat(portable); err == nil && info.IsDir() {
			return portable
		}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, ".tactly")
	}
	if runtime.GOOS == "linux" {
		return filepath.Join(base, "tactly")
	}
	return filepath.Join(base, "Tactly")
}

// ServerDataDir returns the data directory for the self-hosted server.
func ServerDataDir(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if dir := os.Getenv("TACTLY_DATA_DIR"); dir != "" {
		return dir
	}
	return "data"
}
