// Command manifest writes manifest.json for a kam-suite release from the
// archives and SHA256SUMS that GoReleaser produced in dist/. One tag covers all
// three binaries, so the kam and kammon entries point at the same release.
//
// It runs after GoReleaser in the release workflow and fails loudly when a
// target archive or checksum is missing (DESIGN.md DST-25).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"kamstack.bytecoder.nl/internal/stack"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "manifest:", err)
		os.Exit(1)
	}
}

func run() error {
	dist := flag.String("dist", "dist", "directory holding the release archives and SHA256SUMS")
	outPath := flag.String("out", "manifest.json", "where to write the manifest")
	tag := flag.String("tag", "", "release tag (defaults to GITHUB_REF_NAME)")
	repo := flag.String("repo", "", "owner/repo of the monorepo (defaults to GITHUB_REPOSITORY)")
	flag.Parse()

	if *tag == "" {
		*tag = os.Getenv("GITHUB_REF_NAME")
	}
	if *repo == "" {
		*repo = os.Getenv("GITHUB_REPOSITORY")
	}
	if *tag == "" || *repo == "" {
		return fmt.Errorf("-tag and -repo are required (or set GITHUB_REF_NAME and GITHUB_REPOSITORY)")
	}

	version := strings.TrimPrefix(*tag, "v")
	checksumPath := filepath.Join(*dist, "SHA256SUMS")
	raw, err := os.ReadFile(checksumPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", checksumPath, err)
	}
	checksums := stack.ParseSHA256SUMS(raw)
	base := fmt.Sprintf("https://github.com/%s/releases/download/%s/", *repo, *tag)

	manifest, err := stack.BuildManifest(version,
		localRelease("kam", version, *dist, base, checksums),
		localRelease("kammon", version, *dist, base, checksums),
	)
	if err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(*outPath, append(encoded, '\n'), 0o644); err != nil {
		return err
	}
	fmt.Printf("manifest %s: kam %s, kammon %s, %d targets each\n",
		version, manifest.Kam.Version, manifest.Kammon.Version, len(stack.Targets))
	return nil
}

// localRelease describes one component's archives in dist/. A missing artifact
// is left out and BuildManifest reports it by name.
func localRelease(component, version, dist, base string, checksums map[string]string) stack.Release {
	release := stack.Release{
		Tag:       "v" + version,
		AssetURLs: map[string]string{},
		Checksums: checksums,
	}
	for _, target := range stack.Targets {
		asset := stack.AssetName(component, version, target)
		if _, err := os.Stat(filepath.Join(dist, asset)); err == nil {
			release.AssetURLs[asset] = base + asset
		}
	}
	return release
}
