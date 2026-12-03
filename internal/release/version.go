// Package release owns GoTo's version source, release asset names, integrity
// checks and local packaging workflow. It intentionally depends only on the Go
// standard library, so maintaining a version or building a release does not
// require Node.js, Python or another general-purpose runtime.
package release

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var semverPattern = regexp.MustCompile(`^(v?)((0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?)$`)

// Version validates a strict SemVer value and removes an optional leading v.
// Numeric prerelease identifiers may not have leading zeroes.
func Version(value string) (string, error) {
	match := semverPattern.FindStringSubmatch(value)
	if match == nil || match[0] != value {
		return "", fmt.Errorf("expected SemVer such as 1.2.3 or 1.2.3-beta.1, got %q", value)
	}
	if prerelease := match[6]; prerelease != "" {
		for _, part := range strings.Split(prerelease, ".") {
			if len(part) > 1 && part[0] == '0' {
				allDigits := true
				for _, r := range part {
					if r < '0' || r > '9' {
						allDigits = false
						break
					}
				}
				if allDigits {
					return "", fmt.Errorf("numeric prerelease identifier %q has a leading zero", part)
				}
			}
		}
	}
	return match[2], nil
}

// ProjectVersion reads and validates the version in mygo.json. That field is
// the product's only maintained version.
func ProjectVersion(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var config map[string]json.RawMessage
	if err := json.Unmarshal(data, &config); err != nil {
		return "", fmt.Errorf("parse %s: %w", path, err)
	}
	raw, ok := config["version"]
	if !ok {
		return "", fmt.Errorf("%s has no version field", path)
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", fmt.Errorf("%s version must be a string: %w", path, err)
	}
	return Version(value)
}

// UpdateProjectVersion validates value and atomically replaces only the
// mygo.json version. Unknown fields are retained. The previous version is
// returned for a concise CLI confirmation.
func UpdateProjectVersion(path, value string) (previous, updated string, err error) {
	updated, err = Version(value)
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	var config map[string]json.RawMessage
	if err := json.Unmarshal(data, &config); err != nil {
		return "", "", fmt.Errorf("parse %s: %w", path, err)
	}
	raw, ok := config["version"]
	if !ok {
		return "", "", fmt.Errorf("%s has no version field", path)
	}
	var old string
	if err := json.Unmarshal(raw, &old); err != nil {
		return "", "", fmt.Errorf("%s version must be a string: %w", path, err)
	}
	previous, err = Version(old)
	if err != nil {
		return "", "", fmt.Errorf("existing version: %w", err)
	}
	encodedVersion, _ := json.Marshal(updated)
	output, err := replaceTopLevelJSONString(data, "version", encodedVersion)
	if err != nil {
		return "", "", err
	}

	info, err := os.Stat(path)
	if err != nil {
		return "", "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".mygo-version-*.json")
	if err != nil {
		return "", "", err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(info.Mode().Perm()); err != nil {
		tmp.Close()
		return "", "", err
	}
	if _, err := tmp.Write(output); err != nil {
		tmp.Close()
		return "", "", err
	}
	if err := tmp.Close(); err != nil {
		return "", "", err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return "", "", err
	}
	return previous, updated, nil
}

// replaceTopLevelJSONString substitutes one string value without re-serializing
// the rest of the document. This keeps mygo.json's field order, comments-free
// formatting and future unknown fields byte-for-byte stable outside the value.
func replaceTopLevelJSONString(data []byte, field string, replacement []byte) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("project config must be a JSON object")
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, fmt.Errorf("project config has a non-string key")
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, err
		}
		if key != field {
			continue
		}
		var current string
		if err := json.Unmarshal(raw, &current); err != nil {
			return nil, fmt.Errorf("%s must be a string: %w", field, err)
		}
		end := int(decoder.InputOffset())
		start := end - len(raw)
		if start < 0 || start+len(raw) > len(data) || !bytes.Equal(data[start:end], raw) {
			return nil, fmt.Errorf("could not locate %s value", field)
		}
		output := make([]byte, 0, len(data)-len(raw)+len(replacement))
		output = append(output, data[:start]...)
		output = append(output, replacement...)
		output = append(output, data[end:]...)
		return output, nil
	}
	return nil, fmt.Errorf("project config has no %s field", field)
}

// FindRoot walks upward from start until it finds the repository's mygo.json.
// This keeps `go run ./cmd/goto-release` working from a subdirectory.
func FindRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "mygo.json")); err == nil && !info.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("could not find mygo.json above %s", start)
		}
		dir = parent
	}
}
