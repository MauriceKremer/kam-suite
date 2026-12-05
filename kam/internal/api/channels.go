package api

import (
	"context"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"
)

type Channel struct {
	Name           string     `json:"name"`
	KeyStrategy    string     `json:"key_strategy"`
	Enabled        bool       `json:"enabled"`
	Viewable       bool       `json:"viewable"`
	StoredMessages int64      `json:"stored_messages"`
	LastMessageAt  *time.Time `json:"last_message_at"`
}

type ChannelMessage struct {
	ID          int64     `json:"id"`
	ReceivedAt  time.Time `json:"received_at"`
	Sender      *string   `json:"sender"`
	Body        *string   `json:"body"`
	HopCount    int       `json:"hop_count"`
	HopStations []string  `json:"hop_stations"`
	ShareCode   string    `json:"share_code"`
	// SenderHash is the hex pubkey prefix the message payload declared for its
	// sender; "" when the message carried none. Like hop_stations it is a
	// probable identity, not a proven one.
	SenderHash string   `json:"sender_hash"`
	SNRDB      *float64 `json:"snr_db"`
	RSSIDBm    *int     `json:"rssi_dbm"`
	// Viewable is the message's channel setting: whether its text may be shown
	// publicly. KAM still returns the full text either way.
	Viewable bool `json:"viewable"`
}

type ChannelPage struct {
	Messages     []ChannelMessage `json:"messages"`
	NextBeforeID *int64           `json:"next_before_id"`
}

type ChannelReader interface {
	Channels(context.Context) ([]Channel, error)
	Messages(context.Context, string, int, int64, string) (ChannelPage, error)
	Message(context.Context, string, int64) (ChannelMessage, bool, error)
	MessageByCode(context.Context, string) (string, ChannelMessage, bool, error)
}

// registerChannelRoutes adds the channel routes only when a reader was handed
// in; without one they answer 404.
func registerChannelRoutes(mux *http.ServeMux, channels ChannelReader) {
	if channels == nil {
		return
	}
	mux.HandleFunc("GET /v1/channels", func(w http.ResponseWriter, request *http.Request) {
		items, err := channels.Channels(request.Context())
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "could not read channels"})
			return
		}
		if items == nil {
			items = []Channel{}
		}
		writeJSON(w, 200, map[string]any{"channels": items})
	})
	mux.HandleFunc("GET /v1/channels/{name}/messages", func(w http.ResponseWriter, request *http.Request) {
		name := request.PathValue("name")
		items, err := channels.Channels(request.Context())
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "could not read channels"})
			return
		}
		known := false
		for _, item := range items {
			if item.Name == name {
				known = true
				break
			}
		}
		if !known {
			writeJSON(w, 404, map[string]string{"error": "channel not found"})
			return
		}
		query := request.URL.Query()
		limit := 50
		if query.Has("limit") {
			limit, err = strconv.Atoi(query.Get("limit"))
		}
		if err != nil || limit < 1 || limit > 200 {
			writeJSON(w, 400, map[string]string{"error": "limit must be between 1 and 200"})
			return
		}
		var beforeID int64
		if query.Has("before_id") {
			beforeID, err = strconv.ParseInt(query.Get("before_id"), 10, 64)
		}
		if err != nil || beforeID < 0 || (query.Has("before_id") && beforeID == 0) {
			writeJSON(w, 400, map[string]string{"error": "before_id must be a positive integer"})
			return
		}
		search := query.Get("q")
		if !utf8.ValidString(search) || len(search) > 200 {
			writeJSON(w, 400, map[string]string{"error": "q must be at most 200 UTF-8 bytes"})
			return
		}
		page, err := channels.Messages(request.Context(), name, limit, beforeID, search)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "could not read channel messages"})
			return
		}
		if page.Messages == nil {
			page.Messages = []ChannelMessage{}
		}
		writeJSON(w, 200, map[string]any{"channel": name, "messages": page.Messages, "next_before_id": page.NextBeforeID})
	})
	mux.HandleFunc("GET /v1/channels/{name}/messages/{id}", func(w http.ResponseWriter, request *http.Request) {
		name := request.PathValue("name")
		items, err := channels.Channels(request.Context())
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "could not read channels"})
			return
		}
		known := false
		for _, item := range items {
			if item.Name == name {
				known = true
				break
			}
		}
		if !known {
			writeJSON(w, 404, map[string]string{"error": "channel not found"})
			return
		}
		id, err := strconv.ParseInt(request.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			writeJSON(w, 400, map[string]string{"error": "message id must be a positive integer"})
			return
		}
		message, found, err := channels.Message(request.Context(), name, id)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "could not read channel message"})
			return
		}
		if !found {
			writeJSON(w, 404, map[string]string{"error": "message not found"})
			return
		}
		if message.HopStations == nil {
			message.HopStations = []string{}
		}
		writeJSON(w, 200, map[string]any{"channel": name, "message": message})
	})
	mux.HandleFunc("GET /v1/messages/{code}", func(w http.ResponseWriter, request *http.Request) {
		code := request.PathValue("code")
		if code == "" || len(code) > 64 {
			writeJSON(w, 400, map[string]string{"error": "invalid share code"})
			return
		}
		channel, message, found, err := channels.MessageByCode(request.Context(), code)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "could not read message"})
			return
		}
		if !found {
			writeJSON(w, 404, map[string]string{"error": "message not found"})
			return
		}
		if message.HopStations == nil {
			message.HopStations = []string{}
		}
		writeJSON(w, 200, map[string]any{"channel": channel, "message": message})
	})
}
