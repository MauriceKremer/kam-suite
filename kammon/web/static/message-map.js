// Draws one message route on the MapLibre Positron basemap (D57): a LineString
// through the located nodes plus a dot for each. The data is server-rendered
// GeoJSON of numbers only, so no radio text reaches the map (rule 5).
(function () {
  "use strict";

  function init() {
    var el = document.getElementById("message-map");
    if (!el || el.dataset.mapInit === "1" || !window.maplibregl) {
      return;
    }
    el.dataset.mapInit = "1";

    var data;
    try {
      data = JSON.parse(el.dataset.geojson || "{}");
    } catch (e) {
      data = { type: "FeatureCollection", features: [] };
    }

    var map = new maplibregl.Map({
      container: el,
      style: "https://tiles.openfreemap.org/styles/positron",
      center: [0, 0],
      zoom: 1,
      attributionControl: false
    });

    map.on("error", function () {
      var note = document.querySelector("[data-map-offline]");
      if (note) {
        note.hidden = false;
      }
    });

    map.on("load", function () {
      map.addSource("route", { type: "geojson", data: data });
      map.addLayer({
        id: "route-line",
        type: "line",
        source: "route",
        filter: ["==", ["geometry-type"], "LineString"],
        paint: { "line-color": "#3b82f6", "line-width": 3 }
      });
      map.addLayer({
        id: "route-nodes",
        type: "circle",
        source: "route",
        filter: ["==", ["geometry-type"], "Point"],
        paint: {
          "circle-radius": 5,
          "circle-color": "#3b82f6",
          "circle-stroke-color": "#ffffff",
          "circle-stroke-width": 1.5
        }
      });

      // One badge on the straight segment that spans the relays without a position:
      // the count of skipped nodes, never their names (the map carries no radio text).
      (data.features || []).forEach(function (feature) {
        var props = feature.properties || {};
        if (props.kind !== "gap" || !feature.geometry || feature.geometry.type !== "Point") {
          return;
        }
        var say = window.i18n || function (key, english) { return english; };
        var label = props.count + (props.count === 1 ? " " + say("nodeWithoutPosition", "node without a position") : " " + say("nodesWithoutPosition", "nodes without a position"));
        var badge = document.createElement("div");
        badge.className = "route-gap-badge";
        badge.textContent = props.count;
        badge.title = label;
        badge.setAttribute("aria-label", label);
        new maplibregl.Marker({ element: badge }).setLngLat(feature.geometry.coordinates).addTo(map);
      });

      var coords = [];
      (data.features || []).forEach(function (feature) {
        var geometry = feature.geometry || {};
        if (geometry.type === "LineString") {
          geometry.coordinates.forEach(function (point) { coords.push(point); });
        } else if (geometry.type === "Point") {
          coords.push(geometry.coordinates);
        }
      });

      if (coords.length === 1) {
        map.setCenter(coords[0]);
        map.setZoom(9);
      } else if (coords.length > 1) {
        var bounds = new maplibregl.LngLatBounds();
        coords.forEach(function (point) { bounds.extend(point); });
        map.fitBounds(bounds, { padding: 40, maxZoom: 12 });
      }
    });
  }

  if (document.readyState !== "loading") {
    init();
  } else {
    document.addEventListener("DOMContentLoaded", init);
  }
  // The summary fills in by an htmx swap when the first read is still in flight.
  document.addEventListener("htmx:afterSwap", init);
})();
