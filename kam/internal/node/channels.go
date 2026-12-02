package node

import (
	"context"
	"sync"

	"kam.bytecoder.nl/internal/api"
	"kam.bytecoder.nl/internal/db"
	"kam.bytecoder.nl/internal/models"
)

// channelCatalog holds the configured channels for the API. The config watcher
// swaps the whole list on a valid reload; readers get the current slice, which
// is never modified in place.
type channelCatalog struct {
	mu       sync.RWMutex
	channels []models.ChannelConfig
}

func newChannelCatalog(channels []models.ChannelConfig) *channelCatalog {
	c := &channelCatalog{}
	c.set(channels)
	return c
}

func (c *channelCatalog) set(channels []models.ChannelConfig) {
	copied := append([]models.ChannelConfig(nil), channels...)
	c.mu.Lock()
	c.channels = copied
	c.mu.Unlock()
}

func (c *channelCatalog) list() []models.ChannelConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.channels
}

type apiChannels struct {
	persistence *db.Persistence
	catalog     *channelCatalog
}

func (r apiChannels) Channels(ctx context.Context) ([]api.Channel, error) {
	stored, err := r.persistence.ListMonitorChannels(ctx, r.catalog.list())
	if err != nil {
		return nil, err
	}
	channels := make([]api.Channel, 0, len(stored))
	for _, item := range stored {
		channels = append(channels, api.Channel{Name: item.Name, KeyStrategy: item.KeyStrategy, Enabled: item.Enabled, Viewable: item.Viewable, StoredMessages: item.StoredMessages, LastMessageAt: item.LastMessageAt})
	}
	return channels, nil
}

func (r apiChannels) Messages(ctx context.Context, name string, limit int, beforeID int64, query string) (api.ChannelPage, error) {
	stored, err := r.persistence.ListChannelMessages(ctx, name, limit, beforeID, query)
	if err != nil {
		return api.ChannelPage{}, err
	}
	page := api.ChannelPage{Messages: make([]api.ChannelMessage, 0, len(stored.Messages)), NextBeforeID: stored.NextBeforeID}
	for _, item := range stored.Messages {
		page.Messages = append(page.Messages, channelMessageToAPI(item, r.viewable(name)))
	}
	return page, nil
}

func (r apiChannels) Message(ctx context.Context, name string, id int64) (api.ChannelMessage, bool, error) {
	stored, found, err := r.persistence.GetChannelMessage(ctx, name, id)
	if err != nil || !found {
		return api.ChannelMessage{}, found, err
	}
	return channelMessageToAPI(stored, r.viewable(name)), true, nil
}

func (r apiChannels) MessageByCode(ctx context.Context, code string) (string, api.ChannelMessage, bool, error) {
	stored, found, err := r.persistence.GetChannelMessageByCode(ctx, code)
	if err != nil || !found {
		return "", api.ChannelMessage{}, found, err
	}
	return stored.ChannelName, channelMessageToAPI(stored, r.viewable(stored.ChannelName)), true, nil
}

// viewable is the configured channel's setting. A message whose channel is no
// longer configured (history kept after removal) is not viewable.
func (r apiChannels) viewable(name string) bool {
	for _, channel := range r.catalog.list() {
		if channel.Name == name {
			return channel.IsViewable()
		}
	}
	return false
}

func channelMessageToAPI(item db.MonitorChannelMessage, viewable bool) api.ChannelMessage {
	stations := item.HopStations
	if stations == nil {
		stations = []string{}
	}
	return api.ChannelMessage{
		ID: item.ID, ReceivedAt: item.ReceivedAt, Sender: item.Sender, Body: item.Body,
		HopCount: item.HopCount, HopStations: stations, ShareCode: item.ShareCode, SenderHash: item.SenderHash,
		SNRDB: item.SNRDB, RSSIDBm: item.RSSIDBm, Viewable: viewable,
	}
}
