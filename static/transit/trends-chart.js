// Route comparison chart and KPI card interaction.
(function () {
  'use strict';
  const tc = ThemeColors();

  const KPI_LABELS = {
    otp: 'On-Time Performance',
    cancel: 'Cancellation Rate',
    cv: 'Bus Spacing',
    notice: 'Cancel Notice',
    ewt: 'Excess Wait Time',
    wait: 'Worst-Stop Wait'
  };

  function readRouteColors() {
    return (window.RouteMeta && window.RouteMeta.colors) || {};
  }
  function readRouteMetaById() {
    return (window.RouteMeta && window.RouteMeta.byId) || {};
  }

  // Read active KPI from server-rendered data attribute, default to 'otp'.
  let reportKPI = (function() {
    const grid = document.querySelector('.kpi-grid[data-active-kpi]');
    return grid ? grid.getAttribute('data-active-kpi') : 'otp';
  })();

  function init() {
    initReportCardChart();
    initRouteCompareChart();
    initLongTermTrend();
  }

  // ==========================================================================
  // KPI CARD SELECTION
  // ==========================================================================

  function initReportCardChart() {
    const cards = document.querySelectorAll('.kpi-card[data-kpi]');
    for (let i = 0; i < cards.length; i++) {
      cards[i].addEventListener('keydown', function(e) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); selectReportKPI(e.currentTarget.getAttribute('data-kpi')); } });
      cards[i].addEventListener('click', function (e) {
        const kpi = e.currentTarget.getAttribute('data-kpi');
        if (kpi) selectReportKPI(kpi);
      });
    }
  }

  function selectReportKPI(kpi) {
    reportKPI = kpi;

    const cards = document.querySelectorAll('.kpi-card[data-kpi]');
    for (let i = 0; i < cards.length; i++) {
      cards[i].setAttribute('aria-pressed', String(cards[i].getAttribute('data-kpi') === kpi));
      if (cards[i].getAttribute('data-kpi') === kpi) {
        cards[i].classList.add('kpi-active');
      } else {
        cards[i].classList.remove('kpi-active');
      }
    }

    if (window.updateRouteCompare) window.updateRouteCompare(kpi);
    if (window.updateMetricTrend) window.updateMetricTrend();
  }

  // ==========================================================================
  // ROUTE COMPARISON BAR CHART
  //
  // Reads embedded chunk data via window.transitChunks.loadChunks() and
  // aggregates per route in the browser. No fetch — the data is on the
  // page from first paint.
  // ==========================================================================

  function buildRouteCompareData() {
    if (!window.transitChunks) return [];
    const chunks = window.transitChunks.loadChunks();
    const routeMeta = readRouteMetaById();

    const grouped = window.transitChunks.groupByRoute(chunks);
    const out = [];
    grouped.forEach(function(routeChunks, routeID) {
      const meta = routeMeta[routeID] || { short_name: routeID };
      out.push({
        route_id: routeID,
        short_name: meta.short_name || routeID,
        otp:    window.transitChunks.kpi(routeChunks, 'otp',    ''),
        cancel: window.transitChunks.kpi(routeChunks, 'cancel', ''),
        ewt:    window.transitChunks.kpi(routeChunks, 'ewt',    ''),
        cv:     window.transitChunks.kpi(routeChunks, 'cv',     ''),
      });
    });
    return out;
  }

  function initRouteCompareChart() {
    const container = document.getElementById('route-compare-chart');
    if (!container) return;
    const routeColors = readRouteColors();

    const routes = buildRouteCompareData();
    if (!routes.length) return;

    const KPI_TO_COMPARE = { otp: 'otp', cancel: 'cancel', cv: 'cv', ewt: 'ewt', notice: 'cancel', wait: 'ewt' };
    let currentMetric = KPI_TO_COMPARE[reportKPI] || 'otp';

    const COMPARE_METRICS = {
      otp:    { key: 'otp',    label: 'On-Time %',         unit: '%',    lower: false, fmt: function(v) { return v.toFixed(1); } },
      cancel: { key: 'cancel', label: 'Cancellation Rate', unit: '%',    lower: true,  fmt: function(v) { return v.toFixed(1); } },
      cv:     { key: 'cv',     label: 'Bus Spacing', unit: '',    lower: true,  fmt: function(v) { return v.toFixed(2); } },
      ewt:    { key: 'ewt',    label: 'Excess Wait Time (min)',  unit: '',     lower: true,  fmt: function(v) { return v.toFixed(1); } },
    };

    const sorted = routes.slice().sort(function (a, b) {
      const an = parseInt(a.short_name, 10) || 999;
      const bn = parseInt(b.short_name, 10) || 999;
      return an - bn || a.short_name.localeCompare(b.short_name);
    });

    function buildDOM() {
      const esc = window.escapeHtml;
      let html = '<div class="rc-label"></div>';
      html += '<div class="rc-cols">';
      for (let j = 0; j < sorted.length; j++) {
        const r = sorted[j];
        const color = routeColors[r.route_id] || routeColors[r.short_name] || tc.statusMuted;
        html += '<div class="rc-col">';
        html += '<span class="rc-val"></span>';
        html += '<div class="rc-col-track"><span class="rc-zero"></span><div class="rc-col-bar" style="height:0;background:' + esc(color) + ';color:' + esc(color) + '"></div></div>';
        html += '<span class="rc-badge" style="color:' + esc(color) + '">' + esc(r.short_name) + '</span>';
        html += '</div>';
      }
      html += '</div>';
      container.innerHTML = html;
    }

    function updateBars() {
      const m = COMPARE_METRICS[currentMetric];
      if (!m) return;

      let maxVal = 0, minVal = 0;
      for (let i = 0; i < sorted.length; i++) {
        if (sorted[i][m.key] > maxVal) maxVal = sorted[i][m.key];
        if (sorted[i][m.key] < minVal) minVal = sorted[i][m.key];
      }
      if (maxVal === minVal) maxVal = minVal + 1;
      const span = maxVal - minVal, zero = -minVal / span * 100;

      const labelEl = container.querySelector('.rc-label');
      if (labelEl) labelEl.textContent = m.label + (m.lower ? ' \u2014 lower is better' : ' \u2014 higher is better');

      const bars = container.querySelectorAll('.rc-col-bar');
      const vals = container.querySelectorAll('.rc-val');
      for (let k = 0; k < sorted.length; k++) {
        const val = sorted[k][m.key];
        const pct = val == null ? 0 : Math.abs(val) / span * 100;
        if (bars[k]) bars[k].style.bottom = (val < 0 ? (val-minVal)/span*100 : zero) + '%';
        const baseline = container.querySelectorAll('.rc-zero')[k];
        if (baseline) baseline.style.bottom = zero + '%';
        if (bars[k]) bars[k].style.height = pct.toFixed(0) + '%';
        if (vals[k]) vals[k].textContent = val == null ? '—' : m.fmt(val) + m.unit;
        if (bars[k]) bars[k].setAttribute('aria-label', val == null ? 'Insufficient observations' : m.fmt(val) + m.unit);
      }

      const titleEl = document.getElementById('route-compare-title');
      if (titleEl) titleEl.textContent = 'Route Comparison — ' + m.label;
    }

    // Build DOM, force layout, then animate to initial values
    buildDOM();
    requestAnimationFrame(function () { updateBars(); });

    window.updateRouteCompare = function (kpi) {
      const mapped = KPI_TO_COMPARE[kpi] || kpi;
      if (COMPARE_METRICS[mapped]) {
        currentMetric = mapped;
        updateBars();
      }
    };
  }

  // ==========================================================================
  // LONG-TERM TREND (follows the selected KPI)
  // ==========================================================================

  // D3 draws the series; aggregation lives in chunks.js and is tested against Go.
  function initLongTermTrend() {
    const container = document.getElementById('metrics-trend-chart');
    const el = document.getElementById('transit-trend-chunks');
    if (!container || !el || !window.transitChunks || !window.d3) return;
    let chunks;
    try { chunks = JSON.parse(el.textContent || '[]') || []; } catch (_e) { return; }
    const helpers = window.transitChunks;
    const routeSelect = document.getElementById('trend-route');
    const names = readRouteMetaById();
    if (routeSelect) Array.from(helpers.groupByRoute(chunks).keys()).sort(function(a,b) { return a.localeCompare(b, undefined, {numeric: true}); }).forEach(function(id) {
      const option = document.createElement('option'); option.value = id;
      option.textContent = 'Route ' + ((names[id] || {}).short_name || id); routeSelect.appendChild(option);
    });
    const dates = chunks.map(function(c) { return c.date; }).sort();
    function display(value) { return value == null ? 'No reading' : helpers.format(value, reportKPI) + (reportKPI === 'otp' || reportKPI === 'cancel' ? '%' : reportKPI === 'ewt' ? ' min' : ''); }
    function render() {
      container.replaceChildren();
      const selectedRoute = container.dataset.route || (routeSelect ? routeSelect.value : '');
      const rows = chunks.filter(function(c) { return !selectedRoute || c.route_id === selectedRoute; });
      const title = document.getElementById('metrics-trend-title'); title.textContent = 'Trend — ' + KPI_LABELS[reportKPI];
      if (!dates.length) { container.textContent = 'No trend data is available yet.'; return; }
      const series = helpers.trendSeries(rows, reportKPI, container.dataset.historyFrom || dates[0], container.dataset.to || dates[dates.length - 1], '').filter(function(d) { return !container.dataset.from || d.date >= container.dataset.from; });
      const readings = series.flatMap(function(d) { return [d.daily, d.rolling]; }).filter(function(v) { return v != null; });
      if (!readings.length) { container.textContent = container.dataset.route ? 'Not enough data for this metric in the selected month.' : 'Not enough data for this selection. Try another route.'; return; }
      const width = Math.max(280, container.clientWidth || 720), height = 280, margin = {left: 48, right: 24, top: 18, bottom: 32};
      // Include the entire final day, so month shading also works for a single reading.
      const x = d3.scaleUtc().domain([series[0].at, d3.utcDay.offset(series[series.length - 1].at, 1)]).range([margin.left, width-margin.right]);
      const extent = d3.extent(readings), pad = (extent[1] - extent[0] || 1) * .12;
      const y = d3.scaleLinear().domain([Math.min(0, extent[0]-pad), Math.max(1, extent[1]+pad)]).nice().range([height-margin.bottom, margin.top]);
      if (reportKPI === 'otp') y.domain([0, 100]);
      if (reportKPI === 'cancel') {
        // Keep zero visible while fitting the displayed rates, including spikes.
        y.domain([0, Math.max(1, extent[1] * 1.12)]).nice(5);
        y.domain([0, Math.min(100, y.domain()[1])]);
      }
      const svg = d3.select(container).append('svg').attr('class', 'metrics-trend-svg').attr('viewBox', [0,0,width,height])
        .attr('role', 'group').attr('tabindex', 0)
        .attr('aria-label', KPI_LABELS[reportKPI] + ': daily readings and 30-day average. ' + (container.dataset.monthLabel ? container.dataset.monthLabel + ' is shaded. ' : '') + 'Use the left and right arrow keys to explore dates.');
      const monthStart = new Date(container.dataset.month + '-01T00:00:00Z');
      if (Number.isFinite(+monthStart)) {
        const left = Math.max(margin.left, x(monthStart));
        const right = Math.min(width - margin.right, x(d3.utcMonth.offset(monthStart, 1)));
        if (right > left) {
          svg.append('rect').attr('class', 'mt-selected-month')
            .attr('x', left).attr('y', margin.top).attr('width', right - left).attr('height', height - margin.top - margin.bottom);
          svg.append('line').attr('class', 'mt-month-boundary')
            .attr('x1', left).attr('x2', left).attr('y1', margin.top).attr('y2', height - margin.bottom);
        }
      }
      svg.append('g').attr('class','mt-axis').attr('transform','translate(0,'+(height-margin.bottom)+')').call(d3.axisBottom(x).ticks(width < 500 ? 4 : 7).tickFormat(d3.utcFormat('%b %d')).tickSizeOuter(0));
      const yAxis = d3.axisLeft(y).ticks(4).tickSizeOuter(0);
      if (reportKPI === 'otp' || reportKPI === 'cancel') yAxis.tickFormat(function(value) { return value + '%'; });
      if (reportKPI === 'ewt') yAxis.tickFormat(function(value) { return value + 'm'; });
      svg.append('g').attr('class','mt-axis').attr('transform','translate('+margin.left+',0)').call(yAxis);
      const line = d3.line().defined(function(d) { return d.daily != null; }).x(function(d) { return x(d.at); }).y(function(d) { return y(d.daily); });
      svg.append('path').datum(series).attr('class','mt-line mt-daily').attr('d',line);
      svg.selectAll('.mt-dot').data(series.filter(function(d) { return d.daily != null; })).join('circle').attr('class','mt-dot').attr('cx',function(d){return x(d.at);}).attr('cy',function(d){return y(d.daily);}).attr('r',1.7);
      line.defined(function(d) { return d.rolling != null; }).y(function(d) { return y(d.rolling); });
      svg.append('path').datum(series).attr('class','mt-line mt-line-average').attr('d',line);
      const focus = svg.append('line').attr('class','mt-focus').attr('y1',margin.top).attr('y2',height-margin.bottom).attr('visibility','hidden');
      const detail = document.createElement('div');
      detail.className = 'metrics-trend-tooltip';
      detail.setAttribute('role', 'status');
      detail.hidden = true;
      container.appendChild(detail);
      let selectedIndex = series.length - 1;
      function inspect(index) {
        selectedIndex = Math.max(0, Math.min(series.length - 1, index));
        const d = series[selectedIndex];
        focus.attr('x1', x(d.at)).attr('x2', x(d.at)).attr('visibility', 'visible');
        detail.replaceChildren();
        [d3.utcFormat('%b %-d, %Y')(d.at), 'Daily: ' + display(d.daily), '30-day average: ' + display(d.rolling)].forEach(function(text, i) {
          const line = document.createElement(i === 0 ? 'strong' : 'span');
          line.textContent = text;
          detail.appendChild(line);
        });
        detail.hidden = false;
        detail.style.left = Math.max(0, Math.min(container.clientWidth - detail.offsetWidth, x(d.at) / width * container.clientWidth - detail.offsetWidth / 2)) + 'px';
      }
      function dismiss() {
        detail.hidden = true;
        focus.attr('visibility', 'hidden');
      }
      svg.on('pointermove pointerdown', function(event) {
        const at = x.invert(d3.pointer(event, this)[0]);
        inspect(d3.bisector(function(d) { return d.at; }).center(series, at));
      });
      svg.on('pointerleave', function() { if (document.activeElement !== this) dismiss(); });
      svg.on('focus', function() { inspect(selectedIndex); }).on('blur', dismiss);
      svg.on('keydown', function(event) {
        if (event.key === 'Escape') { dismiss(); return; }
        if (!['ArrowLeft', 'ArrowRight', 'Home', 'End'].includes(event.key)) return;
        event.preventDefault();
        inspect(event.key === 'Home' ? 0 : event.key === 'End' ? series.length - 1 : selectedIndex + (event.key === 'ArrowLeft' ? -1 : 1));
      });
    }
    if (routeSelect) routeSelect.addEventListener('change', render);
    window.updateMetricTrend=render;
    let observedWidth=0;
    new ResizeObserver(function(entries){const width=Math.round(entries[0].contentRect.width);if(width!==observedWidth){observedWidth=width;render();}}).observe(container);
    render();
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
