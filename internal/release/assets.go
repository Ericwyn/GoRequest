package release

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Targets is the complete release matrix.
var Targets = []string{"darwin/amd64", "darwin/arm64", "windows/amd64", "windows/arm64", "linux/amd64", "linux/arm64"}

// AssetNames returns the two files each target must produce. The primary asset
// comes first and the portable/archive asset second.
func AssetNames(version, target string) ([]string, error) {
	version, err := Version(version)
	if err != nil {
		return nil, err
	}
	valid := false
	for _, candidate := range Targets {
		if candidate == target {
			valid = true
			break
		}
	}
	if !valid {
		return nil, fmt.Errorf("unsupported target %q", target)
	}
	parts := strings.SplitN(target, "/", 2)
	osName, arch := parts[0], parts[1]
	switch osName {
	case "darwin":
		return []string{fmt.Sprintf("goto-%s-%s.dmg", version, arch), fmt.Sprintf("goto-%s-darwin-%s.tar.gz", version, arch)}, nil
	case "windows":
		return []string{fmt.Sprintf("goto-setup-%s-%s.exe", version, arch), fmt.Sprintf("goto-%s-windows-%s.zip", version, arch)}, nil
	default:
		return []string{fmt.Sprintf("goto-%s-linux-%s.tar.gz", version, arch), fmt.Sprintf("goto-desktop_%s_%s.deb", DebianVersion(version), arch)}, nil
	}
}

// DebianVersion converts the first SemVer prerelease hyphen to Debian's "~"
// ordering separator while leaving build metadata untouched.
func DebianVersion(version string) string {
	return strings.Replace(version, "-", "~", 1)
}

// ExpectedAssets expands the two files for every target.
func ExpectedAssets(version string) ([]string, error) {
	var names []string
	for _, target := range Targets {
		assets, err := AssetNames(version, target)
		if err != nil {
			return nil, err
		}
		names = append(names, assets...)
	}
	return names, nil
}

// VerifyAssets enforces an exact 12-file, non-empty release. SHA256SUMS is the
// only allowed pre-existing file and is regenerated separately.
func VerifyAssets(output, version string) ([]string, error) {
	expected, err := ExpectedAssets(version)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(output)
	if err != nil {
		return nil, err
	}
	actual := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Name() == "SHA256SUMS" {
			continue
		}
		actual = append(actual, entry.Name())
	}
	want := append([]string(nil), expected...)
	got := append([]string(nil), actual...)
	sort.Strings(want)
	sort.Strings(got)
	if strings.Join(want, "\x00") != strings.Join(got, "\x00") {
		return nil, fmt.Errorf("release must contain exactly the 12 expected assets\nexpected: %s\nactual: %s", strings.Join(want, ", "), strings.Join(got, ", "))
	}
	for _, name := range expected {
		info, err := os.Stat(filepath.Join(output, name))
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, fmt.Errorf("release asset %s must be a nonempty regular file", name)
		}
	}
	return expected, nil
}

// WriteChecksums writes a deterministic SHA256SUMS file for expected names.
func WriteChecksums(output string, names []string) error {
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	var content strings.Builder
	for _, name := range sorted {
		file, err := os.Open(filepath.Join(output, name))
		if err != nil {
			return err
		}
		hash := sha256.New()
		_, copyErr := io.Copy(hash, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		fmt.Fprintf(&content, "%x  %s\n", hash.Sum(nil), name)
	}
	return os.WriteFile(filepath.Join(output, "SHA256SUMS"), []byte(content.String()), 0o644)
}

// VerifyAndChecksum validates the aggregate output and then writes SHA256SUMS.
func VerifyAndChecksum(output, version string) ([]string, error) {
	names, err := VerifyAssets(output, version)
	if err != nil {
		return nil, err
	}
	if err := WriteChecksums(output, names); err != nil {
		return nil, err
	}
	return names, nil
}
