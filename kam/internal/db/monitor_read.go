package db

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"kam.bytecoder.nl/internal/models"
)

type MonitorChannel struct {
	Name           string
	KeyStrategy    string
	Enabled        bool
	Viewable       bool
	StoredMessages int64
	LastMessageAt  *time.Time
}

type MonitorChannelMessage struct {
	ChannelName string
	ID          int64
	ReceivedAt  time.Time
	Sender      *string
	Body        *string
	HopCount    int
	// HopStations is the packet's per-hop path hashes in path order, hex
	// encoded, as the group-text writer stored them. Empty when none.
	HopStations []string
	// ShareCode is the short content-derived token, empty on legacy rows.
	// SenderHash is the hex pubkey prefix the message payload declared for its
	// sender (empty for messages that carry none, and on legacy rows).
	ShareCode  string
	SenderHash string
	SNRDB      *float64
	RSSIDBm    *int
}

type MonitorChannelPage struct {
	Messages     []MonitorChannelMessage
	NextBeforeID *int64
}

// MonitorAdvert is one stored advert: the latest one heard per public key,
// because the adverts table replaces a reheard node's row instead of appending.
// Times use the reception clock, never the node's advertised clock.
type MonitorAdvert struct {
	PublicKey        []byte
	NodeHash         byte
	Nickname         *string
	IsChatNode       bool
	IsRepeater       bool
	IsRoomServer     bool
	IsSensor         bool
	HasLocation      bool
	Latitude         *float64
	Longitude        *float64
	SignatureValid   bool
	HopCount         int
	HopStations      []string
	TimeDriftSeconds int64
	AdvertTimestamp  time.Time
	FirstReceivedAt  *time.Time
	LastReceivedAt   time.Time
}

type MonitorAdvertPage struct {
	Adverts   []MonitorAdvert
	Truncated bool
}

// ListMonitorChannels combines public channel configuration with retained message counts.
// It intentionally never reads or returns channel key material.
func (p *Persistence) ListMonitorChannels(ctx context.Context, configured []models.ChannelConfig) ([]MonitorChannel, error) {
	channels := make([]MonitorChannel, 0, len(configured))
	for _, channel := range configured {
		var count int64
		var last sql.NullInt64
		err := p.db.QueryRowContext(ctx, `SELECT COUNT(*), MAX(received_at) FROM group_texts WHERE channel_name = ?`, channel.Name).Scan(&count, &last)
		if err != nil {
			return nil, fmt.Errorf("count channel messages: %w", err)
		}
		item := MonitorChannel{Name: channel.Name, KeyStrategy: channel.KeyStrategy, Enabled: channel.Enabled, Viewable: channel.IsViewable(), StoredMessages: count}
		if last.Valid {
			stamp := time.Unix(last.Int64, 0).UTC()
			item.LastMessageAt = &stamp
		}
		channels = append(channels, item)
	}
	return channels, nil
}

// ListMonitorAdverts returns stored adverts, most recently heard first. A reheard
// node appears once, with its newest advert, so this is a node inventory, not a
// reception log. limit is capped by the caller; one extra row is read to report
// truncation.
func (p *Persistence) ListMonitorAdverts(ctx context.Context, limit int) (MonitorAdvertPage, error) {
	page := MonitorAdvertPage{Adverts: []MonitorAdvert{}}
	if limit < 1 || limit > 10000 {
		return page, fmt.Errorf("limit must be between 1 and 10000")
	}
	rows, err := p.db.QueryContext(ctx, `SELECT public_key, node_hash, nickname,
  is_chat_node, is_repeater, is_room_server, is_sensor,
  has_location, latitude, longitude, signature_valid, hop_count, hop_stations,
  time_drift_seconds, advert_timestamp, first_received_at, received_at
FROM adverts ORDER BY received_at DESC, id DESC LIMIT ?`, limit+1)
	if err != nil {
		return page, fmt.Errorf("read adverts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item MonitorAdvert
		var nodeHash, hasLocation int
		var nickname sql.NullString
		var latitude, longitude sql.NullFloat64
		var firstReceived sql.NullInt64
		var advertTimestamp, received int64
		var hopStations string
		if err := rows.Scan(&item.PublicKey, &nodeHash, &nickname,
			&item.IsChatNode, &item.IsRepeater, &item.IsRoomServer, &item.IsSensor,
			&hasLocation, &latitude, &longitude, &item.SignatureValid, &item.HopCount, &hopStations,
			&item.TimeDriftSeconds, &advertTimestamp, &firstReceived, &received); err != nil {
			return page, fmt.Errorf("scan advert: %w", err)
		}
		item.NodeHash = byte(nodeHash)
		if nickname.Valid && nickname.String != "" {
			value := nickname.String
			item.Nickname = &value
		}
		item.HasLocation = hasLocation != 0
		if item.HasLocation && latitude.Valid && longitude.Valid {
			lat, lon := latitude.Float64, longitude.Float64
			item.Latitude, item.Longitude = &lat, &lon
		}
		item.HopStations = []string{}
		if hopStations != "" {
			if err := json.Unmarshal([]byte(hopStations), &item.HopStations); err != nil {
				return page, fmt.Errorf("decode hop stations for %x: %w", item.PublicKey, err)
			}
		}
		item.AdvertTimestamp = time.Unix(advertTimestamp, 0).UTC()
		if firstReceived.Valid {
			stamp := time.Unix(firstReceived.Int64, 0).UTC()
			item.FirstReceivedAt = &stamp
		}
		item.LastReceivedAt = time.Unix(received, 0).UTC()
		page.Adverts = append(page.Adverts, item)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(page.Adverts) > limit {
		page.Adverts = page.Adverts[:limit]
		page.Truncated = true
	}
	return page, nil
}

// scanChannelMessage reads one group-text row in the column order shared by
// ListChannelMessages and GetChannelMessage.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanChannelMessage(row rowScanner) (MonitorChannelMessage, error) {
	var item MonitorChannelMessage
	var sender, body sql.NullString
	var received int64
	var hopStations string
	var snr sql.NullInt64
	var rssi sql.NullInt64
	// A NULL prefix scans into a nil slice, which hex-encodes as "".
	var senderHash []byte
	if err := row.Scan(&item.ChannelName, &item.ID, &received, &sender, &body, &item.HopCount, &hopStations, &item.ShareCode, &senderHash, &snr, &rssi); err != nil {
		return item, fmt.Errorf("scan channel message: %w", err)
	}
	item.ReceivedAt = time.Unix(received, 0).UTC()
	if sender.Valid {
		value := sender.String
		item.Sender = &value
	}
	if body.Valid {
		value := body.String
		item.Body = &value
	}
	item.SenderHash = hex.EncodeToString(senderHash)
	stations, err := decodeHopStations(hopStations)
	if err != nil {
		return item, err
	}
	item.HopStations = stations
	if snr.Valid {
		value := float64(snr.Int64) / 4
		item.SNRDB = &value
	}
	if rssi.Valid {
		value := int(rssi.Int64)
		item.RSSIDBm = &value
	}
	return item, nil
}

// decodeHopStations decodes the stored JSON array of hex path hashes into a
// non-nil slice, so the API always serves [] rather than null.
func decodeHopStations(raw string) ([]string, error) {
	stations := []string{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &stations); err != nil {
			return nil, fmt.Errorf("decode hop stations: %w", err)
		}
	}
	return stations, nil
}

// GetChannelMessage returns one stored group text by channel and id. The
// boolean reports whether the row exists.
func (p *Persistence) GetChannelMessage(ctx context.Context, channel string, id int64) (MonitorChannelMessage, bool, error) {
	if strings.TrimSpace(channel) == "" {
		return MonitorChannelMessage{}, false, fmt.Errorf("channel name is required")
	}
	if id <= 0 {
		return MonitorChannelMessage{}, false, fmt.Errorf("message id must be positive")
	}
	row := p.db.QueryRowContext(ctx, `SELECT channel_name, id, received_at, sender, body, hop_count, hop_stations, share_code, public_key_prefix, snr_quarter_db, rssi_dbm
FROM group_texts WHERE channel_name=? AND id=?`, channel, id)
	item, err := scanChannelMessage(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return MonitorChannelMessage{}, false, nil
		}
		return MonitorChannelMessage{}, false, err
	}
	return item, true, nil
}

// GetChannelMessageByCode returns the newest stored group text with the given
// share code. The channel name rides on the row because the caller only has the
// code. Legacy rows (empty code) are never matched.
func (p *Persistence) GetChannelMessageByCode(ctx context.Context, code string) (MonitorChannelMessage, bool, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return MonitorChannelMessage{}, false, fmt.Errorf("share code is required")
	}
	row := p.db.QueryRowContext(ctx, `SELECT channel_name, id, received_at, sender, body, hop_count, hop_stations, share_code, public_key_prefix, snr_quarter_db, rssi_dbm
FROM group_texts WHERE share_code=? AND share_code<>'' ORDER BY id DESC LIMIT 1`, code)
	item, err := scanChannelMessage(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return MonitorChannelMessage{}, false, nil
		}
		return MonitorChannelMessage{}, false, err
	}
	return item, true, nil
}

// ListChannelMessages returns the newest matching page. beforeID is exclusive; q is a
// case-insensitive plain substring, never a LIKE pattern.
func (p *Persistence) ListChannelMessages(ctx context.Context, channel string, limit int, beforeID int64, q string) (MonitorChannelPage, error) {
	page := MonitorChannelPage{Messages: []MonitorChannelMessage{}}
	if limit < 1 || limit > 200 {
		return page, fmt.Errorf("limit must be between 1 and 200")
	}
	if len(q) > 200 {
		return page, fmt.Errorf("q must be at most 200 UTF-8 bytes")
	}
	if strings.TrimSpace(channel) == "" {
		return page, fmt.Errorf("channel name is required")
	}
	rows, err := p.db.QueryContext(ctx, `SELECT channel_name, id, received_at, sender, body, hop_count, hop_stations, share_code, public_key_prefix, snr_quarter_db, rssi_dbm
FROM group_texts
WHERE channel_name=? AND (?=0 OR id<?)
AND (?='' OR instr(lower(coalesce(sender,'') || ' ' || coalesce(body,'')),lower(?))>0)
ORDER BY id DESC LIMIT ?`, channel, beforeID, beforeID, q, q, limit+1)
	if err != nil {
		return page, fmt.Errorf("read channel messages: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanChannelMessage(rows)
		if err != nil {
			return page, err
		}
		page.Messages = append(page.Messages, item)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(page.Messages) > limit {
		page.Messages = page.Messages[:limit]
		id := page.Messages[len(page.Messages)-1].ID
		page.NextBeforeID = &id
	}
	return page, nil
}
