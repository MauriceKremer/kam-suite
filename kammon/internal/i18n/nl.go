package i18n

// nlCatalog is the Dutch catalog (MON-L10n-1). Slice 1 proves the mechanism
// with one placeholder entry; the Dutch slice fills the rest.
var nlCatalog = map[string]string{
	"Overview":       "Overzicht",
	"%d minutes ago": "%d minuten geleden", // placeholder spot-check keys for the format/view tests
	"Stale Node":     "Verouderd knooppunt",
}
