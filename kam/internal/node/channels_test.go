package node

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"kam.bytecoder.nl/internal/db"
	"kam.bytecoder.nl/internal/kiss/parsers"
	"kam.bytecoder.nl/internal/models"
)

// Every message carries its channel's viewable setting; a message whose channel
// is no longer configured is not viewable.
func TestAPIChannelsCarryViewable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kam.db")
	persistence, err := db.NewPersistence(path, db.AdvertRetention{}, db.GroupTextsRetention{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_700_000_000, 0)
	for _, message := range []parsers.GroupTextMessage{
		{ChannelName: "#hashtag", Timestamp: now, Sender: "PA3M", Body: "open", ShareCode: "code-open", PublicKeyPrefix: []byte{0xaa, 0xbb, 0xcc, 0xdd}},
		{ChannelName: "#team", Timestamp: now, Sender: "PA3M", Body: "closed", ShareCode: "code-team", PublicKeyPrefix: []byte{0xaa, 0xbb, 0xcc, 0xdd}},
		{ChannelName: "#gone", Timestamp: now, Sender: "PA3M", Body: "orphan", ShareCode: "code-gone", PublicKeyPrefix: []byte{0xaa, 0xbb, 0xcc, 0xdd}},
	} {
		if !persistence.EnqueueGroupText(message) {
			t.Fatal("enqueue refused")
		}
	}
	if err := persistence.Close(); err != nil { // flushes the writer
		t.Fatal(err)
	}
	persistence, err = db.NewPersistence(path, db.AdvertRetention{}, db.GroupTextsRetention{})
	if err != nil {
		t.Fatal(err)
	}
	defer persistence.Close()

	catalog := newChannelCatalog([]models.ChannelConfig{
		{Name: "#hashtag", KeyStrategy: models.KeyStrategyDerived, Enabled: true},
		{Name: "#team", KeyStrategy: models.KeyStrategyExplicit, KeyHex: "00112233445566778899aabbccddeeff", Enabled: true},
	})
	reader := apiChannels{persistence: persistence, catalog: catalog}
	ctx := context.Background()

	channels, err := reader.Channels(ctx)
	if err != nil || len(channels) != 2 || !channels[0].Viewable || channels[1].Viewable {
		t.Fatalf("channels: %+v, %v", channels, err)
	}
	for name, want := range map[string]bool{"#hashtag": true, "#team": false} {
		page, err := reader.Messages(ctx, name, 50, 0, "")
		if err != nil || len(page.Messages) != 1 || page.Messages[0].Viewable != want || page.Messages[0].SenderHash != "aabbccdd" {
			t.Fatalf("%s page: %+v, %v", name, page, err)
		}
		one, found, err := reader.Message(ctx, name, page.Messages[0].ID)
		if err != nil || !found || one.Viewable != want || one.SenderHash != "aabbccdd" {
			t.Fatalf("%s single: %+v, %v, %v", name, one, found, err)
		}
	}
	for code, want := range map[string]bool{"code-open": true, "code-team": false, "code-gone": false} {
		_, message, found, err := reader.MessageByCode(ctx, code)
		if err != nil || !found || message.Viewable != want || message.SenderHash != "aabbccdd" {
			t.Fatalf("%s: %+v, %v, %v", code, message, found, err)
		}
	}

	// A config reload reaches the API without a restart.
	adminOnly := true
	catalog.set([]models.ChannelConfig{{Name: "#hashtag", KeyStrategy: models.KeyStrategyDerived, Enabled: true, AdminOnly: &adminOnly}})
	if _, message, _, err := reader.MessageByCode(ctx, "code-open"); err != nil || message.Viewable {
		t.Fatalf("reloaded admin_only: true not applied: %+v, %v", message, err)
	}
	if channels, err := reader.Channels(ctx); err != nil || len(channels) != 1 || channels[0].Viewable {
		t.Fatalf("reloaded channel list: %+v, %v", channels, err)
	}
}
