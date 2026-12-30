package models

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRepeaterDefaults(t *testing.T) {
	t.Parallel()
	cfg := DefaultRepeaterConfig()
	if cfg.Enabled != false {
		t.Fatalf("enabled: expected false, got %v", cfg.Enabled)
	}
	if cfg.LoopDetect != "moderate" {
		t.Fatalf("loop_detect: expected \"moderate\", got %q", cfg.LoopDetect)
	}
	if cfg.FloodMax != 64 {
		t.Fatalf("flood_max: expected 64, got %d", cfg.FloodMax)
	}
	if cfg.FloodMaxAdvert != 8 {
		t.Fatalf("flood_max_advert: expected 8, got %d", cfg.FloodMaxAdvert)
	}
	if cfg.TxDelay != 0.5 {
		t.Fatalf("txdelay: expected 0.5, got %v", cfg.TxDelay)
	}
}

func TestRepeaterValidation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		cfg      RepeaterConfig
		wantErr  bool
		expected string
	}{
		{"valid empty", RepeaterConfig{}, false, ""},
		{"valid enabled", RepeaterConfig{Enabled: true, LoopDetect: "moderate"}, false, ""},
		{"valid loop_detect off", RepeaterConfig{LoopDetect: "off"}, false, ""},
		{"valid loop_detect minimal", RepeaterConfig{LoopDetect: "minimal"}, false, ""},
		{"valid loop_detect moderate", RepeaterConfig{LoopDetect: "moderate"}, false, ""},
		{"valid loop_detect strict", RepeaterConfig{LoopDetect: "strict"}, false, ""},
		{"invalid loop_detect unknown", RepeaterConfig{LoopDetect: "unknown"}, true, "loop_detect must be off, minimal, moderate or strict"},
		{"invalid flood_max negative", RepeaterConfig{FloodMax: -1}, true, "flood_max must be between 0 and 64"},
		{"invalid flood_max over max", RepeaterConfig{FloodMax: 65}, true, "flood_max must be between 0 and 64"},
		{"invalid flood_max_advert negative", RepeaterConfig{FloodMaxAdvert: -1}, true, "flood_max_advert must be between 0 and 64"},
		{"invalid flood_max_advert over max", RepeaterConfig{FloodMaxAdvert: 65}, true, "flood_max_advert must be between 0 and 64"},
		{"invalid txdelay negative", RepeaterConfig{TxDelay: -1.0}, true, "txdelay must be between 0 and 2"},
		{"invalid txdelay over max", RepeaterConfig{TxDelay: 3.0}, true, "txdelay must be between 0 and 2"},
		{"empty loop_detect with enabled", RepeaterConfig{Enabled: true, LoopDetect: ""}, true, "loop_detect must not be empty when enabled"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.expected)
				}
				if !strings.Contains(err.Error(), tt.expected) {
					t.Errorf("error %q did not contain %q", err.Error(), tt.expected)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			}
		})
	}
}

func TestRepeaterYamlRoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		yaml        string
		wantEnabled bool
		wantDetect  string
		wantMax     int
		wantDelay   float64
	}{
		{"omit all", `enabled: true`, true, "moderate", 64, 0.5},
		{"set enabled only", `enabled: true`, true, "moderate", 64, 0.5},
		{"detect mode only", `loop_detect: off`, false, "off", 64, 0.5},
		{"all fields set", `enabled: true
loop_detect: minimal
flood_max: 32
txdelay: 1.0`, true, "minimal", 32, 1.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &RepeaterConfig{}
			if err := yaml.Unmarshal([]byte(tt.yaml), cfg); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if cfg.Enabled != tt.wantEnabled {
				t.Errorf("enabled: expected %v, got %v", tt.wantEnabled, cfg.Enabled)
			}
			if cfg.LoopDetect != tt.wantDetect {
				t.Errorf("loop_detect: expected %q, got %q", tt.wantDetect, cfg.LoopDetect)
			}
			if cfg.FloodMax != tt.wantMax {
				t.Errorf("flood_max: expected %d, got %d", tt.wantMax, cfg.FloodMax)
			}
			if cfg.TxDelay != tt.wantDelay {
				t.Errorf("txdelay: expected %v, got %v", tt.wantDelay, cfg.TxDelay)
			}

			out, err := yaml.Marshal(cfg)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var loaded RepeaterConfig
			if err := yaml.Unmarshal(out, &loaded); err != nil {
				t.Fatalf("unmarshal round-trip: %v", err)
			}
			if loaded.Enabled != cfg.Enabled || loaded.LoopDetect != cfg.LoopDetect || loaded.FloodMax != cfg.FloodMax || loaded.TxDelay != cfg.TxDelay {
				t.Errorf("round-trip failed: got %+v, want %+v", loaded, cfg)
			}
		})
	}
}

func TestRepeaterFieldInKamConfig(t *testing.T) {
	t.Parallel()
	cfg := &KamConfig{
		Version:  1,
		NodeName: "kam",
		Radio: RadioConfig{
			Port:            "/dev/ttyUSB0",
			Baud:            115200,
			FrequencyHz:     869618000,
			BandwidthHz:     62500,
			SpreadingFactor: 7,
			CodingRate:      5,
		},
		Channels: []ChannelConfig{{Name: "#public", KeyStrategy: "public", KeyHex: "8b3387e9c5cdea6ac9e5edbaa115cd72"}},
		Repeater: &RepeaterConfig{Enabled: true, LoopDetect: "off"},
	}

	if cfg.Repeater == nil {
		t.Fatal("repeater field not present")
	}
	if !cfg.Repeater.Enabled {
		t.Fatalf("expected Enabled=true, got %v", cfg.Repeater.Enabled)
	}
}
