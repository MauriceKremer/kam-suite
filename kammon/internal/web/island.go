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
func islandFor(words i18n.Words) template.JS {
	b, err := json.Marshal(island{
		Copied:               words.Text("Copied"),
		LightMode:            words.Text("Light mode"),
		DarkMode:             words.Text("Dark mode"),
		CopyFailed:           words.Text("Copy failed"),
		PressedCtrlC:         words.Text("Selected — press Ctrl+C"),
		Resume:               words.Text("Resume"),
		Pause:                words.Text("Pause"),
		PausedTitle:          words.Text("Live refresh is paused; click to resume"),
		PauseTitle:           words.Text("Pause live refresh"),
		CopyFullPublicKey:    words.Text("Copy full public key"),
		CopyPublicKey:        words.Text("Copy Public Key"),
		AdminOnThisComputer:  words.Text("This page is for the administrator on this computer."),
		CouldNotReachKAM:     words.Text("KAMmon could not reach KAM. Nothing was changed. Try again."),
		NodeWithoutPosition:  words.Text("node without a position"),
		NodesWithoutPosition: words.Text("nodes without a position"),
		DrawLineToBase:       words.Text("Draw Line to Base"),
		HideLineToBase:       words.Text("Hide Line to Base"),
	})
	if err != nil {
		// Marshal of this struct of plain strings cannot fail.
		panic("i18n island: " + err.Error())
	}
	return template.JS(b)
}
