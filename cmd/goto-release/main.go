// Command goto-release maintains GoTo's single version source and produces,
// verifies or publishes release assets without Node.js.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Ericwyn/goto/internal/release"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		printHelp(stdout)
		return nil
	}
	root, err := release.FindRoot(".")
	if err != nil {
		return err
	}
	switch args[0] {
	case "version":
		return runVersion(root, args[1:], stdout)
	case "build", "verify", "publish":
		return runRelease(root, args[0], args[1:], stdout, stderr)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runVersion(root string, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		version, err := release.ProjectVersion(filepath.Join(root, "mygo.json"))
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, version)
		return nil
	}
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return fmt.Errorf("usage: goto-release version [VERSION]")
	}
	previous, updated, err := release.UpdateProjectVersion(filepath.Join(root, "mygo.json"), args[0])
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Updated GoTo version %s -> %s\n", previous, updated)
	return nil
}

func runRelease(root, command string, args []string, stdout, stderr io.Writer) error {
	opts, err := parseOptions(command, args)
	if err != nil {
		return err
	}
	version, err := release.ResolveVersion(root, opts.version)
	if err != nil {
		return err
	}
	output := opts.output
	if output == "" {
		output = filepath.Join(root, "bin", "release-assets")
	} else if !filepath.IsAbs(output) {
		output = filepath.Join(root, output)
	}
	switch command {
	case "build":
		return release.BuildRelease(context.Background(), release.BuildOptions{Root: root, Output: output, Platform: opts.platform, Version: version}, stdout, stderr)
	case "verify":
		names, err := release.VerifyAndChecksum(output, version)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Verified %d assets; wrote SHA256SUMS\n", len(names))
		return nil
	case "publish":
		if opts.version == "" {
			return fmt.Errorf("publish requires --version (exact tag)")
		}
		repo := strings.TrimSpace(os.Getenv("GH_REPO"))
		if repo == "" {
			return fmt.Errorf("publish requires GH_REPO")
		}
		names, err := release.VerifyAndChecksum(output, version)
		if err != nil {
			return err
		}
		if err := runGH(stdout, stderr, "release", "view", opts.version); err != nil {
			return err
		}
		upload := []string{"release", "upload", opts.version, "--clobber"}
		for _, name := range names {
			upload = append(upload, filepath.Join(output, name))
		}
		upload = append(upload, filepath.Join(output, "SHA256SUMS"))
		return runGH(stdout, stderr, upload...)
	default:
		return fmt.Errorf("unknown release command %q", command)
	}
}

type releaseOptions struct {
	platform string
	version  string
	output   string
}

func parseOptions(command string, args []string) (releaseOptions, error) {
	var opts releaseOptions
	allowed := map[string]bool{"--version": true, "--output": true}
	if command == "build" {
		allowed["--platform"] = true
	}
	for i := 0; i < len(args); i += 2 {
		if i+1 >= len(args) || !allowed[args[i]] || strings.HasPrefix(args[i+1], "--") {
			return opts, fmt.Errorf("invalid argument: %s", args[i])
		}
		switch args[i] {
		case "--platform":
			if opts.platform != "" {
				return opts, fmt.Errorf("duplicate argument: --platform")
			}
			opts.platform = args[i+1]
		case "--version":
			if opts.version != "" {
				return opts, fmt.Errorf("duplicate argument: --version")
			}
			opts.version = args[i+1]
		case "--output":
			if opts.output != "" {
				return opts, fmt.Errorf("duplicate argument: --output")
			}
			opts.output = args[i+1]
		}
	}
	return opts, nil
}

func runGH(stdout, stderr io.Writer, args ...string) error {
	cmd := execCommand("gh", args...)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("gh failed: %w", err)
	}
	return nil
}

var execCommand = exec.Command

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `Usage:
  go run ./cmd/goto-release version [VERSION]
  go run ./cmd/goto-release build --platform linux/amd64 [--version v1.2.3] [--output bin/release-assets]
  go run ./cmd/goto-release verify [--version v1.2.3] [--output bin/release-assets]
  go run ./cmd/goto-release publish --version v1.2.3 [--output bin/release-assets]

Targets: darwin/amd64, darwin/arm64, windows/amd64, windows/arm64, linux/amd64, linux/arm64
Version defaults to mygo.json; use the version command to change it.
Build on the target OS. macOS/Windows use the pinned MyGo CLI; Linux uses
Go plus scripts/build-deb.sh. Build never installs or publishes the app.
verify requires all 12 expected nonempty assets and writes SHA256SUMS.
publish verifies again and uploads to an existing GitHub release; it requires
an explicit --version tag, GH_REPO and GH_TOKEN.`)
}
