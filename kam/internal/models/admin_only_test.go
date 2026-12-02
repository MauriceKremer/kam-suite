package models

import "testing"

func TestChannelViewableDefaultsAndOverride(t *testing.T) {
	cfg, err := ParseKamConfig([]byte(`
version: 1
node_name: "kam"
radio:
  port: "/dev/ttyUSB0"
  baud: 115200
  frequency_hz: 869618000
  bandwidth_hz: 62500
  spreading_factor: 7
  coding_rate: 5
channels:
  - name: "#public"
    key_strategy: "public"
    key_hex: "8b3387e9c5cdea6ac9e5edbaa115cd72"
    enabled: true
  - name: "#hashtag"
    key_strategy: "derived"
    enabled: true
  - name: "#hidden-tag"
    key_strategy: "derived"
    enabled: true
    admin_only: true
  - name: "#team"
    key_strategy: "explicit"
    key_hex: "00112233445566778899aabbccddeeff"
    enabled: true
  - name: "#open-team"
    key_strategy: "explicit"
    key_hex: "00112233445566778899aabbccddeeff"
    enabled: true
    admin_only: false
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := map[string]bool{"#public": true, "#hashtag": true, "#hidden-tag": false, "#team": false, "#open-team": true}
	for _, channel := range cfg.Channels {
		if got := channel.IsViewable(); got != want[channel.Name] {
			t.Errorf("%s: viewable %v, want %v", channel.Name, got, want[channel.Name])
		}
	}
	if cfg.Channels[1].AdminOnly != nil {
		t.Fatalf("an unset admin_only must stay unset so the file is not rewritten with it: %+v", cfg.Channels[1])
	}
}
