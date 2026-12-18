/* OmniDrive Pro — Settings screen (full screen, iOS Settings style, same structure as Home OS / AppManager Pro).
   Loaded by footer.html after the page is ready; talks to the page through window.ODP (footer.html, section 11).
   Pages: home (Tools, Security, Display, About, Sign Out), appearance, about, shares (admin: Shared folders, opened from Connect).
   Tools reuse the existing buttons of the (hidden) tools bar, so every tool keeps its own code in footer.html.
   Appearance is per device: localStorage "odp_ui" = {theme, accent, text, radius, bg, density, tools, blur, opacity}; header.html
   applies it before the first paint (html[data-theme|data-accent|data-text|data-radius|data-bg|data-density|data-tools];
   window.ODP_THEME resolves dark / light / auto and follows Home OS when embedded).
   About checks for a newer release on GitHub (cached 6 h in localStorage "odp_update"). */
(function () {
  'use strict';
  var ODP = window.ODP;
  if (!ODP || document.getElementById('odpSettings')) return;
  var de = document.documentElement;
  var esc = ODP.esc;
  var REPO = 'https://github.com/boystyle2010/omnidrive-pro-docker';

  // ---- Appearance store -----------------------------------------------------------------------------------
  var OPTIONS = {
    theme: [{ id: 'dark', name: 'Dark' }, { id: 'light', name: 'Light' }, { id: 'auto', name: 'Auto' }],
    accent: [
      { id: 'sky', name: 'Sky', c: '#38bdf8' }, { id: 'violet', name: 'Violet', c: '#8b5cf6' },
      { id: 'pink', name: 'Pink', c: '#ec4899' }, { id: 'emerald', name: 'Emerald', c: '#10b981' },
      { id: 'amber', name: 'Amber', c: '#f59e0b' }
    ],
    text: [{ id: 's', name: 'Small' }, { id: 'm', name: 'Default' }, { id: 'l', name: 'Large' }, { id: 'xl', name: 'Larger' }],
    radius: [{ id: 'round', name: 'Rounded', px: 17 }, { id: 'soft', name: 'Soft', px: 9 }, { id: 'crisp', name: 'Crisp', px: 2 }],
    bg: [
      { id: 'aurora', name: 'Glow', css: 'radial-gradient(circle at 20% 30%,rgba(56,189,248,.45),transparent 60%),radial-gradient(circle at 85% 70%,rgba(99,102,241,.45),transparent 60%),#090f1d' },
      { id: 'midnight', name: 'Plain', css: '#090f1d' },
      { id: 'black', name: 'Black', css: '#000' }
    ],
    density: [{ id: 'comfortable', name: 'Comfortable' }, { id: 'compact', name: 'Compact' }]
  };
  var DEFAULTS = { theme: 'dark', accent: 'sky', text: 'm', radius: 'soft', bg: 'aurora', density: 'comfortable', tools: false, splash: true, zoom: false, blur: 40, opacity: 10 };
  function loadUi() {
    var u = {};
    try { u = JSON.parse(localStorage.getItem('odp_ui') || '{}') || {}; } catch (e) {}
    var out = {};
    Object.keys(DEFAULTS).forEach(function (k) { out[k] = u[k] === undefined ? DEFAULTS[k] : u[k]; });
    return out;
  }
  // Appearance is edited as a draft (like Home OS / AppManager Pro): changes show at once, but are only kept on
  // Save. "saved" = what is stored; "ui" = the draft on screen.
  var saved = loadUi(), ui = loadUi();
  function copyUi(o) { var c = {}; Object.keys(DEFAULTS).forEach(function (k) { c[k] = o[k]; }); return c; }
  var followsHomeOS = de.getAttribute('data-accent-src') === 'homeos';
  function applyUi() {
    if (!followsHomeOS) de.setAttribute('data-accent', ui.accent || 'sky');
    if (window.ODP_RADIUS) window.ODP_RADIUS(ui.radius || 'soft');
    [['text', 'm'], ['bg', 'aurora'], ['density', 'comfortable']].forEach(function (p) {
      if (ui[p[0]] && ui[p[0]] !== p[1]) de.setAttribute('data-' + p[0], ui[p[0]]); else de.removeAttribute('data-' + p[0]);
    });
    if (ui.tools) de.setAttribute('data-tools', 'on'); else de.removeAttribute('data-tools');
    if (window.ODP_SET_THEME) window.ODP_SET_THEME(ui.theme || 'dark');
    if (window.ODP_GLASS) window.ODP_GLASS(ui.blur, ui.opacity);
    if (window.HOS_ZOOM) window.HOS_ZOOM(ui.zoom === true);   // home-screen app: Allow zoom (header.html)
  }
  function themeFollowsHomeOS() { return de.getAttribute('data-theme-src') === 'homeos'; }
  function setUi(k, v) { ui[k] = v; applyUi(); render(); }
  function saveUi() {
    var save = {};
    Object.keys(ui).forEach(function (key) { if (ui[key] !== DEFAULTS[key]) save[key] = ui[key]; });
    try { localStorage.setItem('odp_ui', JSON.stringify(save)); } catch (e) { return false; }
    saved = copyUi(ui);
    return true;
  }
  function changedKeys() { return Object.keys(DEFAULTS).filter(function (k) { return String(ui[k]) !== String(saved[k]); }); }
  var LABELS = { theme: 'Mode', accent: 'Accent color', text: 'Text size', radius: 'Corners', bg: 'Background', density: 'Row spacing',
    tools: 'Tools on the file screen', splash: 'Splash screen', zoom: 'Allow zoom', blur: 'Glass Blur', opacity: 'Surface Opacity' };
  function describe(k, v) {
    if (k === 'tools' || k === 'splash' || k === 'zoom') return v ? 'On' : 'Off';
    if (k === 'blur') return v + 'px';
    if (k === 'opacity') return v + '%';
    if (k === 'bg' && v === 'black' && de.getAttribute('data-theme') === 'light') return 'White';
    return optName(k, v);
  }
  function slider(key, label, min, max, unit, val) {
    var p = ((val - min) / (max - min)) * 100;
    return '<label class="odp-slider"><div class="odp-slider-top"><b>' + label + '</b><span data-slider-val="' + key + '">' + val + unit + '</span></div>' +
      '<input type="range" data-slider="' + key + '" data-unit="' + unit + '" min="' + min + '" max="' + max + '" step="1" value="' + val + '" style="--p:' + p + '%" aria-label="' + label + '"></label>';
  }
  function optName(k, id) { var o = OPTIONS[k].filter(function (x) { return x.id === id; })[0]; return o ? o.name : id; }

  // ---- Icons (vector only) --------------------------------------------------------------------------------
  function svg(d, extra) { return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"' + (extra || '') + '>' + d + '</svg>'; }
  var IC = {
    play: svg('<circle cx="12" cy="12" r="10"/><path d="M10 8.5l5.5 3.5-5.5 3.5z"/>'),
    zoom: svg('<circle cx="11" cy="11" r="7"/><path d="M21 21l-5-5M11 8v6M8 11h6"/>'),
    spark: svg('<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z"/><path d="M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z"/>'),
    speed: svg('<path d="M12 14l4-4"/><path d="M3.34 19a10 10 0 1 1 17.32 0"/>'),
    disk: svg('<path d="M21.21 15.89A10 10 0 1 1 8 2.83"/><path d="M22 12A10 10 0 0 0 12 2v10z"/>'),
    globe: svg('<circle cx="12" cy="12" r="10"/><path d="M2 12h20"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/>'),
    zip: svg('<path d="M21 8v13H3V8"/><path d="M1 3h22v5H1z"/><path d="M10 12h4"/>'),
    term: svg('<rect x="2" y="4" width="20" height="16" rx="3"/><path d="M7 9l3 3-3 3M12 15h5"/>'),
    shield: svg('<path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="M9 12l2 2 4-4"/>'),
    brush: svg('<path d="M9.06 11.9l8.07-8.06a2.85 2.85 0 1 1 4.03 4.03l-8.06 8.08"/><path d="M7.07 14.94c-1.66 0-3 1.35-3 3.02 0 1.33-2.5 1.52-2 2.02 1.08 1.1 2.49 2.02 4 2.02 2.2 0 4-1.8 4-4.04a3.01 3.01 0 0 0-3-3.02z"/>'),
    eye: svg('<path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7S1 12 1 12z"/><circle cx="12" cy="12" r="3"/>'),
    info: svg('<circle cx="12" cy="12" r="10"/><path d="M12 16v-4M12 8h.01"/>'),
    out: svg('<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="M16 17l5-5-5-5M21 12H9"/>'),
    grid: svg('<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>'),
    tools: svg('<path d="M14.7 6.3a1 1 0 0 0 0 1.4l1.6 1.6a1 1 0 0 0 1.4 0l3.77-3.77a6 6 0 0 1-7.94 7.94l-6.91 6.91a2.12 2.12 0 0 1-3-3l6.91-6.91a6 6 0 0 1 7.94-7.94l-3.76 3.76z"/>'),
    code: svg('<path d="M16 18l6-6-6-6M8 6l-6 6 6 6"/>'),
    box: svg('<path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"/><path d="M3.27 6.96L12 12.01l8.73-5.05M12 22.08V12"/>'),
    bug: svg('<path d="M8 2l1.88 1.88M14.12 3.88L16 2M9 7.13v-1a3 3 0 1 1 6 0v1"/><path d="M12 20c-3.3 0-6-2.7-6-6v-3a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v3c0 3.3-2.7 6-6 6zM12 20v-9M6.53 9C4.6 8.8 3 7.1 3 5M6 13H2M3 21c0-2.1 1.7-3.9 3.8-4M20.97 5c0 2.1-1.6 3.8-3.5 4M22 13h-4M17.2 17c2.1.1 3.8 1.9 3.8 4"/>'),
    note: svg('<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6M16 13H8M16 17H8M10 9H8"/>'),
    moon: svg('<path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/>'),
    sun: svg('<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>'),
    refresh: svg('<path d="M21 12a9 9 0 1 1-2.64-6.36L21 8"/><path d="M21 3v5h-5"/>'),
    reset: svg('<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/>'),
    heart: '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 21s-7.5-4.6-10-9.3C.4 8.5 2.2 4.5 6 4.5c2.1 0 3.4 1.2 4 2.2.6-1 1.9-2.2 4-2.2 3.8 0 5.6 4 4 7.2C19.5 16.4 12 21 12 21z"/></svg>',
    close: svg('<path d="M18 6L6 18M6 6l12 12"/>', ' stroke-width="2.4"'),
    chev: svg('<path d="M9 6l6 6-6 6"/>'),
    back: svg('<path d="M15 5l-7 7 7 7"/>', ' stroke-width="2.4"'),
    folder: svg('<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>'),
    share: svg('<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="M8.6 13.5l6.8 4M15.4 6.5l-6.8 4"/>')
  };
  var CHEV = '<svg class="chev" viewBox="0 0 8 14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 1l6 6-6 6"/></svg>';
  var EXT = '<svg class="chev w-[13px] h-[13px]" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6M15 3h6v6M10 14L21 3"/></svg>';
  var BADGE = (function () { var b = document.querySelector('.topbar .app-badge'); return b ? b.outerHTML : ''; })();

  // ---- Row helpers ----------------------------------------------------------------------------------------
  function row(o) {
    var tag = o.href ? 'a' : (o.act ? 'button' : 'div');
    var attrs = o.href ? ' href="' + esc(o.href) + '" target="_blank" rel="noopener"' : (o.act ? ' type="button" data-act="' + o.act + '"' : '');
    return '<' + tag + ' class="odp-row' + (o.act || o.href ? '' : ' static') + (o.danger ? ' danger' : '') + '"' + attrs + '>' +
      (o.icon ? '<span class="tile ' + (o.tone || 't-blue') + '">' + o.icon + '</span>' : '') +
      '<span class="txt"><b>' + o.title + '</b>' + (o.sub ? '<small>' + o.sub + '</small>' : '') + '</span>' +
      (o.val ? '<span class="val">' + o.val + '</span>' : '') +
      (o.right || (o.href ? EXT : (o.act && !o.noChev ? CHEV : ''))) + '</' + tag + '>';
  }
  function toggle(o) {
    return '<label class="odp-row">' +
      (o.icon ? '<span class="tile ' + (o.tone || 't-blue') + '">' + o.icon + '</span>' : '') +
      '<span class="txt"><b>' + o.title + '</b>' + (o.sub ? '<small>' + o.sub + '</small>' : '') + '</span>' +
      '<span class="odp-switch"><input type="checkbox" data-toggle="' + o.key + '"' + (o.on ? ' checked' : '') + '><span></span></span></label>';
  }
  function group(label, rowsHtml, note) {
    return (label ? '<div class="odp-label">' + label + '</div>' : '') + '<div class="odp-group">' + rowsHtml + '</div>' +
      (note ? '<div class="odp-note">' + note + '</div>' : '');
  }
  function seg(key, opts, cur) {
    return '<div class="odp-seg">' + opts.map(function (o) {
      return '<button type="button" data-set="' + key + '" data-v="' + o.id + '" class="' + (o.id === cur ? 'on' : '') + '">' + o.name + '</button>';
    }).join('') + '</div>';
  }

  // ---- Server info (version, role, terminal) --------------------------------------------------------------
  var info = { version: '', role: '', terminal: null, platform: '' };
  function loadInfo() {
    fetch(ODP.apiUrl('v1/info'), { credentials: 'same-origin' }).then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) { if (d) { info.version = d.version || ''; info.role = d.role || ''; render(); } }).catch(function () {});
    fetch(ODP.apiUrl('protocols'), { credentials: 'same-origin' }).then(function (r) { return r.ok ? r.json() : null; })
      .then(function (d) { if (d) { info.terminal = !!d.terminal; info.platform = d.platform || ''; if (!info.role) info.role = d.role || ''; render(); } }).catch(function () {});
  }
  // ---- Update check (GitHub Releases of this repo) --------------------------------------------------------
  var upd = { state: '', latest: '', url: '', checked: 0 }; // state: '' | checking | ok | new | error
  try { var cu = JSON.parse(localStorage.getItem('odp_update') || 'null'); if (cu && cu.latest) { upd.latest = cu.latest; upd.url = cu.url; upd.checked = cu.checked || 0; } } catch (e) {}
  function verCmp(a, b) {
    var x = String(a).replace(/^v/, '').split(/[.-]/), y = String(b).replace(/^v/, '').split(/[.-]/);
    for (var i = 0; i < 3; i++) { var d = (parseInt(x[i], 10) || 0) - (parseInt(y[i], 10) || 0); if (d) return d > 0 ? 1 : -1; }
    return 0;
  }
  function updState() {
    if (upd.state === 'checking' || upd.state === 'error') return upd.state;
    if (!upd.latest || !info.version) return '';
    return verCmp(upd.latest, info.version) > 0 ? 'new' : 'ok';
  }
  function checkUpdate(force) {
    if (isHA()) return; // Home Assistant shows add-on updates itself
    if (!force && upd.latest && Date.now() - upd.checked < 6 * 3600e3) { render(); return; }
    upd.state = 'checking'; render();
    fetch('https://api.github.com/repos/boystyle2010/omnidrive-pro-docker/releases/latest', { headers: { Accept: 'application/vnd.github+json' }, credentials: 'omit', cache: 'no-store' })
      .then(function (r) { if (!r.ok) throw new Error('HTTP ' + r.status); return r.json(); })
      .then(function (d) {
        if (!d || !d.tag_name) throw new Error('no release');
        upd.latest = String(d.tag_name).replace(/^v/, ''); upd.url = d.html_url || (REPO + '/releases'); upd.checked = Date.now(); upd.state = '';
        try { localStorage.setItem('odp_update', JSON.stringify({ latest: upd.latest, url: upd.url, checked: upd.checked })); } catch (e) {}
        render();
        if (force) ODP.toast(updState() === 'new' ? 'Update available: v' + upd.latest : 'OmniDrive is up to date');
      })
      .catch(function () { upd.state = 'error'; render(); if (force) ODP.toast('Could not reach GitHub'); });
  }
  // ---- Update through Home OS → AppManager (inside Home OS only) ----------------------------------------------
  // Home OS asks AppManager Pro to update this container; AppManager does every step (backup, pull, recreate,
  // health check, automatic rollback). Home OS sends the progress back with postMessage.
  var hos = { available: false, hasUpdate: false, phase: 'idle', percent: 0, label: '', note: '', error: '' };
  var inFrame = false;
  try { inFrame = ODP.inHomeOS && window.parent !== window && window.parent.location.origin === location.origin; } catch (e) { inFrame = false; }
  function hosPost(type) { try { window.parent.postMessage({ type: type, source: 'omnidrive-pro' }, location.origin); } catch (e) {} }
  if (inFrame) {
    window.addEventListener('message', function (e) {
      var d = e.data;
      if (e.source !== window.parent || !d || typeof d !== 'object') return;
      if (d.type === 'homeos:update-info') { hos.available = !!d.available; hos.hasUpdate = !!d.hasUpdate; }
      else if (d.type === 'homeos:update-progress') {
        hos.available = true; hos.phase = d.phase || 'idle'; hos.percent = d.percent || 0;
        hos.label = d.label || ''; hos.note = d.note || ''; hos.error = d.error || ''; hos.stage = d.stage || '';
      } else return;
      if (page === 'about') render();
    });
    hosPost('homeos:update-info');
  }
  function hosUpdateBlock() {
    var running = hos.phase === 'running', failed = hos.phase === 'failed', done = hos.phase === 'done';
    var color = failed ? 'var(--odp-bad,#ff453a)' : done ? 'var(--odp-ok,#30d158)' : 'inherit';
    return '<div class="odp-block" data-hos-progress><div style="display:flex;align-items:center;gap:8px;font-weight:600;color:' + color + '">' +
      (running ? '<span class="odp-spin"></span>' : '') + '<span class="flex-1">' + esc(hos.label || (done ? 'Update complete' : failed ? 'Update failed' : 'Updating…')) + '</span>' +
      (running ? '<span class="opacity-70 tabular-nums">' + (hos.percent || 0) + '%</span>' : '') + '</div>' +
      (running ? '<div class="mt-2 h-[5px] rounded-[99px] overflow-hidden [background:color-mix(in_srgb,currentColor_14%,transparent)]">' +
        '<div style="height:100%;border-radius:99px;transition:width .7s ease;width:' + Math.max(4, hos.percent || 0) + '%;background:' + (hos.stage === 'rollback' ? '#ff9f0a' : 'var(--accent,#0a84ff)') + '"></div></div>' : '') +
      ((hos.error || hos.note) ? '<small style="display:block;margin-top:6px;' + (failed ? 'color:var(--odp-bad,#ff453a);opacity:1' : '') + '">' + esc(hos.error || hos.note) + '</small>' : '') + '</div>';
  }
  function agoText(t) {
    if (!t) return '';
    var m = Math.round((Date.now() - t) / 60000);
    return m < 1 ? 'just now' : m < 60 ? m + ' min ago' : m < 1440 ? Math.round(m / 60) + ' h ago' : Math.round(m / 1440) + ' d ago';
  }
  // Home Assistant add-on: opened through Ingress, or through port 8090 (Cloudflare, LAN) where only the API knows
  function isHA() { return !!ODP.ingress || info.platform === 'ha'; }
  function platform() { return isHA() ? 'Home Assistant add-on' : (ODP.inHomeOS ? 'Docker · inside Home OS' : 'Docker'); }

  // ---- Pages ----------------------------------------------------------------------------------------------
  var page = 'home', homeScroll = 0;
  var TITLES = { home: 'Settings', appearance: 'Appearance', about: 'About', shares: 'Shared folders' };

  function pageHome() {
    var h = '<div class="odp-hero tap" data-act="page:about" role="button" aria-label="About">' + BADGE + '<div class="min-w-0"><b>' + esc(ODP.appTitle) + '</b><span>' +
      (ODP.appTitle !== 'OmniDrive Pro' ? 'OmniDrive Pro · ' : '') + 'Files, WebDAV, SMB, SFTP &amp; FTP' +
      (info.version ? ' · v' + esc(info.version) : '') + '</span></div></div>';
    var tools = row({ act: 'tool:btnSysDisk', icon: IC.disk, tone: 't-purple', title: 'Storage', sub: 'Disk use and the biggest folders' }) +
      row({ act: 'tool:btnSysConnect', icon: IC.globe, tone: 't-blue', title: 'Connect', sub: 'WebDAV, SMB, SFTP and FTP addresses' }) +
      row({ act: 'tool:btnSysSnap', icon: IC.zip, tone: 't-orange', title: 'Quick Zip', sub: 'Back up this folder to /backup' });
    if (document.getElementById('btnSysTerm')) tools += row({ act: 'tool:btnSysTerm', icon: IC.term, tone: 't-gray', title: 'Terminal', sub: 'Run commands on the server (admin)' });
    h += group('Tools', tools);
    // Shared folders opens from Tools -> Connect (ODP.openSettingsPage('shares')), not from here.
    h += group('Security', row({ act: 'tool:btnSysAudit', icon: IC.shield, tone: 't-green', title: 'Security &amp; Sharing', sub: isHA() ? 'Devices, share links, log' : 'Devices, share links, API Tokens, log' }));
    h += group('Display',
      row({ act: 'page:appearance', icon: IC.brush, tone: 't-acc', title: 'Appearance',
        val: esc((themeFollowsHomeOS() ? 'Home OS' : optName('theme', ui.theme)) + ' · ' + (followsHomeOS ? 'Home OS' : optName('accent', ui.accent))) }) +
      toggle({ key: 'hidden', icon: IC.eye, tone: 't-indigo', title: 'Show hidden files', sub: 'Names that start with a dot', on: ODP.getHidden() }));
    h += group('', row({ act: 'page:about', icon: IC.info, tone: 't-gray', title: 'About', val: info.version ? 'v' + esc(info.version) : '' }));
    var lo = document.getElementById('btnLogout');
    if (lo && lo.classList.contains('show')) h += group('', row({ act: 'logout', icon: IC.out, tone: 't-red', title: 'Sign Out', danger: true, noChev: true }));
    return h;
  }

  function pageAppearance() {
    var h = '';
    var dots = '<div class="odp-dots">' + OPTIONS.accent.map(function (a) {
      return '<button type="button" class="odp-dot' + (a.id === ui.accent ? ' on' : '') + '" data-set="accent" data-v="' + a.id + '" style="background:' + a.c + ';color:' + a.c + '" aria-label="' + a.name + '" title="' + a.name + '">' +
        (a.id === ui.accent ? '<svg viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>' : '') + '</button>';
    }).join('') + '</div>';
    var radius = '<div class="odp-cards">' + OPTIONS.radius.map(function (r) {
      return '<button type="button" class="odp-card' + (r.id === ui.radius ? ' on' : '') + '" data-set="radius" data-v="' + r.id + '">' +
        '<i style="border-radius:' + r.px + 'px;width:72%;margin:0 auto;background:var(--acc-l)"></i>' + r.name + '</button>';
    }).join('') + '</div>';
    var isLight = de.getAttribute('data-theme') === 'light';
    var LIGHT_BG = { aurora: 'radial-gradient(circle at 20% 30%,rgba(56,189,248,.35),transparent 60%),radial-gradient(circle at 85% 70%,rgba(129,140,248,.35),transparent 60%),#e5eef9', midnight: '#e5eef9', black: '#fff' };
    var bgs = '<div class="odp-cards">' + OPTIONS.bg.map(function (b) {
      return '<button type="button" class="odp-card' + (b.id === ui.bg ? ' on' : '') + '" data-set="bg" data-v="' + b.id + '">' +
        '<i class="bg-prev bg-' + b.id + '" style="background:' + (isLight ? LIGHT_BG[b.id] : b.css) + '"></i>' + (isLight && b.id === 'black' ? 'White' : b.name) + '</button>';
    }).join('') + '</div>';
    var modes = '<div class="odp-cards odp-modes">' + OPTIONS.theme.map(function (m) {
      var prev = m.id === 'dark' ? '<i class="mode-prev dark"><em></em><em></em></i>'
        : m.id === 'light' ? '<i class="mode-prev light"><em></em><em></em></i>'
        : '<i class="mode-prev auto"><em></em><em></em></i>';
      return '<button type="button" class="odp-card' + (m.id === ui.theme ? ' on' : '') + '" data-set="theme" data-v="' + m.id + '">' + prev + m.name + '</button>';
    }).join('') + '</div>';
    h += '<div class="odp-label">Look</div><div class="odp-group">' +
      '<div class="odp-block"><b>Mode</b><small>' + (themeFollowsHomeOS() ? 'Inside Home OS, dark or light follows Home OS. Your choice is used when OmniDrive is opened on its own.' : 'Auto follows the light / dark setting of this device.') + '</small>' + modes + '</div>' +
      '<div class="odp-block"><b>Accent color</b><small>' + (followsHomeOS ? 'Inside Home OS the color follows Home OS. Your choice is used when OmniDrive is opened on its own.' : 'The same five colors as Home OS and AppManager Pro.') + '</small>' + dots + '</div>' +
      '<div class="odp-block"><b>Text size</b><small>Makes the whole page bigger or smaller.</small>' + seg('text', OPTIONS.text, ui.text) + '</div>' +
      '<div class="odp-block"><b>Corners</b><small>' + (de.getAttribute('data-radius-src') === 'homeos' ? 'Inside Home OS the corners follow the Home OS style. Your choice is used when OmniDrive is opened on its own.' : 'Soft is the original design.') + '</small>' + radius + '</div>' +
      '<div class="odp-block"><b>Background</b><small>' + (isLight ? 'Glow adds soft color behind the page.' : 'Black saves battery on OLED screens.') + '</small>' + bgs + '</div></div>';
    var glassFollows = de.getAttribute('data-glass-src') === 'homeos';
    h += '<div class="odp-label">Glass material</div><div class="odp-group"><div class="odp-block">' +
      '<div class="odp-glass-prev" aria-hidden="true"><i></i></div>' +
      slider('blur', 'Glass Blur', 0, 64, 'px', +ui.blur) + slider('opacity', 'Surface Opacity', 4, 30, '%', +ui.opacity) +
      '<small class="mt-3">' + (glassFollows ? 'Inside Home OS the glass follows Home OS. Your choice is used when OmniDrive is opened on its own.' : 'The same glass as Home OS: more blur is softer, more opacity is easier to read.') + '</small></div></div>';
    h += '<div class="odp-label">File list</div><div class="odp-group">' +
      '<div class="odp-block"><b>View</b><small>Also with the button next to Sort.</small>' + seg('view', [{ id: 'list', name: 'List' }, { id: 'grid', name: 'Grid' }], ODP.getView()) + '</div>' +
      '<div class="odp-block"><b>Row spacing</b><small>Compact shows more files on a phone.</small>' + seg('density', OPTIONS.density, ui.density) + '</div>' +
      toggle({ key: 'hidden', icon: IC.eye, tone: 't-indigo', title: 'Show hidden files', sub: 'Names that start with a dot', on: ODP.getHidden() }) +
      toggle({ key: 'tools', icon: IC.tools, tone: 't-orange', title: 'Tools on the file screen', sub: 'A row of tool buttons above the list', on: !!ui.tools }) +
      '</div>';
    h += group('App start',
      toggle({ key: 'splash', icon: IC.spark, tone: 't-blue', title: 'Splash screen', sub: 'Animated logo at start', on: ui.splash !== false }) +
      row({ act: 'splash-preview', icon: IC.play, tone: 't-indigo', title: 'Preview', sub: 'Play the splash now', noChev: true }),
      'Shown once each time the app is started' + (ODP.inHomeOS ? ' on its own (inside Home OS, Home OS has its own opening)' : '') + '. Off: the layout shows right away while the files load.');
    h += group('Home-screen app',
      toggle({ key: 'zoom', icon: IC.zoom, tone: 't-teal', title: 'Allow zoom', sub: 'Pinch to zoom in', on: ui.zoom === true }),
      'Only applies when OmniDrive Pro is opened from its home-screen icon. Off (the default) keeps a fixed phone layout, and tapping a field does not zoom in either.');
    h += group('', row({ act: 'reset', icon: IC.reset, tone: 't-gray', title: 'Reset appearance', sub: 'Back to the original look on this device', noChev: true }),
      'Appearance is saved on this device only (each phone or computer keeps its own).');
    return h;
  }

  // Timings of the last full page load, kept by header.html (ODP_BOOT_DONE): server answer, page received, app ready.
  function startGroup() {
    var t = null;
    try { t = JSON.parse(localStorage.getItem('odp_lt') || 'null'); } catch (e) {}
    if (!t || !t.ready) return '';
    var HOW = { pwa: 'Home Screen app', browser: 'browser', homeos: 'inside Home OS', ingress: 'Home Assistant' };
    var ms = function (v) { return v >= 1000 ? (v / 1000).toFixed(2) + ' s' : Math.max(0, v) + ' ms'; };
    var split = t.conn != null;   // timings kept before the split only have srv / html
    return group('Last app start',
      row({ icon: IC.speed, tone: t.ready > 1500 ? 't-orange' : 't-green', title: 'Ready to use', sub: esc((HOW[t.how] || t.how || '') + ' · ' + agoText(t.at)), val: ms(t.ready) }) +
      (split ? row({ icon: IC.globe, tone: 't-blue', title: 'Connection', sub: t.reuse ? 'Reused (no handshake)' : 'DNS + secure handshake', val: ms(t.conn) }) +
        row({ icon: IC.shield, tone: 't-indigo', title: 'Server', sub: 'Sign-in check + folder list', val: ms(t.wait) })
        : row({ icon: IC.globe, tone: 't-blue', title: 'Server answered', val: ms(t.srv) })) +
      row({ icon: IC.note, tone: 't-purple', title: 'Download', val: ms(t.html - t.srv) }) +
      row({ icon: IC.grid, tone: 't-gray', title: 'This device', sub: 'Building the page', val: ms(t.ready - t.html) }),
      'Measured on this device when the app was opened' + (t.splash ? ' (the splash stays longer for its animation)' : '') + '. ' +
      'A slow Connection points at the network path (Cloudflare, VPN, DNS), a slow Server at the server, a slow This device at the phone.');
  }

  function pageAbout() {
    var year = Math.max(2026, new Date().getFullYear());
    var h = '<div class="odp-hero flex-col text-center [padding:22px_16px]">' + BADGE +
      '<div><b class="text-[21px]">OmniDrive Pro</b><span>Multi-protocol storage hub and file manager' +
      (ODP.inHomeOS ? '<br>Shown as <b class="inline [font-size:inherit]">File Manager</b> inside Home OS' : '') + '</span></div>@@VER@@</div>';
    var st = isHA() ? '' : updState();
    var chip = st === 'new' ? '<span class="odp-chip warn">Update available</span>'
      : st === 'ok' ? '<span class="odp-chip ok">Up to date</span>'
      : st === 'checking' ? '<span class="odp-chip">Checking…</span>'
      : st === 'error' ? '<span class="odp-chip err">Check failed</span>' : '';
    h = h.replace('@@VER@@', '<div class="odp-verline"><span class="odp-chip ver">' + (info.version ? 'v' + esc(info.version) : '…') + '</span>' + chip + '</div>' +
      (isHA() ? '<div class="odp-imgline"><span class="whitespace-nowrap">Home Assistant add-on</span></div>'
        : '<div class="odp-imgline"><span class="whitespace-nowrap">ghcr.io/boystyle2010/</span><wbr><span class="whitespace-nowrap">omnidrive-pro-docker:latest</span></div>'));
    var canHos = hos.available && (st === 'new' || hos.hasUpdate);
    var updSub = st === 'new' ? 'v' + esc(upd.latest) + ' is out · ' + (canHos ? 'tap Update now below' : 'update the container (AppManager Pro or docker compose pull)')
      : st === 'ok' ? 'Latest release v' + esc(upd.latest) + ' · checked ' + agoText(upd.checked)
      : st === 'error' ? 'GitHub could not be reached from this browser'
      : 'Compares with the latest release on GitHub';
    if (isHA()) h += group('Updates', row({ icon: IC.refresh, tone: 't-green', title: 'Updates', noChev: true,
      sub: 'Home Assistant shows new versions of the add-on: Settings → Add-ons → OmniDrive Pro' }));
    else h += group('Updates',
      row({ act: 'update-check', icon: IC.refresh, tone: st === 'new' ? 't-orange' : 't-green', title: 'Check for updates', sub: updSub, noChev: true,
        right: st === 'checking' ? '<span class="odp-spin"></span>' : '' }) +
      (canHos && (hos.phase === 'idle' || hos.phase === 'failed') ? row({ act: 'hos-update', icon: IC.refresh, tone: 't-orange', title: hos.phase === 'failed' ? 'Try the update again' : 'Update now',
        sub: 'AppManager Pro updates OmniDrive in the background: backup first, health check, automatic rollback if it fails', noChev: true }) : '') +
      (hos.phase !== 'idle' ? hosUpdateBlock() : '') +
      (st === 'new' ? row({ href: upd.url || (REPO + '/releases'), icon: IC.note, tone: 't-orange', title: 'What’s new in v' + esc(upd.latest), sub: 'Release notes on GitHub' }) : ''));
    h += group('Version',
      row({ icon: IC.box, tone: 't-blue', title: 'Version', val: info.version ? 'v' + esc(info.version) : '…' }) +
      row({ icon: IC.grid, tone: 't-purple', title: 'Platform', val: esc(platform()) }) +
      (info.role ? row({ icon: IC.shield, tone: 't-green', title: 'Your role', val: info.role === 'admin' ? 'Admin' : 'User' }) : ''));
    h += startGroup();
    h += group('Project',
      row({ href: REPO, icon: IC.code, tone: 't-gray', title: 'Source code', sub: 'github.com/boystyle2010/omnidrive-pro-docker' }) +
      row({ href: REPO + '/blob/main/CHANGELOG.md', icon: IC.note, tone: 't-orange', title: 'What’s new', sub: 'Changelog of every release' }) +
      row({ href: REPO + '/pkgs/container/omnidrive-pro-docker', icon: IC.box, tone: 't-indigo', title: 'Container image', sub: 'ghcr.io/boystyle2010/omnidrive-pro-docker' }) +
      row({ href: REPO + '/issues', icon: IC.bug, tone: 't-red', title: 'Report a problem', sub: 'GitHub issues' }));
    h += '<div class="odp-legal"><p><b>Copyright</b></p>' +
      '<p>Copyright © ' + year + ' <a href="https://github.com/boystyle2010" target="_blank" rel="noopener">boystyle2010</a> (Minh Hua). All rights reserved.</p>' +
      '<p>The OmniDrive Pro name, logo, interface design and source code are the work of the author. ' +
      'Copying or redistributing them, in full or in part, needs the author’s permission.</p>' +
      '<p>Open-source parts keep their own licenses: Go, Alpine Linux, Samba, OpenSSH, vsftpd, Ace, marked, DOMPurify, js-yaml, JSZip, PDF.js and xterm.js.</p></div>';
    h += '<div class="odp-credit">Made with ' + IC.heart + ' by boystyle2010 · Part of the Home OS family with AppManager Pro</div>';
    return h;
  }

  // ---- Shared folders (admin): turn each folder on / off and choose Read &amp; Write or Read only ----------------
  // GET / POST /__wpro_api/share_folders: the server writes options.json, the links at the root and smb.conf
  // (Samba re-reads it), so a change works at once in WebDAV, SMB and the file list.
  var shr = { list: null, smb: true, busy: '', error: '' };
  function loadShares() {
    shr.error = '';
    fetch(ODP.apiUrl('share_folders'), { credentials: 'same-origin', cache: 'no-store' })
      .then(function (r) { return r.json().then(function (d) { if (!r.ok) throw new Error(d.error || ('HTTP ' + r.status)); return d; }); })
      .then(function (d) { shr.list = d.folders || []; shr.smb = d.smb !== false; if (page === 'shares') render(); })
      .catch(function (e) { shr.error = e.message || 'Could not load'; if (page === 'shares') render(); });
  }
  function setShare(name, enabled, readOnly) {
    if (shr.busy) return;
    shr.busy = name; render();
    fetch(ODP.apiUrl('share_folders'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: name, enabled: enabled, read_only: readOnly }) })
      .then(function (r) { return r.json().then(function (d) { if (!r.ok || !d.ok) throw new Error(d.error || ('HTTP ' + r.status)); return d; }); })
      .then(function (d) {
        shr.list = d.folders || shr.list; shr.busy = '';
        ODP.toast(d.warning ? 'Saved, but ' + d.warning : (enabled ? name + ': ' + (readOnly ? 'read only' : 'read & write') : name + ' is off'));
        render();
      })
      .catch(function (e) { shr.busy = ''; render(); ODP.toast('Not saved: ' + (e.message || 'error')); });
  }
  function pageShares() {
    if (shr.error) return group('', row({ icon: IC.info, tone: 't-red', title: 'Could not load the folders', sub: esc(shr.error) }) +
      row({ act: 'shares-reload', icon: IC.refresh, tone: 't-gray', title: 'Try again', noChev: true }));
    if (!shr.list) return '<div class="odp-block"><span class="odp-spin"></span></div>';
    var rows = shr.list.map(function (f) {
      var busy = shr.busy === f.name, n = esc(f.name);
      var tags = (f.admin_only ? '<span class="odp-tag">Admins only</span>' : '') + (f.exists ? '' : '<span class="odp-tag warn">Missing</span>');
      var h = '<label class="odp-row' + (busy ? ' opacity-60' : '') + '"><span class="tile ' + (f.enabled ? 't-blue' : 't-gray') + '">' + IC.folder + '</span>' +
        '<span class="txt"><b>' + n + tags + '</b><small>' + esc(f.path) + '</small></span>' +
        (busy ? '<span class="odp-spin"></span>' : '') +
        '<span class="odp-switch"><input type="checkbox" data-share-on="' + n + '"' + (f.enabled ? ' checked' : '') + (shr.busy ? ' disabled' : '') +
        ' aria-label="Share ' + n + '"><span></span></span></label>';
      if (f.enabled) {
        h += '<div class="odp-block pt-0 border-t-0"><div class="odp-seg">' + [[false, 'Read &amp; Write'], [true, 'Read only']].map(function (o) {
          return '<button type="button" data-share-ro="' + n + '" data-v="' + (o[0] ? 1 : 0) + '" class="' + (f.read_only === o[0] ? 'on' : '') + '"' + (shr.busy ? ' disabled' : '') + '>' + o[1] + '</button>';
        }).join('') + '</div></div>';
      }
      return h;
    }).join('');
    return '<p class="odp-sub">Turned on folders show at the root of OmniDrive, in WebDAV and as their own SMB share' +
      (shr.smb ? ' (on the iPhone Files app: connect to the server and pick the folder)' : '') + '.</p>' +
      group('Folders', rows || row({ icon: IC.info, tone: 't-gray', title: 'No folders found' }),
        'Off: the folder is hidden everywhere and its files cannot be opened (nothing is deleted). ' +
        'Read only: nobody can add, change or delete files in it, admins included. ' +
        'The top folder of OmniDrive stays read only while the root is locked; the folders inside it follow the setting here.');
  }

  // ---- Screen ---------------------------------------------------------------------------------------------
  var el = document.createElement('div');
  el.id = 'odpSettings'; el.className = 'odp-set'; el.setAttribute('role', 'dialog'); el.setAttribute('aria-modal', 'true');
  el.innerHTML = '<div class="odp-set-bar" id="odpBar"></div><div class="odp-set-scroll" id="odpScroll"><div class="odp-set-inner" id="odpInner"></div></div>';
  document.body.appendChild(el);
  var bar = el.querySelector('#odpBar'), scroller = el.querySelector('#odpScroll'), inner = el.querySelector('#odpInner');

  function render() {
    if (!el.classList.contains('show')) return;
    var closeBtn = '<button type="button" class="odp-round" data-act="close" aria-label="Close">' + IC.close + '</button>';
    bar.className = 'odp-set-bar' + (page === 'home' ? '' : ' sub');
    bar.innerHTML = page === 'home'
      ? '<h1>Settings</h1>' + closeBtn
      : '<button type="button" class="odp-round" data-act="back" aria-label="Back">' + IC.back + '</button><h2>' + TITLES[page] + '</h2>' + closeBtn;
    inner.innerHTML = (page === 'home' ? '<p class="odp-sub">Make ' + esc(ODP.appTitle === 'File Manager' ? 'File Manager' : 'OmniDrive') + ' work your way</p>' : '') +
      (page === 'appearance' ? pageAppearance() : page === 'about' ? pageAbout() : page === 'shares' ? pageShares() : pageHome());
    renderSave();
  }

  // ---- Unsaved changes: bar at the bottom (N unsaved changes · Discard · Save) + list of what changed --------
  var saveBox = document.createElement('div');
  saveBox.className = 'odp-save'; saveBox.setAttribute('role', 'region'); saveBox.setAttribute('aria-live', 'polite'); saveBox.setAttribute('aria-label', 'Unsaved changes');
  el.appendChild(saveBox);
  var showChanges = false, savedFlash = 0, savedTimer = null;
  function renderSave() {
    var keys = changedKeys(), dirty = keys.length > 0;
    if (!dirty) showChanges = false;
    var visible = dirty || savedFlash;
    el.classList.toggle('has-save', !!visible);
    if (!visible) { saveBox.innerHTML = ''; return; }
    var CHECK = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12.5l4.5 4.5L19 7.5"/></svg>';
    var UP = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 15l6-6 6 6"/></svg>';
    if (!dirty) {
      saveBox.innerHTML = '<div class="odp-save-card saved"><span class="odp-save-okic">' + CHECK + '</span>Changes saved</div>';
      return;
    }
    var dot = function (v) { var a = OPTIONS.accent.filter(function (x) { return x.id === v; })[0]; return a ? '<i class="odp-save-dot" style="background:' + a.c + '"></i>' : ''; };
    var list = '';
    if (showChanges) {
      list = '<div class="odp-save-head">Changes</div><ul class="odp-save-list">' + keys.map(function (k) {
        return '<li><span class="odp-save-k">' + LABELS[k] + '</span><span class="odp-save-v">' +
          '<span class="odp-save-old">' + (k === 'accent' ? dot(saved[k]) : '') + '<s>' + esc(describe(k, saved[k])) + '</s></span>' + IC.chev +
          '<span class="odp-save-new">' + (k === 'accent' ? dot(ui[k]) : '') + '<b>' + esc(describe(k, ui[k])) + '</b></span></span>' +
          '<button type="button" class="odp-save-one" data-act="save-revert" data-k="' + k + '" aria-label="Undo this change: ' + LABELS[k] + '" title="Undo this change">' + IC.reset + '</button></li>';
      }).join('') + '</ul><div class="odp-save-sep"></div>';
    }
    saveBox.innerHTML = '<div class="odp-save-card' + (showChanges ? ' open' : '') + '">' + list + '<div class="odp-save-row">' +
      '<button type="button" class="odp-save-txt" data-act="save-toggle" aria-expanded="' + showChanges + '">' +
        '<span class="odp-save-n">' + keys.length + '</span><span class="odp-save-t"><b>' + (keys.length === 1 ? '1 unsaved change' : keys.length + ' unsaved changes') + '</b>' +
        '<small>' + (showChanges ? 'Hide details' : 'Tap to see details') + '<i class="odp-save-up' + (showChanges ? ' open' : '') + '">' + UP + '</i></small></span></button>' +
      '<button type="button" class="odp-save-undo" data-act="save-discard" aria-label="Undo" title="Undo">' + IC.reset + '</button>' +
      '<button type="button" class="odp-save-btn" data-act="save-save">' + CHECK + 'Save</button>' +
      '</div></div>';
  }
  function doSave() {
    if (!saveUi()) { ODP.toast('Could not save on this device'); return false; }
    savedFlash = 1; showChanges = false; renderSave();
    clearTimeout(savedTimer); savedTimer = setTimeout(function () { savedFlash = 0; renderSave(); }, 1800);
    return true;
  }
  function doDiscard() { ui = copyUi(saved); applyUi(); render(); }

  // Closing with unsaved changes: Save and close / Discard changes / Keep editing (Home OS wording)
  var ask = document.createElement('div');
  ask.className = 'odp-ask';
  el.appendChild(ask);
  function askClose() {
    var n = changedKeys().length;
    ask.innerHTML = '<div class="odp-ask-card" role="alertdialog" aria-label="Save your changes?"><b>Save your changes?</b>' +
      '<p>You have unsaved changes (' + n + '). Closing without saving discards them.</p>' +
      '<button type="button" class="odp-ask-btn primary" data-act="ask-save">Save and close</button>' +
      '<button type="button" class="odp-ask-btn danger" data-act="ask-discard">Discard changes</button>' +
      '<button type="button" class="odp-ask-btn" data-act="ask-keep">Keep editing</button></div>';
    ask.classList.add('show'); el.classList.add('asking');
  }
  function hideAsk() { ask.classList.remove('show'); el.classList.remove('asking'); }
  function go(p) {
    if (page === 'home') homeScroll = scroller.scrollTop;
    page = p; render();
    scroller.scrollTop = p === 'home' ? homeScroll : 0;
    if (p === 'about') { checkUpdate(false); if (inFrame) hosPost('homeos:update-info'); }
    if (p === 'shares') loadShares();
  }
  function open() {
    page = 'home'; el.classList.add('show'); document.body.classList.add('odp-set-open');
    render(); scroller.scrollTop = 0; loadInfo();
  }
  function reallyClose() { hideAsk(); el.classList.remove('show'); document.body.classList.remove('odp-set-open'); }
  function close() { if (changedKeys().length) askClose(); else reallyClose(); }

  el.addEventListener('click', function (e) {
    var sr = e.target.closest('[data-share-ro]');
    if (sr && el.contains(sr)) {
      var sn = sr.getAttribute('data-share-ro'), sf = (shr.list || []).filter(function (f) { return f.name === sn; })[0];
      if (sf && !sr.classList.contains('on')) setShare(sn, true, sr.getAttribute('data-v') === '1');
      return;
    }
    var b = e.target.closest('[data-act],[data-set]');
    if (!b || !el.contains(b)) return;
    var act = b.getAttribute('data-act');
    if (b.hasAttribute('data-set')) {
      var k = b.getAttribute('data-set'), v = b.getAttribute('data-v');
      if (k === 'view') { ODP.setView(v); render(); } else setUi(k, v);
      return;
    }
    if (act === 'close') close();
    else if (act === 'save-toggle') { if (changedKeys().length) { showChanges = !showChanges; renderSave(); } }
    else if (act === 'save-save') doSave();
    else if (act === 'save-discard') doDiscard();
    else if (act === 'save-revert') { var rk = b.getAttribute('data-k'); if (rk) { ui[rk] = saved[rk]; applyUi(); render(); } }
    else if (act === 'ask-save') { if (doSave()) reallyClose(); else hideAsk(); }
    else if (act === 'ask-discard') { doDiscard(); reallyClose(); }
    else if (act === 'ask-keep') hideAsk();
    else if (act === 'back') go('home');
    else if (act.indexOf('page:') === 0) go(act.slice(5));
    else if (act.indexOf('tool:') === 0) { var t = document.getElementById(act.slice(5)); if (t) t.click(); }
    else if (act === 'update-check') checkUpdate(true);
    else if (act === 'shares-reload') { shr.list = null; render(); loadShares(); }
    else if (act === 'splash-preview') { if (window.ODP_SPLASH_PREVIEW) window.ODP_SPLASH_PREVIEW(); }
    else if (act === 'hos-update') { hos.phase = 'running'; hos.percent = 2; hos.error = ''; hos.label = ''; render(); hosPost('homeos:update'); }
    else if (act === 'logout') { var lo = document.getElementById('btnLogout'); if (lo) lo.click(); }
    else if (act === 'reset') {
      // shown as unsaved changes: Save keeps the original look, Discard brings yours back
      ui = copyUi(DEFAULTS); applyUi(); render();
      if (changedKeys().length) { showChanges = true; renderSave(); } else ODP.toast('Already the original look');
    }
  });
  // Glass sliders: apply live while dragging (no re-render, so the drag keeps going), save when let go.
  el.addEventListener('input', function (e) {
    var k = e.target.getAttribute && e.target.getAttribute('data-slider');
    if (!k) return;
    var v = +e.target.value, mn = +e.target.min, mx = +e.target.max;
    ui[k] = v;
    e.target.style.setProperty('--p', ((v - mn) / (mx - mn)) * 100 + '%');
    var out = el.querySelector('[data-slider-val="' + k + '"]');
    if (out) out.textContent = v + e.target.getAttribute('data-unit');
    if (window.ODP_GLASS) window.ODP_GLASS(ui.blur, ui.opacity);
  });
  el.addEventListener('change', function (e) {
    if (e.target.getAttribute && e.target.getAttribute('data-slider')) { renderSave(); return; }
    var so = e.target.getAttribute && e.target.getAttribute('data-share-on');
    if (so) {
      var cur = (shr.list || []).filter(function (f) { return f.name === so; })[0];
      if (cur) setShare(so, !!e.target.checked, !!cur.read_only);
      return;
    }
    var k = e.target.getAttribute && e.target.getAttribute('data-toggle');
    if (k === 'hidden') { ODP.setHidden(e.target.checked); }
    else if (k === 'tools') { setUi('tools', !!e.target.checked); }
    else if (k === 'splash') { setUi('splash', !!e.target.checked); }
    else if (k === 'zoom') { setUi('zoom', !!e.target.checked); }
  });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape' || !el.classList.contains('show')) return;
    // A tool window or dialog above Settings closes first (its own handlers).
    var over = document.querySelector('.suite-modal.show, .ios-dialog-mask.show, .editor-modal.show');
    if (over) return;
    if (ask.classList.contains('show')) { hideAsk(); return; }
    if (page !== 'home') go('home'); else close();
  });

  // Breadcrumbs: fade the left edge while the path is scrolled (footer.html scrolls it to the current folder).
  var crumbs = document.querySelector('.crumbs');
  if (crumbs) {
    var fadeCrumbs = function () { crumbs.classList.toggle('fade-l', crumbs.scrollLeft > 2); };
    crumbs.addEventListener('scroll', fadeCrumbs, { passive: true });
    try { new MutationObserver(function () { requestAnimationFrame(fadeCrumbs); }).observe(crumbs, { childList: true }); } catch (e) {}
    window.addEventListener('resize', fadeCrumbs);
    requestAnimationFrame(fadeCrumbs); setTimeout(fadeCrumbs, 300);
  }

  // "+" next to search: New File / New Folder / Upload Files (the buttons keep their own handlers in footer.html).
  var addBtn = document.getElementById('btnAdd'), addMenu = document.getElementById('addMenu');
  if (addBtn && addMenu) {
    var setAdd = function (open) { addMenu.classList.toggle('show', open); addBtn.classList.toggle('open', open); addBtn.setAttribute('aria-expanded', open ? 'true' : 'false'); };
    addBtn.addEventListener('click', function (e) { e.stopPropagation(); setAdd(!addMenu.classList.contains('show')); });
    addMenu.addEventListener('click', function () { setAdd(false); });
    document.addEventListener('click', function (e) { if (!addMenu.contains(e.target) && e.target !== addBtn) setAdd(false); });
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape') setAdd(false); });
  }

  // Tapping the app logo in the top bar opens Settings -> About.
  var logo = document.querySelector('.topbar .app-badge');
  if (logo) {
    logo.setAttribute('role', 'button'); logo.setAttribute('tabindex', '0'); logo.setAttribute('aria-label', 'About OmniDrive Pro');
    var openAbout = function () { open(); go('about'); };
    logo.addEventListener('click', openAbout);
    logo.addEventListener('keydown', function (e) { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); openAbout(); } });
  }
  var btn = document.getElementById('btnSettings');
  if (btn) btn.addEventListener('click', open);
  applyUi();
  ODP.openSettings = open;
  ODP.openSettingsPage = function (p) { open(); go(p); };
})();
