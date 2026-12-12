// Package editor holds the Automations editor's rules: the form the browser posts, the script
// that goes to KAM, and the calls that change it (D79). HTTP, page copy, the audit trail and the
// store snapshot stay in web, so a rule here is testable without a request.
//
// The client is KAM's own port, kam.Admin, which has two adapters: kam.HTTP in production and
// demo mode, kamfake behind it in the tests. Nothing here imports web, store or i18n; a refused
// action comes back as one of the errors below and web words it. Opening a script for the editor
// is one read with no rules, so web keeps that call rather than wrapping a pass-through here.
package editor

import (
	"context"
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"

	"kammon.bytecoder.nl/internal/kam"
)

// Kind is which editor action a form asks for. The route decides it, never the form.
type Kind int

const (
	Validate Kind = iota + 1 // compile the editor's text, saving nothing
	DryRun                   // run the editor's text against a made-up message
	Save                     // create a script, or update the loaded revision
	Toggle                   // enable or disable the loaded script
	Recover                  // let KAM run a frozen script again
	Delete                   // remove the loaded script
)

// DefaultTimeoutMS is the timeout a new script starts with, and the one an empty field keeps.
const DefaultTimeoutMS = 500

// Action is one editor action, read from the form by Parse.
type Action struct {
	Kind Kind
	ID   string
	Name string
	// Source is the editor's text, unsaved. Validate and DryRun run it as it stands.
	Source string
	// TimeoutMS is the script's timeout in milliseconds: the wanted one for Save and Validate,
	// the test's own for DryRun (0 lets KAM apply its default), and the new one for Recover,
	// where 0 keeps the current timeout (MON-AU-11, 13, 15).
	TimeoutMS int64
	// Enabled is the script's enabled state: the loaded one for Save, which never toggles, and
	// the wanted one for Toggle, which has its own endpoints (MON-AU-10).
	Enabled bool
	// Revision is the revision the form was loaded with. 0 means the script is not on KAM yet.
	Revision int64
	// Message is the dry run's made-up message (MON-AU-15).
	Message kam.DryRunMessage
}

// Outcome is what KAM answered.
type Outcome struct {
	// Script is the script KAM saved, for Save, Toggle and Recover. Nil when nothing was saved.
	Script *kam.Script
	// Dry is the dry run's report. Nil for every other action.
	Dry *kam.DryRunResponse
}

// The reasons an action is refused before KAM is asked. Each has its own words in web, and a
// KAM answer that is not here (a compile error, a 409) travels on as *kam.StatusError.
var (
	ErrNoName           = errors.New("editor: a script needs a name")
	ErrTimeoutFormat    = errors.New("editor: the timeout is not a whole number of milliseconds")
	ErrNewTimeoutFormat = errors.New("editor: the new timeout is not a whole number of milliseconds")
	ErrDryRunTimeout    = errors.New("editor: the test timeout is outside 1..3000 ms")
	ErrNoChannel        = errors.New("editor: the dry run needs a channel")
	ErrHopsFormat       = errors.New("editor: the hop count is not a whole number")
	ErrSNRFormat        = errors.New("editor: the SNR is not a number")
	ErrRSSIFormat       = errors.New("editor: the RSSI is not a whole number")
	ErrDriftFormat      = errors.New("editor: the clock drift is not a whole number")
	ErrNotOnKAM         = errors.New("editor: the script is not on KAM yet")
	ErrStaleRevision    = errors.New("editor: the loaded revision is unusable")
	ErrUnknownKind      = errors.New("editor: unknown action")
)

// Parse reads the form of one action and refuses what the browser could not have meant. The
// first problem is the answer: the console shows one line, as it always has.
func Parse(kind Kind, form url.Values) (Action, error) {
	a := Action{Kind: kind, ID: form.Get("id"), Source: form.Get("source")}
	switch kind {
	case Validate:
		timeout, err := timeout(form.Get("timeout"), DefaultTimeoutMS)
		if err != nil {
			return Action{}, err
		}
		a.TimeoutMS = timeout
	case Save:
		a.Name = strings.TrimSpace(form.Get("name"))
		if a.Name == "" {
			return Action{}, ErrNoName
		}
		timeout, err := timeout(form.Get("timeout"), DefaultTimeoutMS)
		if err != nil {
			return Action{}, err
		}
		a.TimeoutMS = timeout
		// A save never toggles: the enabled state rides from the loaded value (MON-AU-10).
		a.Enabled = form.Get("enabled") == "true"
		if raw := form.Get("revision"); raw != "" && raw != "0" {
			rev, err := revision(raw)
			if err != nil {
				return Action{}, err
			}
			a.Revision = rev
		}
	case DryRun:
		message, err := fixtureMessage(form)
		if err != nil {
			return Action{}, err
		}
		a.Message = message
		if raw := strings.TrimSpace(form.Get("fx_timeout")); raw != "" {
			// KAM answers 422 out of range; KAMmon refuses the obvious ones first (MON-AU-15).
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 1 || n > 3000 {
				return Action{}, ErrDryRunTimeout
			}
			a.TimeoutMS = n
		}
	case Toggle:
		rev, err := loadedRevision(form)
		if err != nil {
			return Action{}, err
		}
		a.Revision, a.Enabled = rev, form.Has("enabled-box")
	case Recover:
		rev, err := loadedRevision(form)
		if err != nil {
			return Action{}, err
		}
		a.Revision = rev
		// An empty field keeps the current timeout; the wire carries 0 for that (MON-AU-11).
		if raw := strings.TrimSpace(form.Get("recover_timeout")); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < 1 {
				return Action{}, ErrNewTimeoutFormat
			}
			a.TimeoutMS = n
		}
	case Delete:
		rev, err := loadedRevision(form)
		if err != nil {
			return Action{}, err
		}
		a.Revision = rev
	default:
		return Action{}, ErrUnknownKind
	}
	return a, nil
}

// Run performs one parsed action. The client must not be nil; web answers "not connected" before
// it gets here.
func Run(ctx context.Context, client kam.Admin, a Action) (Outcome, error) {
	switch a.Kind {
	case Validate:
		return Outcome{}, client.ValidateScript(ctx, a.ID, a.Source, a.TimeoutMS)
	case DryRun:
		dry, err := client.DryRun(ctx, kam.DryRunRequest{Source: a.Source, TimeoutMS: a.TimeoutMS, Message: a.Message})
		if err != nil {
			return Outcome{}, err
		}
		return Outcome{Dry: &dry}, nil
	case Save:
		script := a.Script()
		var saved kam.Script
		var err error
		if a.Revision == 0 {
			saved, err = client.CreateScript(ctx, script)
		} else {
			saved, err = client.UpdateScript(ctx, script, a.Revision)
		}
		if err != nil {
			return Outcome{}, err
		}
		return Outcome{Script: &saved}, nil
	case Toggle:
		var saved kam.Script
		var err error
		if a.Enabled {
			saved, err = client.EnableScript(ctx, a.ID, a.Revision)
		} else {
			saved, err = client.DisableScript(ctx, a.ID, a.Revision)
		}
		if err != nil {
			return Outcome{}, err
		}
		return Outcome{Script: &saved}, nil
	case Recover:
		saved, err := client.RecoverScript(ctx, a.ID, a.TimeoutMS, a.Revision)
		if err != nil {
			return Outcome{}, err
		}
		return Outcome{Script: &saved}, nil
	case Delete:
		return Outcome{}, client.DeleteScript(ctx, a.ID, a.Revision)
	default:
		return Outcome{}, ErrUnknownKind
	}
}

// Script is the script a Save submits: the editor's text with the loaded id and enabled state
// and the wanted name and timeout. web records it as the submitted side of an audit change.
func (a Action) Script() kam.Script {
	return kam.Script{ID: a.ID, Name: a.Name, Source: a.Source, Enabled: a.Enabled, TimeoutMS: a.TimeoutMS}
}

// loadedRevision is the revision every action on a script already on KAM needs: an empty id or a
// revision of 0 is the unsaved script (MON-AU-8), and anything that is not a whole number above
// zero is a stale page.
func loadedRevision(form url.Values) (int64, error) {
	raw := form.Get("revision")
	if form.Get("id") == "" || raw == "" || raw == "0" {
		return 0, ErrNotOnKAM
	}
	return revision(raw)
}

func revision(raw string) (int64, error) {
	rev, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || rev < 1 {
		return 0, ErrStaleRevision
	}
	return rev, nil
}

// timeout reads a milliseconds field: an empty field keeps the default, a whole number of at
// least one millisecond is right (MON-AU-13).
func timeout(raw string, def int64) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || n < 1 || strings.Contains(raw, ".") {
		return 0, ErrTimeoutFormat
	}
	return n, nil
}

// fixtureMessage reads the made-up message of a dry run (MON-AU-15, §3). An empty field means
// "not set"; KAM applies its own default. A filled signal field means the message carries
// receiving data — has_rx_meta then says so.
func fixtureMessage(form url.Values) (kam.DryRunMessage, error) {
	message := kam.DryRunMessage{Channel: strings.TrimSpace(form.Get("fx_channel"))}
	if message.Channel == "" {
		return message, ErrNoChannel
	}
	message.Sender = form.Get("fx_sender")
	message.Body = form.Get("fx_body")
	whole := func(name string, problem error) (int, error) {
		raw := strings.TrimSpace(form.Get(name))
		if raw == "" {
			return 0, nil
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			return 0, problem
		}
		return n, nil
	}
	hops, err := whole("fx_hops", ErrHopsFormat)
	if err != nil {
		return message, err
	}
	message.HopCount = hops
	var hasMeta bool
	if snr := strings.TrimSpace(form.Get("fx_snr")); snr != "" {
		f, err := strconv.ParseFloat(snr, 64)
		if err != nil {
			return message, ErrSNRFormat
		}
		// The wire carries quarter dB (Automations.md §3.1); the form speaks dB.
		message.SNRQuarterDB = ptr(int(math.Round(f * 4)))
		hasMeta = true
	}
	if raw := strings.TrimSpace(form.Get("fx_rssi")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil {
			return message, ErrRSSIFormat
		}
		message.RSSIdBm = ptr(n)
		hasMeta = true
	}
	message.HasRxMeta = hasMeta
	if strings.TrimSpace(form.Get("fx_drift")) != "" {
		drift, err := whole("fx_drift", ErrDriftFormat)
		if err != nil {
			return message, err
		}
		message.TimeDriftSeconds = ptr(drift)
	}
	return message, nil
}

// ptr is a small helper for the optional fixture fields.
func ptr[T any](v T) *T { return &v }
