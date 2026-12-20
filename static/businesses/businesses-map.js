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
    corporations_canada: "Corp. Canada",
    justthemenu: "Just the Menu",
    fwbia: "FWBIA",
    tbchamber: "Chamber",
    rcip: "RCIP",
    lmia: "LMIA",
    thunderbaylocal: "TBay Local",
    waterfront_bia: "Waterfront BIA",
    westfort_bia: "Westfort",
    bayalgoma_bia: "Bay & Algoma",
    intercity: "Intercity Mall",
    nadf: "NADF",
    curated: "Curated"
  };

  var CATEGORY_META = {
    "Professional Services":      { slug: "professional",   icon: "💼", label: "Professional" },
    "Food & Drink":               { slug: "food",           icon: "🍽️", label: "Food & Drink" },
    "Retail & Shopping":          { slug: "retail",         icon: "🛍️", label: "Retail" },
    "Trades & Construction":      { slug: "trades",         icon: "🔧", label: "Trades" },
    "Other Services":             { slug: "other",          icon: "⚙️", label: "Other" },
    "Health & Wellness":          { slug: "health",         icon: "🩺", label: "Health" },
    "Arts, Fitness & Recreation": { slug: "arts",           icon: "🎨", label: "Arts & Rec" },
    "Automotive & Fuel":          { slug: "auto",           icon: "🚗", label: "Auto & Fuel" },
    "Finance & Real Estate":      { slug: "finance",        icon: "🏦", label: "Finance" },
    "Personal Care & Beauty":     { slug: "personal",       icon: "✂️", label: "Personal Care" },
    "Accommodations":             { slug: "accommodations", icon: "🏨", label: "Lodging" },
    "Cannabis":                   { slug: "cannabis",       icon: "🌿", label: "Cannabis" }
  };

  function categoryBadge(b) {
    if (!b.category) return "";
    var meta = CATEGORY_META[b.category] || { slug: "other", icon: "", label: b.category };
    var icon = meta.icon ? '<span aria-hidden="true">' + meta.icon + "</span> " : "";
    return '<span class="biz-pill biz-cat-' + meta.slug + '" title="' + esc(b.category) + '">' + icon + esc(meta.label) + "</span>";
  }

  var PAGE_SIZE = 80;
  var allData = [];
  var totalRCIP = 0;
  var totalLMIA = 0;
  var filtered = [];
  var renderedCount = 0;
  var markerMap = new Map();
  var selectedId = null;
  var pinnedPopupId = null;
  var hoverCloseTimer = null;

  function clearHoverClose() {
    if (hoverCloseTimer) {
      clearTimeout(hoverCloseTimer);
      hoverCloseTimer = null;
    }
  }

  function scheduleHoverClose(marker) {
    clearHoverClose();
    hoverCloseTimer = setTimeout(function () {
      hoverCloseTimer = null;
      if (!pinnedPopupId && marker) marker.closePopup();
    }, 220);
  }

  var state = {
    cat: "",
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
    var qs = (b.lmia.quarters || []).join(", ");
    var tip = "View ESDC Positive LMIA records" + (qs ? " (" + qs + ")" : "");
    if (url) {
      var attr = stopProp ? ' data-stop-card="1"' : "";
      var ext = url.charAt(0) === "/" ? "" : ' target="_blank" rel="noopener"';
      return '<a class="biz-pill biz-badge-lmia" href="' + esc(url) + '"' + ext + ' title="' + esc(tip) + '"' + attr + ">" + esc(label) + "</a>";
    }
    return '<span class="biz-pill biz-badge-lmia" title="' + esc(tip) + '">' + esc(label) + "</span>";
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
      categoryBadge(b) +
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

  function cleanOccupations(lmia) {
    if (!lmia || !lmia.occupations || !lmia.occupations.length) return "";
    var seen = {};
    var out = [];
    for (var i = 0; i < lmia.occupations.length; i++) {
      var label = String(lmia.occupations[i]).replace(/^\d{4,5}\s*-\s*/, "").trim();
      if (label && !seen[label]) {
        seen[label] = 1;
        out.push(label);
      }
    }
    return out.join(", ");
  }

  function cardHTML(b) {
    var cls = "biz-card" + (selectedId === b.id ? " is-selected" : "");
    var occs = cleanOccupations(b.lmia);
    var metaLine = b.address
      ? esc(b.address) + (b.phone ? " · " + esc(b.phone) : "")
      : (occs ? "<span>LMIA roles: " + esc(occs) + "</span>" : "<span>No street address</span>");
    return '<div class="' + cls + '" role="listitem" tabindex="0" data-id="' + esc(b.id) + '">' +
      '<div class="biz-card-head">' +
        '<div class="biz-card-name">' + esc(b.name) + "</div>" +
        categoryBadge(b) +
      "</div>" +
      '<div class="biz-card-meta">' + metaLine + "</div>" +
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

  var catBarEl = document.getElementById("biz-cat-bar");
  var catBtns = catBarEl ? Array.prototype.slice.call(catBarEl.querySelectorAll(".biz-cat-btn")) : [];

  function setCategory(val, silent) {
    state.cat = val || "";
    if (catBarEl) catBarEl.classList.toggle("has-selection", state.cat !== "");
    catBtns.forEach(function (btn) {
      var active = (btn.getAttribute("data-cat") || "") === state.cat;
      btn.classList.toggle("active", active);
      btn.setAttribute("aria-pressed", active ? "true" : "false");
    });
    if (!silent) applyFilters(false);
  }

  if (catBarEl) {
    catBarEl.addEventListener("click", function (e) {
      var btn = e.target.closest(".biz-cat-btn");
      if (!btn) return;
      var val = btn.getAttribute("data-cat") || "";
      setCategory(val !== "" && state.cat === val ? "" : val, false);
    });
  }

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

  var pendingFocusHandler = null;
  function focusCard(id) {
    selectedId = id;
    var prev = listEl.querySelector(".biz-card.is-selected");
    if (prev) prev.classList.remove("is-selected");
    var curr = listEl.querySelector('.biz-card[data-id="' + CSS.escape(id) + '"]');
    if (curr) curr.classList.add("is-selected");
    var biz = filtered.find(function (b) { return b.id === id; });
    if (!biz || biz.lat == null || biz.lon == null) return;
    mapEl.scrollIntoView({ behavior: "smooth", block: "nearest" });

    if (pendingFocusHandler) {
      map.off("moveend", pendingFocusHandler);
      pendingFocusHandler = null;
    }

    var openPin = function () {
      var m = markerMap.get(id);
      if (m) {
        pinnedPopupId = id;
        clearHoverClose();
        m.openPopup();
      }
    };

    var reducedMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    var targetZoom = Math.max(map.getZoom(), 16);

    pendingFocusHandler = function () {
      pendingFocusHandler = null;
      openPin();
    };
    map.once("moveend", pendingFocusHandler);

    if (reducedMotion) {
      map.setView([biz.lat, biz.lon], targetZoom, { animate: false });
    } else if (map.getZoom() !== targetZoom) {
      map.flyTo([biz.lat, biz.lon], targetZoom, { duration: 0.45, easeLinearity: 0.35 });
    } else {
      map.panTo([biz.lat, biz.lon], { animate: true, duration: 0.35 });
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
      (function (b) {
        var fill = b.lmia ? colors.lmia : (b.rcip_status ? colors.rcip : colors.base);
        var m = L.circleMarker([b.lat, b.lon], {
          radius: 5,
          fillColor: fill,
          color: colors.stroke,
          weight: 1.2,
          fillOpacity: 0.9
        }).bindPopup(popupHTML(b), { autoPan: false }).addTo(markerLayer);

        m.on("mouseover", function () {
          clearHoverClose();
          m.setRadius(7);
          if (pinnedPopupId !== b.id) {
            pinnedPopupId = null;
            m.openPopup();
          }
        });
        m.on("mouseout", function () {
          m.setRadius(5);
          if (pinnedPopupId !== b.id) {
            scheduleHoverClose(m);
          }
        });
        m.on("click", function () {
          pinnedPopupId = b.id;
          clearHoverClose();
        });
        markerMap.set(b.id, m);
      })(mappable[k]);
    }
  }

  function matchesCategory(b, cat) {
    if (!cat) return true;
    if (cat === "__justthemenu__") {
      return !!(b.sources && b.sources.indexOf("justthemenu") !== -1);
    }
    return b.category === cat;
  }

  function updateFilterCounts(baseForCats, baseForFlags) {
    var catCounts = {};
    var jtmCount = 0;
    for (var i = 0; i < baseForCats.length; i++) {
      var b = baseForCats[i];
      if (b.category) catCounts[b.category] = (catCounts[b.category] || 0) + 1;
      if (b.sources && b.sources.indexOf("justthemenu") !== -1) jtmCount++;
    }
    catBtns.forEach(function (btn) {
      var val = btn.getAttribute("data-cat") || "";
      var n = val === "" ? baseForCats.length : (val === "__justthemenu__" ? jtmCount : (catCounts[val] || 0));
      var countEl = btn.querySelector(".biz-cat-count");
      if (countEl) countEl.textContent = n.toLocaleString();
      btn.classList.toggle("is-empty", val !== "" && n === 0 && !btn.classList.contains("active"));
    });

    var rcipCount = 0;
    var lmiaCount = 0;
    for (var j = 0; j < baseForFlags.length; j++) {
      var f = baseForFlags[j];
      if (f.rcip_status && (!state.lmia || f.lmia)) rcipCount++;
      if (f.lmia && (!state.rcip || f.rcip_status)) lmiaCount++;
    }
    var rcipEl = document.querySelector("#biz-toggle-rcip .biz-toggle-count");
    if (rcipEl) rcipEl.textContent = rcipCount + "/" + totalRCIP;
    var lmiaEl = document.querySelector("#biz-toggle-lmia .biz-toggle-count");
    if (lmiaEl) lmiaEl.textContent = lmiaCount + "/" + totalLMIA;
  }

  function applyFilters(fromMapMove) {
    var q = qEl.value.trim().toLowerCase();
    var qDigits = q.replace(/\D/g, "");
    if (qDigits.length === 11 && qDigits.charAt(0) === "1") qDigits = qDigits.slice(1);
    var isPhoneQuery = qDigits.length >= 3 && /^[\d\s().+-]+$/.test(q);
    var cat = state.cat;
    var bounds = state.bounds ? map.getBounds() : null;

    var baseForCats = [];
    var baseForFlags = [];
    filtered = [];

    for (var i = 0; i < allData.length; i++) {
      var b = allData[i];
      if (q) {
        var hay = (b.name + " " + (b.address || "") + " " + (b.category || "") + " " + (b.subcategory || "") + " " + (b.phone || "") + " " + (b.neighbourhood || "")).toLowerCase();
        var textMatch = hay.indexOf(q) !== -1;
        var phoneMatch = isPhoneQuery && b.phone && b.phone.replace(/\D/g, "").indexOf(qDigits) !== -1;
        if (!textMatch && !phoneMatch) continue;
      }
      if (bounds) {
        if (b.lat == null || b.lon == null) continue;
        if (!bounds.contains([b.lat, b.lon])) continue;
      }

      var catMatch = matchesCategory(b, cat);
      if (catMatch) baseForFlags.push(b);

      if (state.rcip && !b.rcip_status) continue;
      if (state.lmia && !b.lmia) continue;

      baseForCats.push(b);
      if (catMatch) filtered.push(b);
    }

    updateFilterCounts(baseForCats, baseForFlags);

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

  var helpWrap = document.getElementById("biz-help-wrap");
  var helpBtn = document.getElementById("biz-filter-help");
  if (helpWrap && helpBtn) {
    var setHelpOpen = function (open) {
      helpWrap.classList.toggle("is-open", open);
      helpBtn.setAttribute("aria-expanded", open ? "true" : "false");
    };
    helpBtn.addEventListener("click", function (e) {
      e.stopPropagation();
      setHelpOpen(!helpWrap.classList.contains("is-open"));
    });
    document.addEventListener("click", function (e) {
      if (!helpWrap.contains(e.target)) setHelpOpen(false);
    });
    document.addEventListener("keydown", function (e) {
      if (e.key === "Escape" && helpWrap.classList.contains("is-open")) {
        setHelpOpen(false);
        helpBtn.focus();
      }
    });
  }

  var expandResizeTimer = null;
  function setExpanded(on) {
    state.expanded = !!on;
    root.classList.toggle("is-expanded", state.expanded);
    var expandBtn = document.getElementById("biz-toggle-expand");
    if (expandBtn) {
      expandBtn.classList.toggle("active", state.expanded);
      expandBtn.setAttribute("aria-pressed", state.expanded ? "true" : "false");
    }
    clearTimeout(expandResizeTimer);
    requestAnimationFrame(function () {
      map.invalidateSize({ animate: false });
    });
    expandResizeTimer = setTimeout(function () {
      map.invalidateSize({ animate: false });
      if (allData.length) drawMarkers();
    }, 240);
  }

  wireToggle("biz-toggle-expand", "expanded", setExpanded);

  if (window.matchMedia) {
    var bigScreenMQ = window.matchMedia("(min-width: 1280px) and (min-height: 740px)");
    var onScreenChange = function (e) {
      if (!e.matches && state.expanded) setExpanded(false);
    };
    if (bigScreenMQ.addEventListener) {
      bigScreenMQ.addEventListener("change", onScreenChange);
    } else if (bigScreenMQ.addListener) {
      bigScreenMQ.addListener(onScreenChange);
    }
  }

  var qTimer = null;
  qEl.addEventListener("input", function () {
    clearTimeout(qTimer);
    qTimer = setTimeout(function () { applyFilters(false); }, 150);
  });

  resetEl.addEventListener("click", function () {
    qEl.value = "";
    setCategory("", true);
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

  map.on("popupopen", function (e) {
    var el = e.popup && e.popup.getElement();
    if (!el || el._bizHoverBound) return;
    el._bizHoverBound = true;
    el.addEventListener("mouseenter", clearHoverClose);
    el.addEventListener("mouseleave", function () {
      if (!pinnedPopupId) scheduleHoverClose(e.popup._source);
    });
  });

  map.on("popupclose", function () {
    clearHoverClose();
    pinnedPopupId = null;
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
      totalRCIP = 0;
      totalLMIA = 0;
      for (var i = 0; i < allData.length; i++) {
        if (allData[i].rcip_status) totalRCIP++;
        if (allData[i].lmia) totalLMIA++;
      }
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
