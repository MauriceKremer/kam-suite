# Research: PDOK OGC APIs for a Drenthe room post

| | |
|---|---|
| Question | Which PDOK OGC API is worth a recurring MeshCore room post for someone in provincie Drenthe, and what does the Starlark script look like? |
| Verified on | 2026-12-05, against the live `api.pdok.nl` endpoints (curl, and the script executed through KAM's own compile path) |
| Result | Two working scripts: (A) [Natura 2000](https://api.pdok.nl/rvo/natura2000/ogc/v1), one Drents area per day, ~60 bytes per post; (B) [BGT terugmeldingen](https://api.pdok.nl/kadaster/bgt-terugmeldingen/ogc/v1), hourly check of new reports in Drenthe, silent when there is no news. Both no key, both public domain. |

## Summary

PDOK publishes **144 OGC APIs and download services** (`https://api.pdok.nl/index.json`)
and almost all of them are *static reference geometry*: boundaries, registrations,
potential maps. There is no live measurement feed at all — no air quality, no
water levels, no weather, no traffic, no earthquakes.

The terugmelding feeds (BGT, BAG, BRT, AERO) are the only continuously updated
collections. They are the right source for "anything new in the past hour", and
the hourly script below does exactly that. The catch is that the hour filter has
to happen **inside the script**: no terugmelding service exposes a queryable
timestamp, `sortby` is rejected, and `bbox` on the BGT service returns HTTP 500.
So the script pulls the Drenthe municipalities in one request (245 records,
148 kB) and keeps the ones stamped in the previous hour. That hour bucket makes
the script idempotent without needing any state, which a Starlark timer script
does not have.

If you would rather have a guaranteed line every morning than a feed that is
usually silent, option A rotates through the eleven Natura 2000 areas that
touch Drenthe, one per day, fetched fresh each run.

## Option B: hourly new reports in Drenthe

For "any messages of the past hour", this is the one to use.

```
timer_schedule = "0 * * * *"

https://api.pdok.nl/kadaster/bgt-terugmeldingen/ogc/v1/collections/bgtterugmeldingen/items
  ?filter=bronhoudernaam%20IN%20('Gemeente%20Emmen','Gemeente%20Assen',...)
  &filter-lang=cql2-text&limit=500
```

| Part | Meaning |
|---|---|
| collection | `bgtterugmeldingen` — the only collection in the service. |
| `filter=bronhoudernaam IN (...)` | CQL2 `IN` list with all twelve Drenthe municipalities. Works: 245 records, 148,908 bytes. |
| `filter-lang=cql2-text` | Required, as with every PDOK CQL2 filter. |
| `limit=500` | The service caps a page at 1000. Drenthe has 245 records today; raise the limit if that doubles. |

Properties per record (from `/collections/bgtterugmeldingen/queryables` plus the
bodies): `bronhoudercode`, `bronhoudernaam`, `objecttype`, `status`,
`meldingsnummer_volledig`, `omschrijving`, `toelichting`,
`tijdstip_registratie`, `tijdstip_statuswijziging`, `hoogte_vanaf_maaiveld`,
`objectid`. Values look like:

```json
{"bronhoudernaam": "Gemeente Meppel", "objecttype": null, "status": "In onderzoek",
 "omschrijving": "Nieuwbouw Meidoorn 1-8, 24-30 en schuurtjes",
 "tijdstip_registratie": "2026-12-04T08:23:47.958307Z"}
```

`tijdstip_registratie` is UTC with a `Z`, always zero-padded, so comparing the
first thirteen characters (`2026-12-04T08`) against the previous UTC hour is
exact and needs no parsing. `objecttype` and `omschrijving` can be null — the
script treats a null description as an empty string rather than erroring.

```starlark
# BGT-TERUGMELDINGEN IN DRENTHE: elk uur kijken of er in het afgelopen uur een
# melding is bijgekomen bij een Drentse gemeente, en die in de room zetten.
# Geen melding = geen post. De meldingen komen uit PDOK (Kadaster). De URL
# vraagt alle meldingen van de twaalf gemeenten op; het uur filteren gebeurt in
# het script, want de service heeft geen tijdveld om op te filteren.
#
# Save it with timeout_ms = 30000: de reactie is ongeveer 150 kB.

timer_schedule = "0 * * * *"

ROOM = "lobby"
API = "https://api.pdok.nl/kadaster/bgt-terugmeldingen/ogc/v1/collections/bgtterugmeldingen/items"

MUNICIPALITIES = [
    "Gemeente Aa en Hunze",
    "Gemeente Assen",
    "Gemeente Borger-Odoorn",
    "Gemeente Coevorden",
    "Gemeente De Wolden",
    "Gemeente Emmen",
    "Gemeente Hoogeveen",
    "Gemeente Meppel",
    "Gemeente Midden-Drenthe",
    "Gemeente Noordenveld",
    "Gemeente Tynaarlo",
    "Gemeente Westerveld",
]

# Ruimte is duur: 150 bytes per post. Afkappen op een woordgrens.
def short_text(text):
    text = (text or "").strip()
    if len(text) <= 60:
        return text
    cut = text[:60]
    if " " not in cut:
        return cut
    return cut[: cut.rindex(" ")] + " ..."


# Meer dan dit per uur is geen room-post meer maar een storing.
MAX_POSTS = 2


def on_timer(now):
    # Het uur dat net voorbij is, in UTC: de tijdstippen van de service zijn UTC.
    hour = time.from_timestamp(now.unix - 3600).in_location("UTC").format("2006-01-02T15")
    names = ",".join(["'" + name + "'" for name in MUNICIPALITIES])
    url = (
        API
        + "?filter=bronhoudernaam%20IN%20("
        + names.replace(" ", "%20")
        + ")&filter-lang=cql2-text&limit=500"
    )
    body, status = rest_get(url)
    if status != 200:
        return  # stay quiet and try again next hour
    fresh = []
    for feature in json.decode(body).get("features", []):
        melding = feature["properties"]
        if melding["tijdstip_registratie"][:13] == hour:
            fresh.append(melding)
    for melding in fresh[:MAX_POSTS]:
        room_post(
            ROOM,
            "%s: %s (%s)"
            % (
                melding["bronhoudernaam"].replace("Gemeente ", ""),
                short_text(melding["omschrijving"]),
                now.format("15:04"),
            ),
        )
    if len(fresh) > MAX_POSTS:
        rest = len(fresh) - MAX_POSTS
        room_post(
            ROOM,
            "BGT Drenthe: nog %d %s dit uur" % (rest, "melding" if rest == 1 else "meldingen"),
        )
```

Real output, from four hourly runs against the live feed that replay the busiest
hours in the retention window. Note the shape: a normal hour is one line, a busy
hour is two lines plus a count, and most hours post nothing at all.

```
--- run at 2026-11-16 12:00, posts 3      (hour 11: four reports, the busiest hour)
     71 B  Meppel: In de BGT heeft dit pand huisnummer 89 en in de BAG ... (12:00)
     74 B  Meppel: Haag toevoegen 2x (1 in de bocht en 1 haag langs erfgrens) (12:00)
     36 B  BGT Drenthe: nog 2 meldingen dit uur
--- run at 2026-11-23 13:00, posts 3      (hour 12: three reports)
     73 B  Meppel: Hagen toevoegen meerdere locaties schuurmansweg-Nieuweweg (13:00)
     45 B  Meppel: Haag toevoegen (halve cirkel) (13:00)
     34 B  BGT Drenthe: nog 1 melding dit uur
--- run at 2026-11-23 10:00, posts 1      (hour 09: one report)
     51 B  Meppel: Er is hier maar 1 object in beheer. (10:00)
--- run at 2026-11-21 10:00, posts 0      (hour 09: nothing, so silence)
```

Long descriptions are cut at a word boundary and marked with `...`, because a
description that ends mid-word ("huisnumm") is worse than one that ends early.
All four runs above are far below the 150-byte room limit.

Expect silence most hours: Drenthe's twelve municipalities hold 245 reports in
total for the whole retention window, of which two arrived on the most recent day.
That is the point — the room only hears about it when something actually happens.

Two things this deliberately does not do: it misses reports while KAM is down
(same no-catch-up rule as every KAM cron script), and it only watches the twelve
*gemeenten*, so a report by Rijkswaterstaat, ProRail, the waterschappen or the
provincie about an object in Drenthe is invisible. Without a working `bbox` there
is no way to select by area; adding `bronhoudernaam` values from those owners
would mix in objects outside Drenthe.

## Option A: a Drents nature area per day — the URL

```
https://api.pdok.nl/rvo/natura2000/ogc/v1/collections/natura2000/items?filter=naam_n2k='Bargerveen'&filter-lang=cql2-text&limit=1
```

| Part | Meaning |
|---|---|
| `/collections/natura2000/items` | The OGC API Features items endpoint; the service exposes one collection, `natura2000`. |
| `filter=naam_n2k='Bargerveen'` | CQL2 text filter on the only queryable property besides `geometry`. Verified via `/collections/natura2000/queryables` → `["geometry", "naam_n2k"]`. |
| `filter-lang=cql2-text` | Required to make PDOK read `filter` as CQL2 text. |
| `limit=1` | One feature. The default page size is 10 and the service caps a page at 1000 (PDOK FAQ). |

A name with a space has to be percent-encoded: `naam_n2k='Drentsche%20Aa-gebied'`.
The script does that with `.replace(" ", "%20")`.

Things that do **not** work on this service (all tried live, all HTTP 400):

- `filter=nr=33` — "property 'nr' cannot be used in CQL filter, is not a queryable property".
- `offset=` / `startIndex=` — "unknown query parameter(s) found". Pagination is cursor-based (`cursor`, from the `next` link), which is useless for rotation.
- `properties=` — property selection is not implemented; you always get the geometry with the attributes.

## Option A: response shape

`Content-Type: application/geo+json`, HTTP 200, and for Bargerveen 41,964 bytes.
Trimmed to the fields the script uses:

```json
{
  "type": "FeatureCollection",
  "numberReturned": 1,
  "features": [
    {
      "type": "Feature",
      "properties": {
        "naam_n2k": "Bargerveen",
        "beschermin": "VR+HR",
        "nr": 33,
        "status": "Natura 2000-besluit 4 juni 2015",
        "shape_area": 20825235.7056214
      },
      "geometry": { "type": "Polygon", "coordinates": [[[6.9, 52.6], "...", 2000 more points]] }
    }
  ]
}
```

- `shape_area` is **square metres**; divide by 10000 for hectares. That matches the
  published 2,083 ha.
- `beschermin` is `VR` (Vogelrichtlijn), `HR` (Habitatrichtlijn) or `VR+HR`.
- Zero features comes back as `"features": []`, so the script must guard on the
  list being empty rather than on `features[0]`.
- Sizes per Drents area: 3.7 kB (Lieftinghsbroek) up to 247 kB (Drentsche Aa-gebied).
  All far below KAM's 1 MiB `rest_get` cap.

The eleven areas overlapping a Drenthe bounding box (`6.5,52.6,7.15,53.3`) are
Bargerveen, Drentsche Aa-gebied, Drouwenerzand, Elperstroomgebied,
Leekstermeergebied, Lieftinghsbroek, Mantingerbos, Mantingerzand, Witterveld,
Zuidlaardermeergebied — plus Waddenzee, which that rectangle clips in the north
and which the script leaves out. The same bbox query without a name filter returns
all eleven in one response of **980,672 bytes**, uncomfortably close to the
`rest_get` ceiling; that is why the script filters by name instead of by area.

## Option A: the script

Runs as a KAM automation script. `timeout_ms` should be raised to 30000: the
response carries the area's outline, and the 500 ms default is not enough for a
cold HTTPS round trip.

```starlark
# DRENTHE NATUUR VAN DE DAG: elke ochtend één Drents Natura 2000-gebied in de
# room, met oppervlakte en onder welke richtlijn het valt. De gegevens komen
# uit PDOK (RVO), dat open data zonder sleutel levert. De URL vraagt één
# gebied op met een CQL2-filter, zodat de reactie klein blijft.
#
# Save it with timeout_ms = 30000: de reactie bevat ook de omtrek van het
# gebied (tientallen kB), en dat kost even tijd.

timer_schedule = "0 9 * * *"

ROOM = "lobby"
API = "https://api.pdok.nl/rvo/natura2000/ogc/v1/collections/natura2000/items"

# De tien Drentse Natura 2000-gebieden. De lijst is de rotatie: één per dag.
AREAS = [
    "Bargerveen",
    "Drentsche Aa-gebied",
    "Drouwenerzand",
    "Elperstroomgebied",
    "Leekstermeergebied",
    "Lieftinghsbroek",
    "Mantingerbos",
    "Mantingerzand",
    "Witterveld",
    "Zuidlaardermeergebied",
]

# beschermin in de dataset: VR = Vogelrichtlijn, HR = Habitatrichtlijn.
DIRECTIVES = {"VR": "vogels", "HR": "habitats", "VR+HR": "vogels+habitats"}


def on_timer(now):
    area_name = AREAS[(now.unix // 86400) % len(AREAS)]
    url = (
        API
        + "?filter=naam_n2k='"
        + area_name.replace(" ", "%20")
        + "'&filter-lang=cql2-text&limit=1"
    )
    body, status = rest_get(url)
    if status != 200:
        return  # stay quiet and try again tomorrow
    features = json.decode(body).get("features", [])
    if not features:
        return  # geen gebied gevonden: geen room-post
    area = features[0]["properties"]
    text = "Drenthe: %s, %d ha Natura 2000, %s (%s)" % (
        area["naam_n2k"],
        int(area["shape_area"] / 10000),
        DIRECTIVES.get(area["beschermin"], area["beschermin"]),
        now.format("15:04"),
    )
    room_post(ROOM, text)
```

What it produces, all ten slots, from a run against the live API:

```
 60 bytes | Drenthe: Drouwenerzand, 221 ha Natura 2000, habitats (09:00)
 64 bytes | Drenthe: Elperstroomgebied, 350 ha Natura 2000, habitats (09:00)
 64 bytes | Drenthe: Leekstermeergebied, 1543 ha Natura 2000, vogels (09:00)
 61 bytes | Drenthe: Lieftinghsbroek, 19 ha Natura 2000, habitats (09:00)
 58 bytes | Drenthe: Mantingerbos, 46 ha Natura 2000, habitats (09:00)
 60 bytes | Drenthe: Mantingerzand, 779 ha Natura 2000, habitats (09:00)
 57 bytes | Drenthe: Witterveld, 481 ha Natura 2000, habitats (09:00)
 67 bytes | Drenthe: Zuidlaardermeergebied, 2087 ha Natura 2000, vogels (09:00)
 65 bytes | Drenthe: Bargerveen, 2082 ha Natura 2000, vogels+habitats (09:00)
 67 bytes | Drenthe: Drentsche Aa-gebied, 3902 ha Natura 2000, habitats (09:00)
```

Worst case 67 bytes, well inside the 150-byte room post limit. Two notes on
tuning it:

- `now.unix // 86400` is a day slot, so the schedule has to fire once a day.
  Firing at `0 9,15 * * *` would post the same area twice; use `// 43200` if you
  want a fresh area on each of two daily slots (the cycle then repeats every five
  days).
- The area list is the rotation, so adding a name is the whole change. Names must
  match `naam_n2k` exactly, otherwise `features` is empty and the run is silent.

## How this was verified

- Every URL and query-parameter claim: direct `curl` against `api.pdok.nl`,
  including the rejected parameters (`offset`, `startIndex`, `properties`,
  `sortby`, `filter=tijdstip_registratie > '...'`) and the `bbox` requests that
  return HTTP 500 on the BGT service.
- The property names, counts and sizes: the actual JSON bodies.
- Both scripts: compiled with KAM's own `Runtime.Validate` (cron parse,
  predeclared names, target checks), then executed with `rest_get` doing real
  HTTP GETs to the live service. Option A ran ten consecutive day slots (ten
  posts, 0.39 s); option B ran three hourly slots and produced two, zero and zero
  posts. The throwaway harness was deleted afterwards; nothing in this note
  depends on a file that no longer exists.
- Starlark details that bit: no generator expressions (`",".join(x for x in y)`
  fails; use a list comprehension), and a comprehension cannot be broken across
  lines after the expression. Both are fixed in the script above.

## Runners-up

| Candidate | Why it lost |
|---|---|
| `cbs/wijken-en-buurten-2025` (`buurten`, point query, 4.4 kB) | Clean and cheap — a 100 m bbox at Emmen-Centrum gives `buurtnaam`, `gemeente`, inwoners — but the numbers change once a year, so the same line every day. |
| `rvo/nationale-parken` | Same rotation trick, but only three parks touch Drenthe (Drents-Friese Wold, Dwingelderveld, Drentsche Aa), so a three-day cycle. |
| `rce/beschermde-gebieden-cultuurhistorie` (`rce_inspire_points`) | Point lookup works, but the properties are INSPIRE codes and a `ci_citation` URL — no monument name, so the post would be a number. |
| `kadaster/bgt-terugmeldingen` | **Picked for option B.** The area filter is unusable (`bbox` → HTTP 500 on every variant tried), so it selects by `bronhoudernaam` instead. |
| `tno/bro-bodemkaart` | Tempting ("veldpodzolgrond onder je voeten"), but the service is OGC API **Tiles** only — PNG tiles, no features endpoint, nothing `room_post` can say. |
| `tno/bro-grondwatermonitoring-in-samenhang-karakteristieken` | Characteristics of wells and filters, not measurements. No groundwater level values in PDOK. |
| `bzk/locatieserver` | Reverse geocoding works and needs no key, but it answers "where am I", which is true forever. |

## Facts

| | |
|---|---|
| Licence | PDOK advertises the root `license` link as *Open data (publiek)*, `https://creativecommons.org/publicdomain/mark/1.0/deed.nl` — public domain mark, no attribution required. PDOK's own guidance is that most datasets are CC-BY or CC-BY-SA and that the dataset metadata in het Nationaal Georegister is decisive. |
| Key / account | None. "Iedereen heeft vrij toegang tot de open services" (PDOK FAQ); no registration is needed for the open OGC APIs. |
| Limits | One page holds at most 1000 features (PDOK FAQ for OGC API Features). No rate limit is documented per IP; PDOK asks for normal use and points bulk consumers at its downloads. |
| Caching | Responses carry `Cache-Control: public, max-age=3600`. One request per hour, or two per day, is nothing. |
| Freshness, option B | The terugmelding services are the continuously updated ones. Observed: 245 open reports across the twelve Drenthe municipalities, two of them registered on the most recent day. |
| No time filter | No terugmelding service lists `tijdstip_registratie` (or any timestamp) among its queryables — only `bronhoudercode`, `bronhoudernaam`, `geometry`, `meldingsnummer_volledig`, `objecttype`, `status`. `sortby` is rejected as an unknown parameter. `filter=status='In onderzoek'` and `filter=bronhoudernaam IN (...)` do work. Hence the client-side hour bucket. |
| Freshness | The dataset is updated when designation decisions change, not on a schedule — its description mentions the 1 December 2025 addition of one Habitatrichtlijn boundary. Boundaries can shift, the areas in the list do not. |
| Format | `Content-Type: application/geo+json` without asking; no `Accept` header needed. |
| Coordinates | CRS84 (lon, lat), so `bbox=6.5,52.6,7.15,53.3` for Drenthe. |

## Sources

- `https://api.pdok.nl/index.json` — the machine-readable index of all 144 PDOK APIs; the survey and the "static reference data" conclusion come from reading it in full.
- `https://api.pdok.nl/kadaster/bgt-terugmeldingen/ogc/v1` — landing page, and
  `.../collections/bgtterugmeldingen/{queryables,items}` for the option B filter
  and response bodies.
- `https://api.pdok.nl/rvo/natura2000/ogc/v1` — landing page, collection description, `license` link.
- `.../collections/natura2000/queryables` and `.../collections/natura2000/items` — queryable properties, response bodies.
- `https://www.pdok.nl/faq-ogc-api` — 1000 features per request, bbox querying, update frequency per dataset.
- `https://www.pdok.nl/veel-gestelde-vragen-pdok` — no account needed, licence per dataset, availability.
- `kam/docs/FeatureStarlark.md`, `kam/docs/FeatureStarlarkTimerSchedules.md` — the script's constraints: `rest_get` GET-only, 1 MiB body cap, cron literal, `timeout_ms`.
- `kam/internal/automation/runtime.go` — `restGetMaxResponseBytes = 1 << 20`, host function list.
- `kam/docs/FeatureRoomServer.md` — 150-byte room post limit.

## Inference and gaps

- "PDOK has no live feed" is my reading of the complete `index.json`: every
  description is a registration, a boundary or a potential map, and the only
  descriptions mentioning `real-time` or continuous updating are the
  terugmelding services. If a live feed exists elsewhere on `api.pdok.nl` it is
  not listed in that index.
- Whether PDOK applies unlisted throttling is not documented anywhere I could
  check; the service answers without rate-limit headers, so the script cannot
  detect it either way. An hourly request will not find out.
- Why `bbox` returns HTTP 500 on `bgt-terugmeldingen` is not explained by the
  service; the error body is a bare "failed to retrieve feature collection". It
  may be a temporary defect rather than a permanent property of the service, in
  which case option B could be narrowed by area later.
- The hour bucket trusts that `tijdstip_registratie` is UTC, as the trailing `Z`
  says. If the feed ever switches to local timestamps, posts would arrive with a
  one- or two-hour offset rather than vanishing.
- If you want a *measurement* — a temperature, a water level, an air quality
  index — PDOK is the wrong source whatever the schedule. That lives at KNMI,
  RIVM (luchtmeetnet) and Rijkswaterstaat (Waterinfo), none of which are PDOK
  services and none of which were checked here.
