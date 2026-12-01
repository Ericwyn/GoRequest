package core

import (
	"os"
	"path/filepath"
)

const ProjectDirectory = ".goto"

// IsProjectDirectoryName accepts the original on-disk format without renaming
// an existing checkout or splitting its credential/history identity.
func IsProjectDirectoryName(name string) bool {
	return name == ProjectDirectory || name == ".gorequest"
}

// UserDataDirectory keeps an existing original installation in place. A fresh
// install uses GoTo; no configuration, history or credentials are copied.
func UserDataDirectory(base string) string {
	current := filepath.Join(base, "GoTo")
	if _, err := os.Lstat(current); !os.IsNotExist(err) {
		return current
	}
	legacy := filepath.Join(base, "GoRequest")
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return current
}
