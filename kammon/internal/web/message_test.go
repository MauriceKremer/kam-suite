package web

import (
	"encoding/base64"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"

	"kammon.bytecoder.nl/internal/kam"
	"kammon.bytecoder.nl/internal/store"
)

func testShareCode() string {
	return base64.RawURLEncoding.EncodeToString([]byte("12345678"))
}

func TestIsShareCode(t *testing.T) {
	valid := testShareCode()
	if !isShareCode(valid) {
		t.Fatalf("%q should be a valid share code", valid)
	}
	for _, bad := range []string{"", "short", "not a code!", "aaaaaaaaaaa=", strings.Repeat("a", 12)} {
		if isShareCode(bad) {
			t.Errorf("%q should not be a valid share code", bad)
		}
	}
}

func TestHaversineAndBearing(t *testing.T) {
	// One degree of latitude is about 111.2 km; due east is about 111.3 km at the equator.
	if got := haversineKm(0, 0, 1, 0); math.Abs(got-111.19) > 0.5 {
		t.Fatalf("north distance = %.2f km", got)
	}
	if got := haversineKm(0, 0, 0, 1); math.Abs(got-111.32) > 0.5 {
		t.Fatalf("east distance = %.2f km", got)
	}
	if got := bearingDeg(0, 0, 1, 0); got > 0.5 && got < 359.5 {
		t.Fatalf("north bearing = %.2f", got)
	}
	if got := bearingDeg(0, 0, 0, 1); math.Abs(got-90) > 0.5 {
		t.Fatalf("east bearing = %.2f", got)
	}
	for bearing, want := range map[float64]string{0: "N", 45: "NE", 90: "E", 135: "SE", 180: "S", 225: "SW", 270: "W", 315: "NW", 350: "N"} {
		if got := compassPoint(bearing); got != want {
			t.Errorf("compassPoint(%v) = %q, want %q", bearing, got, want)
		}
	}
}

func TestMessageSummaryPage(t *testing.T) {
	h := newHarness(t)
	h.st.SetAdverts([]kam.Advert{
		{PublicKey: "aabbccdd", Nickname: ptr("Canal relay"), HasLocation: true, Latitude: ptr(52.7800), Longitude: ptr(6.9060)},
		{PublicKey: "bbccddee", Nickname: ptr("North ridge"), HasLocation: true, Latitude: ptr(52.8000), Longitude: ptr(6.9500)},
	}, false, t0)
	code := testShareCode()
	// One message with a located hop, an unlocated hop, and a located hop.
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#emmen", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("PA3M"), Body: ptr("Signal check from the north path"),
			HopCount: 3, HopStations: []string{"aa", "ff", "bb"},
		}}}, nil, t0, nil)

	client := h.login(t, "admin", "admin")
	resp, err := client.Get(h.ts.URL + "/" + code)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d: %s", resp.StatusCode, body)
	}
	for _, want := range []string{
		"PA3M", "Signal check from the north path",
		"Canal relay", "North ridge", "Your node (KAM)",
		"No position", // the ff hop has no located match
		"km", "°",     // distance and direction are measured
		"http://127.0.0.1:8080/" + code, // the hostaddress share link
		"probable, not proven",
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("page misses %q", want)
		}
	}
}

func TestMessageSummaryPageRespectsChannelVisibility(t *testing.T) {
	h := newHarness(t)
	code := testShareCode()
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#emmen", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("SecretSender"), Body: ptr("hidden text"),
		}}}, nil, t0, nil)

	viewer := h.login(t, "viewer", "viewer")
	resp, err := viewer.Get(h.ts.URL + "/" + code)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("viewer on a non-allow-listed channel: %d", resp.StatusCode)
	}
	if strings.Contains(string(body), "hidden text") {
		t.Fatal("viewer was sent message text")
	}
}

func TestChannelsPageLinksToMessageSummary(t *testing.T) {
	h := newHarness(t)
	code := testShareCode()
	h.st.CompleteText(store.TextRequest{Kind: "channel", Channel: "#emmen", Limit: 50},
		kam.ChannelMessages{Channel: "#emmen", Messages: []kam.ChannelMessage{{
			ID: 2, ShareCode: code, ReceivedAt: t0, Sender: ptr("PA3M"), Body: ptr("Signal check"),
		}}}, nil, t0, nil)

	admin := h.login(t, "admin", "admin")
	resp, err := admin.Get(h.ts.URL + "/channels?channel=%23emmen")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	// Demo sets hostaddress, so the row links to the same absolute share link.
	want := `href="http://127.0.0.1:8080/` + code + `"`
	if !strings.Contains(string(body), want) {
		t.Errorf("channels page is missing the summary link %q", want)
	}
}

func TestMessageSummaryPageRejectsBadCode(t *testing.T) {
	h := newHarness(t)
	client := h.login(t, "admin", "admin")
	resp, err := client.Get(h.ts.URL + "/not-a-real-code")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Fatalf("bad code status = %d", resp.StatusCode)
	}
}

// MON-MS-12: with guest_access on, an anonymous visitor opens the summary link
// for a message KAM marks viewable without a login, as the built-in viewer.
func TestMessageSummaryPageIsGuestReadable(t *testing.T) {
	h := newGuestHarness(t, true)
	code := testShareCode()
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#public", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("OpenSender"), Body: ptr("Public status"), Viewable: true,
		}}}, nil, t0, nil)

	status, body, _ := get(t, h.client(t), h.ts.URL+"/"+code)
	if status != http.StatusOK {
		t.Fatalf("anonymous guest on a viewable message: %d", status)
	}
	for _, want := range []string{"OpenSender", "Public status", "Guest"} {
		if !strings.Contains(body, want) {
			t.Errorf("guest page misses %q", want)
		}
	}
}

// MON-MS-12: the guest is still a viewer, so a message KAM does not mark viewable
// stays hidden even when guest access is on (API-CH-5).
func TestMessageSummaryPageGuestRespectsChannelVisibility(t *testing.T) {
	h := newGuestHarness(t, true)
	code := testShareCode()
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#emmen", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("SecretSender"), Body: ptr("hidden text"),
		}}}, nil, t0, nil)

	status, body, _ := get(t, h.client(t), h.ts.URL+"/"+code)
	if status != http.StatusNotFound {
		t.Fatalf("guest on a message that is not viewable: %d", status)
	}
	if strings.Contains(body, "hidden text") {
		t.Fatal("guest was sent hidden message text")
	}
}

// MON-MS-12: with guest_access off, the summary link needs a session like any
// viewer page, so an anonymous visitor is sent to the login page.
func TestMessageSummaryPageRequiresLoginWithoutGuestAccess(t *testing.T) {
	h := newGuestHarness(t, false)
	code := testShareCode()
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#public", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("OpenSender"), Body: ptr("Public status"),
		}}}, nil, t0, nil)

	status, _, header := get(t, h.client(t), h.ts.URL+"/"+code)
	if status != http.StatusSeeOther || header.Get("Location") != "/login" {
		t.Fatalf("guest_access off: %d %q", status, header.Get("Location"))
	}
}
