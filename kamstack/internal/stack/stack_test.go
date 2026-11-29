package stack

import (
	"strings"
	"testing"
)

func TestBuildManifestNeedsEveryTarget(t *testing.T) {
	kam := fullRelease("kam", "v0.7.0")
	kammon := fullRelease("kammon", "v0.7.0")

	manifest, err := BuildManifest("0.7.0", kam, kammon)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if manifest.Version != "0.7.0" || manifest.Kam.Version != "0.7.0" {
		t.Fatalf("manifest = %+v", manifest)
	}
	for _, target := range Targets {
		asset := AssetName("kam", "0.7.0", target)
		if manifest.Kam.Targets[target].URL == "" || manifest.Kam.Targets[target].SHA256 == "" {
			t.Errorf("%s missing from manifest: %+v", target, manifest.Kam.Targets)
		}
		if !strings.HasSuffix(manifest.Kam.Targets[target].URL, asset) {
			t.Errorf("%s url = %q", target, manifest.Kam.Targets[target].URL)
		}
	}
}

func TestBuildManifestFailsLoudlyOnMissingArchive(t *testing.T) {
	kam := fullRelease("kam", "v0.7.0")
	delete(kam.AssetURLs, AssetName("kam", "0.7.0", "linux/armv7"))

	_, err := BuildManifest("0.7.0", kam, fullRelease("kammon", "v0.7.0"))
	if err == nil || !strings.Contains(err.Error(), "kam_0.7.0_linux_armv7.tar.gz (asset)") {
		t.Fatalf("error = %v", err)
	}
}

func TestBuildManifestFailsLoudlyOnMissingChecksum(t *testing.T) {
	kammon := fullRelease("kammon", "v0.7.0")
	delete(kammon.Checksums, AssetName("kammon", "0.7.0", "linux/arm64"))

	_, err := BuildManifest("0.7.0", fullRelease("kam", "v0.7.0"), kammon)
	if err == nil || !strings.Contains(err.Error(), "SHA256SUMS") {
		t.Fatalf("error = %v", err)
	}
}

func TestBuildManifestRejectsWrongReleaseTag(t *testing.T) {
	kam := fullRelease("kam", "v0.7.0")
	kam.Tag = "v0.6.0"

	_, err := BuildManifest("0.7.0", kam, fullRelease("kammon", "v0.7.0"))
	if err == nil || !strings.Contains(err.Error(), "kam release is v0.6.0, expected v0.7.0") {
		t.Fatalf("error = %v", err)
	}
}

func TestParseSHA256SUMS(t *testing.T) {
	raw := "abc123  kam_0.7.0_linux_amd64.tar.gz\ndef456 *kammon_0.7.0_linux_arm64.tar.gz\n\n"
	got := ParseSHA256SUMS([]byte(raw))
	if got["kam_0.7.0_linux_amd64.tar.gz"] != "abc123" {
		t.Errorf("plain line = %q", got["kam_0.7.0_linux_amd64.tar.gz"])
	}
	if got["kammon_0.7.0_linux_arm64.tar.gz"] != "def456" {
		t.Errorf("binary line = %q", got["kammon_0.7.0_linux_arm64.tar.gz"])
	}
}

func TestAssetName(t *testing.T) {
	if got := AssetName("kam", "0.7.0", "linux/armv7"); got != "kam_0.7.0_linux_armv7.tar.gz" {
		t.Fatalf("asset = %q", got)
	}
}

func fullRelease(component, tag string) Release {
	version := strings.TrimPrefix(tag, "v")
	release := Release{Tag: tag, AssetURLs: map[string]string{}, Checksums: map[string]string{}}
	for _, target := range Targets {
		asset := AssetName(component, version, target)
		release.AssetURLs[asset] = "https://example.test/" + asset
		release.Checksums[asset] = "checksum-" + target
	}
	return release
}
