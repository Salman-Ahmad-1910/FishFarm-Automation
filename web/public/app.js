'use strict';

(function () {
  var CFG = window.FISHFARM_CONFIG || {};
  var API = (CFG.apiBase || '') + '/api';
  var POLL_MS = CFG.pollMs || 4000;

  var state = {
    pressure: [],
    temperature: [],
    limits: [],
    limitsById: {},
    connected: false,
    everLoaded: false,
    lastUpdate: null,
    soundOn: false,
    hideNoData: true,
    alarmIds: null, // null until the first successful load
  };

  var audioCtx = null;

  // ---------- tiny helpers ----------
  function $(id) { return document.getElementById(id); }

  function el(tag, props, children) {
    var node = document.createElement(tag);
    if (props) {
      Object.keys(props).forEach(function (k) {
        if (k === 'class') node.className = props[k];
        else if (k === 'text') node.textContent = props[k];
        else node.setAttribute(k, props[k]);
      });
    }
    (children || []).forEach(function (c) {
      if (c == null) return;
      node.appendChild(typeof c === 'string' ? document.createTextNode(c) : c);
    });
    return node;
  }

  function num(v) { return v == null || isNaN(Number(v)) ? null : Number(v); }

  function fmt(v) {
    var n = num(v);
    return n == null ? '--' : n.toFixed(2);
  }

  function unitLabel(u) { return u === 'C' ? '°C' : u; }

  function prettyName(sensorId, type) {
    var m = /(\d+)$/.exec(sensorId || '');
    var base = type === 'pressure' ? 'Pressure' : 'Temperature';
    return m ? base + ' ' + m[1] : sensorId;
  }

  function ago(iso) {
    if (!iso) return 'never';
    var s = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 1000));
    if (s < 60) return s + 's ago';
    if (s < 3600) return Math.floor(s / 60) + 'm ago';
    if (s < 86400) return Math.floor(s / 3600) + 'h ago';
    return Math.floor(s / 86400) + 'd ago';
  }

  var STATUS_TEXT = {
    NORMAL: 'NORMAL',
    NOT_CONFIGURED: 'NO LIMITS SET',
    SENSOR_OFFLINE: 'OFFLINE',
    HIGH_PRESSURE: 'HIGH PRESSURE',
    LOW_PRESSURE: 'LOW PRESSURE',
    HIGH_TEMPERATURE: 'HIGH TEMP',
    LOW_TEMPERATURE: 'LOW TEMP',
  };

  // 'nodata' = never reported, 'alarm' = needs attention, 'ok' = fine
  function classify(item) {
    if (!item.last_seen) return 'nodata';
    if (item.alarm_status === 'NORMAL' || item.alarm_status === 'NOT_CONFIGURED') return 'ok';
    return 'alarm';
  }

  function alarmReason(item, type) {
    var unit = type === 'pressure' ? 'kPa' : '°C';
    var name = prettyName(item.sensor_id, type);
    switch (item.alarm_status) {
      case 'SENSOR_OFFLINE': return name + ': sensor offline, no data received (reading 0)';
      case 'HIGH_PRESSURE':
      case 'HIGH_TEMPERATURE': return name + ': ' + fmt(item.pressure_kpa != null ? item.pressure_kpa : item.temperature_c) + ' ' + unit + ' is above the upper limit';
      case 'LOW_PRESSURE':
      case 'LOW_TEMPERATURE': return name + ': ' + fmt(item.pressure_kpa != null ? item.pressure_kpa : item.temperature_c) + ' ' + unit + ' is below the lower limit';
      default: return name + ': ' + (item.alarm_status || 'alarm');
    }
  }

  // ---------- network ----------
  function fetchJson(url, options) {
    var ctrl = new AbortController();
    var timer = setTimeout(function () { ctrl.abort(); }, 8000);
    var opts = options || {};
    opts.signal = ctrl.signal;
    return fetch(url, opts).then(function (r) {
      clearTimeout(timer);
      return r.text().then(function (text) {
        var body = null;
        try { body = text ? JSON.parse(text) : null; } catch (e) { /* not json */ }
        if (!r.ok) {
          var msg = body && body.message ? body.message : 'Server returned ' + r.status;
          throw new Error(msg);
        }
        if (body == null) throw new Error('Invalid response from the server');
        return body;
      });
    }, function (err) {
      clearTimeout(timer);
      throw new Error(err && err.name === 'AbortError' ? 'Request timed out' : 'Unable to reach the server');
    });
  }

  function listOf(body) { return Array.isArray(body.data) ? body.data : []; }

  function poll() {
    return Promise.all([
      fetchJson(API + '/pressure/current'),
      fetchJson(API + '/temperature/current'),
      fetchJson(API + '/limits').catch(function () { return null; }), // limits are optional for display
    ]).then(function (res) {
      state.pressure = listOf(res[0]);
      state.temperature = listOf(res[1]);
      if (res[2]) {
        state.limits = listOf(res[2]);
        state.limitsById = {};
        state.limits.forEach(function (l) { state.limitsById[l.sensor_id] = l; });
      }
      state.connected = true;
      state.everLoaded = true;
      state.lastUpdate = new Date();
      state.error = null;
      checkAlarms();
    }).catch(function (err) {
      state.connected = false;
      state.error = err.message;
    }).then(render);
  }

  // ---------- alarm sound ----------
  function beep() {
    if (!state.soundOn || !audioCtx) return;
    try {
      [0, 0.35, 0.7].forEach(function (offset) {
        var osc = audioCtx.createOscillator();
        var gain = audioCtx.createGain();
        osc.type = 'square';
        osc.frequency.value = 880;
        gain.gain.value = 0.08;
        osc.connect(gain);
        gain.connect(audioCtx.destination);
        var t = audioCtx.currentTime + offset;
        osc.start(t);
        osc.stop(t + 0.22);
      });
    } catch (e) { /* ignore */ }
  }

  function allAlarmIds() {
    var ids = {};
    state.pressure.forEach(function (i) { if (classify(i) === 'alarm') ids[i.sensor_id] = true; });
    state.temperature.forEach(function (i) { if (classify(i) === 'alarm') ids[i.sensor_id] = true; });
    return ids;
  }

  function checkAlarms() {
    var now = allAlarmIds();
    var started = false;
    Object.keys(now).forEach(function (id) {
      if (state.alarmIds === null || !state.alarmIds[id]) started = true;
    });
    state.alarmIds = now;
    if (started) beep();
    var n = Object.keys(now).length;
    document.title = (n > 0 ? '(' + n + ') ' : '') + 'FishFarm Monitor';
  }

  // ---------- rendering ----------
  function visible(list) {
    return state.hideNoData ? list.filter(function (i) { return classify(i) !== 'nodata'; }) : list;
  }

  function tile(cls, number, label) {
    return el('div', { class: 'tile ' + cls }, [
      el('div', { class: 'num', text: String(number) }),
      el('div', { class: 'lbl', text: label }),
    ]);
  }

  function renderSummary(type, list) {
    var box = $('summary-' + type);
    var alarms = list.filter(function (i) { return classify(i) === 'alarm'; }).length;
    var ok = list.filter(function (i) { return classify(i) === 'ok'; }).length;
    var nodata = list.filter(function (i) { return classify(i) === 'nodata'; }).length;
    box.replaceChildren(
      tile('', list.length, 'Sensors'),
      tile('ok', ok, 'Normal'),
      tile(alarms > 0 ? 'alarm' : '', alarms, 'Active alarms'),
      tile('', nodata, 'No data yet')
    );
  }

  function renderAlarms(type, list) {
    var box = $('alarms-' + type);
    var active = list.filter(function (i) { return classify(i) === 'alarm'; });
    if (!active.length) { box.replaceChildren(); return; }
    var ul = el('ul');
    active.forEach(function (i) { ul.appendChild(el('li', { text: alarmReason(i, type) })); });
    box.replaceChildren(el('div', { class: 'alarm-box' }, [el('h3', { text: '⚠ Active alarms (' + active.length + ')' }), ul]));
  }

  function limitBar(value, lim) {
    var min = lim ? num(lim.min) : null;
    var max = lim ? num(lim.max) : null;
    var v = num(value);
    if (min == null || max == null || v == null) return null;
    var span = max - min;
    var lo = min - span * 0.5;
    var hi = max + span * 0.5;
    function pct(x) { return Math.max(0, Math.min(100, ((x - lo) / (hi - lo)) * 100)); }
    var band = el('div', { class: 'band' });
    band.style.left = pct(min) + '%';
    band.style.width = (pct(max) - pct(min)) + '%';
    var marker = el('div', { class: 'marker' });
    marker.style.left = pct(v) + '%';
    return el('div', { class: 'bar' }, [band, marker]);
  }

  function card(item, type) {
    var cls = classify(item);
    var lim = state.limitsById[item.sensor_id];
    var raw = type === 'pressure' ? item.pressure_kpa : item.temperature_c;
    var unit = type === 'pressure' ? 'kPa' : '°C';

    var badgeCls = cls;
    var badgeText = STATUS_TEXT[item.alarm_status] || item.alarm_status || '';
    if (cls === 'nodata') badgeText = 'NO DATA YET';
    if (item.alarm_status === 'NOT_CONFIGURED' && cls === 'ok') badgeCls = 'warn';

    var children = [
      el('div', { class: 'card-head' }, [
        el('div', { class: 'card-name', text: prettyName(item.sensor_id, type) }),
        el('span', { class: 'badge ' + badgeCls, text: badgeText }),
      ]),
      el('div', { class: 'value' }, [
        document.createTextNode(cls === 'nodata' ? '--' : fmt(raw)),
        el('span', { class: 'unit', text: unit }),
      ]),
    ];

    if (cls !== 'nodata') {
      var bar = limitBar(raw, lim);
      if (bar) children.push(bar);
    }

    if (lim && num(lim.min) != null && num(lim.max) != null) {
      children.push(el('div', { class: 'meta', text: 'Limits: ' + fmt(lim.min) + ' – ' + fmt(lim.max) + ' ' + unit + ' (' + lim.source + ')' }));
    } else {
      children.push(el('div', { class: 'meta', text: 'Limits: not set' }));
    }
    children.push(el('div', { class: 'meta', text: 'Last data: ' + ago(item.last_seen) }));

    if (item.alarm_status === 'SENSOR_OFFLINE' && cls === 'alarm') {
      children.push(el('div', { class: 'note', text: 'Sensor offline – no data received.' }));
    }

    return el('div', { class: 'card ' + cls }, children);
  }

  function renderCards(type, list) {
    var grid = $('grid-' + type);
    var shown = visible(list);
    if (!shown.length) {
      grid.replaceChildren(el('p', { class: 'hint', text: state.everLoaded
        ? 'No sensors to show. Untick "Hide sensors with no data yet" to see every sensor.'
        : 'Loading…' }));
      return;
    }
    grid.replaceChildren.apply(grid, shown.map(function (i) { return card(i, type); }));
  }

  function renderLimits() {
    var box = $('limitsList');
    if (!state.limits.length) {
      box.replaceChildren(el('p', { class: 'hint', text: state.everLoaded ? 'No limits data available.' : 'Loading…' }));
      return;
    }
    var groups = [['pressure', 'Pressure sensors'], ['temperature', 'Temperature sensors']];
    var nodes = groups.map(function (g) {
      var rows = state.limits.filter(function (l) { return l.sensor_type === g[0]; });
      var tbody = el('tbody');
      rows.forEach(function (l) {
        var unit = unitLabel(l.unit);
        var btn = el('button', { class: 'btn', type: 'button', text: 'Edit' });
        btn.addEventListener('click', function () { openDialog(l); });
        tbody.appendChild(el('tr', null, [
          el('td', { text: prettyName(l.sensor_id, l.sensor_type) }),
          el('td', { text: num(l.min) == null ? '—' : fmt(l.min) + ' ' + unit }),
          el('td', { text: num(l.max) == null ? '—' : fmt(l.max) + ' ' + unit }),
          el('td', null, [el('span', { class: 'src ' + (l.source === 'custom' ? 'custom' : ''), text: l.source })]),
          el('td', null, [btn]),
        ]));
      });
      var table = el('table', null, [
        el('thead', null, [el('tr', null, ['Sensor', 'Lower limit', 'Upper limit', 'Source', ''].map(function (h) { return el('th', { text: h }); }))]),
        tbody,
      ]);
      return el('div', { class: 'limits-group' }, [el('h3', { text: g[1] }), table]);
    });
    box.replaceChildren.apply(box, nodes);
  }

  function render() {
    // connection indicator
    var pill = $('connPill');
    var banner = $('errorBanner');
    if (state.connected) {
      pill.className = 'pill pill-ok';
      pill.textContent = 'Connected';
      banner.hidden = true;
      $('lastUpdated').textContent = 'Updated ' + state.lastUpdate.toLocaleTimeString() + ' · refreshes every ' + (POLL_MS / 1000) + 's';
    } else if (state.everLoaded) {
      pill.className = 'pill pill-bad';
      pill.textContent = 'Disconnected';
      banner.hidden = false;
      banner.textContent = 'Server disconnected: ' + (state.error || 'unable to reach the server') + '. Showing the last data received at ' + (state.lastUpdate ? state.lastUpdate.toLocaleTimeString() : '?') + '.';
    } else if (state.error) {
      pill.className = 'pill pill-bad';
      pill.textContent = 'Disconnected';
      banner.hidden = false;
      banner.textContent = 'Unable to reach the server: ' + state.error;
      $('lastUpdated').textContent = 'No data yet';
    }

    renderSummary('pressure', state.pressure);
    renderAlarms('pressure', state.pressure);
    renderCards('pressure', state.pressure);

    renderSummary('temperature', state.temperature);
    renderAlarms('temperature', state.temperature);
    renderCards('temperature', state.temperature);

    // do not rebuild the limits table while the edit dialog is open
    if (!$('limitDialog').open) renderLimits();
  }

  // ---------- limits dialog ----------
  var editing = null;

  function openDialog(l) {
    editing = l;
    var unit = unitLabel(l.unit);
    $('dlgTitle').textContent = 'Limits – ' + prettyName(l.sensor_id, l.sensor_type);
    $('dlgRange').textContent = 'Allowed range: ' + l.range_min + ' to ' + l.range_max + ' ' + unit;
    $('dlgUnitMin').textContent = '(' + unit + ')';
    $('dlgUnitMax').textContent = '(' + unit + ')';
    $('dlgMin').value = num(l.min) == null ? '' : l.min;
    $('dlgMax').value = num(l.max) == null ? '' : l.max;
    $('dlgError').hidden = true;
    $('dlgReset').hidden = l.source !== 'custom';
    $('limitDialog').showModal();
  }

  function dlgError(msg) {
    var e = $('dlgError');
    e.textContent = msg;
    e.hidden = false;
  }

  function dlgBusy(busy) {
    ['dlgSave', 'dlgReset', 'dlgCancel'].forEach(function (id) { $(id).disabled = busy; });
  }

  function afterLimitChange() {
    $('limitDialog').close();
    editing = null;
    return poll();
  }

  function saveLimit(ev) {
    ev.preventDefault();
    if (!editing) return;
    var minStr = $('dlgMin').value.trim();
    var maxStr = $('dlgMax').value.trim();
    var min = Number(minStr);
    var max = Number(maxStr);
    if (minStr === '' || maxStr === '' || isNaN(min) || isNaN(max)) return dlgError('Enter both limits as numbers.');
    if (min >= max) return dlgError('Lower limit must be less than the upper limit.');
    if (min < editing.range_min || max > editing.range_max) {
      return dlgError('Limits must be within ' + editing.range_min + ' and ' + editing.range_max + '.');
    }
    dlgBusy(true);
    fetchJson(API + '/limits/' + encodeURIComponent(editing.sensor_id), {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ min: min, max: max }),
    }).then(afterLimitChange, function (err) { dlgError(err.message); })
      .then(function () { dlgBusy(false); });
  }

  function resetLimit() {
    if (!editing) return;
    dlgBusy(true);
    fetchJson(API + '/limits/' + encodeURIComponent(editing.sensor_id), { method: 'DELETE' })
      .then(afterLimitChange, function (err) { dlgError(err.message); })
      .then(function () { dlgBusy(false); });
  }

  // ---------- UI wiring ----------
  function showTab(name) {
    document.querySelectorAll('.tab').forEach(function (t) { t.classList.toggle('active', t.dataset.tab === name); });
    document.querySelectorAll('.panel').forEach(function (p) { p.classList.toggle('active', p.id === 'tab-' + name); });
    try { localStorage.setItem('fishfarm.tab', name); } catch (e) { /* ignore */ }
  }

  function init() {
    document.querySelectorAll('.tab').forEach(function (t) {
      t.addEventListener('click', function () { showTab(t.dataset.tab); });
    });
    try {
      var saved = localStorage.getItem('fishfarm.tab');
      if (saved) showTab(saved);
      var hide = localStorage.getItem('fishfarm.hideNoData');
      if (hide !== null) state.hideNoData = hide === '1';
    } catch (e) { /* ignore */ }
    $('hideNoData').checked = state.hideNoData;
    $('hideNoData').addEventListener('change', function (e) {
      state.hideNoData = e.target.checked;
      try { localStorage.setItem('fishfarm.hideNoData', state.hideNoData ? '1' : '0'); } catch (err) { /* ignore */ }
      render();
    });

    $('soundBtn').addEventListener('click', function () {
      state.soundOn = !state.soundOn;
      if (state.soundOn) {
        var AC = window.AudioContext || window.webkitAudioContext;
        if (AC && !audioCtx) audioCtx = new AC();
        if (audioCtx && audioCtx.state === 'suspended') audioCtx.resume();
        $('soundBtn').textContent = '🔔 Alarm sound on';
        beep(); // short test so the user knows it works
      } else {
        $('soundBtn').textContent = '🔇 Enable alarm sound';
      }
    });

    $('limitForm').addEventListener('submit', saveLimit);
    $('dlgCancel').addEventListener('click', function () { $('limitDialog').close(); editing = null; });
    $('dlgReset').addEventListener('click', resetLimit);

    poll();
    setInterval(poll, POLL_MS);
  }

  init();
})();
