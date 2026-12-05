package web

import (
	"encoding/base64"
	"encoding/json"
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

func TestMessageGeoJSONKeepsCoLocatedDots(t *testing.T) {
	nodes := []messageNode{
		{Name: "A", Located: true, Number: 1, lat: 52.5, lon: 6.9},
		{Name: "B", Located: true, Number: 2, lat: 52.5, lon: 6.9},
		{Name: "Relay x", Number: 3},
		{Name: "C", Located: true, Number: 4, lat: 53.0, lon: 7.0, Position: "53.00000, 7.00000"},
	}
	var collection struct {
		Features []json.RawMessage `json:"features"`
	}
	if err := json.Unmarshal([]byte(messageGeoJSON(nodes)), &collection); err != nil {
		t.Fatal(err)
	}
	// One line, one dot per located node, even when two advertise the same
	// spot, and one badge for the unlocated relay in between: the dots are
	// numbered like the nodes table, not collapsed.
	if len(collection.Features) != 5 {
		t.Fatalf("features = %d, want 5 (line + 3 dots + 1 gap)", len(collection.Features))
	}
	type dot struct {
		Geometry struct {
			Coordinates []float64 `json:"coordinates"`
		} `json:"geometry"`
		Properties struct {
			Kind   string `json:"kind"`
			Number int    `json:"number"`
		} `json:"properties"`
	}
	xs := make([]float64, 0, 3)
	for i, want := range []int{1, 2, 4} {
		var dot dot
		if err := json.Unmarshal(collection.Features[i+1], &dot); err != nil {
			t.Fatal(err)
		}
		if dot.Properties.Kind != "node" || dot.Properties.Number != want {
			t.Errorf("dot %d = kind %q number %d, want kind node number %d", i, dot.Properties.Kind, dot.Properties.Number, want)
		}
		xs = append(xs, dot.Geometry.Coordinates[0])
	}
	if xs[0] != xs[1] {
		t.Errorf("co-located dots no longer overlap: %.5f vs %.5f", xs[0], xs[1])
	}
}

// MON-MS-13: an unlocated relay between two located nodes becomes a gap badge
// halfway along the straight segment, carrying only a count.
func TestMessageGeoJSONMarksSkippedNodes(t *testing.T) {
	nodes := []messageNode{
		{Name: "A", Located: true, Number: 1, lat: 52.0, lon: 6.0},
		{Name: "Relay x", Number: 2},
		{Name: "Relay y", Number: 3},
		{Name: "B", Located: true, Number: 4, lat: 53.0, lon: 7.0},
	}
	var collection struct {
		Features []struct {
			Geometry struct {
				Coordinates json.RawMessage `json:"coordinates"`
			} `json:"geometry"`
			Properties struct {
				Kind  string `json:"kind"`
				Count int    `json:"count"`
			} `json:"properties"`
		} `json:"features"`
	}
	if err := json.Unmarshal([]byte(messageGeoJSON(nodes)), &collection); err != nil {
		t.Fatal(err)
	}
	var gaps int
	for _, feature := range collection.Features {
		if feature.Properties.Kind != "gap" {
			continue
		}
		gaps++
		if feature.Properties.Count != 2 {
			t.Errorf("gap count = %d, want 2", feature.Properties.Count)
		}
		var point []float64
		if err := json.Unmarshal(feature.Geometry.Coordinates, &point); err != nil {
			t.Fatal(err)
		}
		if point[0] != 6.5 || point[1] != 52.5 {
			t.Errorf("gap midpoint = %v, want [6.5 52.5]", point)
		}
	}
	if gaps != 1 {
		t.Fatalf("gaps = %d, want 1", gaps)
	}
}

// MON-MS-13: nothing is skipped, so no badge is drawn.
func TestMessageGeoJSONWithoutGaps(t *testing.T) {
	nodes := []messageNode{
		{Name: "A", Located: true, Number: 1, lat: 52.0, lon: 6.0},
		{Name: "B", Located: true, Number: 2, lat: 53.0, lon: 7.0},
	}
	if strings.Contains(messageGeoJSON(nodes), `"kind":"gap"`) {
		t.Fatal("a route without skipped nodes drew a gap badge")
	}
}

// MON-MS-15: the leg counts the radio hops it covers, so an unlocated relay in
// between makes it 2 rather than 1.
func TestMessageLegsCountHops(t *testing.T) {
	nodes := []messageNode{
		{Name: "A", Located: true, lat: 52.0, lon: 6.0},
		{Name: "Relay x"},
		{Name: "B", Located: true, lat: 53.0, lon: 7.0},
		{Name: "C", Located: true, lat: 53.1, lon: 7.1},
	}
	legs := messageLegs(nodes)
	if len(legs) != 2 {
		t.Fatalf("legs = %d, want 2", len(legs))
	}
	if legs[0].Hops != 2 || legs[1].Hops != 1 {
		t.Errorf("hops = %d, %d, want 2, 1", legs[0].Hops, legs[1].Hops)
	}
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
	// One message with a located sender, a located hop, an unlocated hop, and a
	// hop that resolves to the sender's own node (absorbed into the sender row).
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#emmen", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("PA3M"), Body: ptr("Signal check from the north path"),
			HopCount: 4, HopStations: []string{"aa", "bb", "ff", "ccccc"}, SenderHash: "aabbccdd",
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
		"North ridge", "Your node (KAM)",
		"No position", // the ff hop has no located match
		"km", "°",     // distance and direction are measured
		"http://127.0.0.1:8080/" + code, // the hostaddress share link
		"probable, not proven",
	} {
		if !strings.Contains(string(body), want) {
			t.Errorf("page misses %q", want)
		}
	}
	// The sender row comes first (positioned through the payload's key
	// prefix), and the first hop was absorbed into it.
	if got := `<tr><td class="mono muted">1</td><td>PA3M</td><td>52.78000, 6.90600</td></tr>`; !strings.Contains(string(body), got) {
		t.Errorf("first row is not the located sender; page: %s", body)
	}
	// The ccc hop does not match the sender's node, so it stays a relay.
	for _, absent := range []string{"Relay aa", "Relay aabbccdd"} {
		if strings.Contains(string(body), absent) {
			t.Errorf("page lists the absorbed hop %q", absent)
		}
	}
	// The map keeps its own class, so only message-map.js draws it: the route
	// line and the numbered dots travel with it.
	for _, want := range []string{`class="route-map"`, `&#34;kind&#34;:&#34;route&#34;`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("page misses %q", want)
		}
	}
	if strings.Contains(string(body), `class="advert-map"`) {
		t.Error("the message map must not advertise the class adverts-map.js scans")
	}
}

// The sender row is listed even when the key cannot place it: no position,
// first in the list, and the line simply starts at the first located node.
func TestMessageSummarySenderWithoutLocation(t *testing.T) {
	h := newHarness(t)
	h.st.SetAdverts([]kam.Advert{
		{PublicKey: "bbccddee", Nickname: ptr("North ridge"), HasLocation: true, Latitude: ptr(52.8000), Longitude: ptr(6.9500)},
	}, false, t0)
	code := testShareCode()
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#emmen", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("PA3M"), Body: ptr("where am I?"),
			HopCount: 1, HopStations: []string{"bb"}, SenderHash: "aabbccdd",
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
	senderRow := `<tr><td class="mono muted">1</td><td>PA3M</td><td><span class="muted">No position</span></td></tr>`
	hopRow := `<tr><td class="mono muted">2</td><td>North ridge</td><td>52.8`
	if !strings.Contains(string(body), senderRow) {
		t.Errorf("first row is not the unlocated sender; page: %s", body)
	}
	if !strings.Contains(string(body), hopRow) {
		t.Errorf("second row is not the located hop; page: %s", body)
	}
	// The map stays away: the sender and the hop make only one positioned node.
	if strings.Contains(string(body), `data-geojson="[{`) {
		t.Errorf("a single positioned node must not draw a map; page: %s", body)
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

// MON-MS-14: when the sender has no position, the map says so instead of
// looking like the line starts at a relay.
func TestMessageSummarySenderWithoutLocationNotesTheMap(t *testing.T) {
	h := newHarness(t)
	h.st.SetAdverts([]kam.Advert{
		{PublicKey: "bbccddee", Nickname: ptr("North ridge"), HasLocation: true, Latitude: ptr(52.8000), Longitude: ptr(6.9500)},
		{PublicKey: "ccddeeff", Nickname: ptr("South dike"), HasLocation: true, Latitude: ptr(52.7500), Longitude: ptr(6.8500)},
	}, false, t0)
	code := testShareCode()
	h.st.CompleteText(store.TextRequest{Kind: "message_code", Code: code},
		kam.ChannelMessages{Channel: "#emmen", Messages: []kam.ChannelMessage{{
			ID: 41, ShareCode: code, ReceivedAt: t0, Sender: ptr("PA3M"), Body: ptr("two located relays"),
			HopCount: 2, HopStations: []string{"bb", "cc"}, SenderHash: "aabbccdd",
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
	if !strings.Contains(string(body), "The sender has no position, so the line starts at the first located node.") {
		t.Errorf("the map does not explain the unlocated sender; page: %s", body)
	}
	// The legs count the hops that reach the base node, not the map segments.
	if !strings.Contains(string(body), `<th>Hops</th>`) {
		t.Error("the legs table has no hops column")
	}
}
