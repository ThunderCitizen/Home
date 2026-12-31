(function () {
  "use strict";

  function init() {
  var root = document.getElementById("biz-directory");
  var mapEl = document.getElementById("biz-map");
  if (!root || !mapEl || typeof L === "undefined") return;

  var DATA_URL = root.getAttribute("data-json-url") || "/static/businesses/businesses.json";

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
    "Professional Services":         { slug: "professional",  icon: "💼", label: "Consulting & Business" },
    "Engineering & Architecture":    { slug: "engineering",   icon: "📐", label: "Engineering & Arch." },
    "Restaurants":                   { slug: "restaurants",   icon: "🍽️", label: "Restaurants" },
    "Cafés & Bakeries":              { slug: "cafes",         icon: "☕", label: "Cafés & Bakeries" },
    "Fast Food & Takeout":           { slug: "fastfood",      icon: "🍕", label: "Fast Food" },
    "Bars & Pubs":                   { slug: "bars",          icon: "🍺", label: "Bars & Pubs" },
    "General Retail":                { slug: "retail",        icon: "🛍️", label: "General Retail" },
    "Clothing & Accessories":        { slug: "clothing",      icon: "👗", label: "Clothing" },
    "Home & Garden":                 { slug: "home",          icon: "🛋️", label: "Home & Garden" },
    "Gifts, Crafts & Florists":      { slug: "gifts",         icon: "🎁", label: "Gifts & Crafts" },
    "Mining, Forestry & Industrial": { slug: "industrial",    icon: "⛏️", label: "Mining & Industrial" },
    "Construction & Contracting":    { slug: "construction",  icon: "🏗️", label: "Construction" },
    "Plumbers & HVAC":               { slug: "plumbers",      icon: "🚰", label: "Plumbers & HVAC" },
    "Electricians":                  { slug: "electricians",  icon: "⚡", label: "Electricians" },
    "Roofing & Windows":             { slug: "roofing",       icon: "🪟", label: "Roofing & Windows" },
    "Landscaping & Yard":            { slug: "landscaping",   icon: "🌳", label: "Landscaping & Yard" },
    "Painting & Carpentry":          { slug: "carpentry",     icon: "🎨", label: "Painting & Carpentry" },
    "Childcare & Education":         { slug: "childcare",     icon: "🎓", label: "Childcare & Edu" },
    "Community & Non-Profits":       { slug: "community",     icon: "🤝", label: "Community" },
    "Pets & Animals":                { slug: "pets",          icon: "🐾", label: "Pets & Vets" },
    "Home, Cleaning & Storage":      { slug: "homestorage",   icon: "🧹", label: "Cleaning & Storage" },
    "Other Services":                { slug: "other",         icon: "⚙️", label: "Other" },
    "Health & Wellness":             { slug: "health",        icon: "🩺", label: "Health & Wellness" },
    "Clinics & Medical":             { slug: "clinics",       icon: "🏥", label: "Clinics & Doctors" },
    "Dental":                        { slug: "dental",        icon: "🦷", label: "Dentists" },
    "Counselling & Mental Health":   { slug: "counselling",   icon: "🧠", label: "Counselling" },
    "Chiro & Physio":                { slug: "chiro",         icon: "🦴", label: "Chiro & Physio" },
    "Optometrists & Hearing":        { slug: "optometry",     icon: "👓", label: "Optometry & Hearing" },
    "Senior & Home Care":            { slug: "seniorcare",    icon: "🫶", label: "Senior & Home Care" },
    "Pharmacy":                      { slug: "pharmacy",      icon: "💊", label: "Pharmacies" },
    "Entertainment & Arts":          { slug: "entertainment", icon: "🎬", label: "Entertainment" },
    "Gyms & Fitness":                { slug: "gyms",          icon: "🏋️", label: "Gyms & Fitness" },
    "Sports & Recreation":           { slug: "sports",        icon: "⛳", label: "Sports & Rec" },
    "Mechanics & Auto Repair":       { slug: "mechanics",     icon: "🔧", label: "Mechanics & Tires" },
    "Car Dealerships":               { slug: "dealers",       icon: "🚗", label: "Car Dealerships" },
    "Auto Parts, Wash & Towing":     { slug: "autoparts",     icon: "🛞", label: "Parts, Wash & Towing" },
    "Gas Stations":                  { slug: "gas",           icon: "⛽", label: "Gas Stations" },
    "Convenience Stores":            { slug: "convenience",   icon: "🏪", label: "Convenience" },
    "Real Estate & Rentals":         { slug: "realestate",    icon: "🏠", label: "Real Estate" },
    "Banks & Credit Unions":         { slug: "banks",         icon: "🏦", label: "Banks & Credit" },
    "Accounting & Tax":              { slug: "accounting",    icon: "🧾", label: "Accounting & Tax" },
    "Insurance & Financial":         { slug: "insurance",     icon: "🛡️", label: "Insurance & Financial" },
    "Hair & Barbers":                { slug: "hair",          icon: "✂️", label: "Hair & Barbers" },
    "Spas, Nails & Beauty":          { slug: "spas",          icon: "💅", label: "Spas & Nails" },
    "Tattoos & Piercing":            { slug: "tattoos",       icon: "🖋️", label: "Tattoos & Piercing" },
    "Hotels & Lodging":              { slug: "hotels",        icon: "🏨", label: "Hotels & Lodging" },
    "Taxis, Buses & Car Rentals":    { slug: "transit",       icon: "🚕", label: "Taxis, Bus & Rentals" },
    "Airlines & Travel":             { slug: "travel",        icon: "✈️", label: "Airlines & Travel" },
    "Liquor & Cannabis":             { slug: "liquor",        icon: "🍷", label: "Liquor & Cannabis" },
    "Grocery & Markets":             { slug: "grocery",       icon: "🛒", label: "Grocery" },
    "Legal":                         { slug: "legal",         icon: "⚖️", label: "Lawyers & Legal" },
    "Tech & Media":                  { slug: "tech",          icon: "💻", label: "Tech & Media" },
    "Shipping & Logistics":          { slug: "shipping",      icon: "🚚", label: "Shipping" }
  };

  function categoryBadge(b) {
    if (!b.category) return "";
    var meta = CATEGORY_META[b.category] || { slug: "other", icon: "", label: b.category };
    var icon = meta.icon ? '<span aria-hidden="true">' + meta.icon + "</span> " : "";
    return '<span class="biz-pill biz-cat-' + meta.slug + '" title="' + esc(b.category) + '">' + icon + esc(meta.label) + "</span>";
  }

  var PAGE_SIZE = 80;
  var allData = [];
  var lastSearchBounds = [];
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

  var CATEGORY_GROUP = {
    "Restaurants":                   "dining",
    "Cafés & Bakeries":              "dining",
    "Fast Food & Takeout":           "dining",
    "Bars & Pubs":                   "dining",
    "General Retail":                "shopping",
    "Clothing & Accessories":        "shopping",
    "Gifts, Crafts & Florists":      "shopping",
    "Home & Garden":                 "shopping",
    "Grocery & Markets":             "shopping",
    "Liquor & Cannabis":             "shopping",
    "Convenience Stores":            "shopping",
    "Entertainment & Arts":          "lifestyle",
    "Sports & Recreation":           "lifestyle",
    "Gyms & Fitness":                "lifestyle",
    "Spas, Nails & Beauty":          "lifestyle",
    "Hair & Barbers":                "lifestyle",
    "Tattoos & Piercing":            "lifestyle",
    "Clinics & Medical":             "health",
    "Dental":                        "health",
    "Counselling & Mental Health":   "health",
    "Chiro & Physio":                "health",
    "Pharmacy":                      "health",
    "Senior & Home Care":            "health",
    "Optometrists & Hearing":        "health",
    "Health & Wellness":             "health",
    "Mining, Forestry & Industrial": "trades",
    "Construction & Contracting":    "trades",
    "Plumbers & HVAC":               "trades",
    "Electricians":                  "trades",
    "Painting & Carpentry":          "trades",
    "Roofing & Windows":             "trades",
    "Landscaping & Yard":            "trades",
    "Professional Services":         "business",
    "Tech & Media":                  "business",
    "Insurance & Financial":         "business",
    "Banks & Credit Unions":         "business",
    "Real Estate & Rentals":         "business",
    "Engineering & Architecture":    "business",
    "Legal":                         "business",
    "Accounting & Tax":              "business",
    "Mechanics & Auto Repair":       "auto",
    "Gas Stations":                  "auto",
    "Auto Parts, Wash & Towing":     "auto",
    "Car Dealerships":               "auto",
    "Hotels & Lodging":              "travel",
    "Shipping & Logistics":          "travel",
    "Airlines & Travel":             "travel",
    "Taxis, Buses & Car Rentals":    "travel",
    "Other Services":                "community",
    "Childcare & Education":         "community",
    "Home, Cleaning & Storage":      "community",
    "Community & Non-Profits":       "community",
    "Pets & Animals":                "community"
  };

  var GROUP_LABELS = {
    dining:    "dining food restaurants cafes coffee bakery fast food pizza takeout bars pubs breweries drinks",
    shopping:  "shopping retail clothing gifts crafts florists home garden groceries liquor lcbo beer wine cannabis dispensary convenience variety corner store",
    lifestyle: "lifestyle entertainment arts movies music sports recreation gyms fitness spas nails beauty massage hair barbers tattoos piercing",
    health:    "health medical clinics walk-in hospital dental dentist counselling mental chiro physio optometry hearing senior care pharmacy wellness",
    trades:    "trades plumbers plumber hvac furnace electricians electrician roofing windows landscaping yard painting carpentry construction mining forestry industry",
    business:  "business finance consulting engineering architecture real estate banks credit insurance accounting tax tech legal lawyers",
    auto:      "auto mechanics tires repair dealerships gas fuel station truck stop ev parts wash towing",
    travel:    "travel hotels motels lodging airlines airport taxis buses car rentals shipping logistics",
    community: "community home storage cleaning family pets vets childcare education other"
  };

  var state = {
    program: "",        // "", "rcip", or "lmia" (mutually exclusive)
    justthemenu: false, // only active when state.group === "dining"
    group: "",
    cat: "",
    allSubs: false,
    nearMe: false,
    bounds: false,
    grid: true
  };

  var map = L.map(mapEl, { preferCanvas: true, maxZoom: 19 }).setView([48.406, -89.26], 12);
  mapEl._leafletMap = map;

  if (window.ThunderMapTiles) window.ThunderMapTiles().addTo(map);
  var markerLayer = L.layerGroup().addTo(map);
  var userLatLng = null;
  var locationMarker = null;
  var locationCircle = null;
  var locateErrTimer = null;
  var GRID_MAX_ZOOM = 14; // zoom <= 14 shows density grid; zoom >= 15 shows individual pins
  var GRID_MIN_COUNT = 60; // sparse filters (e.g. small categories) show pins directly
  var CLUSTER_PX = 6; // screen-pixel threshold (only truly overlapping dot centers)
  var CLUSTER_MAX_METERS = 3.5; // physical cap so separate neighbouring storefronts never merge

  function pinColors() {
    var tc = window.ThemeColors();
    var deep = getComputedStyle(document.documentElement).getPropertyValue("--term-bg-deep").trim();
    return {
      base: tc.accent,
      stroke: deep || tc.termBg,
      jtm: "#f59e0b",
      rcip: "#2dd4bf",
      lmia: "#a5b4fc",
      closed: tc.statusError || "#dc2626"
    };
  }

  function safeHref(u) {
    var s = String(u || "").trim();
    return /^(https?:\/\/|\/)/i.test(s) ? s : "";
  }

  var esc = window.escapeHtml;

  var SMALL_SOURCES = {
    waterfront_bia: 1, fwbia: 1, westfort_bia: 1, bayalgoma_bia: 1,
    ontario_health: 1, ontario_childcare: 1, ontario_alcohol: 1, agco_cannabis: 1,
    rcip: 1, lmia: 1
  };

  function hasJTM(b) {
    return !!(b.justthemenu_url || (b.sources && b.sources.indexOf("justthemenu") !== -1));
  }

  function jtmBadge(b, stopProp) {
    if (!hasJTM(b)) return "";
    var url = safeHref(b.justthemenu_url || (b.source_urls && b.source_urls.justthemenu) || "");
    var inner = '<svg class="biz-pill-ico" width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20"/><path d="M6.5 2H20v20H6.5A2.5 2.5 0 0 1 4 19.5v-15A2.5 2.5 0 0 1 6.5 2z"/><line x1="9" y1="7" x2="16" y2="7"/><line x1="9" y1="11" x2="14" y2="11"/></svg>Just the Menu';
    if (url) {
      var attr = stopProp ? ' data-stop-card="1"' : "";
      return '<a class="biz-pill biz-badge-jtm" href="' + esc(url) + '" target="_blank" rel="noopener" title="View menu on Just the Menu"' + attr + ">" + inner + "</a>";
    }
    return '<span class="biz-pill biz-badge-jtm">' + inner + "</span>";
  }

  function visibleSources(b) {
    var srcs = (b.sources || []).filter(function (s) {
      if (s === "justthemenu" && hasJTM(b)) return false;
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
    var url = safeHref((b.source_urls && b.source_urls.rcip) || "");
    var labels = {
      hiring: { text: "RCIP", tip: "Designated RCIP employer in a 2026 Thunder Bay priority sector" },
      not_hiring: { text: "RCIP · Not Hiring", tip: "Designated RCIP employer currently marked not hiring by CEDC" },
      excluded_2026: { text: "RCIP · Sector Excluded", tip: "Designated RCIP employer whose sector is excluded from 2026 priority sectors" }
    };
    var info = labels[b.rcip_status] || { text: "RCIP", tip: "Thunder Bay RCIP designated employer" };
    if (url) {
      var attr = stopProp ? ' data-stop-card="1"' : "";
      return '<a class="biz-pill biz-badge-rcip" href="' + esc(url) + '" target="_blank" rel="noopener" title="' + esc(info.tip) + '"' + attr + ">" + esc(info.text) + "</a>";
    }
    return '<span class="biz-pill biz-badge-rcip" title="' + esc(info.tip) + '">' + esc(info.text) + "</span>";
  }

  function closedBadge(b, stopProp) {
    if (!b.closed) return "";
    const baseText = b.closed_note || "Closed";
    const url = safeHref(b.closed_url || "");
    if (url) {
      const attr = stopProp ? ' data-stop-card="1"' : "";
      return '<a class="biz-pill biz-badge-closed" href="' + esc(url) + '" target="_blank" rel="noopener" title="Business closed — read news article"' + attr + ">" + esc(baseText + " · News") + "</a>";
    }
    return '<span class="biz-pill biz-badge-closed" title="Business permanently closed">' + esc(baseText) + "</span>";
  }

  function lmiaBadge(b, stopProp) {
    if (!b.lmia) return "";
    var url = safeHref((b.source_urls && b.source_urls.lmia) || "");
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
    var url = safeHref((b.source_urls && b.source_urls[s]) || "");
    if (url) {
      var attr = stopProp ? ' data-stop-card="1"' : "";
      return '<a class="biz-pill biz-badge-source" href="' + esc(url) + '" target="_blank" rel="noopener"' + attr + ">" + esc(label) + "</a>";
    }
    return '<span class="biz-pill biz-badge-source">' + esc(label) + "</span>";
  }

  function distanceKm(lat1, lon1, lat2, lon2) {
    var R = 6371;
    var dLat = (lat2 - lat1) * Math.PI / 180;
    var dLon = (lon2 - lon1) * Math.PI / 180;
    var a = Math.sin(dLat / 2) * Math.sin(dLat / 2) +
      Math.cos(lat1 * Math.PI / 180) * Math.cos(lat2 * Math.PI / 180) *
      Math.sin(dLon / 2) * Math.sin(dLon / 2);
    return R * 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1 - a));
  }

  function formatDist(km) {
    if (km < 1) return Math.round(km * 1000) + " m";
    if (km < 10) return km.toFixed(1) + " km";
    return Math.round(km) + " km";
  }

  function distTag(b) {
    if (!state.nearMe || !userLatLng || b.lat == null || b.lon == null) return "";
    return '<span class="biz-dist-tag">' + formatDist(distanceKm(userLatLng.lat, userLatLng.lng, b.lat, b.lon)) + "</span>";
  }

  function formatPopupHours(raw) {
    if (!raw) return "";
    var s = String(raw).trim();
    if (s.indexOf(")") !== -1 && s.indexOf("(") !== -1) {
      var parts = s.split(/\)\s*,?\s*\(/);
      var clean = [];
      for (var i = 0; i < parts.length; i++) {
        var line = parts[i].replace(/^\(+|\)+$/g, "").replace(/,\s*$/, "").trim();
        if (line) clean.push(line);
      }
      if (clean.length) return clean.join("\n");
    }
    return s;
  }

  function sharedAddress(items) {
    var counts = Object.create(null);
    var display = Object.create(null);
    var addressed = 0;
    for (var i = 0; i < items.length; i++) {
      var raw = items[i].address;
      if (!raw) continue;
      addressed++;
      var norm = String(raw)
        .replace(/,?\s*(?:unit|ste\.?|suite|#|\(|inside\b).*$/i, "")
        .replace(/[,\s]+$/, "")
        .trim();
      if (!norm) continue;
      var key = norm.toLowerCase();
      counts[key] = (counts[key] || 0) + 1;
      if (!display[key] || norm.length < display[key].length) {
        display[key] = norm;
      }
    }
    if (!addressed) return "";
    var bestKey = "";
    var bestCount = 0;
    for (var k in counts) {
      if (Object.prototype.hasOwnProperty.call(counts, k) && counts[k] > bestCount) {
        bestCount = counts[k];
        bestKey = k;
      }
    }
    return bestCount / addressed >= 0.6 ? display[bestKey] : "";
  }

  function clusterPopupHTML(c) {
    var addr = sharedAddress(c.items);
    var canZoom = c.spreadM > 1.5 && map.getZoom() < 19;
    var rows = [];
    for (var i = 0; i < c.items.length; i++) {
      var b = c.items[i];
      var meta = b.category ? (CATEGORY_META[b.category] || { icon: "", label: b.category }) : null;
      var catText = meta ? ((meta.icon ? meta.icon + " " : "") + meta.label) : "";
      var tags = "";
      if (b.closed) tags += '<span class="biz-pill biz-badge-closed biz-cluster-tag">Closed</span>';
      if (hasJTM(b)) tags += '<span class="biz-pill biz-badge-jtm biz-cluster-tag">JTM</span>';
      if (b.rcip_status) tags += '<span class="biz-pill biz-badge-rcip biz-cluster-tag">RCIP</span>';
      if (b.lmia) tags += '<span class="biz-pill biz-badge-lmia biz-cluster-tag">LMIA</span>';
      rows.push(
        '<button type="button" class="biz-cluster-item" data-cluster-biz-id="' + esc(b.id) + '">' +
          '<span class="biz-cluster-item-main">' +
            '<span class="biz-cluster-item-name">' + esc(b.name) + "</span>" +
            (catText ? '<span class="biz-cluster-item-cat">' + esc(catText) + "</span>" : "") +
          "</span>" +
          (tags ? '<span class="biz-cluster-item-tags">' + tags + "</span>" : "") +
        "</button>"
      );
    }
    return '<div class="biz-popup biz-popup--cluster">' +
      '<div class="biz-cluster-head">' +
        '<div>' +
          '<div class="biz-cluster-title">' + c.items.length + " businesses here</div>" +
          (addr ? '<div class="biz-cluster-addr">' + esc(addr) + "</div>" : "") +
        "</div>" +
        (canZoom ? '<button type="button" class="biz-cluster-zoom-btn" data-cluster-zoom="1">Zoom in</button>' : "") +
      "</div>" +
      '<div class="biz-cluster-list" role="list">' + rows.join("") + "</div>" +
    "</div>";
  }

  function popupHTML(b, backCluster) {
    var rows = [];
    if (b.address) {
      rows.push("<dt>Addr</dt><dd>" + esc(b.address) + (b.postcode ? ", " + esc(b.postcode) : "") + "</dd>");
    }
    if (b.phone) {
      rows.push("<dt>Phone</dt><dd>" + esc(b.phone) + "</dd>");
    }
    var pDist = distTag(b);
    if (pDist) {
      rows.push("<dt>Dist</dt><dd>" + pDist + " away</dd>");
    }
    if (b.ward || b.neighbourhood) {
      var loc = b.ward || "";
      if (b.neighbourhood) loc = loc ? loc + " · " + b.neighbourhood : b.neighbourhood;
      rows.push("<dt>Area</dt><dd>" + esc(loc) + "</dd>");
    }
    if (b.hours) {
      rows.push('<dt>Hours</dt><dd class="biz-popup-hours">' + esc(formatPopupHours(b.hours)) + "</dd>");
    }

    var badges = closedBadge(b, false) +
      jtmBadge(b, false) +
      rcipBadge(b, false) +
      lmiaBadge(b, false) +
      visibleSources(b).map(function (s) { return sourceBadge(b, s, false); }).join("");

    var links = [];
    var safeSite = safeHref(b.website);
    if (safeSite) {
      links.push('<a href="' + esc(safeSite) + '" target="_blank" rel="noopener">Website</a>');
    }
    if (b.lat != null) {
      links.push('<a href="https://www.google.com/maps/search/?api=1&query=' + encodeURIComponent(b.name + " Thunder Bay") + '" target="_blank" rel="noopener">Google Maps</a>');
    }

    var html = '<div class="biz-popup">';
    if (backCluster && backCluster.items && backCluster.items.length > 1) {
      html += '<div class="biz-popup-nav"><button type="button" class="biz-popup-back" data-cluster-back="1">\u2190 All ' + backCluster.items.length + " here</button></div>";
    }
    html += '<div class="biz-popup-head">' +
        '<div class="biz-popup-title">' + esc(b.name) + "</div>" +
        categoryBadge(b) +
      "</div>";
    if (rows.length) {
      html += '<dl class="biz-popup-dl">' + rows.join("") + "</dl>";
    }
    if (badges || links.length) {
      html += '<div class="biz-popup-foot">';
      if (badges) {
        html += '<div class="biz-popup-badges">' + badges + "</div>";
      }
      if (links.length) {
        html += '<div class="biz-popup-links">' + links.join("") + "</div>";
      }
      html += "</div>";
    }
    html += "</div>";
    return html;
  }

  function centerPopupInView(marker) {
    if (!marker) return;
    var raf = window.requestAnimationFrame || function (cb) { return setTimeout(cb, 16); };
    raf(function () {
      var popup = marker.getPopup && marker.getPopup();
      if (!popup || !popup.isOpen || !popup.isOpen()) return;
      if (popup.update) popup.update();
      var popupEl = popup.getElement && popup.getElement();
      if (!popupEl) return;

      var mRect = mapEl.getBoundingClientRect();
      var pRect = popupEl.getBoundingClientRect();
      if (!mRect.width || !mRect.height || !pRect.width || !pRect.height) return;

      var pinPt = map.latLngToContainerPoint(marker.getLatLng());
      var boxTop = Math.min(pRect.top, mRect.top + pinPt.y - 12);
      var boxBottom = Math.max(pRect.bottom, mRect.top + pinPt.y + 18);
      var dy = ((boxTop + boxBottom) / 2) - (mRect.top + mRect.height / 2);
      var dx = (pRect.left + pRect.width / 2) - (mRect.left + mRect.width / 2);

      var topAfter = pRect.top - dy;
      if (topAfter < mRect.top + 10) {
        dy -= (mRect.top + 10 - topAfter);
      }

      if (pRect.width <= mRect.width - 24) {
        var leftAfter = pRect.left - dx;
        var rightAfter = pRect.right - dx;
        if (leftAfter < mRect.left + 12) {
          dx -= (mRect.left + 12 - leftAfter);
        } else if (rightAfter > mRect.right - 12) {
          dx += (rightAfter - (mRect.right - 12));
        }
      }

      if (Math.abs(dx) > 4 || Math.abs(dy) > 4) {
        var reducedMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
        map.panBy([dx, dy], { animate: !reducedMotion, duration: 0.28 });
      }
    });
  }

  function clusterMappable(mappable) {
    var mPerPx = 156543.03392 * Math.cos(48.4 * Math.PI / 180) / Math.pow(2, map.getZoom());
    var effPx = Math.max(Math.min(CLUSTER_PX, CLUSTER_MAX_METERS / mPerPx), 0.5);
    var r2 = effPx * effPx;
    var grid = Object.create(null);
    var clusters = [];

    for (var i = 0; i < mappable.length; i++) {
      var b = mappable[i];
      var pt = map.latLngToLayerPoint([b.lat, b.lon]);
      var gx = Math.floor(pt.x / effPx);
      var gy = Math.floor(pt.y / effPx);
      var best = null;
      var bestD2 = r2 + 1;

      for (var ox = -1; ox <= 1; ox++) {
        for (var oy = -1; oy <= 1; oy++) {
          var bucket = grid[(gx + ox) + "," + (gy + oy)];
          if (!bucket) continue;
          for (var j = 0; j < bucket.length; j++) {
            var cand = bucket[j];
            var dx = pt.x - cand.ax;
            var dy = pt.y - cand.ay;
            var d2 = dx * dx + dy * dy;
            if (d2 <= r2 && d2 < bestD2) {
              bestD2 = d2;
              best = cand;
            }
          }
        }
      }

      if (best) {
        best.items.push(b);
        best.latSum += b.lat;
        best.lonSum += b.lon;
        if (b.lat < best.minLat) best.minLat = b.lat;
        if (b.lat > best.maxLat) best.maxLat = b.lat;
        if (b.lon < best.minLon) best.minLon = b.lon;
        if (b.lon > best.maxLon) best.maxLon = b.lon;
      } else {
        var c = {
          ax: pt.x,
          ay: pt.y,
          items: [b],
          latSum: b.lat,
          lonSum: b.lon,
          minLat: b.lat,
          maxLat: b.lat,
          minLon: b.lon,
          maxLon: b.lon
        };
        clusters.push(c);
        var key = gx + "," + gy;
        if (!grid[key]) grid[key] = [];
        grid[key].push(c);
      }
    }

    var out = [];
    for (var k = 0; k < clusters.length; k++) {
      var cl = clusters[k];
      var n = cl.items.length;
      var lat = cl.latSum / n;
      var lon = cl.lonSum / n;
      var dLatM = (cl.maxLat - cl.minLat) * 111320;
      var dLonM = (cl.maxLon - cl.minLon) * 111320 * Math.cos(lat * Math.PI / 180);
      out.push({
        items: cl.items,
        lat: lat,
        lon: lon,
        spreadM: Math.sqrt(dLatM * dLatM + dLonM * dLonM),
        key: "cluster:" + cl.items[0].id + ":" + n
      });
    }
    return out;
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
    var cls = "biz-card" + (selectedId === b.id ? " is-selected" : "") + (b.closed ? " is-closed" : "");
    var occs = cleanOccupations(b.lmia);
    var metaParts = [];
    var cDist = distTag(b);
    if (cDist) {
      metaParts.push(cDist);
    }
    if (b.address) {
      metaParts.push(esc(b.address));
    } else if (b.lat != null && b.lon != null) {
      metaParts.push("Pinned on map");
    }
    if (b.phone) {
      metaParts.push(esc(b.phone));
    }
    var metaLine;
    if (metaParts.length) {
      metaLine = metaParts.join(" · ");
    } else if (occs) {
      metaLine = "<span>LMIA roles: " + esc(occs) + "</span>";
    } else {
      metaLine = "<span>No street address listed</span>";
    }
    return '<div class="' + cls + '" role="listitem" tabindex="0" data-id="' + esc(b.id) + '">' +
      '<div class="biz-card-head">' +
        '<div class="biz-card-name">' + esc(b.name) + "</div>" +
        categoryBadge(b) +
      "</div>" +
      '<div class="biz-card-meta">' + metaLine + "</div>" +
      '<div class="biz-card-badges">' +
        closedBadge(b, true) +
        jtmBadge(b, true) +
        (b.ward ? '<span class="biz-pill biz-badge-ward">' + esc(b.ward) + "</span>" : "") +
        (b.neighbourhood ? '<span class="biz-pill biz-badge-nbhd">' + esc(b.neighbourhood) + "</span>" : "") +
        rcipBadge(b, true) +
        lmiaBadge(b, true) +
        visibleSources(b).map(function (s) { return sourceBadge(b, s, true); }).join("") +
        (safeHref(b.website) ? '<a class="biz-pill biz-badge-web" href="' + esc(safeHref(b.website)) + '" target="_blank" rel="noopener" data-stop-card="1">web</a>' : "") +
      "</div>" +
    "</div>";
  }

  var listEl = document.getElementById("biz-list");
  var statsEl = document.getElementById("biz-stats");
  var qEl = document.getElementById("biz-q");
  var resetEl = document.getElementById("biz-reset");

  var catBarEl = document.getElementById("biz-cat-bar");
  var allSubsBtn = document.getElementById("biz-toggle-all-subs");
  var allSubsGrid = catBarEl ? catBarEl.querySelector(".biz-cat-panel-grid--allsubs") : null;
  var allBtn = document.getElementById("biz-cat-all");
  var programBtns = catBarEl ? Array.prototype.slice.call(catBarEl.querySelectorAll(".biz-toggle-chip[data-program]")) : [];
  var jtmBtn = document.getElementById("biz-toggle-jtm");
  var lmiaBarEl = document.getElementById("biz-lmia-bar");
  var groupBtns = catBarEl ? Array.prototype.slice.call(catBarEl.querySelectorAll(".biz-cat-cell[data-group]")) : [];
  var groupAllBtns = catBarEl ? Array.prototype.slice.call(catBarEl.querySelectorAll(".biz-cat-panel-all[data-group-all]")) : [];
  var subcatBtns = catBarEl ? Array.prototype.slice.call(catBarEl.querySelectorAll(".biz-cat-row-btn[data-cat]")) : [];
  var catGridEl = document.getElementById("biz-cat-grid");
  var drawerEl = document.getElementById("biz-cat-drawer");
  var groupPanels = catBarEl ? Array.prototype.slice.call(catBarEl.querySelectorAll(".biz-cat-panel[data-panel-group]")) : [];

  function matchesProgram(b, prog) {
    if (!prog) return true;
    if (prog === "rcip") return !!b.rcip_status;
    if (prog === "lmia") return !!b.lmia;
    return true;
  }

  function setFilterSelection(groupSlug, catKey, silent) {
    state.group = groupSlug || "";
    state.cat = state.group ? (catKey || "") : "";
    if (state.group !== "dining") state.justthemenu = false;
    var activePanel = state.allSubs ? "__all_subs__" : state.group;

    if (catBarEl) catBarEl.classList.toggle("has-selection", state.group !== "" || state.cat !== "");
    if (catGridEl) catGridEl.hidden = state.allSubs;
    if (drawerEl) {
      drawerEl.hidden = !activePanel;
      drawerEl.classList.toggle("is-replacing-grid", state.allSubs);
    }
    if (lmiaBarEl) lmiaBarEl.hidden = state.program !== "lmia";

    if (allSubsBtn) {
      allSubsBtn.classList.toggle("active", state.allSubs);
      allSubsBtn.setAttribute("aria-pressed", state.allSubs ? "true" : "false");
      allSubsBtn.setAttribute("aria-expanded", state.allSubs ? "true" : "false");
    }

    groupPanels.forEach(function (panel) {
      var pg = panel.getAttribute("data-panel-group") || "";
      var show = activePanel !== "" && pg === activePanel;
      panel.hidden = !show;
      var grid = panel.querySelector(".biz-cat-panel-grid");
      if (grid) grid.classList.toggle("has-cat-selection", show && state.cat !== "");
    });

    if (allBtn) {
      var isAllActive = state.program === "" && !state.justthemenu && state.group === "" && state.cat === "";
      allBtn.classList.toggle("active", isAllActive);
      allBtn.setAttribute("aria-pressed", isAllActive ? "true" : "false");
    }

    programBtns.forEach(function (pbtn) {
      var prog = pbtn.getAttribute("data-program") || "";
      var isOn = prog !== "" && prog === state.program;
      pbtn.classList.toggle("active", isOn);
      pbtn.setAttribute("aria-pressed", isOn ? "true" : "false");
    });

    if (jtmBtn) {
      jtmBtn.classList.toggle("active", state.justthemenu);
      jtmBtn.setAttribute("aria-pressed", state.justthemenu ? "true" : "false");
    }

    groupBtns.forEach(function (btn) {
      var g = btn.getAttribute("data-group") || "";
      var isSelected = g !== "" && g === state.group;
      btn.classList.toggle("active", isSelected);
      btn.setAttribute("aria-pressed", isSelected ? "true" : "false");
      btn.setAttribute("aria-expanded", (activePanel === g) ? "true" : "false");
    });

    groupAllBtns.forEach(function (abtn) {
      var ag = abtn.getAttribute("data-group-all") || "";
      var isGroupAll = ag === "__all_subs__"
        ? (state.allSubs && state.cat === "")
        : (ag === state.group && state.cat === "" && (ag !== "dining" || !state.justthemenu));
      abtn.classList.toggle("active", isGroupAll);
      abtn.setAttribute("aria-pressed", isGroupAll ? "true" : "false");
    });

    subcatBtns.forEach(function (sbtn) {
      var c = sbtn.getAttribute("data-cat") || "";
      var isActive = c !== "" && c === state.cat;
      sbtn.classList.toggle("active", isActive);
      sbtn.setAttribute("aria-pressed", isActive ? "true" : "false");
    });

    if (!silent) applyFilters(false);
  }

  if (catBarEl) {
    catBarEl.addEventListener("click", function (e) {
      var btn = e.target.closest("#biz-toggle-all-subs, [data-reset-all], [data-program], [data-toggle-jtm], [data-cat], [data-group-all], [data-group]");
      if (!btn) return;
      if (btn.id === "biz-toggle-all-subs") {
        state.allSubs = !state.allSubs;
        if (state.allSubs && state.cat === "") {
          setFilterSelection("", "", false);
        } else {
          setFilterSelection(state.group, state.cat, false);
        }
        return;
      }
      if (btn.hasAttribute("data-reset-all")) {
        state.program = "";
        state.justthemenu = false;
        state.allSubs = false;
        setFilterSelection("", "", false);
        return;
      }
      if (btn.hasAttribute("data-program")) {
        var prog = btn.getAttribute("data-program") || "";
        if (state.program === prog) {
          state.program = "";
          setFilterSelection(state.group, state.cat, false);
        } else {
          state.program = prog;
          if (state.group !== "" || state.cat !== "") {
            if (hasMatches(prog, state.group, state.cat, state.justthemenu)) {
              setFilterSelection(state.group, state.cat, false);
            } else if (state.justthemenu && hasMatches(prog, state.group, state.cat, false)) {
              state.justthemenu = false;
              setFilterSelection(state.group, state.cat, false);
            } else if (state.group !== "" && hasMatches(prog, state.group, "", false)) {
              state.justthemenu = false;
              setFilterSelection(state.group, "", false);
            } else {
              state.allSubs = false;
              state.justthemenu = false;
              setFilterSelection("", "", false);
            }
          } else {
            setFilterSelection("", "", false);
          }
        }
        return;
      }
      if (btn.hasAttribute("data-toggle-jtm")) {
        if (state.justthemenu) {
          state.justthemenu = false;
          setFilterSelection(state.group, state.cat, false);
        } else {
          state.justthemenu = true;
          if (state.cat !== "" && !hasMatches(state.program, "dining", state.cat, true)) {
            setFilterSelection("dining", "", false);
          } else {
            setFilterSelection("dining", state.cat, false);
          }
        }
        return;
      }
      if (btn.hasAttribute("data-cat")) {
        var catVal = btn.getAttribute("data-cat") || "";
        var parentGroup = btn.getAttribute("data-parent-group") || "";
        if (state.cat === catVal) {
          setFilterSelection(state.allSubs ? "" : parentGroup, "", false);
        } else {
          setFilterSelection(parentGroup || CATEGORY_GROUP[catVal] || "community", catVal, false);
        }
        return;
      }
      if (btn.hasAttribute("data-group-all")) {
        var ag = btn.getAttribute("data-group-all") || "";
        if (ag === "__all_subs__") {
          state.allSubs = true;
          setFilterSelection("", "", false);
        } else {
          if (ag === "dining") state.justthemenu = false;
          setFilterSelection(ag, "", false);
        }
        return;
      }
      var grpVal = btn.getAttribute("data-group") || "";
      state.allSubs = false;
      if (state.group === grpVal && state.cat === "") {
        setFilterSelection("", "", false);
      } else {
        setFilterSelection(grpVal, "", false);
      }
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
      var entry = markerMap.get(id);
      if (!entry) return;
      clearHoverClose();
      if (entry.cluster) {
        pinnedPopupId = entry.cluster.key;
        entry.marker._bizView = id;
        entry.marker.setPopupContent(popupHTML(entry.biz, entry.cluster));
        entry.marker.openPopup();
        centerPopupInView(entry.marker);
      } else {
        pinnedPopupId = id;
        entry.marker.openPopup();
        centerPopupInView(entry.marker);
      }
    };

    var reducedMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    var targetZoom = Math.max(map.getZoom(), 16);

    if (map.getZoom() === targetZoom && map.distance(map.getCenter(), [biz.lat, biz.lon]) < 2) {
      openPin();
      return;
    }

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

    // Zoomed in (or sparse filter) -> screen-pixel clustered pins
    var clusters = clusterMappable(mappable);
    for (var k = 0; k < clusters.length; k++) {
      (function (c) {
        if (c.items.length === 1) {
          var b = c.items[0];
          var fill;
          if (b.closed) fill = colors.closed;
          else if (state.program === "lmia" && b.lmia) fill = colors.lmia;
          else if (state.program === "rcip" && b.rcip_status) fill = colors.rcip;
          else if (state.justthemenu && hasJTM(b)) fill = colors.jtm;
          else fill = b.lmia ? colors.lmia : (b.rcip_status ? colors.rcip : colors.base);
          var m = L.circleMarker([b.lat, b.lon], {
            radius: 5,
            fillColor: fill,
            color: colors.stroke,
            weight: 1.2,
            fillOpacity: 0.9
          }).bindPopup(popupHTML(b), { autoPan: false, maxWidth: 310 }).addTo(markerLayer);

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
            if (!m.isPopupOpen()) m.openPopup();
            centerPopupInView(m);
          });
          markerMap.set(b.id, { marker: m, cluster: null, biz: b });
          return;
        }

        var hasLmia = false;
        var hasRcip = false;
        var hasJtm = false;
        for (var ci = 0; ci < c.items.length; ci++) {
          if (c.items[ci].lmia) hasLmia = true;
          if (c.items[ci].rcip_status) hasRcip = true;
          if (hasJTM(c.items[ci])) hasJtm = true;
        }
        var tone;
        if (state.program === "lmia" && hasLmia) tone = "lmia";
        else if (state.program === "rcip" && hasRcip) tone = "rcip";
        else if (state.justthemenu && hasJtm) tone = "jtm";
        else if (hasLmia) tone = "lmia";
        else if (hasRcip) tone = "rcip";
        else tone = "base";

        var count = c.items.length;
        var w = 20;
        var h = 20;
        var sizeCls = "";
        if (count >= 100) {
          w = 28;
          h = 20;
          sizeCls = " is-lg";
        } else if (count >= 10) {
          w = 22;
          h = 22;
          sizeCls = " is-md";
        }

        var cm = L.marker([c.lat, c.lon], {
          icon: L.divIcon({
            className: "biz-cluster-marker",
            html: '<span class="biz-cluster-dot biz-cluster-dot--' + tone + sizeCls + '">' + count + "</span>",
            iconSize: [w, h],
            iconAnchor: [w / 2, h / 2]
          }),
          zIndexOffset: 200
        }).bindPopup(clusterPopupHTML(c), { autoPan: false, maxWidth: 320 }).addTo(markerLayer);
        cm._bizCluster = c;
        cm._bizView = "list";

        cm.on("mouseover", function () {
          clearHoverClose();
          if (pinnedPopupId !== c.key) {
            pinnedPopupId = null;
            if (cm._bizView !== "list") {
              cm._bizView = "list";
              cm.setPopupContent(clusterPopupHTML(c));
            }
            cm.openPopup();
          }
        });
        cm.on("mouseout", function () {
          if (pinnedPopupId !== c.key) {
            scheduleHoverClose(cm);
          }
        });
        cm.on("click", function () {
          pinnedPopupId = c.key;
          clearHoverClose();
          if (!cm.isPopupOpen()) {
            if (cm._bizView !== "list") {
              cm._bizView = "list";
              cm.setPopupContent(clusterPopupHTML(c));
            }
            cm.openPopup();
          }
          centerPopupInView(cm);
        });

        for (var cj = 0; cj < c.items.length; cj++) {
          markerMap.set(c.items[cj].id, { marker: cm, cluster: c, biz: c.items[cj] });
        }
      })(clusters[k]);
    }
  }

  function matchesCategory(b, group, cat) {
    if (!group && !cat) return true;
    if (cat) return b.category === cat;
    return (CATEGORY_GROUP[b.category] || "community") === group;
  }

  function hasMatches(prog, grp, cat, jtm) {
    for (var i = 0; i < lastSearchBounds.length; i++) {
      var b = lastSearchBounds[i];
      if (!matchesProgram(b, prog)) continue;
      if (!matchesCategory(b, grp, cat)) continue;
      if (jtm && !hasJTM(b)) continue;
      return true;
    }
    return false;
  }

  function updateFilterCounts(baseSearchBounds, baseForProgram) {
    if (allBtn) {
      var allCountEl = allBtn.querySelector(".biz-cat-count");
      if (allCountEl) allCountEl.textContent = baseSearchBounds.length.toLocaleString();
    }

    programBtns.forEach(function (pbtn) {
      var prog = pbtn.getAttribute("data-program") || "";
      var n = 0;
      for (var i = 0; i < baseSearchBounds.length; i++) {
        if (matchesProgram(baseSearchBounds[i], prog)) n++;
      }
      var countEl = pbtn.querySelector(".biz-cat-count");
      if (countEl) countEl.textContent = n.toLocaleString();
      pbtn.classList.toggle("is-empty", n === 0 && state.program !== prog);
    });

    var catCounts = {};
    var diningJtmCatCounts = {};
    var diningJtmTotal = 0;
    var groupCounts = {};
    for (var j = 0; j < baseForProgram.length; j++) {
      var b = baseForProgram[j];
      if (b.category) {
        catCounts[b.category] = (catCounts[b.category] || 0) + 1;
        var gSlug = CATEGORY_GROUP[b.category] || "community";
        groupCounts[gSlug] = (groupCounts[gSlug] || 0) + 1;
        if (gSlug === "dining" && hasJTM(b)) {
          diningJtmTotal++;
          diningJtmCatCounts[b.category] = (diningJtmCatCounts[b.category] || 0) + 1;
        }
      }
    }

    if (jtmBtn) {
      var jtmCountEl = jtmBtn.querySelector(".biz-cat-count");
      if (jtmCountEl) jtmCountEl.textContent = diningJtmTotal.toLocaleString();
      jtmBtn.classList.toggle("is-empty", diningJtmTotal === 0 && !state.justthemenu);
    }

    groupBtns.forEach(function (btn) {
      var val = btn.getAttribute("data-group") || "";
      var n = groupCounts[val] || 0;
      var countEl = btn.querySelector(".biz-cat-count");
      if (countEl) countEl.textContent = n.toLocaleString();
      btn.classList.toggle("is-empty", n === 0 && !btn.classList.contains("active"));
    });

    groupAllBtns.forEach(function (abtn) {
      var val = abtn.getAttribute("data-group-all") || "";
      var n = val === "__all_subs__" ? baseForProgram.length : (groupCounts[val] || 0);
      var countEl = abtn.querySelector(".biz-cat-count");
      if (countEl) countEl.textContent = n.toLocaleString();
    });

    var isNarrowed = state.program !== "" || state.justthemenu || qEl.value.trim() !== "" || state.bounds;
    subcatBtns.forEach(function (sbtn) {
      var cVal = sbtn.getAttribute("data-cat") || "";
      var isInAllSubs = !!(allSubsGrid && allSubsGrid.contains(sbtn));
      var isDiningJtm = !isInAllSubs && state.justthemenu && sbtn.getAttribute("data-parent-group") === "dining";
      var sn = isDiningJtm ? (diningJtmCatCounts[cVal] || 0) : (catCounts[cVal] || 0);
      var sCountEl = sbtn.querySelector(".biz-cat-count");
      if (sCountEl) sCountEl.textContent = sn.toLocaleString();
      var isEmpty = cVal !== "" && sn === 0 && !sbtn.classList.contains("active");
      sbtn.classList.toggle("is-empty", isEmpty);
      sbtn.hidden = isNarrowed && isEmpty;
    });

    if (allSubsBtn) {
      var nonEmptyCats = 0;
      for (var ck in catCounts) {
        if (Object.prototype.hasOwnProperty.call(catCounts, ck) && catCounts[ck] > 0) nonEmptyCats++;
      }
      var allSubsCountEl = allSubsBtn.querySelector(".biz-cat-count");
      if (allSubsCountEl) allSubsCountEl.textContent = nonEmptyCats.toLocaleString();
    }
  }

  function applyFilters(fromMapMove) {
    var q = qEl.value.trim().toLowerCase();
    var qDigits = q.replace(/\D/g, "");
    if (qDigits.length === 11 && qDigits.charAt(0) === "1") qDigits = qDigits.slice(1);
    var isPhoneQuery = qDigits.length >= 3 && /^[\d\s().+-]+$/.test(q);
    var group = state.group;
    var cat = state.cat;
    var bounds = state.bounds ? map.getBounds() : null;

    var baseSearchBounds = [];
    var baseForProgram = [];
    filtered = [];

    for (var i = 0; i < allData.length; i++) {
      var b = allData[i];
      if (q) {
        var grpTerms = GROUP_LABELS[CATEGORY_GROUP[b.category] || "community"] || "";
        var jtmTerms = hasJTM(b) ? " justthemenu just the menu menu" : "";
        var hay = (b.name + " " + (b.address || "") + " " + (b.category || "") + " " + grpTerms + jtmTerms + (b.closed ? " closed " + (b.closed_note || "") : "") + " " + (b.subcategory || "") + " " + (b.phone || "") + " " + (b.neighbourhood || "")).toLowerCase();
        var textMatch = hay.indexOf(q) !== -1;
        var phoneMatch = isPhoneQuery && b.phone && b.phone.replace(/\D/g, "").indexOf(qDigits) !== -1;
        if (!textMatch && !phoneMatch) continue;
      }
      if (bounds) {
        if (b.lat == null || b.lon == null) continue;
        if (!bounds.contains([b.lat, b.lon])) continue;
      }

      baseSearchBounds.push(b);
      if (!matchesProgram(b, state.program)) continue;

      baseForProgram.push(b);
      if (matchesCategory(b, group, cat) && (!state.justthemenu || hasJTM(b))) filtered.push(b);
    }

    if (state.nearMe && userLatLng) {
      var uLat = userLatLng.lat;
      var uLon = userLatLng.lng;
      filtered.sort(function (a, b) {
        var aHas = a.lat != null && a.lon != null;
        var bHas = b.lat != null && b.lon != null;
        if (aHas && bHas) return distanceKm(uLat, uLon, a.lat, a.lon) - distanceKm(uLat, uLon, b.lat, b.lon);
        if (aHas) return -1;
        if (bHas) return 1;
        return 0;
      });
    }

    lastSearchBounds = baseSearchBounds;
    updateFilterCounts(baseSearchBounds, baseForProgram);
    syncURL();

    if (!fromMapMove) {
      drawMarkers();
    }
    statsEl.innerHTML = "Showing <strong>" + filtered.length.toLocaleString() + "</strong> / " + allData.length.toLocaleString();
    resetList();
  }

  function syncURL() {
    if (!window.history || !window.history.replaceState || typeof URLSearchParams === "undefined") return;
    try {
      var params = new URLSearchParams();
      var qVal = qEl.value.trim();
      if (qVal) params.set("q", qVal);
      if (state.program) params.set("program", state.program);
      if (state.group) params.set("group", state.group);
      if (state.cat) params.set("cat", state.cat);
      if (state.justthemenu && state.group === "dining") params.set("jtm", "1");
      if (state.allSubs) params.set("allsubs", "1");
      var qs = params.toString();
      var target = qs ? (window.location.pathname + "?" + qs) : window.location.pathname;
      window.history.replaceState(null, "", target);
    } catch (e) { /* ignore storage/history errors in restricted contexts */ }
  }

  function readInitialURL() {
    if (typeof URLSearchParams === "undefined") return;
    try {
      var params = new URLSearchParams(window.location.search);
      var qVal = params.get("q");
      if (qVal) qEl.value = qVal;
      var prog = params.get("program");
      if (prog === "rcip" || prog === "lmia") state.program = prog;
      var catVal = params.get("cat") || "";
      var grpVal = params.get("group") || "";
      if (catVal && !CATEGORY_META[catVal]) catVal = "";
      if (grpVal && !GROUP_LABELS[grpVal]) grpVal = "";
      if (catVal && !grpVal) grpVal = CATEGORY_GROUP[catVal] || "";
      if (grpVal) state.group = grpVal;
      if (catVal) state.cat = catVal;
      if (params.get("jtm") === "1" && state.group === "dining") state.justthemenu = true;
      if (params.get("allsubs") === "1") state.allSubs = true;
      setFilterSelection(state.group, state.cat, true);
    } catch (e) { /* ignore malformed URL params */ }
  }

  var locateBtn = document.getElementById("biz-toggle-locate");
  var locateErrEl = document.getElementById("biz-locate-err");

  function showLocateErr(msg) {
    if (!locateErrEl) return;
    locateErrEl.textContent = msg;
    locateErrEl.hidden = false;
    clearTimeout(locateErrTimer);
    locateErrTimer = setTimeout(function () {
      locateErrEl.hidden = true;
      locateErrEl.textContent = "";
    }, 4500);
  }

  function pulseLocationDot() {
    if (!locationMarker) return;
    var el = locationMarker.getElement();
    var dot = el ? el.querySelector(".location-dot") : null;
    if (!dot) return;
    dot.classList.remove("locate-pulse-fade");
    dot.classList.add("locate-pulse");
    setTimeout(function () { dot.classList.add("locate-pulse-fade"); }, 50);
    setTimeout(function () { dot.classList.remove("locate-pulse", "locate-pulse-fade"); }, 1600);
  }

  function applyLocation(lat, lon, accuracy) {
    userLatLng = L.latLng(lat, lon);
    if (locationMarker) {
      locationMarker.setLatLng(userLatLng);
      locationCircle.setLatLng(userLatLng);
      locationCircle.setRadius(accuracy);
    } else {
      var locColor = window.ThemeColors().statusInfo;
      locationCircle = L.circle(userLatLng, {
        radius: accuracy,
        color: locColor,
        fillColor: locColor,
        fillOpacity: 0.08,
        weight: 1,
        interactive: false
      }).addTo(map);
      locationMarker = L.marker(userLatLng, {
        icon: L.divIcon({
          html: '<span class="location-dot" role="img" aria-label="Your location"></span>',
          className: "location-marker no-chrome",
          iconSize: [18, 18],
          iconAnchor: [9, 9]
        }),
        interactive: false,
        zIndexOffset: 1000
      }).addTo(map);
    }
    state.nearMe = true;
    if (locateBtn) {
      locateBtn.classList.add("active");
      locateBtn.setAttribute("aria-pressed", "true");
    }
    map.setView(userLatLng, Math.max(map.getZoom(), GRID_MAX_ZOOM + 1), { animate: true });
    pulseLocationDot();
    applyFilters(false);
  }

  if (locateBtn) {
    locateBtn.addEventListener("click", function () {
      if (state.nearMe) {
        state.nearMe = false;
        locateBtn.classList.remove("active");
        locateBtn.setAttribute("aria-pressed", "false");
        applyFilters(false);
        return;
      }
      if (userLatLng) {
        state.nearMe = true;
        locateBtn.classList.add("active");
        locateBtn.setAttribute("aria-pressed", "true");
        map.setView(userLatLng, Math.max(map.getZoom(), GRID_MAX_ZOOM + 1), { animate: true });
        pulseLocationDot();
        applyFilters(false);
        return;
      }
      if (!navigator.geolocation) {
        showLocateErr("Geolocation not supported");
        return;
      }
      locateBtn.classList.add("locate-btn-loading");
      var safetyTimer = setTimeout(function () {
        locateBtn.classList.remove("locate-btn-loading");
      }, 12000);
      navigator.geolocation.getCurrentPosition(
        function (pos) {
          clearTimeout(safetyTimer);
          locateBtn.classList.remove("locate-btn-loading");
          applyLocation(pos.coords.latitude, pos.coords.longitude, pos.coords.accuracy);
        },
        function (err) {
          clearTimeout(safetyTimer);
          locateBtn.classList.remove("locate-btn-loading");
          var msg = "Unable to get location";
          if (err.code === 1) msg = "Location permission denied";
          else if (err.code === 2) msg = "Location unavailable";
          else if (err.code === 3) msg = "Location request timed out";
          showLocateErr(msg);
        },
        { enableHighAccuracy: false, timeout: 10000, maximumAge: 60000 }
      );
    });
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
    state.program = "";
    state.justthemenu = false;
    state.allSubs = false;
    state.nearMe = false;
    userLatLng = null;
    if (locationMarker) {
      map.removeLayer(locationMarker);
      locationMarker = null;
    }
    if (locationCircle) {
      map.removeLayer(locationCircle);
      locationCircle = null;
    }
    if (locateBtn) {
      locateBtn.classList.remove("active", "locate-btn-loading");
      locateBtn.setAttribute("aria-pressed", "false");
    }
    setFilterSelection("", "", true);
    state.bounds = false;
    var boundsBtn = document.getElementById("biz-toggle-bounds");
    if (boundsBtn) {
      boundsBtn.classList.remove("active");
      boundsBtn.setAttribute("aria-pressed", "false");
    }
    map.setView([48.406, -89.26], 12);
    applyFilters(false);
  });

  map.on("popupopen", function (e) {
    var el = e.popup && e.popup.getElement();
    if (!el) return;
    el._bizActivePopup = e.popup;

    if (!el._bizHoverBound) {
      el._bizHoverBound = true;
      el.addEventListener("mouseenter", clearHoverClose);
      el.addEventListener("mouseleave", function () {
        if (!pinnedPopupId && el._bizActivePopup) {
          scheduleHoverClose(el._bizActivePopup._source);
        }
      });
    }

    if (!el._bizClusterClickBound) {
      el._bizClusterClickBound = true;
      L.DomEvent.disableScrollPropagation(el);
      L.DomEvent.disableClickPropagation(el);
      el.addEventListener("click", function (ev) {
        var activePopup = el._bizActivePopup;
        var src = activePopup && activePopup._source;
        if (!src || !src._bizCluster) return;

        var itemBtn = ev.target.closest("[data-cluster-biz-id]");
        if (itemBtn) {
          ev.stopPropagation();
          ev.preventDefault();
          var bizId = itemBtn.getAttribute("data-cluster-biz-id");
          var found = null;
          for (var i = 0; i < src._bizCluster.items.length; i++) {
            if (src._bizCluster.items[i].id === bizId) {
              found = src._bizCluster.items[i];
              break;
            }
          }
          if (!found) return;
          pinnedPopupId = src._bizCluster.key;
          clearHoverClose();
          selectedId = found.id;
          var prevCard = listEl.querySelector(".biz-card.is-selected");
          if (prevCard) prevCard.classList.remove("is-selected");
          var currCard = listEl.querySelector('.biz-card[data-id="' + CSS.escape(found.id) + '"]');
          if (currCard) currCard.classList.add("is-selected");
          src._bizView = found.id;
          activePopup.setContent(popupHTML(found, src._bizCluster));
          centerPopupInView(src);
          return;
        }

        var backBtn = ev.target.closest("[data-cluster-back]");
        if (backBtn) {
          ev.stopPropagation();
          ev.preventDefault();
          pinnedPopupId = src._bizCluster.key;
          clearHoverClose();
          src._bizView = "list";
          activePopup.setContent(clusterPopupHTML(src._bizCluster));
          centerPopupInView(src);
          return;
        }

        var zoomBtn = ev.target.closest("[data-cluster-zoom]");
        if (zoomBtn) {
          ev.stopPropagation();
          ev.preventDefault();
          var target = [src._bizCluster.lat, src._bizCluster.lon];
          var nextZoom = Math.min(map.getZoom() + 2, 19);
          var reducedMotion = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
          map.closePopup();
          map.setView(target, nextZoom, { animate: !reducedMotion });
        }
      });
    }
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

  // React to Citizen's live theme switcher (ThunderMapTiles handles tile swap)
  window.addEventListener("theme-changed", function () {
    if (locationCircle) {
      var lc = window.ThemeColors().statusInfo;
      locationCircle.setStyle({ color: lc, fillColor: lc });
    }
    if (allData.length) drawMarkers();
  });

  readInitialURL();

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
