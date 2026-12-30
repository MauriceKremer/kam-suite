package models

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// RepeaterConfig is the repeater block of kam.yml. When enabled, KAM forwards
// flood packets it hears, like a MeshCore repeater.
type RepeaterConfig struct {
	Enabled        bool    `yaml:"enabled"`
	LoopDetect     string  `yaml:"loop_detect,omitempty"`      // off|minimal|moderate|strict
	FloodMax       int     `yaml:"flood_max,omitempty"`        // 0-64
	FloodMaxAdvert int     `yaml:"flood_max_advert,omitempty"` // 0-64, separate advert hop limit
	TxDelay        float64 `yaml:"txdelay,omitempty"`          // 0-2
}

// DefaultRepeaterConfig returns the settings used when repeater block is omitted.
func DefaultRepeaterConfig() RepeaterConfig {
	return RepeaterConfig{Enabled: false, LoopDetect: "moderate", FloodMax: 64, FloodMaxAdvert: 8, TxDelay: 0.5}
}

// Validate checks the repeater settings.
func (r RepeaterConfig) Validate() error {
	if r.LoopDetect == "" && r.Enabled {
		return fmt.Errorf("repeater.loop_detect must not be empty when enabled")
	}
	if r.LoopDetect != "" {
		switch r.LoopDetect {
		case "off", "minimal", "moderate", "strict":
			// valid
		default:
			return fmt.Errorf("repeater.loop_detect must be off, minimal, moderate or strict, got %q", r.LoopDetect)
		}
	}
	if r.FloodMax < 0 || r.FloodMax > 64 {
		return fmt.Errorf("repeater.flood_max must be between 0 and 64, got %d", r.FloodMax)
	}
	if r.FloodMaxAdvert < 0 || r.FloodMaxAdvert > 64 {
		return fmt.Errorf("repeater.flood_max_advert must be between 0 and 64, got %d", r.FloodMaxAdvert)
	}
	if r.TxDelay < 0 || r.TxDelay > 2 {
		return fmt.Errorf("repeater.txdelay must be between 0 and 2, got %v", r.TxDelay)
	}
	return nil
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (r *RepeaterConfig) UnmarshalYAML(node *yaml.Node) error {
	type plain RepeaterConfig
	p := plain(DefaultRepeaterConfig())
	if err := node.Decode(&p); err != nil {
		return err
	}
	*r = RepeaterConfig(p)
	return nil
}
