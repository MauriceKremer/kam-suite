// Package stack turns verified release assets into the manifest kamstack
// installs from (DESIGN.md DST-24, DST-25). The monorepo tags kam, kammon and
// kamstack together, so one tag already guarantees a matched pair.
package stack

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Targets are the platforms every component release ships.
var Targets = []string{"linux/arm64", "linux/armv7", "linux/amd64"}

// Release is what the release workflow verified about one component release.
type Release struct {
	Tag       string
	AssetURLs map[string]string
	Checksums map[string]string
}

// Manifest is the JSON document attached to a kamstack release and consumed by
// `kamstack update` (DST-26, DST-27).
type Manifest struct {
	Version string    `json:"version"`
	Kam     Component `json:"kam"`
	Kammon  Component `json:"kammon"`
}

// Component is one installed binary and the archive for every target.
type Component struct {
	Version string            `json:"version"`
	Targets map[string]Target `json:"targets"`
}

// Target is one downloadable archive and its SHA-256.
type Target struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// BuildManifest checks that every expected archive and checksum is present,
// then assembles the manifest. version is the monorepo release version without
// the leading v; both components carry it.
func BuildManifest(version string, kam, kammon Release) (Manifest, error) {
	kamComponent, err := component("kam", version, kam)
	if err != nil {
		return Manifest{}, err
	}
	kammonComponent, err := component("kammon", version, kammon)
	if err != nil {
		return Manifest{}, err
	}
	return Manifest{
		Version: version,
		Kam:     kamComponent,
		Kammon:  kammonComponent,
	}, nil
}

func component(name, version string, release Release) (Component, error) {
	tag := "v" + version
	if release.Tag != "" && release.Tag != tag {
		return Component{}, fmt.Errorf("%s release is %s, expected %s", name, release.Tag, tag)
	}
	result := Component{Version: version, Targets: map[string]Target{}}
	var missing []string
	for _, target := range Targets {
		asset := AssetName(name, version, target)
		url := release.AssetURLs[asset]
		sha := release.Checksums[asset]
		switch {
		case url == "":
			missing = append(missing, asset+" (asset)")
		case sha == "":
			missing = append(missing, asset+" (SHA256SUMS)")
		default:
			result.Targets[target] = Target{URL: url, SHA256: sha}
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return Component{}, fmt.Errorf("%s %s: missing %s", name, tag, strings.Join(missing, ", "))
	}
	return result, nil
}

// ParseManifest decodes the manifest a kamstack release publishes.
func ParseManifest(raw []byte) (Manifest, error) {
	var manifest Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return Manifest{}, err
	}
	if manifest.Version == "" || manifest.Kam.Version == "" || manifest.Kammon.Version == "" {
		return Manifest{}, fmt.Errorf("manifest is missing a version")
	}
	return manifest, nil
}

// AssetName is the archive name the release workflow publishes.
func AssetName(component, version, target string) string {
	arch := strings.TrimPrefix(target, "linux/")
	return fmt.Sprintf("%s_%s_linux_%s.tar.gz", component, version, arch)
}

// ParseSHA256SUMS reads the `sha256sum` output attached to each release.
func ParseSHA256SUMS(raw []byte) map[string]string {
	checksums := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		checksums[strings.TrimPrefix(fields[1], "*")] = fields[0]
	}
	return checksums
}
