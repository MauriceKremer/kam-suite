package editor

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"testing"

	"kammon.bytecoder.nl/internal/kam"
)

// stub is the port, with only the calls a test needs answering. The embedded interface keeps the
// twelve it does not: calling one panics, which is exactly what a test should notice.
type stub struct {
	kam.Admin
	created, updated, toggled bool
	revision                  int64
	submitted                 kam.Script
}

func (s *stub) CreateScript(_ context.Context, script kam.Script) (kam.Script, error) {
	s.created, s.submitted = true, script
	script.ID, script.Revision = "new", 1
	return script, nil
}

func (s *stub) UpdateScript(_ context.Context, script kam.Script, expected int64) (kam.Script, error) {
	s.updated, s.submitted, s.revision = true, script, expected
	script.Revision = expected + 1
	return script, nil
}

func (s *stub) EnableScript(_ context.Context, id string, expected int64) (kam.Script, error) {
	s.toggled, s.revision = true, expected
	return kam.Script{ID: id, Revision: expected + 1, Enabled: true}, nil
}

func (s *stub) DisableScript(_ context.Context, id string, expected int64) (kam.Script, error) {
	s.toggled, s.revision = true, expected
	return kam.Script{ID: id, Revision: expected + 1}, nil
}

// A save is a create while the script is not on KAM, and an update carrying the loaded revision
// once it is (MON-AU-8).
func TestSaveCreatesThenUpdates(t *testing.T) {
	client := &stub{}
	action, err := Parse(Save, url.Values{"name": {"echo.star"}, "source": {"def on_group_text(m): pass"}, "timeout": {"250"}, "enabled": {"true"}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := Run(context.Background(), client, action)
	if err != nil {
		t.Fatal(err)
	}
	if !client.created || client.updated || out.Script == nil || out.Script.ID != "new" {
		t.Fatalf("create: created=%v updated=%v out=%+v", client.created, client.updated, out)
	}
	if got := client.submitted; got.Name != "echo.star" || got.TimeoutMS != 250 || !got.Enabled {
		t.Fatalf("submitted script = %+v", got)
	}

	client = &stub{}
	action, err = Parse(Save, url.Values{"id": {"echo"}, "revision": {"4"}, "name": {"echo.star"}, "timeout": {"500"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Run(context.Background(), client, action); err != nil {
		t.Fatal(err)
	}
	if client.created || !client.updated || client.revision != 4 {
		t.Fatalf("update: created=%v updated=%v revision=%d", client.created, client.updated, client.revision)
	}
}

// A save never toggles: the enabled state rides from the loaded value, and a toggle reaches KAM's
// own endpoints (MON-AU-10).
func TestToggleCarriesTheWantedState(t *testing.T) {
	for _, c := range []struct{ box, want bool }{{false, false}, {true, true}} {
		form := url.Values{"id": {"echo"}, "revision": {"2"}}
		if c.box {
			form.Set("enabled-box", "on")
		}
		action, err := Parse(Toggle, form)
		if err != nil {
			t.Fatal(err)
		}
		client := &stub{}
		out, err := Run(context.Background(), client, action)
		if err != nil {
			t.Fatal(err)
		}
		if !client.toggled || client.revision != 2 || out.Script.Enabled != c.want {
			t.Fatalf("box %v: toggled=%v revision=%d enabled=%v", c.box, client.toggled, client.revision, out.Script.Enabled)
		}
	}
}

// Every action on a script that is not on KAM is refused before KAM hears of it; an unusable
// revision is a stale page, never a call with revision 0 (MON-AU-8, 9).
func TestLoadedActionsRefuseWhatTheFormCannotMean(t *testing.T) {
	for _, kind := range []Kind{Toggle, Recover, Delete} {
		for _, form := range []url.Values{
			{"revision": {"2"}},
			{"id": {"echo"}},
			{"id": {"echo"}, "revision": {""}},
			{"id": {"echo"}, "revision": {"0"}},
		} {
			if _, err := Parse(kind, form); !errors.Is(err, ErrNotOnKAM) {
				t.Errorf("kind %d, form %v: err = %v, want ErrNotOnKAM", kind, form, err)
			}
		}
		for _, raw := range []string{"x", "-1", "0.5"} {
			if _, err := Parse(kind, url.Values{"id": {"echo"}, "revision": {raw}}); !errors.Is(err, ErrStaleRevision) {
				t.Errorf("kind %d, revision %q: err = %v, want ErrStaleRevision", kind, raw, err)
			}
		}
	}
}

// The name and the timeout are checked with KAMmon's own words before KAM is asked (MON-AU-13).
func TestSaveFieldRules(t *testing.T) {
	if _, err := Parse(Save, url.Values{"name": {"  "}}); !errors.Is(err, ErrNoName) {
		t.Errorf("blank name: err = %v", err)
	}
	for _, raw := range []string{"0", "-5", "2.5", "abc"} {
		if _, err := Parse(Save, url.Values{"name": {"a"}, "timeout": {raw}}); !errors.Is(err, ErrTimeoutFormat) {
			t.Errorf("timeout %q: err = %v", raw, err)
		}
	}
	action, err := Parse(Save, url.Values{"name": {"a"}})
	if err != nil || action.TimeoutMS != DefaultTimeoutMS {
		t.Fatalf("empty timeout keeps the default: %+v %v", action, err)
	}
}

// A recover's timeout is optional: empty keeps KAM's current one and travels as 0 (MON-AU-11).
func TestRecoverTimeoutRules(t *testing.T) {
	base := url.Values{"id": {"echo"}, "revision": {"3"}}
	if action, err := Parse(Recover, base); err != nil || action.TimeoutMS != 0 {
		t.Fatalf("empty recover timeout: %+v %v", action, err)
	}
	if action, err := Parse(Recover, url.Values{"id": {"echo"}, "revision": {"3"}, "recover_timeout": {"900"}}); err != nil || action.TimeoutMS != 900 {
		t.Fatalf("recover timeout: %+v %v", action, err)
	}
	for _, raw := range []string{"0", "abc", "1.5"} {
		form := url.Values{"id": {"echo"}, "revision": {"3"}, "recover_timeout": {raw}}
		if _, err := Parse(Recover, form); !errors.Is(err, ErrNewTimeoutFormat) {
			t.Errorf("recover timeout %q: err = %v", raw, err)
		}
	}
}

// The fixture reads dB into quarter dB for the wire, and a filled signal field is what makes the
// message carry receiving data (Automations.md §3.1, MON-AU-15).
func TestDryRunFixture(t *testing.T) {
	form := url.Values{
		"source":     {"def on_group_text(m): pass"},
		"fx_channel": {"#emmen"}, "fx_sender": {"PA3M"}, "fx_body": {"!ping"},
		"fx_hops": {"2"}, "fx_snr": {"8.5"}, "fx_rssi": {"-97"}, "fx_drift": {"3"},
	}
	action, err := Parse(DryRun, form)
	if err != nil {
		t.Fatal(err)
	}
	message := action.Message
	if action.Source != form.Get("source") {
		t.Errorf("the unsaved source must travel: %q", action.Source)
	}
	if message.SNRQuarterDB == nil || *message.SNRQuarterDB != 34 || !message.HasRxMeta || message.HopCount != 2 ||
		message.RSSIdBm == nil || *message.RSSIdBm != -97 || message.TimeDriftSeconds == nil || *message.TimeDriftSeconds != 3 {
		t.Fatalf("fixture message = %+v", message)
	}

	// An empty field means not set: KAM applies its own defaults.
	empty, err := Parse(DryRun, url.Values{"fx_channel": {"#public"}})
	if err != nil || empty.Message.SNRQuarterDB != nil || empty.Message.HasRxMeta || empty.Message.HopCount != 0 {
		t.Fatalf("empty fixture = %+v (%v)", empty.Message, err)
	}

	for _, c := range []struct {
		form url.Values
		want error
	}{
		{url.Values{}, ErrNoChannel},
		{url.Values{"fx_channel": {"#a"}, "fx_hops": {"two"}}, ErrHopsFormat},
		{url.Values{"fx_channel": {"#a"}, "fx_snr": {"loud"}}, ErrSNRFormat},
		{url.Values{"fx_channel": {"#a"}, "fx_rssi": {"-97.5"}}, ErrRSSIFormat},
		{url.Values{"fx_channel": {"#a"}, "fx_drift": {"soon"}}, ErrDriftFormat},
		{url.Values{"fx_channel": {"#a"}, "fx_timeout": {"0"}}, ErrDryRunTimeout},
		{url.Values{"fx_channel": {"#a"}, "fx_timeout": {"3001"}}, ErrDryRunTimeout},
	} {
		if _, err := Parse(DryRun, c.form); !errors.Is(err, c.want) {
			t.Errorf("form %v: err = %v, want %v", c.form, err, c.want)
		}
	}
}

// Every kind reaches exactly one KAM call, with the arguments the form asked for. The stub
// records what crossed the port, so this is the interface's own test surface.
func TestRunReachesOneKAMCallPerKind(t *testing.T) {
	forms := map[Kind]url.Values{
		Validate: {"id": {"echo"}, "source": {"src"}, "timeout": {"250"}},
		DryRun:   {"source": {"src"}, "fx_channel": {"#emmen"}, "fx_timeout": {"900"}},
		Recover:  {"id": {"echo"}, "revision": {"3"}, "recover_timeout": {"900"}},
		Delete:   {"id": {"echo"}, "revision": {"3"}},
	}
	want := map[Kind]string{
		Validate: "validate echo src 250",
		DryRun:   "dryrun src 900 #emmen",
		Recover:  "recover echo 900 3",
		Delete:   "delete echo 3",
	}
	for kind, form := range forms {
		action, err := Parse(kind, form)
		if err != nil {
			t.Fatalf("kind %d: parse: %v", kind, err)
		}
		client := &recorder{}
		if _, err := Run(context.Background(), client, action); err != nil {
			t.Fatalf("kind %d: run: %v", kind, err)
		}
		if client.call != want[kind] {
			t.Errorf("kind %d: KAM saw %q, want %q", kind, client.call, want[kind])
		}
	}
}

// A dry run's report is what web renders, replies and all (MON-AU-17).
func TestRunReturnsTheDryRunReport(t *testing.T) {
	client := &recorder{dry: kam.DryRunResponse{OK: true, DurationMS: 7, Replies: []kam.DryRunReply{{Channel: "#emmen", Text: "pong"}}}}
	action, err := Parse(DryRun, url.Values{"source": {"src"}, "fx_channel": {"#emmen"}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := Run(context.Background(), client, action)
	if err != nil {
		t.Fatal(err)
	}
	if out.Dry == nil || !out.Dry.OK || out.Dry.DurationMS != 7 || len(out.Dry.Replies) != 1 || out.Dry.Replies[0].Text != "pong" {
		t.Fatalf("outcome = %+v", out.Dry)
	}
}

// recorder answers every call and writes down the one that arrived.
type recorder struct {
	kam.Admin
	dry  kam.DryRunResponse
	call string
}

func (r *recorder) ValidateScript(_ context.Context, id, source string, timeout int64) error {
	r.call = fmt.Sprintf("validate %s %s %d", id, source, timeout)
	return nil
}

func (r *recorder) DryRun(_ context.Context, test kam.DryRunRequest) (kam.DryRunResponse, error) {
	r.call = fmt.Sprintf("dryrun %s %d %s", test.Source, test.TimeoutMS, test.Message.Channel)
	return r.dry, nil
}

func (r *recorder) RecoverScript(_ context.Context, id string, timeout, expected int64) (kam.Script, error) {
	r.call = fmt.Sprintf("recover %s %d %d", id, timeout, expected)
	return kam.Script{ID: id, Revision: expected + 1}, nil
}

func (r *recorder) DeleteScript(_ context.Context, id string, revision int64) error {
	r.call = fmt.Sprintf("delete %s %d", id, revision)
	return nil
}

// An action KAM refuses comes back as KAM's own error, untouched: its text carries the line and
// column of a compile failure (MON-AU-7).
func TestRunPassesKAMErrorThrough(t *testing.T) {
	refused := &kam.StatusError{Status: 422, Text: "line 3: missing colon"}
	client := &stub{Admin: refuse{err: refused}}
	action, err := Parse(Validate, url.Values{"source": {"x"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = Run(context.Background(), client, action)
	var se *kam.StatusError
	if !errors.As(err, &se) || se.Text != refused.Text {
		t.Fatalf("err = %v, want KAM's status error", err)
	}
}

type refuse struct {
	kam.Admin
	err error
}

func (r refuse) ValidateScript(context.Context, string, string, int64) error { return r.err }
