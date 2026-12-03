package release

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const (
	buildVersionPackage   = "github.com/Ericwyn/goto/internal/desktop.buildVersion"
	sourceRevisionPackage = "github.com/Ericwyn/goto/internal/desktop.buildSourceRevision"
)

var revisionPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// BuildOptions describes one target build invoked by the shared release CLI.
type BuildOptions struct {
	Root     string
	Output   string
	Platform string
	Version  string
}

// DefaultPlatform returns the current host target supported by the release
// matrix.
func DefaultPlatform() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}

// ResolveVersion applies the explicit release tag, checks RELEASE_TAG and
// validates the result against mygo.json's single version source.
func ResolveVersion(root, explicit string) (string, error) {
	project, err := ProjectVersion(filepath.Join(root, "mygo.json"))
	if err != nil {
		return "", err
	}
	if tag := strings.TrimSpace(os.Getenv("RELEASE_TAG")); tag != "" {
		tagVersion, err := Version(tag)
		if err != nil {
			return "", fmt.Errorf("RELEASE_TAG: %w", err)
		}
		if tagVersion != project {
			return "", fmt.Errorf("release tag %s does not match mygo.json version %s", tag, project)
		}
	}
	value := explicit
	if value == "" {
		value = project
	}
	return Version(value)
}

// BuildRelease builds, packages and copies both assets for one target.
func BuildRelease(ctx context.Context, opts BuildOptions, stdout, stderr io.Writer) error {
	version, err := Version(opts.Version)
	if err != nil {
		return err
	}
	platform := opts.Platform
	if platform == "" {
		platform = DefaultPlatform()
	}
	names, err := AssetNames(version, platform)
	if err != nil {
		return err
	}
	parts := strings.SplitN(platform, "/", 2)
	targetOS, arch := parts[0], parts[1]
	if targetOS != runtime.GOOS {
		return fmt.Errorf("packaging must run on the target OS: requested %s on %s", targetOS, runtime.GOOS)
	}
	if err := os.MkdirAll(opts.Output, 0o755); err != nil {
		return err
	}
	revision, err := sourceRevision(ctx, opts.Root)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(opts.Output, ".release-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	if targetOS == "linux" {
		err = buildLinux(ctx, opts.Root, stage, names, version, arch, revision, stdout, stderr)
	} else {
		err = buildMyGo(ctx, opts.Root, stage, platform, names, version, revision, stdout, stderr)
	}
	if err != nil {
		return err
	}
	for _, name := range names {
		info, err := os.Stat(filepath.Join(stage, name))
		if err != nil || info.Size() == 0 {
			return fmt.Errorf("missing asset: %s", name)
		}
		if err := copyFile(filepath.Join(stage, name), filepath.Join(opts.Output, name)); err != nil {
			return err
		}
	}
	fmt.Fprintf(stdout, "Built %s:\n%s\n", platform, strings.Join(names, "\n"))
	return nil
}

func buildLinux(ctx context.Context, root, stage string, names []string, version, arch, revision string, stdout, stderr io.Writer) error {
	payload := filepath.Join(stage, "portable")
	if err := os.MkdirAll(payload, 0o755); err != nil {
		return err
	}
	ldflags := fmt.Sprintf("-s -w -X %s=%s -X %s=%s", buildVersionPackage, version, sourceRevisionPackage, revision)
	env := []string{"GOOS=linux", "GOARCH=" + arch, "CGO_ENABLED=0"}
	if err := run(ctx, root, env, stdout, stderr, "go", "build", "-trimpath", "-ldflags", ldflags, "-o", filepath.Join(payload, "goto-desktop"), "./cmd/goto-desktop"); err != nil {
		return err
	}
	for _, name := range []string{"LICENSE", "NOTICE"} {
		if err := copyFile(filepath.Join(root, name), filepath.Join(payload, name)); err != nil {
			return err
		}
	}
	readme := "GoTo native Linux build\nRun ./goto-desktop\nRuntime dependencies: GTK 3, Pango, Cairo, libepoxy, libsecret, CA certificates.\nFor desktop integration and dependency installation, use the matching .deb.\n"
	if err := os.WriteFile(filepath.Join(payload, "README.txt"), []byte(readme), 0o644); err != nil {
		return err
	}
	if err := createTarGz(filepath.Join(stage, names[0]), payload, []string{"goto-desktop", "LICENSE", "NOTICE", "README.txt"}); err != nil {
		return err
	}
	if err := run(ctx, root, env, stdout, stderr, "sh", filepath.Join(root, "scripts", "build-deb.sh"), "--version", version, "--arch", arch, "--output", stage); err != nil {
		return err
	}
	return nil
}

func buildMyGo(ctx context.Context, root, stage, platform string, names []string, version, revision string, stdout, stderr io.Writer) error {
	tools := filepath.Join(stage, "tools")
	if err := os.MkdirAll(tools, 0o755); err != nil {
		return err
	}
	mygoVersion, err := capture(ctx, root, nil, "go", "list", "-m", "-f", "{{.Version}}", "github.com/egoist/mygo")
	if err != nil {
		return err
	}
	if !regexp.MustCompile(`^v[0-9]+\.`).MatchString(mygoVersion) {
		return fmt.Errorf("MyGo must be pinned to a module version, got %q", mygoVersion)
	}
	if err := run(ctx, root, []string{"GOBIN=" + tools, "CGO_ENABLED=0"}, stdout, stderr, "go", "install", "github.com/egoist/mygo/cmd/mygo@"+mygoVersion); err != nil {
		return err
	}
	configPath := filepath.Join(root, "mygo.json")
	original, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}
	info, err := os.Stat(configPath)
	if err != nil {
		return err
	}
	if err := setConfigVersion(configPath, version); err != nil {
		return err
	}

	mygo := filepath.Join(tools, "mygo")
	if runtime.GOOS == "windows" {
		mygo += ".exe"
	}
	env := []string{
		"CGO_ENABLED=0",
		"MYGO_LDFLAGS=-X " + sourceRevisionPackage + "=" + revision,
		"PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH"),
	}
	buildErr := run(ctx, root, env, stdout, stderr, mygo, "build", "-platform", platform, "-skip-notarize", "-o", filepath.Join(stage, "build"))
	restoreErr := os.WriteFile(configPath, original, info.Mode().Perm())
	if buildErr != nil {
		return buildErr
	}
	if restoreErr != nil {
		return fmt.Errorf("restore mygo.json after packaging: %w", restoreErr)
	}
	built := filepath.Join(stage, "build", strings.ReplaceAll(platform, "/", "-"))
	if err := copyFile(filepath.Join(built, names[0]), filepath.Join(stage, names[0])); err != nil {
		return err
	}
	parts := strings.SplitN(platform, "/", 2)
	if parts[0] == "darwin" {
		return createTarGz(filepath.Join(stage, names[1]), built, []string{"GoTo.app"})
	}
	return createZip(filepath.Join(stage, names[1]), built, []string{"GoTo.exe", "LICENSE", "NOTICE"})
}

func setConfigVersion(path, version string) error {
	current, err := ProjectVersion(path)
	if err != nil {
		return err
	}
	if current == version {
		return nil
	}
	_, _, err = UpdateProjectVersion(path, version)
	return err
}

func sourceRevision(ctx context.Context, root string) (string, error) {
	status, err := capture(ctx, root, nil, "git", "status", "--porcelain")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(status) != "" {
		return "", nil
	}
	revision, err := capture(ctx, root, nil, "git", "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", err
	}
	if !revisionPattern.MatchString(revision) {
		return "", fmt.Errorf("invalid source revision %q", revision)
	}
	return revision, nil
}

func run(ctx context.Context, dir string, overrides []string, stdout, stderr io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = mergedEnv(overrides...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s failed: %w", name, err)
	}
	return nil
}

func capture(ctx context.Context, dir string, overrides []string, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = mergedEnv(overrides...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s failed: %w: %s", name, err, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func mergedEnv(overrides ...string) []string {
	values := make(map[string]string)
	for _, item := range os.Environ() {
		if i := strings.IndexByte(item, '='); i >= 0 {
			values[item[:i]] = item[i+1:]
		}
	}
	for _, item := range overrides {
		if i := strings.IndexByte(item, '='); i >= 0 {
			values[item[:i]] = item[i+1:]
		}
	}
	out := make([]string, 0, len(values))
	for key, value := range values {
		out = append(out, key+"="+value)
	}
	return out
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func createTarGz(dest, base string, names []string) error {
	file, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer file.Close()
	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)

	for _, name := range names {
		root := filepath.Join(base, name)
		err := filepath.Walk(root, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(base, path)
			if err != nil {
				return err
			}
			link := ""
			if info.Mode()&os.ModeSymlink != 0 {
				link, err = os.Readlink(path)
				if err != nil {
					return err
				}
			}
			header, err := tar.FileInfoHeader(info, link)
			if err != nil {
				return err
			}
			header.Name = filepath.ToSlash(rel)
			header.Uid, header.Gid = 0, 0
			header.Uname, header.Gname = "", ""
			if err := tarWriter.WriteHeader(header); err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return nil
			}
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(tarWriter, file)
			closeErr := file.Close()
			if copyErr != nil {
				return copyErr
			}
			return closeErr
		})
		if err != nil {
			return err
		}
	}
	if err := tarWriter.Close(); err != nil {
		return err
	}
	return gzipWriter.Close()
}

func createZip(dest, base string, names []string) error {
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	archive := zip.NewWriter(out)
	for _, name := range names {
		path := filepath.Join(base, name)
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = name
		header.Method = zip.Deflate
		writer, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(writer, in)
		closeErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return archive.Close()
}
