package web

import (
	"encoding/json"
	"html/template"

	"kammon.bytecoder.nl/internal/i18n"
)

// islandJSON is the type of the layout's JSON island value: html/template's template.JS,
// declared here so the escaping guard (safety_test.go) keeps its one-file whitelist.
type islandJSON = template.JS

// island holds the strings the static scripts use, under the field names the scripts read
// from the #i18n JSON island. Every value is the resolved language's wording, English
// when untranslated (MON-L10n-4).
type island struct {
	Copied               string `json:"copied"`
	LightMode            string `json:"lightMode"`
	DarkMode             string `json:"darkMode"`
	CopyFailed           string `json:"copyFailed"`
	PressedCtrlC         string `json:"selectedPressCtrlC"`
	Resume               string `json:"resume"`
	Pause                string `json:"pause"`
	PausedTitle          string `json:"pausedTitle"`
	PauseTitle           string `json:"pauseTitle"`
	CopyFullPublicKey    string `json:"copyFullPublicKey"`
	CopyPublicKey        string `json:"copyPublicKey"`
	AdminOnThisComputer  string `json:"adminOnThisComputer"`
	CouldNotReachKAM     string `json:"couldNotReachKAM"`
	NodeWithoutPosition  string `json:"nodeWithoutPosition"`
	NodesWithoutPosition string `json:"nodesWithoutPosition"`
	DrawLineToBase       string `json:"drawLineToBase"`
	HideLineToBase       string `json:"hideLineToBase"`
}

// islandFor renders the client string set of one language into the layout's script island.
// encoding/json escapes <, > and \u0026, so the JSON stays escape-safe inside a script element.
func islandFor(lang string) template.JS {
	b, err := json.Marshal(island{
		Copied:               i18n.Lookup(lang, "Copied"),
		LightMode:            i18n.Lookup(lang, "Light mode"),
		DarkMode:             i18n.Lookup(lang, "Dark mode"),
		CopyFailed:           i18n.Lookup(lang, "Copy failed"),
		PressedCtrlC:         i18n.Lookup(lang, "Selected — press Ctrl+C"),
		Resume:               i18n.Lookup(lang, "Resume"),
		Pause:                i18n.Lookup(lang, "Pause"),
		PausedTitle:          i18n.Lookup(lang, "Live refresh is paused; click to resume"),
		PauseTitle:           i18n.Lookup(lang, "Pause live refresh"),
		CopyFullPublicKey:    i18n.Lookup(lang, "Copy full public key"),
		CopyPublicKey:        i18n.Lookup(lang, "Copy Public Key"),
		AdminOnThisComputer:  i18n.Lookup(lang, "This page is for the administrator on this computer."),
		CouldNotReachKAM:     i18n.Lookup(lang, "KAMmon could not reach KAM. Nothing was changed. Try again."),
		NodeWithoutPosition:  i18n.Lookup(lang, "node without a position"),
		NodesWithoutPosition: i18n.Lookup(lang, "nodes without a position"),
		DrawLineToBase:       i18n.Lookup(lang, "Draw Line to Base"),
		HideLineToBase:       i18n.Lookup(lang, "Hide Line to Base"),
	})
	if err != nil {
		// Marshal of this struct of plain strings cannot fail.
		panic("i18n island: " + err.Error())
	}
	return template.JS(b)
}
