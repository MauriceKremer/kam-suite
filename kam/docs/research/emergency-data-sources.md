# Research: open data for an emergency communications node in Drenthe

| | |
|---|---|
| Question | Which keyless, machine-readable Dutch sources give data worth broadcasting over a volunteer emergency mesh node in Drenthe? |
| Verified on | 2026-12-05 against the live endpoints (curl) and through KAM's own compile path |
| Short answer | Weather warnings (Meteoalarm/KNMI), a rain nowcast and forecast (Open-Meteo), station observations (Buienradar), air quality (Luchtmeetnet). Everything about outages, alerts and dispatch — the data an emergency net actually wants — is closed. |

## What an emergency net can and cannot get

A KAM script can make one plain GET without a key and gets at most 1 MiB back.
Within that envelope the Dutch open-data landscape offers weather, air quality and
geodata. It does **not** offer the three things an emergency network would ask for
first:

- **Power outages.** No grid operator publishes a keyless feed. Enexis serves an
  HTML/Next.js page; the only national aggregator (energieonderbrekingen.nl) hands
  out JSON "na akkoord van de regionale netbeheerder".
- **NL-Alert.** No official public feed exists; the widely used third-party
  endpoint is undocumented and unofficial.
- **Dispatch traffic (P2000).** There is no official API. Every consumer feed is
  an unofficial aggregator, several paid or bearer-keyed, with no reuse terms.

So the honest scope is: **official warnings and weather**, which is still the
difference between a room that knows a storm or dense fog is coming and one that
does not. Below: what works, with the evidence, then two finished scripts.

## Usable from a keyless GET

| Source | Endpoint | Size measured | Format |
|---|---|---|---|
| Official warnings (KNMI via Meteoalarm) | `https://feeds.meteoalarm.org/api/v1/warnings/feeds-netherlands` | 83,035 B | CAP JSON, `nl-NL` and `en-GB` blocks |
| Rain nowcast + forecast | `https://api.open-meteo.com/v1/forecast?latitude=52.79&longitude=6.90&minutely_15=precipitation&forecast_minutely_15=8&timezone=Europe%2FAmsterdam` | 404 B | JSON |
| Station observations | `https://data.buienradar.nl/2.0/feed/json` | 35,114 B | JSON, 40 stations |
| Air quality, nearest station | `https://api.luchtmeetnet.nl/open_api/concentrations?formula=NO2&longitude=6.90&latitude=52.79` | 2,026 B | JSON, hourly values |

### Meteoalarm (the KNMI warnings)

The feed is an array of CAP alerts. Each alert carries `identifier`, `msgType`,
`sent`, `status`, and an `info` **list** — two entries, one `en-GB` and one
`nl-NL`, so filter on `language == "nl-NL"` or you post English to a Dutch room.

```json
{"identifier": "2.49.0.0.528.0.NL.20261130020733..._8", "msgType": "Update",
 "sent": "2026-11-30T02:40:54+00:00",
 "info": [{"language": "nl-NL", "event": "Matige Mist", "headline": "Plaatselijk dichte mist.",
           "onset": "2026-11-29T18:00:00+00:00", "expires": "2026-11-30T02:40:53+00:00",
           "area": [{"areaDesc": "Noord-Nederland, Oost-Nederland, Noord-Holland en Utrecht ...",
                     "polygon": ["52.07830,4.22889 52.08940,4.24480 ..."]}],
           "parameter": [{"value": "1; green; Minor", "valueName": "awareness_level"},
                         {"value": "4; Fog", "valueName": "awareness_type"}]}]}
```

Three properties decide how a script uses it:

- **`expires` is not a validity end.** In the observed alert, `expires`
  (02:40:53) was *earlier* than `sent` (02:40:54): it marks when this version
  stops being current. The feed also keeps stale alerts — it still listed a
  30 November warning on 5 December. So the script uses `sent` to decide whether
  something is news, and does not print `expires` at all.
- **Drenthe is usually not named.** KNMI scales up: "Noord-Nederland,
  Oost-Nederland, ...". A Groningen-only warning reads "Groningen en delen van:
  Waddeneilanden en Waddenzeegebied" and is correctly skipped for Drenthe.
  Coarse in both directions, and there is no province code to filter on.
- **Level lives in `parameter`.** `awareness_level` is
  `"<n>; <colour>; <severity>"`, e.g. `1; green; Minor`. Posting the colour word
  keeps it honest.

### Open-Meteo

`minutely_15.precipitation` gives 15-minute precipitation in mm, with
`timezone=Europe/Amsterdam` so slot times are local. Eight slots is two hours.
Licence: CC BY 4.0 per their licence page — attribution required.

### Buienradar (attribution, and read the terms)

Two endpoints work: `gpsgadget.buienradar.nl/data/raintext?lat=&lon=` (240 B, 24
lines of `value|HH:MM`, five-minute steps, value 0 = dry) and the station feed
(40 stations with `temperature`, `windspeedBft`, `windgusts`, `visibility`,
`rainFallLastHour`, nearest to Emmen is a handful of kilometres away). The station
feed itself carries `"(C)opyright Buienradar / RTL. Alle rechten voorbehouden"` and
a `terms` string. **All rights reserved is not open data** — fine for a private
node, worth thinking about before a public emergency service depends on it. The
raintext endpoint has no documented licence at all and no documented intensity
scale, so the scripts below use Open-Meteo instead and never claim mm/h from it.

### Luchtmeetnet

`open_api/concentrations` needs `formula` (e.g. `NO2`), `longitude` and
`latitude`; returns the nearest station's hourly values with
`timestamp_measured`. Without `formula` the service answers
`{"message": "Missing Authentication Token"}`, which looks like an auth problem
but is really a missing parameter — the plain `concentrations` path is keyed.

## Script 1: KNMI warnings for Drenthe, hourly

```starlark
timer_schedule = "0 * * * *"
FEED = "https://feeds.meteoalarm.org/api/v1/warnings/feeds-netherlands"
AREAS = ["Drenthe", "Oost-Nederland", "Noord-Nederland"]
LEVELS = {"green": "groen", "yellow": "geel", "orange": "oranje", "red": "rood"}


def drenthe_area(info):
    for area in info.get("area", []):
        text = area.get("areaDesc", "")
        for name in AREAS:
            if name in text:
                return name
    return ""


def level_colour(info):
    for parameter in info.get("parameter", []):
        if parameter.get("valueName") == "awareness_level":
            return LEVELS.get(parameter.get("value", "").split(";")[1].strip(), "?")
    return "?"


def on_timer(now):
    hour = time.from_timestamp(now.unix - 3600).in_location("UTC").format("2006-01-02T15")
    body, status = rest_get(FEED)
    if status != 200:
        return
    for warning in json.decode(body).get("warnings", []):
        alert = warning.get("alert", {})
        if alert.get("sent", "")[:13] != hour:
            continue  # niet nieuw of bijgewerkt in dit uur
        for info in alert.get("info", []):
            if info.get("language") != "nl-NL":
                continue
            area = drenthe_area(info)
            if not area:
                continue
            room_post(ROOM, "KNMI %s: %s, %s (%s)"
                      % (level_colour(info), info.get("event", ""), area, now.format("15:04")))
```

Verified: one post for the slot after the fog warning was issued, silence for a
slot with nothing new.

```
--- knmi, slot 2026-11-30 03:00 UTC (live feed): 1 post(s)
     47 B  KNMI groen: Matige Mist, Oost-Nederland (03:00)
--- knmi, slot 2026-12-05 12:00 UTC (nothing new in the feed): 0 post(s)
```

## Script 2: rain in the next two hours

```starlark
timer_schedule = "0 * * * *"
API = ("https://api.open-meteo.com/v1/forecast?latitude=52.79&longitude=6.90"
       + "&minutely_15=precipitation&forecast_minutely_15=8&timezone=Europe%2FAmsterdam")


def on_timer(now):
    body, status = rest_get(API)
    if status != 200:
        return
    amounts = json.decode(body)["minutely_15"]["precipitation"]
    if not amounts or amounts[0] > 0:
        return  # al nat: niets nieuws te melden
    for index in range(len(amounts)):
        if amounts[index] > 0:
            tenths = int(amounts[index] * 10)
            room_post(ROOM, "Regen over %d min, %d.%d mm (Emmen, %s)"
                      % (index * 15, tenths // 10, tenths % 10, now.format("15:04")))
            return
```

The `amounts[0] > 0` guard is what keeps it quiet: it fires once when rain is
still ahead, then stays silent while it rains. `index * 15` is accurate to a
quarter of an hour, because slot 0 is the quarter we are already in.

Verified with a stub (nothing was wet anywhere in the Netherlands that day) and
against the live API:

```
--- rain, stub: dry now, rain in slot 2: 1 post(s)
     40 B  Regen over 30 min, 0.4 mm (Emmen, 12:00)
--- rain, stub: dry for two hours: 0 post(s)
--- rain, live feed: 0 post(s)
```

## Rejected, with the evidence

| Claimed source | What actually happens |
|---|---|
| KNMI open-data warnings (`cdn.knmi.nl/knmi/json/waarschuwingen/...`) | 403 `AccessDenied`. The KNMI Data Platform is a keyed service; `api.dataplatform.knmi.nl/warnings/v1` → 404. |
| Rijkswaterstaat Waterinfo / DDAPI (water levels, storm surge) | `waterinfo.rws.nl/api/...` → 404 for every path tried, and the DDAPI answers 404 for guessed paths. The service is documented as keyed and POST-oriented, which is out of reach for `rest_get` anyway. |
| NDW (road closures, delays) | Only `.xml.gz` DATEX II files (`actueel_beeld.xml.gz`, `measurement_current.xml.gz`). No gzip decompression and no XML parser in a script. |
| Enexis outages | `www.enexis.nl/api/storingen` → 404, `storingen.enexis.nl` → no answer, only a 236 kB Next.js page. No feed. |
| `crisis.nl` | Also a TLS trap: the certificate is issued for `crisis.nl` only, so `https://www.crisis.nl/` fails verification (`subjectAltName does not match host name`). The bare host loads, but it is a Next.js page with no feed. |
| NL-Alert | No official public feed; the third-party endpoint in circulation is undocumented and unowned. |
| P2000 / 112 | `112radar.nl/api/incidents` → 404, `alarmeringen.nl/feeds/rss/...` → 404, `112-nederland.nl/rss` → 401, `politie.nl/rss/nieuws/drenthe` → 404. No keyless official feed. |
| RTV Drenthe | `/rss`, `/rss.xml`, `/feed` → 404 or the same single-page-app HTML. No feed. |
| Natuurbrandrisico (fire risk) | HTML map page on brandweer.nl's WordPress; no documented risk-level API. |
| KNMI earthquakes (FDSN) | The host sometimes quoted for this, `fdsn.knmi.nl`, does not resolve from here (`Could not resolve host`). Unverified, not recommended until someone confirms a working host. |
| PDOK | Static geodata only — see [pdok-ogc-apis.md](pdok-ogc-apis.md). The one continuously updated feed there is municipal map corrections, not emergencies. |

## Limits of what is here

- **No outage, alert or dispatch data.** Nothing in this note tells a room that
  the power is out or that a fire is burning. That is not a gap in the research;
  it is what the licences and APIs allow.
- **Warnings arrive in the room, not by push.** A once-an-hour script means up to
  60 minutes of delay on an orange warning. Halving it is a one-line cron change,
  at the cost of more `rest_get` calls.
- **Starlark has no try/except.** A malformed field in a feed freezes the script
  (recoverable through the scripts API, not silently). The scripts above read
  only fields the feeds always carry, but they cannot defend themselves.
- **String formatting has no `%f`** in go.starlark.net ("unknown conversion %"),
  hence the tenths arithmetic in the rain script.

## Sources

- `feeds.meteoalarm.org/api/v1/warnings/feeds-netherlands` — live response, 83,035 B, both language blocks, the `awareness_level` parameter, the stale 30 November alert.
- `open-meteo.com/en/licence` — CC BY 4.0, attribution.
- `gpsgadget.buienradar.nl` and `data.buienradar.nl/2.0/feed/json` — live bodies, copyright and terms strings, station fields.
- `api.luchtmeetnet.nl/open_api/concentrations` — live response and the missing-`formula` error.
- `www.pdok.nl/faq-ogc-api`, `api.pdok.nl/index.json` — the PDOK side, per the companion note.
- `kam/internal/automation/runtime.go` (1 MiB `rest_get` cap), `kam/docs/FeatureStarlark.md` (script limits), `kam/docs/FeatureRoomServer.md` (150-byte posts).

## Corrections to the background research pass

The delegated search agent could not call anything (its sandbox had no fetch
tool), so its claims are documentation-only. Two did not survive contact:

- It reported the Meteoalarm NL feed as "~6 MB in 2023, over KAM's cap". Measured
  today: **83,035 bytes**, comfortably inside the limit.
- It offered `fdsn.knmi.nl` as the KNMI earthquake host. That host does not
  resolve, so the earthquake row is parked as unverified rather than usable.
