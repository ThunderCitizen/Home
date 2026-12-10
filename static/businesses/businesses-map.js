/* global L, ThunderMapTiles */
(function () {
  "use strict";

  function init() {
  var root = document.getElementById("biz-directory");
  var mapEl = document.getElementById("biz-map");
  if (!root || !mapEl || typeof L === "undefined") return;

  var DATA_URL = root.getAttribute("data-json-url") || "/static/businesses/businesses.json";
  var WARDS_URL = root.getAttribute("data-wards-url") || "/static/councillors/thunder-bay-wards.geojson";

  var SOURCE_LABELS = {
    overture: "Overture",
    osm: "OSM",
    visitthunderbay: "Visit TBay",
    cedc_mining: "CEDC Mining",
    bbb: "BBB",
    agco_cannabis: "AGCO Cannabis",
    ontario_alcohol: "ON Alcohol",
    ontario_health: "ON Health",
    ontario_childcare: "ON Childcare",
    justthemenu: "Just the Menu",
    fwbia: "FWBIA",
    tbchamber: "Chamber",
    rcip: "RCIP",
    lmia: "LMIA",
    thunderbaylocal: "TBay Local",
    waterfront_bia: "Waterfront BIA",
    westfort_bia: "Westfort",
    bayalgoma_bia: "Bay & Algoma"
  };

  var PAGE_SIZE = 80;
  var allData = [];
  var filtered = [];
  var renderedCount = 0;
  var markerMap = new Map();
  var selectedId = null;

  var state = {
    cat: "",
    ward: "",
    src: "",
    rcip: false,
    lmia: false,
    bounds: false,
    grid: true
  };

  var map = L.map(mapEl, { preferCanvas: true, maxZoom: 19 }).setView([48.406, -89.26], 12);
  mapEl._leafletMap = map;

  var tiles = window.ThunderMapTiles ? window.ThunderMapTiles().addTo(map) : null;
  var markerLayer = L.layerGroup().addTo(map);
  var wardsLayer = null;
  var GRID_MAX_ZOOM = 14; // zoom <= 14 shows density grid; zoom >= 15 shows individual pins
  var GRID_MIN_COUNT = 60; // sparse filters (e.g. small categories) show pins directly

  function cssVar(name, fallback) {
    var v = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
    return v || fallback;
  }

  function pinColors() {
    return {
      base: cssVar("--accent", "#4ade80"),
      stroke: cssVar("--term-bg-deep", "#0d1a0d"),
      rcip: "#2dd4bf",
      lmia: "#a5b4fc"
    };
  }

  function esc(s) {
    return String(s || "").replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }

  var BIA_SOURCES = { waterfront_bia: 1, fwbia: 1, westfort_bia: 1, bayalgoma_bia: 1 };
  var ONTARIO_SOURCES = { ontario_health: 1, ontario_childcare: 1, ontario_alcohol: 1, agco_cannabis: 1 };
  var SMALL_SOURCES = {
    waterfront_bia: 1, fwbia: 1, westfort_bia: 1, bayalgoma_bia: 1,
    ontario_health: 1, ontario_childcare: 1, ontario_alcohol: 1, agco_cannabis: 1,
    rcip: 1, lmia: 1
  };

  function visibleSources(b) {
    var srcs = (b.sources || []).filter(function (s) {
      if (s === "rcip" && b.rcip_status) return false;
      if (s === "lmia" && b.lmia) return false;
      return true;
    });
    if (srcs.length <= 1) return srcs;
    var major = srcs.filter(function (s) { return !SMALL_SOURCES[s]; });
    return major.length ? major : srcs;
  }

  function rcipBadge(b, stopProp) {
    if (!b.rcip_status) return "";
    var url = (b.source_urls && b.source_urls.rcip) || "";
    var labels = {
      hiring: { text: "RCIP · Hiring", tip: "Designated RCIP employer in a 2026 Thunder Bay priority sector" },
      not_hiring: { text: "RCIP · Not Hiring", tip: "Designated RCIP employer currently marked not hiring by CEDC" },
      excluded_2026: { text: "RCIP · Sector Excluded", tip: "Designated RCIP employer whose sector is excluded from 2026 priority sectors" }
    };
    var info = labels[b.rcip_status] || { text: "RCIP · " + b.rcip_status, tip: "Thunder Bay RCIP designated employer" };
    if (url) {
      var attr = stopProp ? ' data-stop-card="1"' : "";
      return '<a class="biz-pill biz-badge-rcip" href="' + esc(url) + '" target="_blank" rel="noopener" title="' + esc(info.tip) + '"' + attr + ">" + esc(info.text) + "</a>";
    }
    return '<span class="biz-pill biz-badge-rcip" title="' + esc(info.tip) + '">' + esc(info.text) + "</span>";
  }

  function lmiaBadge(b, stopProp) {
    if (!b.lmia) return "";
    var url = (b.source_urls && b.source_urls.lmia) || "";
    var label = "LMIA: " + b.lmia.approved_positions + " pos";
    if (url) {
      var attr = stopProp ? ' data-stop-card="1"' : "";
      return '<a class="biz-pill biz-badge-lmia" href="' + esc(url) + '" target="_blank" rel="noopener"' + attr + ">" + esc(label) + "</a>";
    }
    return '<span class="biz-pill biz-badge-lmia">' + esc(label) + "</span>";
  }

  function sourceBadge(b, s, stopProp) {
    var label = SOURCE_LABELS[s] || s;
    var url = (b.source_urls && b.source_urls[s]) || "";
    if (url) {
      var attr = stopProp ? ' data-stop-card="1"' : "";
      return '<a class="biz-pill biz-badge-source" href="' + esc(url) + '" target="_blank" rel="noopener"' + attr + ">" + esc(label) + "</a>";
    }
    return '<span class="biz-pill biz-badge-source">' + esc(label) + "</span>";
  }

  function popupHTML(b) {
    var links = [];
    if (b.website) {
      links.push('<a href="' + esc(b.website) + '" target="_blank" rel="noopener">Website</a>');
    }
    if (b.lat != null) {
      links.push('<a href="https://www.google.com/maps/search/?api=1&query=' + encodeURIComponent(b.name + " Thunder Bay") + '" target="_blank" rel="noopener">Google Maps</a>');
    }
    var html = '<div class="biz-popup">' +
      '<div class="biz-popup-title">' + esc(b.name) + "</div>" +
      '<div class="biz-popup-cat">' + esc(b.category) + (b.subcategory ? " · " + esc(b.subcategory) : "") + "</div>";
    if (b.address) {
      html += '<div class="biz-popup-row">' + esc(b.address) + (b.postcode ? ", " + esc(b.postcode) : "") + "</div>";
    }
    if (b.phone) {
      html += '<div class="biz-popup-row">' + esc(b.phone) + "</div>";
    }
    if (b.hours) {
      html += '<div class="biz-popup-hours">' + esc(b.hours) + "</div>";
    }
    if (b.ward || b.neighbourhood) {
      var loc = b.ward || "";
      if (b.neighbourhood) loc = loc ? loc + " (" + b.neighbourhood + ")" : b.neighbourhood;
      html += '<div class="biz-popup-row">' + esc(loc) + "</div>";
    }
    if (b.rcip_status) {
      html += '<div class="biz-popup-flag">RCIP Designated: ' + esc(b.rcip_status) + "</div>";
    }
    if (b.lmia) {
      html += '<div class="biz-popup-flag">Positive LMIA: ' + b.lmia.approved_positions + " pos (" + b.lmia.approved_lmias + " LMIAs · " + b.lmia.quarters.map(esc).join(", ") + ")</div>";
    }
    html += '<div class="biz-popup-badges">' +
      rcipBadge(b, false) +
      lmiaBadge(b, false) +
      visibleSources(b).map(function (s) { return sourceBadge(b, s, false); }).join("") +
      "</div>";
    if (links.length) {
      html += '<div class="biz-popup-links">' + links.join("") + "</div>";
    }
    html += "</div>";
    return html;
  }

  function cardHTML(b) {
    var cls = "biz-card" + (selectedId === b.id ? " is-selected" : "");
    return '<div class="' + cls + '" role="listitem" tabindex="0" data-id="' + esc(b.id) + '">' +
      '<div class="biz-card-head">' +
        '<div class="biz-card-name">' + esc(b.name) + "</div>" +
        '<div class="biz-card-cat">' + esc(b.category) + "</div>" +
      "</div>" +
      '<div class="biz-card-meta">' +
        (b.address ? esc(b.address) : "<span>No street address</span>") +
        (b.phone ? " · " + esc(b.phone) : "") +
      "</div>" +
      '<div class="biz-card-badges">' +
        (b.ward ? '<span class="biz-pill biz-badge-ward">' + esc(b.ward) + "</span>" : "") +
        (b.neighbourhood ? '<span class="biz-pill biz-badge-nbhd">' + esc(b.neighbourhood) + "</span>" : "") +
        rcipBadge(b, true) +
        lmiaBadge(b, true) +
        visibleSources(b).map(function (s) { return sourceBadge(b, s, true); }).join("") +
        (b.website ? '<a class="biz-pill biz-badge-web" href="' + esc(b.website) + '" target="_blank" rel="noopener" data-stop-card="1">web</a>' : "") +
      "</div>" +
    "</div>";
  }

  var listEl = document.getElementById("biz-list");
  var statsEl = document.getElementById("biz-stats");
  var qEl = document.getElementById("biz-q");
  var resetEl = document.getElementById("biz-reset");

  // Stylized terminal dropdowns
  var dropdowns = [];
  function closeAllDropdowns(except) {
    dropdowns.forEach(function (dd) {
      if (dd !== except) dd.close();
    });
  }

  function initDropdown(id, stateKey) {
    var wrap = root.querySelector('.biz-dd[data-dd="' + id + '"]');
    if (!wrap) return;
    var trigger = document.getElementById(id + "-trigger");
    var valEl = document.getElementById(id + "-value");
    var menu = document.getElementById(id + "-menu");
    var defaultLabel = wrap.getAttribute("data-default-label") || "All";
    var options = Array.prototype.slice.call(menu.querySelectorAll(".biz-dd-option"));

    var dd = {
      open: function () {
        closeAllDropdowns(dd);
        menu.hidden = false;
        trigger.setAttribute("aria-expanded", "true");
        var sel = menu.querySelector(".biz-dd-option.is-selected");
        if (sel) sel.scrollIntoView({ block: "nearest" });
      },
      close: function () {
        menu.hidden = true;
        trigger.setAttribute("aria-expanded", "false");
      },
      setValue: function (val, silent) {
        state[stateKey] = val;
        var label = defaultLabel;
        options.forEach(function (opt) {
          var match = opt.getAttribute("data-value") === val;
          opt.classList.toggle("is-selected", match);
          opt.setAttribute("aria-selected", match ? "true" : "false");
          if (match) label = opt.getAttribute("data-label") || defaultLabel;
        });
        valEl.textContent = label;
        trigger.classList.toggle("has-value", val !== "");
        if (!silent) applyFilters(false);
      }
    };
    dropdowns.push(dd);

    trigger.addEventListener("click", function (e) {
      e.stopPropagation();
      if (menu.hidden) dd.open(); else dd.close();
    });

    menu.addEventListener("click", function (e) {
      var opt = e.target.closest(".biz-dd-option");
      if (!opt) return;
      dd.setValue(opt.getAttribute("data-value") || "", false);
      dd.close();
      trigger.focus();
    });

    wrap.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && !menu.hidden) {
        e.preventDefault();
        dd.close();
        trigger.focus();
        return;
      }
      if ((e.key === "ArrowDown" || e.key === "ArrowUp") && !menu.hidden) {
        e.preventDefault();
        var idx = options.indexOf(document.activeElement);
        if (idx === -1) idx = options.findIndex(function (o) { return o.classList.contains("is-selected"); });
        var next = e.key === "ArrowDown" ? Math.min(idx + 1, options.length - 1) : Math.max(idx - 1, 0);
        if (options[next]) options[next].focus();
      }
    });
    return dd;
  }

  initDropdown("biz-cat", "cat");
  initDropdown("biz-ward", "ward");
  initDropdown("biz-src", "src");

  document.addEventListener("click", function (e) {
    if (!e.target.closest(".biz-dd")) closeAllDropdowns(null);
  });

  function appendMoreCards() {
    if (renderedCount >= filtered.length) return;
    var next = filtered.slice(renderedCount, renderedCount + PAGE_SIZE);
    var frag = document.createElement("div");
    frag.innerHTML = next.map(cardHTML).join("");
    while (frag.firstElementChild) {
      listEl.appendChild(frag.firstElementChild);
    }
    renderedCount += next.length;
  }

  function resetList() {
    listEl.innerHTML = "";
    listEl.scrollTop = 0;
    renderedCount = 0;
    if (filtered.length === 0) {
      listEl.innerHTML = '<div class="biz-empty">No businesses match your current filters.</div>';
      return;
    }
    appendMoreCards();
  }

  function focusCard(id) {
    selectedId = id;
    var prev = listEl.querySelector(".biz-card.is-selected");
    if (prev) prev.classList.remove("is-selected");
    var curr = listEl.querySelector('.biz-card[data-id="' + CSS.escape(id) + '"]');
    if (curr) curr.classList.add("is-selected");
    var biz = filtered.find(function (b) { return b.id === id; });
    if (!biz || biz.lat == null || biz.lon == null) return;
    mapEl.scrollIntoView({ behavior: "smooth", block: "nearest" });
    var targetZoom = Math.max(map.getZoom(), 16);
    if (map.getZoom() !== targetZoom) {
      map.once("zoomend", function () {
        var m = markerMap.get(id);
        if (m) m.openPopup();
      });
      map.setView([biz.lat, biz.lon], targetZoom);
    } else {
      map.panTo([biz.lat, biz.lon]);
      var m = markerMap.get(id);
      if (m) m.openPopup();
    }
  }

  listEl.addEventListener("click", function (e) {
    if (e.target.closest('[data-stop-card="1"]')) return;
    var card = e.target.closest(".biz-card");
    if (card) focusCard(card.getAttribute("data-id"));
  });

  listEl.addEventListener("keydown", function (e) {
    if (e.key !== "Enter" && e.key !== " ") return;
    if (e.target.closest('[data-stop-card="1"]')) return;
    var card = e.target.closest(".biz-card");
    if (card) {
      e.preventDefault();
      focusCard(card.getAttribute("data-id"));
    }
  });

  listEl.addEventListener("scroll", function () {
    if (listEl.scrollTop + listEl.clientHeight >= listEl.scrollHeight - 250) {
      appendMoreCards();
    }
  });

  function drawMarkers() {
    var colors = pinColors();
    markerLayer.clearLayers();
    markerMap.clear();

    var zoom = map.getZoom();
    var mappable = [];
    for (var i = 0; i < filtered.length; i++) {
      if (filtered[i].lat != null && filtered[i].lon != null) mappable.push(filtered[i]);
    }

    // Zoomed out with many points -> crisp fine-grained square density grid
    if (state.grid && zoom <= GRID_MAX_ZOOM && mappable.length > GRID_MIN_COUNT) {
      var stepLat = 0.025 / Math.pow(2, zoom - 11);
      var stepLon = stepLat / Math.cos(48.4 * Math.PI / 180);
      var cells = Object.create(null);
      var maxCnt = 1;

      for (var j = 0; j < mappable.length; j++) {
        var pt = mappable[j];
        var gy = Math.floor(pt.lat / stepLat);
        var gx = Math.floor(pt.lon / stepLon);
        var key = gx + "," + gy;
        var cell = cells[key];
        if (!cell) {
          cell = { gx: gx, gy: gy, count: 0 };
          cells[key] = cell;
        }
        cell.count++;
        if (cell.count > maxCnt) maxCnt = cell.count;
      }

      var logMax = Math.log(maxCnt + 1);
      Object.keys(cells).forEach(function (key) {
        var c = cells[key];
        var lat0 = c.gy * stepLat;
        var lon0 = c.gx * stepLon;
        var bounds = [[lat0, lon0], [lat0 + stepLat, lon0 + stepLon]];
        var intensity = logMax > 0 ? Math.log(c.count + 1) / logMax : 0.5;
        var fillOp = 0.14 + intensity * 0.46;

        var rect = L.rectangle(bounds, {
          color: colors.base,
          weight: 1,
          opacity: 0.55,
          fillColor: colors.base,
          fillOpacity: fillOp
        }).addTo(markerLayer);

        rect.on("mouseover", function () {
          rect.setStyle({ weight: 2, opacity: 1 });
        });
        rect.on("mouseout", function () {
          rect.setStyle({ weight: 1, opacity: 0.55 });
        });
        rect.on("click", function () {
          var nextZoom = Math.min(Math.max(map.getZoom() + 2, 15), 16);
          map.setView([lat0 + stepLat / 2, lon0 + stepLon / 2], nextZoom);
        });

        L.marker([lat0 + stepLat / 2, lon0 + stepLon / 2], {
          interactive: false,
          icon: L.divIcon({
            className: "biz-grid-label",
            html: String(c.count),
            iconSize: [36, 18],
            iconAnchor: [18, 9]
          })
        }).addTo(markerLayer);
      });
      return;
    }

    // Zoomed in (or sparse filter) -> individual business pins
    for (var k = 0; k < mappable.length; k++) {
      var b = mappable[k];
      var fill = b.lmia ? colors.lmia : (b.rcip_status ? colors.rcip : colors.base);
      var m = L.circleMarker([b.lat, b.lon], {
        radius: 5,
        fillColor: fill,
        color: colors.stroke,
        weight: 1.2,
        fillOpacity: 0.9
      }).bindPopup(popupHTML(b)).addTo(markerLayer);
      markerMap.set(b.id, m);
    }
  }

  function applyFilters(fromMapMove) {
    var q = qEl.value.trim().toLowerCase();
    var cat = state.cat;
    var ward = state.ward;
    var src = state.src;
    var bounds = state.bounds ? map.getBounds() : null;

    filtered = allData.filter(function (b) {
      if (cat) {
        if (cat === "__justthemenu__") {
          if (!b.sources || b.sources.indexOf("justthemenu") === -1) return false;
        } else if (b.category !== cat) {
          return false;
        }
      }
      if (ward) {
        if (ward === "__none__") {
          if (b.ward) return false;
        } else if (b.ward !== ward) {
          return false;
        }
      }
      if (src) {
        var srcs = b.sources || [];
        if (src === "__bia__") {
          if (!srcs.some(function (s) { return !!BIA_SOURCES[s]; })) return false;
        } else if (src === "__ontario__") {
          if (!srcs.some(function (s) { return !!ONTARIO_SOURCES[s]; })) return false;
        } else if (srcs.indexOf(src) === -1) {
          return false;
        }
      }
      if (state.rcip && !b.rcip_status) return false;
      if (state.lmia && !b.lmia) return false;
      if (q) {
        var hay = (b.name + " " + (b.address || "") + " " + (b.category || "") + " " + (b.subcategory || "") + " " + (b.phone || "") + " " + (b.neighbourhood || "")).toLowerCase();
        if (hay.indexOf(q) === -1) return false;
      }
      if (bounds) {
        if (b.lat == null || b.lon == null) return false;
        if (!bounds.contains([b.lat, b.lon])) return false;
      }
      return true;
    });

    if (!fromMapMove) {
      drawMarkers();
    }
    statsEl.innerHTML = "Showing <strong>" + filtered.length.toLocaleString() + "</strong> / " + allData.length.toLocaleString();
    resetList();
  }

  function wireToggle(id, key, onChange) {
    var btn = document.getElementById(id);
    if (!btn) return;
    btn.addEventListener("click", function () {
      state[key] = !state[key];
      btn.classList.toggle("active", state[key]);
      btn.setAttribute("aria-pressed", state[key] ? "true" : "false");
      onChange(state[key]);
    });
  }

  wireToggle("biz-toggle-rcip", "rcip", function () { applyFilters(false); });
  wireToggle("biz-toggle-lmia", "lmia", function () { applyFilters(false); });
  wireToggle("biz-toggle-bounds", "bounds", function () { applyFilters(false); });
  wireToggle("biz-toggle-grid", "grid", function () { drawMarkers(); });

  var qTimer = null;
  qEl.addEventListener("input", function () {
    clearTimeout(qTimer);
    qTimer = setTimeout(function () { applyFilters(false); }, 150);
  });

  resetEl.addEventListener("click", function () {
    qEl.value = "";
    dropdowns.forEach(function (dd) { dd.setValue("", true); dd.close(); });
    state.rcip = false;
    state.lmia = false;
    state.bounds = false;
    ["biz-toggle-rcip", "biz-toggle-lmia", "biz-toggle-bounds"].forEach(function (id) {
      var b = document.getElementById(id);
      if (b) {
        b.classList.remove("active");
        b.setAttribute("aria-pressed", "false");
      }
    });
    map.setView([48.406, -89.26], 12);
    applyFilters(false);
  });

  map.on("zoomend", function () {
    if (allData.length) drawMarkers();
  });

  map.on("moveend", function () {
    if (state.bounds) applyFilters(true);
  });

  // React to Citizen's live theme switcher (Solarized Light <-> Phosphor Dark)
  new MutationObserver(function () {
    if (tiles) tiles.swap();
    if (wardsLayer) {
      wardsLayer.setStyle({ color: cssVar("--accent", "#4ade80") });
    }
    if (allData.length) drawMarkers();
  }).observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });

  // Load ward outlines
  fetch(WARDS_URL)
    .then(function (r) { return r.ok ? r.json() : null; })
    .then(function (geo) {
      if (!geo) return;
      wardsLayer = L.geoJSON(geo, {
        style: function () {
          return {
            color: cssVar("--accent", "#4ade80"),
            weight: 1.4,
            opacity: 0.4,
            fillOpacity: 0.03
          };
        },
        interactive: false
      });
      wardsLayer.addTo(map);
    })
    .catch(function () {});

  // Load business directory JSON
  fetch(DATA_URL)
    .then(function (r) { return r.json(); })
    .then(function (data) {
      allData = Array.isArray(data) ? data : [];
      applyFilters(false);
    })
    .catch(function () {
      listEl.innerHTML = '<div class="biz-empty">Could not load business directory data.</div>';
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
