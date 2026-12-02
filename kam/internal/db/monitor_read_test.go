package db

import (
	"context"
	"path/filepath"
	"testing"

	"kam.bytecoder.nl/internal/models"
)

func TestMonitorChannelCatalogAndHistory(t *testing.T) {
	p, err := NewPersistence(filepath.Join(t.TempDir(), "monitor.db"), AdvertRetention{}, GroupTextsRetention{})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx := context.Background()
	rows := []struct {
		name, sender, body string
		received           int64
		hopStations        string
		shareCode          string
		prefix             []byte
		snr                *int
		rssi               *int
	}{
		{"#emmen", "PA3M", "first trail report", 100, `["a1","b2"]`, "code-1", []byte{0xaa, 0xbb, 0xcc, 0xdd}, ptrInt(34), ptrInt(-97)},
		{"#emmen", "Scout", "second report", 200, `["cc"]`, "code-2", nil, nil, nil},
		{"#emmen", "Other", "literal %_ marker", 250, `[]`, "code-3", nil, nil, nil},
		{"#public", "PA3M", "public beacon", 300, `[]`, "code-4", []byte{0x01, 0x02}, ptrInt(9), ptrInt(-110)},
	}
	for _, row := range rows {
		_, err := p.db.Exec(`INSERT INTO group_texts(channel_name,sender,body,txt_type,attempt,message_timestamp,time_drift_seconds,received_at,hop_stations,share_code,public_key_prefix,snr_quarter_db,rssi_dbm) VALUES(?,?,?,0,0,?,?,?,?,?,?,?,?)`, row.name, row.sender, row.body, row.received, 0, row.received, row.hopStations, row.shareCode, row.prefix, row.snr, row.rssi)
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	channels, err := p.ListMonitorChannels(ctx, []models.ChannelConfig{{Name: "#emmen", KeyStrategy: "derived", Enabled: true}, {Name: "#empty", KeyStrategy: "explicit", Enabled: false}})
	if err != nil {
		t.Fatal(err)
	}
	if !channels[0].Viewable || channels[1].Viewable {
		t.Fatalf("viewable defaults: derived must be viewable, explicit not: %+v", channels)
	}
	if len(channels) != 2 || channels[0].StoredMessages != 3 || channels[0].LastMessageAt == nil || channels[1].StoredMessages != 0 || channels[1].LastMessageAt != nil {
		t.Fatalf("channels: %+v", channels)
	}
	page, err := p.ListChannelMessages(ctx, "#emmen", 1, 0, "report")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Messages) != 1 || page.Messages[0].ID != 2 || page.NextBeforeID == nil || *page.NextBeforeID != 2 {
		t.Fatalf("page: %+v", page)
	}
	if page.Messages[0].SNRDB != nil || page.Messages[0].RSSIDBm != nil {
		t.Fatalf("unknown metadata must remain null: %+v", page.Messages[0])
	}
	if len(page.Messages[0].HopStations) != 1 || page.Messages[0].HopStations[0] != "cc" {
		t.Fatalf("hop stations: %+v", page.Messages[0].HopStations)
	}
	if page.Messages[0].ShareCode != "code-2" || page.Messages[0].ChannelName != "#emmen" {
		t.Fatalf("share code/channel: %+v", page.Messages[0])
	}
	// A message without a stored prefix reads as an empty sender hash.
	if page.Messages[0].SenderHash != "" {
		t.Fatalf("sender hash: %+v", page.Messages[0])
	}
	older, err := p.ListChannelMessages(ctx, "#emmen", 50, *page.NextBeforeID, "")
	if err != nil || len(older.Messages) != 1 || older.Messages[0].ID != 1 || older.Messages[0].SNRDB == nil || *older.Messages[0].SNRDB != 8.5 || older.Messages[0].RSSIDBm == nil || *older.Messages[0].RSSIDBm != -97 {
		t.Fatalf("older: %+v, %v", older, err)
	}
	wildcards, err := p.ListChannelMessages(ctx, "#emmen", 50, 0, "%_")
	if err != nil || len(wildcards.Messages) != 1 || wildcards.Messages[0].ID != 3 {
		t.Fatalf("wildcard characters were not treated literally: %+v, %v", wildcards, err)
	}

	one, found, err := p.GetChannelMessage(ctx, "#emmen", 1)
	if err != nil || !found {
		t.Fatalf("get message: %+v, found=%v, err=%v", one, found, err)
	}
	if len(one.HopStations) != 2 || one.HopStations[0] != "a1" || one.HopStations[1] != "b2" {
		t.Fatalf("one message hop stations: %+v", one.HopStations)
	}
	// The stored 4-byte pubkey prefix reads back as lowercase hex.
	if one.SenderHash != "aabbccdd" {
		t.Fatalf("sender hash: %q", one.SenderHash)
	}
	if _, found, err := p.GetChannelMessage(ctx, "#emmen", 999); err != nil || found {
		t.Fatalf("missing message: found=%v, err=%v", found, err)
	}
	if _, found, err := p.GetChannelMessage(ctx, "#public", 1); err != nil || found {
		t.Fatalf("message from another channel: found=%v, err=%v", found, err)
	}
	byCode, found, err := p.GetChannelMessageByCode(ctx, "code-1")
	if err != nil || !found || byCode.ID != 1 || byCode.ChannelName != "#emmen" || len(byCode.HopStations) != 2 {
		t.Fatalf("by code: %+v, found=%v, err=%v", byCode, found, err)
	}
	if _, found, err := p.GetChannelMessageByCode(ctx, "no-such-code"); err != nil || found {
		t.Fatalf("unknown code: found=%v, err=%v", found, err)
	}
}

func ptrInt(v int) *int { return &v }
