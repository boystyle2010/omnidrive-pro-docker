/* OmniDrive Pro: file screen (was the inline script of footer.html). Runs at the end of the listing page. */
(function () {
  // CSRF protection: every state-changing API call carries a custom header. Browsers cannot send a
  // custom header cross-origin without a CORS preflight, which the server never approves.
  (function () {
    var _fetch = window.fetch;
    window.fetch = function (url, opts) {
      try {
        if (opts && /^POST$/i.test(opts.method || '') && String(url).indexOf('/__wpro_api/') !== -1) {
          opts.headers = Object.assign({}, opts.headers || {}, { 'X-WPro-CSRF': '1' });
        }
      } catch (e) {}
      return _fetch.call(this, url, opts);
    };
  })();
  var GL = {
    img:'<rect x="3.5" y="5" width="17" height="14" rx="2.5"/><circle cx="9" cy="10" r="1.6"/><path d="M4 17l5-4.5 3.5 3 3-2.5 4.5 4"/>',
    vid:'<rect x="3" y="6.5" width="12.5" height="11" rx="2.5"/><path d="M15.5 10.5l5-3v9l-5-3z"/>',
    aud:'<path d="M9 17.5V6l10-2v11.5"/><circle cx="6.8" cy="17.5" r="2.2"/><circle cx="16.8" cy="15.5" r="2.2"/>',
    doc:'<path d="M7 3.5h6.5L19 9v11.5H7z"/><path d="M13.5 3.5V9H19"/>',
    txt:'<path d="M5 7h14M5 11h14M5 15h14M5 19h8"/>',
    zip:'<path d="M3.5 8h17v11.5h-17zM3 4.5h18V8H3zM10 12h4"/>',
    cfg:'<circle cx="12" cy="12" r="3"/><path d="M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M18.4 5.6l-2.1 2.1M7.7 16.3l-2.1 2.1"/>',
    code:'<path d="M9 8l-4 4 4 4M15 8l4 4-4 4"/>',
    md:'<path d="M4 7h16v10H4z"/><path d="M7 14V10l2 2 2-2v4M15 14v-4M13.5 12.5L15 14l1.5-1.5"/>',
    hex:'<path d="M4 6h16M4 12h16M4 18h16M8 4v16M16 4v16"/>'
  };
  var T = [
    ['img','img','jpg jpeg png gif webp heic bmp svg ico'],
    ['vid','vid','mp4 mkv mov avi webm m4v'],
    ['aud','aud','mp3 flac wav m4a ogg aac'],
    ['pdf','doc','pdf'],['md','md','md markdown'],
    ['doc','doc','doc docx odt rtf pages'],['xls','doc','xls xlsx csv ods numbers'],
    ['ppt','doc','ppt pptx key'],['txt','txt','txt log'],
    ['zip','zip','zip tar gz tgz rar 7z xz'],
    ['cfg','cfg','yaml yml json conf cfg ini toml env lock'],
    ['code','code','py js ts sh html css xml php sql dockerfile'],
    ['hex','hex','db sqlite sqlite3 bin dat so wasm pyc']
  ];
  var EDITABLE_EXT = /^(yaml|yml|json|conf|cfg|ini|toml|env|lock|txt|md|markdown|log|py|js|ts|sh|bash|html|htm|css|xml|php|sql|csv|gitignore|dockerignore|htaccess)$/i;
  var IMG_EXT = /^(jpg|jpeg|png|gif|webp|bmp|svg|ico)$/i;
  var VID_EXT = /^(mp4|webm|mov|m4v)$/i;
  var AUD_EXT = /^(mp3|wav|m4a|ogg|aac|flac)$/i;
  var ARCH_EXT = /^(zip|tar)$/i;
  var BIN_HEX_EXT = /^(db|sqlite|sqlite3|bin|dat|so|wasm|pyc)$/i;
  var ACE_MODES = {yaml:'yaml',yml:'yaml',json:'json',py:'python',sh:'sh',bash:'sh',js:'javascript',ts:'typescript',html:'html',htm:'html',css:'css',php:'php',xml:'xml',sql:'sql',md:'markdown',markdown:'markdown',ini:'ini',conf:'sh',cfg:'ini',toml:'toml',dockerfile:'dockerfile'};

  var MAP = {};
  T.forEach(function (t) { t[2].split(' ').forEach(function (e) { MAP[e] = [t[0], t[1]]; }); });
  var FOLDER = '<span class="ic folder"><svg viewBox="0 0 36 30"><path fill="#0a84ff" d="M2 5.5A3.5 3.5 0 0 1 5.5 2h7.6a3.5 3.5 0 0 1 2.7 1.3l1.5 1.8a3.5 3.5 0 0 0 2.7 1.3H30.5A3.5 3.5 0 0 1 34 9.9v14.6A3.5 3.5 0 0 1 30.5 28h-25A3.5 3.5 0 0 1 2 24.5z"/><path fill="#5ac8fa" d="M2 10.5A3.5 3.5 0 0 1 5.5 7h25A3.5 3.5 0 0 1 34 10.5v14A3.5 3.5 0 0 1 30.5 28h-25A3.5 3.5 0 0 1 2 24.5z"/></svg></span>';
  var CHECK_ICON = '<span class="sel-chk"><svg viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6L9 17l-5-5"/></svg></span>';
  var MORE_DOTS_SVG = '<svg viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="2"/><circle cx="12" cy="12" r="2"/><circle cx="19" cy="12" r="2"/></svg>';

  function fileIcon(name) {
    var m = /\.([a-z0-9]+)$/i.exec(name);
    var t = (m && MAP[m[1].toLowerCase()]) || ['file', 'doc'];
    return '<span class="ic t-' + t[0] + '"><svg viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">' + GL[t[1]] + '</svg></span>';
  }
  // Escape for BOTH text and attribute contexts (quotes included) to prevent XSS via file names.
  function esc(s) { return String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;').replace(/'/g, '&#39;'); }
  // Safe storage wrappers: never throw when storage is blocked (private mode / blocked cookies).
  function lsGet(k, d) { try { var v = localStorage.getItem(k); return v === null ? d : v; } catch (e) { return d; } }
  function lsSet(k, v) { try { localStorage.setItem(k, v); } catch (e) {} }
  function ssGet(k) { try { return sessionStorage.getItem(k); } catch (e) { return null; } }
  function ssSet(k, v) { try { sessionStorage.setItem(k, v); } catch (e) {} }
  function ssDel(k) { try { sessionStorage.removeItem(k); } catch (e) {} }
  // Libraries on demand (header.html ODP_NEED). A library that fails to load is reported and the tool falls back
  // to its plain mode (textarea editor, raw Markdown, no YAML check, tar-style listing, plain terminal).
  function needLibs(names) {
    if (!window.ODP_NEED) return Promise.resolve();
    return window.ODP_NEED.apply(null, names).catch(function (e) { showToast((e && e.message) || 'Could not load a library'); });
  }
  // Safe Markdown rendering: always sanitized, never raw HTML from user files.
  function renderMarkdownSafe(raw) {
    if (window.marked && window.DOMPurify) return DOMPurify.sanitize(marked.parse(raw));
    return '<pre>' + esc(raw) + '</pre>';
  }
  var MAX_EDIT_BYTES = 5 * 1024 * 1024, MAX_ARCHIVE_BYTES = 100 * 1024 * 1024;
  function headSize(url) {
    return fetch(url, { method: 'HEAD', credentials: 'same-origin' }).then(function (r) {
      var n = parseInt(r.headers.get('Content-Length') || '0', 10);
      return isNaN(n) ? 0 : n;
    }).catch(function () { return 0; });
  }
  function validName(n) {
    n = (n || '').trim();
    return !!n && n !== '.' && n !== '..' && n.indexOf('/') === -1 && n.indexOf('\\') === -1;
  }
  // Files created directly at Root are NOT persistent (Root is rebuilt on every container start).
  function requireFolder() {
    if (typeof segs !== 'undefined' && !segs.length) {
      showToast('Open a folder first — files at Root are not saved');
      return false;
    }
    return true;
  }
  function plural(n, w) { return n + ' ' + w + (n === 1 ? '' : 's'); }
  function up(n) { return n > 0 ? new Array(n + 1).join('../') : './'; }
  function fmtBytes(b) {
    if (!b || b <= 0) return '0 B';
    var u = ['B','KB','MB','GB','TB'], i = Math.floor(Math.log(b) / Math.log(1024));
    return (b / Math.pow(1024, i)).toFixed(i > 1 ? 2 : 1) + ' ' + u[i];
  }
  function showToast(msg) {
    var t = document.getElementById('toast');
    t.classList.toggle('top', !!editorModal.classList.contains('show'));
    t.textContent = msg; t.classList.add('show');
    clearTimeout(showToast._t);
    showToast._t = setTimeout(function () { t.classList.remove('show'); }, 2400);
  }

  // Hệ thống Hộp thoại iOS Glassmorphism
  var iosDialogMask = document.getElementById('iosDialogMask');
  var iosDlgIcon = document.getElementById('iosDlgIcon');
  var iosDlgTitle = document.getElementById('iosDlgTitle');
  var iosDlgMsg = document.getElementById('iosDlgMsg');
  var iosDlgInput = document.getElementById('iosDlgInput');
  var iosDlgBtns = document.getElementById('iosDlgBtns');

  var DLG_ICONS = {
    info: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11l5 5v11a2 2 0 0 1-2 2z"/><polyline points="17 21 17 13 7 13 7 21"/><polyline points="7 3 7 8 15 8"/></svg>',
    warn: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M10.29 3.86L1.82 18a2 2 0 0 0 1.71 3h16.94a2 2 0 0 0 1.71-3L13.71 3.86a2 2 0 0 0-3.42 0z"/><line x1="12" y1="9" x2="12" y2="13"/><line x1="12" y1="17" x2="12.01" y2="17"/></svg>',
    danger: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6"/><path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>'
  };

  function showIosDialog(opts) {
    var type = opts.type || 'info';
    iosDlgIcon.className = 'ios-dlg-ic' + (type === 'danger' ? ' danger' : (type === 'warn' ? ' warn' : ''));
    iosDlgIcon.innerHTML = DLG_ICONS[type] || DLG_ICONS.info;
    iosDlgTitle.textContent = opts.title || 'Confirm';
    iosDlgMsg.innerHTML = opts.message || '';

    if (opts.input) {
      iosDlgInput.classList.add('show');
      iosDlgInput.value = opts.defaultValue || '';
      iosDlgInput.placeholder = opts.placeholder || '';
    } else {
      iosDlgInput.classList.remove('show');
    }

    iosDlgBtns.innerHTML = '';
    (opts.buttons || []).forEach(function (b) {
      var btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'ios-dlg-btn ' + (b.role || '');
      btn.textContent = b.label;
      btn.addEventListener('click', function () {
        var val = iosDlgInput.value;
        iosDialogMask.classList.remove('show');
        if (b.onClick) b.onClick(val);
      });
      iosDlgBtns.appendChild(btn);
    });

    iosDialogMask.classList.add('show');
    if (opts.input) {
      setTimeout(function () { iosDlgInput.focus(); iosDlgInput.select(); }, 60);
    }
  }

  iosDlgInput.addEventListener('keydown', function (e) {
    if (e.key === 'Enter') {
      e.preventDefault();
      var primaryBtn = iosDlgBtns.querySelector('.primary');
      if (primaryBtn) primaryBtn.click();
    }
  });

  // 1. Gắn App Icon nhỏ lên thanh tiêu đề + TỰ ĐỘNG KHÔI PHỤC MÀU NỀN GỐC CHO HOME ASSISTANT (Tuyệt đối không làm lem màu sang Dashboard)
  function injectTopBarIconClean() {
    try {
      if (!window.parent || window.parent === window) return;
      // Home Assistant Ingress only: inside Home OS (same origin through its proxy) this must never touch
      // the Home OS page (it renamed Home OS titles that mention "OmniDrive").
      if (!/^\/api\/hassio_ingress\//.test(location.pathname)) return;
      var doc = window.parent.document;
      // Xóa sạch mọi thuộc tính background-color từng bị gán nhầm lên cửa sổ cha của HASS
      if (doc.documentElement) doc.documentElement.style.removeProperty('background-color');
      if (doc.body) doc.body.style.removeProperty('background-color');
      if (window.frameElement) {
        window.frameElement.style.removeProperty('background-color');
        window.frameElement.style.removeProperty('height');
        window.frameElement.style.removeProperty('margin-bottom');
        if (window.frameElement.parentElement) {
          window.frameElement.parentElement.style.removeProperty('background-color');
        }
      }

      var walk = function (root) {
        if (!root) return;
        var nodes = root.querySelectorAll ? root.querySelectorAll('.main-title, [slot="title"], .title') : [];
        for (var i = 0; i < nodes.length; i++) {
          var el = nodes[i];
          var txt = el.textContent ? el.textContent.trim() : '';
          if ((txt.indexOf('WebDAV') !== -1 || txt.indexOf('OmniDrive') !== -1)) {
            if (txt.indexOf('(') !== -1) {
              el.textContent = 'OmniDrive Pro';
            }
            if (!el.querySelector('.wpro-ha-ic')) {
              el.style.display = 'inline-flex'; el.style.alignItems = 'center'; el.style.gap = '9px';
              var span = doc.createElement('span');
              span.className = 'wpro-ha-ic';
              span.style.cssText = 'display:inline-grid;place-items:center;width:24px;height:24px;border-radius:6px;background:linear-gradient(160deg,#2f6bff,#0d1f8f);flex:none;';
              span.innerHTML = '<svg width="17" height="17" viewBox="0 0 24 24"><path d="M3.5 7.5a2 2 0 0 1 2-2h4l1.6 1.6h7.4a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z" fill="#fff"/><rect x="12.5" y="11.5" width="8" height="8" rx="2" fill="#22b3ff" stroke="#fff" stroke-width="1"/></svg>';
              el.insertBefore(span, el.firstChild);
            }
          }
        }
        var all = root.querySelectorAll ? root.querySelectorAll('*') : [];
        for (var j = 0; j < all.length; j++) {
          if (all[j].tagName === 'HASS-SUBPAGE' || all[j].tagName === 'HA-PANEL-CUSTOM' || all[j].tagName === 'HA-INGRESS') {
            all[j].style.removeProperty('background-color');
          }
          if (all[j].shadowRoot) walk(all[j].shadowRoot);
        }
      };
      walk(doc);
    } catch (e) {}
  }
  injectTopBarIconClean();
  setTimeout(injectTopBarIconClean, 350);

  // 2. Đường dẫn Ingress, WebDAV & Nút Sign Out
  var ingressMatch = location.pathname.match(/^(\/api\/hassio_ingress\/[^\/]+)/);
  var ingressPrefix = ingressMatch ? ingressMatch[1] : '';
  // Nền tảng server: add-on Home Assistant trả về platform "ha" qua /__wpro_api/protocols, Docker thì không.
  // Mặc định dựa vào Ingress (để dùng được ngay trước khi API trả lời), sau đó API quyết định.
  var isHAEnv = !!ingressPrefix;
  // Opened inside Home OS (its proxy serves OmniDrive under /proxy/<id>/ and sets window.__homeosShim to that
  // prefix): the prefix is not part of the folder path, so hide it from the title, breadcrumbs and file paths.
  // Requests keep working: the Home OS shim adds the prefix to fetch / XHR by itself.
  var homeosPrefix = (typeof window.__homeosShim === 'string' && /^\/proxy\/[^\/]+$/.test(window.__homeosShim) &&
    location.pathname.indexOf(window.__homeosShim + '/') === 0) ? window.__homeosShim : '';
  // Embed mode for Home OS: tell Home OS our header has its own back button (it then hides its
  // floating one) and go back with homeos:close. Same origin only (Home OS proxies OmniDrive).
  if (homeosPrefix && document.documentElement.classList.contains('in-homeos')) {
    var hosPost = function (type) { try { window.parent.postMessage({ type: type }, location.origin); } catch (e) {} };
    var hosBack = document.getElementById('homeosBack');
    if (hosBack) hosBack.addEventListener('click', function () { hosPost('homeos:close'); });
    hosPost('homeos:ready');
  }
  var p = location.pathname.replace(/^\/api\/hassio_ingress\/[^\/]+/, '');
  if (homeosPrefix) p = p.slice(homeosPrefix.length);
  p = p || '/';
  if (!/\/$/.test(p)) p += '/';
  var segs = p.split('/').filter(Boolean).map(function (s) { try { return decodeURIComponent(s); } catch (e) { return s; } });

  var btnLogout = document.getElementById('btnLogout');
  if (!ingressPrefix && btnLogout) {
    btnLogout.classList.add('show');
    btnLogout.addEventListener('click', function () {
      showIosDialog({
        type: 'warn',
        title: 'Sign Out',
        message: 'Are you sure you want to sign out of OmniDrive Pro on this device?',
        buttons: [
          { label: 'Sign Out', role: 'danger', onClick: function () {
            fetch('/__wpro_api/logout', { method: 'POST' }).then(function () {
              location.replace('/.fancyindex/login.html');
            });
          }},
          { label: 'Cancel', role: 'cancel' }
        ]
      });
    });
  }

  function buildWebdavUrl(relPath) {
    if (!relPath) return location.pathname;
    if (/^https?:\/\//i.test(relPath)) return relPath;
    if (relPath.indexOf('/') === 0) return ingressPrefix + relPath;
    var cleanRel = relPath.replace(/^\.\//, '');
    return location.pathname.replace(/\/?$/, '/') + cleanRel;
  }
  function apiUrl(endpoint) { return ingressPrefix + '/__wpro_api/' + endpoint; }
  // Gửi Destination dạng đường dẫn tuyệt đối (bắt đầu bằng "/"): nginx dav chấp nhận và
  // không so khớp host nên không lỗi 502 khi chạy sau Cloudflare Tunnel / reverse proxy.
  function buildDestinationHeader(targetInternalPath) { return targetInternalPath; }
  function reportDavError(label, r) {
    var st = r && r.status ? r.status : 0, why = '';
    if (st === 412) why = ' — a file with that name already exists';
    else if (st === 409) why = ' — target folder does not exist or is read-only';
    else if (st === 403 || st === 401) why = ' — permission denied';
    else if (st === 502 || st === 504) why = ' — check your reverse proxy';
    showToast(label + ' failed (' + (st || 'network') + ')' + why);
  }

  // ---- Duplicate-name protection -------------------------------------------------------------
  // Nothing is ever overwritten silently: when a name already exists in this folder the user picks
  // Replace / Keep Both / Skip / Cancel. The decision applies to every conflicting item of that action.
  function nameTaken(n) { return Object.prototype.hasOwnProperty.call(rowMapByName, n); }
  function existingIsDir(n) { var r = rowMapByName[n]; return !!(r && r._item && r._item.isDir); }
  function takenNames() { var t = {}; Object.keys(rowMapByName).forEach(function (k) { t[k] = 1; }); return t; }
  function uniqueName(name, taken) {
    if (!taken[name]) return name;
    var i = name.lastIndexOf('.'), base = i > 0 ? name.slice(0, i) : name, ext = i > 0 ? name.slice(i) : '', k = 1, c;
    do { c = base + ' (' + k + ')' + ext; k++; } while (taken[c]);
    return c;
  }
  // entries: [{name, isDir}] -> done('none' | 'replace' | 'both' | 'skip' | null /* cancelled */)
  function resolveConflicts(entries, done) {
    var hits = entries.filter(function (e) { return nameTaken(e.name); });
    if (!hits.length) { done('none'); return; }
    var list = hits.slice(0, 3).map(function (e) { return '<b>' + esc(e.name) + '</b>'; }).join(', ') + (hits.length > 3 ? ' and ' + (hits.length - 3) + ' more' : '');
    var anyDir = hits.some(function (e) { return e.isDir || existingIsDir(e.name); });
    showIosDialog({
      type: 'warn',
      title: hits.length === 1 ? 'Name already exists' : hits.length + ' names already exist',
      message: list + (hits.length === 1 ? ' already exists' : ' already exist') + ' in this folder.<br><br>' +
        '<b>Replace</b> overwrites the existing ' + (anyDir ? 'file/folder (a folder is deleted with everything in it)' : (hits.length === 1 ? 'file' : 'files')) + '.<br>' +
        '<b>Keep Both</b> saves the new one as <code>name (1)</code>.<br>' +
        '<b>Skip</b> leaves the existing one untouched.',
      buttons: [
        { label: 'Keep Both', role: 'primary', onClick: function () { done('both'); } },
        { label: 'Replace', role: 'danger', onClick: function () { done('replace'); } },
        { label: 'Skip', role: '', onClick: function () { done('skip'); } },
        { label: 'Cancel', role: 'cancel', onClick: function () { done(null); } }
      ]
    });
  }

  // 3. Tiêu đề, Back & Breadcrumbs
  // Inside Home OS this is the "File Manager" (Home OS has its own name for the app; OmniDrive Pro elsewhere).
  var appTitle = homeosPrefix ? 'File Manager' : 'OmniDrive Pro';
  // The header is the app bar (like AppManager Pro / Home OS): the app name stays, the folder is in the breadcrumbs.
  document.getElementById('title').textContent = homeosPrefix ? 'File Manager' : 'OmniDrive';
  document.title = segs.length ? segs[segs.length - 1] + ' \u2022 ' + appTitle : appTitle;
  var nav = document.getElementById('nav'), back = document.getElementById('back');
  if (segs.length) {
    back.querySelector('span').textContent = segs.length > 1 ? segs[segs.length - 2] : 'Home';
    nav.classList.add('show');
  }
  var homeIcon = '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 10.5L12 3l9 7.5v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 19.5z"/></svg>';
  var html = segs.length ? '<a href="' + up(segs.length) + '">' + homeIcon + 'Home</a>' : '<b data-copy="/">' + homeIcon + 'Home</b>';
  segs.forEach(function (s, i) {
    var last = i === segs.length - 1, fullPath = '/' + segs.slice(0, i + 1).join('/');
    html += '<span class="sep">›</span>' + (last ? '<b data-copy="' + esc(fullPath) + '">' + esc(s) + '</b>' : '<a href="' + up(segs.length - 1 - i) + '">' + esc(s) + '</a>');
  });
  var crumbsEl = document.getElementById('crumbs');
  crumbsEl.innerHTML = html; crumbsEl.scrollLeft = crumbsEl.scrollWidth;
  crumbsEl.addEventListener('click', function (e) {
    var b = e.target.closest('b[data-copy]');
    if (b && navigator.clipboard) { navigator.clipboard.writeText(b.getAttribute('data-copy')); showToast('Copied path: ' + b.getAttribute('data-copy')); }
  });

  // 4. Danh sách hàng, Multi-Select & Git Status Integration
  var rows = [].slice.call(document.querySelectorAll('#list tbody tr'));
  var showHidden = lsGet('wpro_hidden', '0') === '1';
  function rowVisible(r) { return !!r._item && (showHidden || !r.classList.contains('dotrow')); }
  var nd = 0, nf = 0, selectMode = false, selectedSet = [], rowMapByName = {};
  var btnSelectMode = document.getElementById('btnSelectMode'), batchBar = document.getElementById('batchBar'), batchCountEl = document.getElementById('batchCount');

  function updateBatchUI() {
    batchCountEl.textContent = selectedSet.length ? selectedSet.length + ' selected' : 'Select items';
    batchBar.classList.toggle('show', selectMode);
    [].forEach.call(batchBar.querySelectorAll('.batch-actions .clip-btn'), function (b) { b.disabled = !selectedSet.length; });
    var allBtn = document.getElementById('btnBatchAll');
    if (allBtn) { var total = rows.filter(rowVisible).length; allBtn.textContent = (total && selectedSet.length === total) ? 'Deselect All' : 'Select All'; }
  }
  btnSelectMode.addEventListener('click', function () {
    selectMode = !selectMode;
    document.body.classList.toggle('select-mode', selectMode);
    btnSelectMode.classList.toggle('active', selectMode);
    if (!btnSelectMode._icon) btnSelectMode._icon = btnSelectMode.innerHTML;
    btnSelectMode.innerHTML = selectMode ? '<span>Done</span>' : btnSelectMode._icon;
    btnSelectMode.title = selectMode ? 'Done' : 'Select';
    if (!selectMode) { selectedSet = []; rows.forEach(function (r) { r.classList.remove('selected'); }); }
    updateBatchUI();
  });

  rows.forEach(function (tr) {
    var a = tr.querySelector('td.link a');
    if (!a) return;
    var href = a.getAttribute('href') || '', name = (a.getAttribute('title') || a.textContent || '').trim();
    if (tr.classList.contains('parent') || href === '../') { tr.classList.add('parent'); return; }
    var isDir = /\/$/.test(href), label = name.replace(/\/$/, '');
    if (label === '.fancyindex') { tr.classList.add('sysrow'); return; }   // add-on internal assets, never shown
    if (label.charAt(0) === '.') tr.classList.add('dotrow');
    if (isDir) { tr.classList.add('dir'); nd++; } else { nf++; }
    a.innerHTML = CHECK_ICON + (isDir ? FOLDER : fileIcon(label)) + '<span class="nm"><span class="nm-txt">' + esc(label) + '</span></span>';
    tr.setAttribute('data-n', label.toLowerCase());
    rowMapByName[label] = tr;
    var itemObj = { name: label, href: href, isDir: isDir, internalPath: p + encodeURIComponent(label) + (isDir ? '/' : '') };
    tr._item = itemObj;
    var szCell = tr.querySelector('td.size');
    itemObj.bytes = szCell ? parseSizeText(szCell.textContent) : null;

    var moreBtn = document.createElement('button');
    moreBtn.type = 'button'; moreBtn.className = 'more-btn';
    moreBtn.innerHTML = MORE_DOTS_SVG;
    tr.appendChild(moreBtn);
  });

  // One click listener for the whole list (event delegation): rows can be replaced without re-binding.
  var listBody = document.querySelector('#list tbody');
  if (listBody) listBody.addEventListener('click', function (e) {
    var tr = e.target.closest ? e.target.closest('tr') : null, itemObj = tr && tr._item;
    if (!itemObj) return;   // parent / system rows: plain links
    e.preventDefault();
    if (e.target.closest('.more-btn')) { e.stopPropagation(); openActionSheet(itemObj); return; }
    if (selectMode) {
      var idx = selectedSet.indexOf(itemObj);
      if (idx === -1) { selectedSet.push(itemObj); tr.classList.add('selected'); }
      else { selectedSet.splice(idx, 1); tr.classList.remove('selected'); }
      updateBatchUI(); return;
    }
    if (itemObj.isDir) location.href = itemObj.href; else openSmartViewer(itemObj);
  });

  function updateSummary() {
    var vd = 0, vf = 0, hid = 0;
    rows.forEach(function (r) {
      if (!r._item) return;
      if (!rowVisible(r)) { hid++; return; }
      if (r._item.isDir) vd++; else vf++;
    });
    var t = plural(vd, 'folder') + ' • ' + plural(vf, 'file') + (hid ? ' • ' + hid + ' hidden' : '');
    document.getElementById('stat').textContent = t;
    document.getElementById('subStat').textContent = t;   // the path is in the breadcrumbs below
  }
  document.body.classList.toggle('show-hidden', showHidden);
  updateSummary();

  fetch(apiUrl('git_status?path=' + encodeURIComponent(p))).then(function (r) { return r.json(); }).then(function (data) {
    if (!data || !data.is_git) return;
    var pill = document.getElementById('gitRepoPill');
    document.getElementById('gitBranchName').textContent = data.branch || 'git';
    pill.classList.add('show');
    var st = data.statuses || {};
    Object.keys(st).forEach(function (fname) {
      var tr = rowMapByName[fname];
      if (!tr) return;
      var nmSpan = tr.querySelector('.nm');
      if (!nmSpan || nmSpan.querySelector('.git-dot')) return;
      var dot = document.createElement('span');
      var isMod = st[fname] === 'modified';
      dot.className = 'git-dot ' + (isMod ? 'mod' : 'add');
      dot.title = isMod ? 'Git: Modified' : 'Git: Added / Untracked';
      nmSpan.appendChild(dot);
    });
  }).catch(function () {});

  // 5. iOS Mini Background Audio Player
  var bgAudioBar = document.getElementById('bgAudioBar'), bgAudioEl = document.getElementById('bgAudioEl');
  var bgAudioTitle = document.getElementById('bgAudioTitle'), bgAudioSpeedLabel = document.getElementById('bgAudioSpeedLabel');
  var btnBgPlayPause = document.getElementById('btnBgPlayPause'), bgPlayPauseSvg = document.getElementById('bgPlayPauseSvg'), btnBgSpeed = document.getElementById('btnBgSpeed');
  var PAUSE_SVG = '<rect x="6" y="5" width="4" height="14" rx="1"/><rect x="14" y="5" width="4" height="14" rx="1"/>';
  var PLAY_SVG = '<polygon points="6 4 20 12 6 20 6 4"/>';
  var SPEEDS = [0.5, 0.75, 1.0, 1.25, 1.5, 2.0], curSpeedIdx = 2;

  function startBackgroundAudio(title, src, currentTime, rate) {
    bgAudioTitle.textContent = title;
    bgAudioEl.src = src;
    bgAudioEl.currentTime = currentTime || 0;
    bgAudioEl.playbackRate = rate || 1.0;
    bgAudioSpeedLabel.textContent = (rate || 1.0) + 'x';
    btnBgSpeed.textContent = (rate || 1.0) + 'x';
    bgAudioBar.classList.add('show');
    bgAudioEl.play().catch(function () {});
    bgPlayPauseSvg.innerHTML = PAUSE_SVG;
    showToast('Playing in background');
  }
  btnBgPlayPause.addEventListener('click', function () {
    if (bgAudioEl.paused) { bgAudioEl.play(); bgPlayPauseSvg.innerHTML = PAUSE_SVG; }
    else { bgAudioEl.pause(); bgPlayPauseSvg.innerHTML = PLAY_SVG; }
  });
  btnBgSpeed.addEventListener('click', function () {
    curSpeedIdx = (curSpeedIdx + 1) % SPEEDS.length;
    var sp = SPEEDS[curSpeedIdx];
    bgAudioEl.playbackRate = sp;
    bgAudioSpeedLabel.textContent = sp + 'x';
    btnBgSpeed.textContent = sp + 'x';
  });
  document.getElementById('btnBgStop').addEventListener('click', function () {
    bgAudioEl.pause(); bgAudioEl.src = ''; bgAudioBar.classList.remove('show');
  });

  // 6. Trình sửa Code (Ace IDE + Unsaved Changes Guard + YAML Linter)
  var editorModal = document.getElementById('editorModal'), edTitle = document.getElementById('edTitle'), edLang = document.getElementById('edLang');
  var dirtyDot = document.getElementById('dirtyDot');
  var aceContainer = document.getElementById('aceContainer'), edArea = document.getElementById('edArea'), mdView = document.getElementById('mdView');
  var edPreview = document.getElementById('edPreview'), edSave = document.getElementById('edSave'), edMdToggle = document.getElementById('edMdToggle');
  var edSubbar = document.getElementById('edSubbar'), edStatus = document.getElementById('edStatus'), yamlAlert = document.getElementById('yamlAlert');
  var minimapWrap = document.getElementById('minimapWrap'), minimapCanvas = document.getElementById('minimapCanvas'), minimapVp = document.getElementById('minimapVp');
  var aceEditor = null, currentEditUrl = '', currentExt = '', isMarkdownFile = false, mdPreviewActive = false, minimapEnabled = true;
  var originalContent = '', isDirty = false, isLoadingContent = false;
  var editorFontSize = parseInt(lsGet('wpro_fsize', '14'), 10) || 14;

  function updateDirtyState() {
    if (isLoadingContent || !currentEditUrl) return;
    var cur = getEditorContent();
    isDirty = (cur !== originalContent);
    dirtyDot.classList.toggle('show', isDirty);
    edSave.classList.toggle('unsaved', isDirty);
    var baseExt = (currentExt || 'TEXT').toUpperCase() + (isMarkdownFile ? ' • MARKDOWN' : '');
    edLang.textContent = baseExt + (isDirty ? ' • UNSAVED' : '');
  }

  window.addEventListener('beforeunload', function (e) {
    if (editorModal.classList.contains('show') && isDirty) {
      e.preventDefault();
      e.returnValue = '';
    }
  });

  function renderMinimap() {
    if (!aceEditor || !minimapEnabled || !minimapWrap.classList.contains('show')) return;
    var rect = minimapWrap.getBoundingClientRect();
    if (rect.height <= 0) return;
    minimapCanvas.width = 58;
    minimapCanvas.height = rect.height;
    var ctx = minimapCanvas.getContext('2d');
    ctx.clearRect(0, 0, 58, rect.height);
    var lines = aceEditor.session.getDocument().getAllLines();
    var total = Math.max(lines.length, 1);
    var step = Math.max(2, Math.min(4, rect.height / total));
    for (var i = 0; i < lines.length; i++) {
      var y = i * step;
      if (y > rect.height) break;
      var ln = lines[i];
      if (!ln || !ln.trim()) continue;
      var indent = ln.search(/\S|$/);
      var len = Math.min(48, Math.ceil((ln.length - indent) * 0.65));
      var trimmed = ln.trim();
      ctx.fillStyle = trimmed.indexOf('#') === 0 ? '#484f58' : (trimmed.indexOf(':') !== -1 ? '#58a6ff' : '#8b949e');
      ctx.fillRect(Math.min(18, 4 + indent * 1.5), y, Math.max(4, len), Math.max(1.2, step - 0.8));
    }
    var firstVis = aceEditor.getFirstVisibleRow();
    var lastVis = aceEditor.getLastVisibleRow();
    var vpTop = Math.min(rect.height - 20, (firstVis / total) * rect.height);
    var vpH = Math.max(20, ((lastVis - firstVis + 1) / total) * rect.height);
    minimapVp.style.top = vpTop + 'px';
    minimapVp.style.height = Math.min(rect.height, vpH) + 'px';
  }

  minimapWrap.addEventListener('mousedown', function (e) {
    if (!aceEditor) return;
    var jump = function (ev) {
      var r = minimapWrap.getBoundingClientRect();
      var ratio = Math.max(0, Math.min(1, (ev.clientY - r.top) / r.height));
      var targetRow = Math.floor(ratio * aceEditor.session.getLength());
      aceEditor.scrollToLine(targetRow, true, true, function () {});
      renderMinimap();
    };
    jump(e);
    var move = function (ev) { jump(ev); };
    var upEv = function () { window.removeEventListener('mousemove', move); window.removeEventListener('mouseup', upEv); };
    window.addEventListener('mousemove', move);
    window.addEventListener('mouseup', upEv);
  });

  function validateYamlContent() {
    if (!/^(yaml|yml)$/i.test(currentExt) || !window.jsyaml) {
      yamlAlert.classList.remove('show');
      if (aceEditor) aceEditor.session.clearAnnotations();
      return true;
    }
    try {
      // Bỏ các tag riêng của Home Assistant (!include, !secret, !input...) nhưng giữ tag chuẩn YAML (!!set, !!binary...)
      var src = getEditorContent().replace(/(^|[^!])![a-zA-Z_][a-zA-Z0-9_]*(?=[ \t\r\n]|$)/gm, '$1');
      // Home Assistant đọc YAML theo chuẩn 1.1 (PyYAML): dùng schema YAML 1.1 (js-yaml 5+), bản cũ dùng mặc định
      jsyaml.loadAll(src, { schema: jsyaml.YAML11_SCHEMA || jsyaml.DEFAULT_SCHEMA });
      yamlAlert.className = 'yaml-alert show yaml-ok';
      yamlAlert.textContent = '✓ Valid Home Assistant YAML syntax';
      if (aceEditor) aceEditor.session.clearAnnotations();
      return true;
    } catch (err) {
      var errLine = (err.mark && typeof err.mark.line === 'number') ? err.mark.line : 0;
      yamlAlert.className = 'yaml-alert show';
      yamlAlert.textContent = 'YAML Error (Line ' + (errLine + 1) + '): ' + err.reason;
      if (aceEditor) {
        aceEditor.session.setAnnotations([{
          row: errLine,
          column: (err.mark && err.mark.column) || 0,
          text: 'Home Assistant YAML: ' + err.reason,
          type: 'error'
        }]);
      }
      return false;
    }
  }

  function initAce() {
    if (aceEditor || !window.ace) return;
    ace.config.set('basePath', ingressPrefix + '/.fancyindex/vendor/ace/');
    aceEditor = ace.edit('aceContainer');
    aceEditor.setTheme('ace/theme/one_dark');
    aceEditor.setOptions({
      fontSize: editorFontSize + 'px',
      fontFamily: '"SF Mono", Menlo, Monaco, Consolas, monospace',
      showPrintMargin: false,
      tabSize: 2,
      useSoftTabs: true,
      wrap: false,
      scrollPastEnd: 0.3,
      enableMultiselect: true,
      useWorker: false
    });
    aceEditor.session.on('change', function () {
      validateYamlContent();
      updateDirtyState();
      renderMinimap();
    });
    aceEditor.session.on('changeScrollTop', function () { renderMinimap(); });
    aceEditor.selection.on('changeCursor', function () {
      var ranges = aceEditor.selection.getAllRanges ? aceEditor.selection.getAllRanges() : [];
      var curPos = aceEditor.getCursorPosition();
      edStatus.textContent = (ranges.length > 1 ? ranges.length + ' cursors • ' : '') + 'Ln ' + (curPos.row + 1) + ', Col ' + (curPos.column + 1);
    });
    aceEditor.commands.addCommand({ name: 'saveFile', bindKey: { win: 'Ctrl-S', mac: 'Command-S' }, exec: function () { promptSaveCurrentFile(); } });
  }

  edArea.addEventListener('input', function () {
    validateYamlContent();
    updateDirtyState();
  });

  function forceAceLayout() {
    if (!aceEditor) return;
    requestAnimationFrame(function () {
      aceEditor.resize(true);
      aceEditor.renderer.updateFull(true);
      renderMinimap();
    });
    setTimeout(function () {
      if (aceEditor) {
        aceEditor.resize(true);
        aceEditor.renderer.updateFull(true);
        renderMinimap();
      }
    }, 120);
  }
  window.addEventListener('resize', forceAceLayout);

  function getEditorContent() { return aceEditor ? aceEditor.getValue() : edArea.value; }
  function setEditorContent(val, ext) {
    isLoadingContent = true;
    initAce();
    edArea.readOnly = false;
    if (aceEditor) aceEditor.setReadOnly(false);
    if (aceEditor) {
      aceContainer.style.display = 'block'; edArea.style.display = 'none';
      minimapWrap.classList.toggle('show', minimapEnabled);
      aceEditor.session.setOption('useWorker', false);
      aceEditor.session.setMode('ace/mode/' + (ACE_MODES[ext] || 'yaml'));
      aceEditor.session.setValue(val);
      aceEditor.clearSelection();
      aceEditor.moveCursorTo(0, 0);
      aceEditor.session.getUndoManager().reset();
      forceAceLayout();
    } else {
      aceContainer.style.display = 'none'; minimapWrap.classList.remove('show'); edArea.style.display = 'block'; edArea.value = val;
    }
    originalContent = val;
    isDirty = false;
    isLoadingContent = false;
    dirtyDot.classList.remove('show');
    edSave.classList.remove('unsaved');
    validateYamlContent();
  }

  function toggleMarkdownPreview(forceState) {
    mdPreviewActive = typeof forceState === 'boolean' ? forceState : !mdPreviewActive;
    edMdToggle.classList.toggle('active', mdPreviewActive);
    edMdToggle.textContent = mdPreviewActive ? 'Edit Code' : 'Preview';
    if (mdPreviewActive) {
      var rawMd = getEditorContent();
      mdView.innerHTML = renderMarkdownSafe(rawMd);
      mdView.style.display = 'block'; aceContainer.style.display = 'none'; minimapWrap.classList.remove('show'); edArea.style.display = 'none';
    } else {
      mdView.style.display = 'none';
      if (aceEditor) { aceContainer.style.display = 'block'; minimapWrap.classList.toggle('show', minimapEnabled); forceAceLayout(); }
      else edArea.style.display = 'block';
    }
  }
  edMdToggle.addEventListener('click', function () { toggleMarkdownPreview(); });

  function openSmartViewer(item) {
    var label = item.name, href = item.href;
    var extMatch = /\.([a-z0-9]+)$/i.exec(label), ext = extMatch ? extMatch[1].toLowerCase() : '';
    if (IMG_EXT.test(ext)) { openMediaModal(label, href, 'img', ext); return; }
    if (VID_EXT.test(ext)) { openMediaModal(label, href, 'vid', ext); return; }
    if (AUD_EXT.test(ext)) { openMediaModal(label, href, 'aud', ext); return; }
    if (ext === 'pdf') { openPdfJsModal(label, href); return; }
    if (ARCH_EXT.test(ext)) { openArchiveInspector(label, href, ext); return; }
    if (BIN_HEX_EXT.test(ext)) { openHexViewer(label, href); return; }
    if (EDITABLE_EXT.test(ext) || EDITABLE_EXT.test(label) || !ext) openCodeEditor(label, href, ext || 'yaml');
    else openHexViewer(label, href);
  }

  function openPdfJsModal(label, href) {
    currentEditUrl = ''; isDirty = false; dirtyDot.classList.remove('show');
    edTitle.textContent = label; edLang.textContent = 'PDF.JS VIEWER';
    editorModal.classList.add('show');
    aceContainer.style.display = 'none'; minimapWrap.classList.remove('show'); edArea.style.display = 'none'; mdView.style.display = 'none';
    edSubbar.style.display = 'none'; edSave.style.display = 'none'; edMdToggle.style.display = 'none'; yamlAlert.classList.remove('show');
    edPreview.style.display = 'flex';
    var fullUrl = buildWebdavUrl(href);
    edPreview.innerHTML =
      '<div class="pdf-toolbar">' +
        '<button id="pdfPrev" class="ed-chip" type="button">◀ Prev</button>' +
        '<span id="pdfPageInfo">Loading PDF...</span>' +
        '<button id="pdfNext" class="ed-chip" type="button">Next ▶</button>' +
        '<button id="pdfZoomOut" class="ed-chip" type="button">−</button>' +
        '<button id="pdfZoomIn" class="ed-chip" type="button">＋</button>' +
      '</div>' +
      '<div style="overflow:auto;max-width:100%;max-height:78vh;display:grid;place-items:center"><canvas id="pdfCanvas"></canvas></div>';

    function pdfFallback() {
      edPreview.innerHTML = '<iframe src="' + esc(fullUrl) + '" style="width:100%;height:82vh;border:0;border-radius:8px;background:#fff"></iframe>';
    }
    var pdfCanvasEl = document.getElementById('pdfCanvas');
    loadPdfJs().then(function (pdfjsLib) {
    if (document.getElementById('pdfCanvas') !== pdfCanvasEl) return; // người dùng đã mở file khác
    if (!pdfjsLib) { pdfFallback(); return; }
    var pdfBase = ingressPrefix + '/.fancyindex/vendor/pdfjs/';
    pdfjsLib.GlobalWorkerOptions.workerSrc = pdfBase + 'pdf.worker.module.js';
    var pdfDoc = null, pageNum = 1, scale = 1.35;
    var canvas = document.getElementById('pdfCanvas'), ctx = canvas.getContext('2d'), info = document.getElementById('pdfPageInfo');

    function renderPage(num) {
      pdfDoc.getPage(num).then(function (page) {
        var viewport = page.getViewport({ scale: scale });
        canvas.height = viewport.height; canvas.width = viewport.width;
        page.render({ canvas: canvas, canvasContext: ctx, viewport: viewport });
        info.textContent = 'Page ' + num + ' / ' + pdfDoc.numPages + ' (' + Math.round(scale * 100) + '%)';
      });
    }
    pdfjsLib.getDocument({
      url: fullUrl, isEvalSupported: false, enableScripting: false,
      cMapUrl: pdfBase + 'cmaps/', cMapPacked: true,
      standardFontDataUrl: pdfBase + 'standard_fonts/', wasmUrl: pdfBase + 'wasm/'
    }).promise.then(function (doc) {
      pdfDoc = doc; renderPage(pageNum);
    }).catch(pdfFallback);

    document.getElementById('pdfPrev').addEventListener('click', function () { if (pdfDoc && pageNum > 1) { pageNum--; renderPage(pageNum); } });
    document.getElementById('pdfNext').addEventListener('click', function () { if (pdfDoc && pageNum < pdfDoc.numPages) { pageNum++; renderPage(pageNum); } });
    document.getElementById('pdfZoomIn').addEventListener('click', function () { if (pdfDoc) { scale = Math.min(3.0, scale + 0.25); renderPage(pageNum); } });
    document.getElementById('pdfZoomOut').addEventListener('click', function () { if (pdfDoc) { scale = Math.max(0.6, scale - 0.25); renderPage(pageNum); } });
    });
  }

  // pdf.js là ES module: chỉ nạp (import động) khi người dùng mở file PDF lần đầu
  var pdfJsPromise = null;
  function loadPdfJs() {
    if (window.pdfjsLib) return Promise.resolve(window.pdfjsLib);
    if (!pdfJsPromise) {
      pdfJsPromise = import(ingressPrefix + '/.fancyindex/vendor/pdfjs/pdf.module.js')
        .then(function (m) { window.pdfjsLib = m; return m; })
        .catch(function () { pdfJsPromise = null; return null; });
    }
    return pdfJsPromise;
  }

  function openHexViewer(label, href) {
    currentEditUrl = ''; isDirty = false; dirtyDot.classList.remove('show');
    edTitle.textContent = label; edLang.textContent = 'HEX / BINARY INSPECTOR';
    editorModal.classList.add('show');
    aceContainer.style.display = 'none'; minimapWrap.classList.remove('show'); edArea.style.display = 'none'; mdView.style.display = 'none';
    edSubbar.style.display = 'none'; edSave.style.display = 'none'; edMdToggle.style.display = 'none'; yamlAlert.classList.remove('show');
    edPreview.style.display = 'flex';
    edPreview.innerHTML = '<div style="color:#8b949e">Reading binary stream...</div>';

    var fullUrl = buildWebdavUrl(href);
    fetch(fullUrl, { headers: { 'Range': 'bytes=0-16383' }, credentials: 'same-origin' }).then(function (r) { return r.arrayBuffer(); }).then(function (buf) {
      var bytes = new Uint8Array(buf), maxLen = Math.min(bytes.length, 8192), rowsHtml = [];
      for (var offset = 0; offset < maxLen; offset += 16) {
        var offHex = ('00000000' + offset.toString(16)).slice(-8).toUpperCase();
        var hexPart = [], asciiPart = '';
        for (var i = 0; i < 16; i++) {
          if (offset + i < maxLen) {
            var b = bytes[offset + i];
            hexPart.push(('0' + b.toString(16)).slice(-2).toUpperCase());
            asciiPart += (b >= 32 && b <= 126) ? esc(String.fromCharCode(b)) : '·';
          } else {
            hexPart.push('  ');
            asciiPart += ' ';
          }
          if (i === 7) hexPart.push('');
        }
        rowsHtml.push('<div class="hex-row"><span class="hex-off">' + offHex + '</span><span class="hex-bytes">' + hexPart.join(' ') + '</span><span class="hex-ascii">' + asciiPart + '</span></div>');
      }
      var headNote = '<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px;color:#8b949e;font-size:12px;flex-wrap:wrap;gap:8px"><span>Showing first ' + fmtBytes(maxLen) + ' (Total: ' + fmtBytes(bytes.length) + ')</span><button id="btnForceTextEdit" class="ed-chip" type="button">Force Open in Text Editor</button></div>';
      edPreview.innerHTML = '<div class="hex-wrap">' + headNote + (rowsHtml.join('') || '<div>Empty file (0 bytes)</div>') + '</div>';
      var forceBtn = document.getElementById('btnForceTextEdit');
      if (forceBtn) forceBtn.addEventListener('click', function () { openCodeEditor(label, href, 'txt'); });
    }).catch(function (e) {
      edPreview.innerHTML = '<div style="color:var(--red)">Failed to read binary file: ' + esc(e.message) + '</div>';
    });
  }

  function openArchiveInspector(label, href, ext) {
    currentEditUrl = ''; isDirty = false; dirtyDot.classList.remove('show');
    edTitle.textContent = label; edLang.textContent = ext.toUpperCase() + ' ARCHIVE INSPECTOR';
    editorModal.classList.add('show');
    aceContainer.style.display = 'none'; minimapWrap.classList.remove('show'); edArea.style.display = 'none'; mdView.style.display = 'none';
    edSubbar.style.display = 'none'; edSave.style.display = 'none'; edMdToggle.style.display = 'none'; yamlAlert.classList.remove('show');
    edPreview.style.display = 'flex'; edPreview.innerHTML = '<div style="color:#8b949e">Reading archive contents...</div>';

    var archUrl = buildWebdavUrl(href);
    headSize(archUrl).then(function (size) {
      if (size > MAX_ARCHIVE_BYTES) throw new Error('archive is ' + fmtBytes(size) + ' — too large to inspect in the browser, download it instead');
      return fetch(archUrl, { credentials: 'same-origin' });
    }).then(function (r) { return r.arrayBuffer(); }).then(function (buf) {
      return ext === 'zip' ? needLibs(['zip']).then(function () { return buf; }) : buf;
    }).then(function (buf) {
      if (ext === 'zip' && window.JSZip) {
        return JSZip.loadAsync(buf).then(function (zip) {
          var items = [];
          zip.forEach(function (relPath, file) { items.push('<div class="arch-item"><span>' + esc(relPath) + '</span><span>' + (file.dir ? 'DIR' : '') + '</span></div>'); });
          edPreview.innerHTML = '<div class="arch-list">' + (items.join('') || '<div class="arch-item">Empty archive</div>') + '</div>';
        });
      } else {
        var view = new Uint8Array(buf), pos = 0, items = [];
        while (pos + 512 <= view.length && items.length < 300) {
          var name = '';
          for (var i = 0; i < 100 && view[pos + i] !== 0; i++) name += String.fromCharCode(view[pos + i]);
          if (!name) break;
          var sizeOct = '';
          for (var j = 124; j < 136 && view[pos + j] !== 0 && view[pos + j] !== 32; j++) sizeOct += String.fromCharCode(view[pos + j]);
          var size = parseInt(sizeOct, 8) || 0;
          items.push('<div class="arch-item"><span>' + esc(name) + '</span><span>' + (size ? (size / 1024).toFixed(1) + ' KB' : '') + '</span></div>');
          pos += 512 + Math.ceil(size / 512) * 512;
        }
        edPreview.innerHTML = '<div class="arch-list">' + (items.join('') || '<div class="arch-item">Compressed TAR archive — Download to extract</div>') + '</div>';
      }
    }).catch(function (e) { edPreview.innerHTML = '<div style="color:var(--red)">Could not inspect archive: ' + esc(e.message) + '</div>'; });
  }

  function openMediaModal(label, href, type, ext) {
    currentEditUrl = ''; isDirty = false; dirtyDot.classList.remove('show');
    edTitle.textContent = label; edLang.textContent = ext.toUpperCase() + ' MEDIA PLAYER';
    editorModal.classList.add('show');
    aceContainer.style.display = 'none'; minimapWrap.classList.remove('show'); edArea.style.display = 'none'; mdView.style.display = 'none';
    edSubbar.style.display = 'none'; edSave.style.display = 'none'; edMdToggle.style.display = 'none'; yamlAlert.classList.remove('show');
    edPreview.style.display = 'flex';
    var fullUrl = buildWebdavUrl(href);
    if (type === 'img') {
      edPreview.innerHTML = '<img src="' + esc(fullUrl) + '" alt="' + esc(label) + '">';
      return;
    }
    var mediaBox = type === 'vid'
      ? '<video id="proMediaEl" src="' + esc(fullUrl) + '" controls autoplay playsinline></video>'
      : '<div class="ios-player-card">' +
          '<div class="ios-art-big"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/></svg></div>' +
          '<div class="ios-track-title">' + esc(label) + '</div>' +
          '<audio id="proMediaEl" src="' + esc(fullUrl) + '" controls autoplay></audio>' +
        '</div>';

    var speedBtns = [0.5, 0.75, 1.0, 1.25, 1.5, 2.0].map(function (s) {
      return '<button class="ed-chip spd-btn' + (s === 1.0 ? ' active' : '') + '" data-spd="' + s + '" type="button">' + s + 'x</button>';
    }).join('');
    var ctrlBar =
      '<div class="media-ctrl-bar">' +
        '<div class="media-row">' + speedBtns + '</div>' +
        '<div class="media-row">' +
          '<button id="medBack10" class="ed-chip" type="button">↺ -10s</button>' +
          '<button id="medFwd10" class="ed-chip" type="button">↻ +10s</button>' +
          '<button id="medBgPlay" class="ed-chip" style="border-color:var(--blue);color:#58a6ff" type="button">Play in Background</button>' +
        '</div>' +
      '</div>';
    edPreview.innerHTML = mediaBox + ctrlBar;

    var mediaEl = document.getElementById('proMediaEl');
    document.getElementById('medBack10').addEventListener('click', function () { mediaEl.currentTime = Math.max(0, mediaEl.currentTime - 10); });
    document.getElementById('medFwd10').addEventListener('click', function () { mediaEl.currentTime = Math.min(mediaEl.duration || 99999, mediaEl.currentTime + 10); });
    [].slice.call(edPreview.querySelectorAll('.spd-btn')).forEach(function (b) {
      b.addEventListener('click', function () {
        var sp = parseFloat(this.getAttribute('data-spd'));
        mediaEl.playbackRate = sp;
        [].slice.call(edPreview.querySelectorAll('.spd-btn')).forEach(function (x) { x.classList.remove('active'); });
        this.classList.add('active');
      });
    });
    document.getElementById('medBgPlay').addEventListener('click', function () {
      var curT = mediaEl.currentTime || 0, curR = mediaEl.playbackRate || 1.0;
      mediaEl.pause();
      editorModal.classList.remove('show', 'zen');
      edPreview.innerHTML = '';
      startBackgroundAudio(label, fullUrl, curT, curR);
    });
  }

  function openCodeEditor(label, href, ext, isBrandNewFile) {
    currentEditUrl = buildWebdavUrl(href);
    currentExt = ext;
    edTitle.textContent = label;
    isMarkdownFile = /^(md|markdown)$/i.test(ext);
    edLang.textContent = (ext || 'TEXT').toUpperCase() + (isMarkdownFile ? ' • MARKDOWN' : '');
    editorModal.classList.add('show');
    edPreview.style.display = 'none'; edPreview.innerHTML = ''; mdView.style.display = 'none';
    edSubbar.style.display = 'flex'; edSave.style.display = 'inline-flex';
    edMdToggle.style.display = isMarkdownFile ? 'inline-flex' : 'none';
    mdPreviewActive = false; edMdToggle.classList.remove('active'); edMdToggle.textContent = 'Preview';
    edStatus.textContent = 'Loading...';
    edSave.disabled = true;

    // Editor libraries first (loaded once, usually already prefetched); ignore if another file was opened meanwhile
    var myUrl = currentEditUrl;
    needLibs(['ace', 'yaml'].concat(isMarkdownFile ? ['md'] : [])).then(function () {
      if (currentEditUrl !== myUrl || !editorModal.classList.contains('show')) return;
      if (isBrandNewFile) {
        edSave.disabled = false;
        setEditorContent('', ext);
        edStatus.textContent = 'UTF-8 • New File';
        return;
      }

      function loadEditorText() {
      var sep = currentEditUrl.indexOf('?') === -1 ? '?' : '&';
      fetch(currentEditUrl + sep + '_ts=' + Date.now(), {
        cache: 'no-store',
        credentials: 'same-origin',
        headers: { 'Accept': 'text/plain, */*' }
      }).then(function (r) {
        if (!r.ok) throw new Error('HTTP ' + r.status);
        return r.text();
      }).then(function (txt) {
        edSave.disabled = false;
        setEditorContent(txt, ext);
        // Binary guard: decoding binary data as UTF-8 is lossy, so saving would corrupt the file.
        if (txt.indexOf('\u0000') !== -1 || txt.indexOf('�') !== -1) {
          edSave.disabled = true; edArea.readOnly = true;
          if (aceEditor) aceEditor.setReadOnly(true);
          edStatus.textContent = 'Binary file • read-only';
          showIosDialog({
            type: 'warn',
            title: 'Binary File Detected',
            message: '<b>' + esc(label) + '</b> does not look like a text file. Saving it from the text editor would corrupt it, so it was opened read-only.',
            buttons: [
              { label: 'Hex Inspector', role: 'primary', onClick: function () { openHexViewer(label, href); } },
              { label: 'Edit Anyway (risky)', role: 'danger', onClick: function () {
                edSave.disabled = false; edArea.readOnly = false;
                if (aceEditor) aceEditor.setReadOnly(false);
                edStatus.textContent = 'Editing binary — save at your own risk';
              }},
              { label: 'Close', role: 'cancel', onClick: function () { forceCloseEditor(); } }
            ]
          });
          return;
        }
        var lineCount = txt ? txt.split('\n').length : 1;
        edStatus.textContent = 'UTF-8 • ' + lineCount + (lineCount === 1 ? ' line' : ' lines') + (txt === '' ? ' (Empty file)' : '');
        if (isMarkdownFile && txt.trim().length > 0) toggleMarkdownPreview(true);
      }).catch(function (err) {
        edSave.disabled = true;
        edStatus.textContent = 'Load Error';
        showIosDialog({
          type: 'danger',
          title: 'Could Not Load File',
          message: 'Failed to load <b>' + esc(label) + '</b> (' + esc(err.message) + '). Saving is disabled to protect your existing file.',
          buttons: [
            { label: 'Retry Loading', role: 'primary', onClick: function () { openCodeEditor(label, href, ext, false); } },
            { label: 'Close Editor', role: 'cancel', onClick: function () { forceCloseEditor(); } }
          ]
        });
      });
      }

      // Size guard: huge files freeze the browser tab and risk data loss on save.
      headSize(currentEditUrl).then(function (size) {
        if (size > MAX_EDIT_BYTES) {
          edSave.disabled = true; edStatus.textContent = 'Too large to edit';
          showIosDialog({
            type: 'warn',
            title: 'File Too Large to Edit',
            message: '<b>' + esc(label) + '</b> is ' + fmtBytes(size) + '. Editing files over ' + fmtBytes(MAX_EDIT_BYTES) + ' in the browser can freeze the page or corrupt the file.',
            buttons: [
              { label: 'Hex Inspector', role: 'primary', onClick: function () { openHexViewer(label, href); } },
              { label: 'Close', role: 'cancel', onClick: function () { forceCloseEditor(); } }
            ]
          });
          return;
        }
        loadEditorText();
      });
    });
  }

  function executeSaveFile(onSuccessCallback) {
    if (!currentEditUrl) return;
    edSave.disabled = true;
    edStatus.textContent = 'Saving...';
    var contentToSave = getEditorContent();

    fetch(currentEditUrl, {
      method: 'PUT',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'text/plain; charset=utf-8' },
      body: contentToSave
    }).then(function (r) {
      edSave.disabled = false;
      if (r.ok || r.status === 201 || r.status === 204) {
        originalContent = contentToSave;
        isDirty = false;
        dirtyDot.classList.remove('show');
        edSave.classList.remove('unsaved');
        edLang.textContent = (currentExt || 'TEXT').toUpperCase() + (isMarkdownFile ? ' • MARKDOWN' : '');
        edStatus.textContent = 'Saved ' + new Date().toLocaleTimeString();
        showToast('✓ Saved ' + edTitle.textContent);
        edSave.textContent = '✓ Saved'; edSave.classList.add('saved-ok');
        clearTimeout(edSave._t);
        edSave._t = setTimeout(function () { edSave.textContent = 'Save'; edSave.classList.remove('saved-ok'); }, 1800);
        if (isMarkdownFile && mdPreviewActive) toggleMarkdownPreview(true);
        if (onSuccessCallback) onSuccessCallback();
      } else {
        throw new Error('HTTP ' + r.status);
      }
    }).catch(function (err) {
      edSave.disabled = false;
      showIosDialog({
        type: 'danger',
        title: 'Save Failed',
        message: 'Could not save <b>' + esc(edTitle.textContent) + '</b>: ' + esc(err.message),
        buttons: [{ label: 'OK', role: 'primary' }]
      });
    });
  }

  function promptSaveCurrentFile(onSuccessCallback) {
    if (!currentEditUrl) return;
    var yamlOk = validateYamlContent();
    if (!yamlOk) {
      showIosDialog({
        type: 'warn',
        title: 'YAML Syntax Error',
        message: 'This file contains a YAML syntax error. Saving now may prevent Home Assistant from reloading configuration. Save anyway?',
        buttons: [
          { label: 'Save Anyway', role: 'danger', onClick: function () { executeSaveFile(onSuccessCallback); } },
          { label: 'Cancel & Fix', role: 'cancel' }
        ]
      });
      return;
    }
    showIosDialog({
      type: 'info',
      title: 'Save Changes?',
      message: 'Do you want to save your changes to <b>' + esc(edTitle.textContent) + '</b>?',
      buttons: [
        { label: 'Save File', role: 'primary', onClick: function () { executeSaveFile(onSuccessCallback); } },
        { label: 'Cancel', role: 'cancel' }
      ]
    });
  }

  function forceCloseEditor() {
    isDirty = false;
    currentEditUrl = '';
    dirtyDot.classList.remove('show');
    edSave.classList.remove('unsaved');
    editorModal.classList.remove('show', 'zen');
    edPreview.innerHTML = '';
    yamlAlert.classList.remove('show');
  }

  edSave.addEventListener('click', function () { promptSaveCurrentFile(); });
  document.getElementById('edClose').addEventListener('click', function () {
    if (currentEditUrl && isDirty) {
      showIosDialog({
        type: 'warn',
        title: 'Unsaved Changes',
        message: 'You have unsaved edits in <b>' + esc(edTitle.textContent) + '</b>. What would you like to do?',
        buttons: [
          { label: 'Save & Close', role: 'primary', onClick: function () { executeSaveFile(forceCloseEditor); } },
          { label: 'Discard Changes', role: 'danger', onClick: function () { forceCloseEditor(); } },
          { label: 'Keep Editing', role: 'cancel' }
        ]
      });
    } else {
      forceCloseEditor();
    }
  });

  document.getElementById('edUndo').addEventListener('click', function () { if (aceEditor) aceEditor.undo(); });
  document.getElementById('edRedo').addEventListener('click', function () { if (aceEditor) aceEditor.redo(); });
  document.getElementById('edFind').addEventListener('click', function () { if (aceEditor) aceEditor.execCommand('find'); });
  document.getElementById('edMultiCursor').addEventListener('click', function () {
    if (!aceEditor) return;
    aceEditor.execCommand('selectMoreAfter');
    showToast('Multi-Cursor: Hold Alt/Option + Click or tap ✚ Cursor');
  });
  document.getElementById('edTab').addEventListener('click', function () { if (aceEditor) aceEditor.indent(); });
  document.getElementById('edComment').addEventListener('click', function () { if (aceEditor) aceEditor.toggleCommentLines(); });
  document.getElementById('edFontUp').addEventListener('click', function () {
    editorFontSize = Math.min(24, editorFontSize + 1);
    lsSet('wpro_fsize', editorFontSize);
    if (aceEditor) aceEditor.setFontSize(editorFontSize + 'px');
    showToast('Font size: ' + editorFontSize + 'px');
  });
  document.getElementById('edFontDown').addEventListener('click', function () {
    editorFontSize = Math.max(10, editorFontSize - 1);
    lsSet('wpro_fsize', editorFontSize);
    if (aceEditor) aceEditor.setFontSize(editorFontSize + 'px');
    showToast('Font size: ' + editorFontSize + 'px');
  });
  document.getElementById('edWrap').addEventListener('click', function () {
    if (aceEditor) { var w = aceEditor.session.getUseWrapMode(); aceEditor.session.setUseWrapMode(!w); showToast(!w ? 'Word Wrap: On' : 'Word Wrap: Off'); }
  });
  document.getElementById('edMinimapToggle').addEventListener('click', function () {
    minimapEnabled = !minimapEnabled;
    this.classList.toggle('active', minimapEnabled);
    minimapWrap.classList.toggle('show', minimapEnabled && !mdPreviewActive);
    forceAceLayout();
  });
  document.getElementById('edZen').addEventListener('click', function () {
    editorModal.classList.toggle('zen');
    forceAceLayout();
  });

  // 7. System Operations, Multi-Protocol Connect Hub & Security Suite Modal
  var suiteModal = document.getElementById('suiteModal'), suiteTitle = document.getElementById('suiteTitle'), suiteBody = document.getElementById('suiteBody');
  var IC_TERM = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="4" width="20" height="16" rx="3"/><path d="M7 9l3 3-3 3M12 15h5"/></svg>';
  var IC_DISK = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M21.21 15.89A10 10 0 1 1 8 2.83"/><path d="M22 12A10 10 0 0 0 12 2v10z"/></svg>';
  var IC_SNAP = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 8v13H3V8"/><path d="M1 3h22v5H1z"/><path d="M10 12h4"/></svg>';
  var IC_GLOBE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>';
  var IC_SHIELD = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="M9 12l2 2 4-4"/></svg>';
  var IC_SHARE = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8"/><polyline points="16 6 12 2 8 6"/><line x1="12" y1="2" x2="12" y2="15"/></svg>';

  function openSuiteModal(titleHtml, htmlContent) {
    suiteTitle.innerHTML = titleHtml;
    suiteBody.innerHTML = htmlContent;
    suiteModal.classList.add('show');
  }
  document.getElementById('suiteClose').addEventListener('click', function () { suiteModal.classList.remove('show'); suiteBody.innerHTML = ''; });
  suiteModal.addEventListener('click', function (e) { if (e.target === suiteModal) { suiteModal.classList.remove('show'); suiteBody.innerHTML = ''; } });

  // 7A. Web Terminal
  document.getElementById('btnSysTerm').addEventListener('click', function () { needLibs(['term']).then(openWebTerminal); });
  function openWebTerminal() {
    openSuiteModal(IC_TERM + '<span>Web Terminal</span>',
      '<div style="display:flex;justify-content:space-between;align-items:center;margin-bottom:10px;gap:8px;flex-wrap:wrap">' +
        '<span style="font-size:12.5px;color:var(--muted)">Path: <b style="color:#fff">' + esc(p) + '</b></span>' +
        '<div style="display:flex;gap:6px;flex-wrap:wrap">' +
          '<button id="btnQuickDf" class="ed-chip" type="button">df -h</button>' +
          '<button id="btnQuickLs" class="ed-chip" type="button">ls -la</button>' +
          '<button id="btnQuickGit" class="ed-chip" type="button">git status</button>' +
          '<button id="btnQuickGitPull" class="ed-chip" type="button">git pull</button>' +
        '</div>' +
      '</div>' +
      '<div class="term-frame">' +
        '<div id="xtermBox" style="width:100%;height:310px;padding:8px"></div>' +
        '<form id="termCmdForm" style="display:flex;border-top:1px solid #30363d;background:#0d1117">' +
          '<span style="padding:9px 10px;color:#30d158;font-family:monospace;font-weight:700">$</span>' +
          '<input id="termCmdInput" type="text" placeholder="Enter command (e.g. df -h, git pull)..." autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false" style="flex:1;min-width:0;background:transparent;border:0;color:#fff;font-family:monospace;font-size:14px;outline:none">' +
          '<button type="submit" class="ed-btn save" style="border-radius:0;height:38px">Run</button>' +
        '</form>' +
      '</div>'
    );

    var box = document.getElementById('xtermBox');
    var term = window.Terminal ? new Terminal({ cursorBlink: true, fontSize: 12.5, rows: 17, theme: { background: '#000000' } }) : null;
    if (term) {
      term.open(box);
      term.writeln('\x1b[1;36mOmniDrive Pro System Shell\x1b[0m');
      term.writeln('Working directory: \x1b[1;33m' + p + '\x1b[0m');
    } else {
      box.style.cssText = 'height:310px;overflow:auto;padding:10px;font-family:monospace;white-space:pre-wrap;color:#e6edf3;font-size:12.5px';
      box.textContent = 'OmniDrive Pro System Shell\nWorking directory: ' + p + '\n';
    }

    function runCmd(cmd) {
      if (!cmd) return;
      if (term) term.writeln('\r\n\x1b[1;32mroot@omnidrive:' + p + '# \x1b[0m' + cmd);
      else box.textContent += '\nroot@omnidrive:' + p + '# ' + cmd + '\n';
      fetch(apiUrl('exec'), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cmd: cmd, cwd: p }) })
        .then(function (r) { return r.json(); })
        .then(function (res) {
          var out = (res.output || '(done)\n').replace(/\r?\n/g, '\r\n');
          if (term) term.write(out);
          else { box.textContent += res.output || ''; box.scrollTop = box.scrollHeight; }
        });
    }
    document.getElementById('termCmdForm').addEventListener('submit', function (e) {
      e.preventDefault();
      var inp = document.getElementById('termCmdInput');
      var c = inp.value.trim(); inp.value = '';
      runCmd(c);
    });
    document.getElementById('btnQuickDf').addEventListener('click', function () { runCmd('df -h'); });
    document.getElementById('btnQuickLs').addEventListener('click', function () { runCmd('ls -la'); });
    document.getElementById('btnQuickGit').addEventListener('click', function () { runCmd('git status'); });
    document.getElementById('btnQuickGitPull').addEventListener('click', function () { runCmd('git pull'); });
  }

  // 7B. Disk Usage Analytics
  document.getElementById('btnSysDisk').addEventListener('click', function () {
    openSuiteModal(IC_DISK + '<span>Storage Analytics</span>', '<div style="text-align:center;padding:30px;color:var(--muted)">Calculating folder sizes...</div>');
    fetch(apiUrl('disk')).then(function (r) { return r.json(); }).then(function (d) {
      if (d.error) throw new Error(d.error);
      var palette = ['#0a84ff', '#30d158', '#ff9f0a', '#bf5af2', '#ff453a', '#5ac8fa', '#ffd60a', '#64d2ff'];
      var folders = (d.folders || []).sort(function (a, b) { return b.bytes - a.bytes; });
      var R = 70, C = 2 * Math.PI * R, offset = 0;
      var circles = '', legend = '';
      var denom = Math.max(d.total || 1, 1);

      folders.forEach(function (f, idx) {
        var col = palette[idx % palette.length];
        var frac = Math.max(0, Math.min(1, f.bytes / denom));
        var dash = frac * C;
        circles += '<circle r="' + R + '" cx="90" cy="90" fill="transparent" stroke="' + col + '" stroke-width="22" stroke-dasharray="' + dash.toFixed(2) + ' ' + C.toFixed(2) + '" stroke-dashoffset="' + (-offset).toFixed(2) + '" transform="rotate(-90 90 90)"/>';
        offset += dash;
        legend += '<div class="legend-item"><div class="legend-left"><span class="legend-dot" style="background:' + col + '"></span><b>/' + esc(f.name) + '</b></div><span>' + fmtBytes(f.bytes) + '</span></div>';
      });

      // "Other": space used on the disk that is not inside the listed shares (OS, apps, containers, unlisted folders).
      // Computed from the disk totals, so no extra scan is needed. Skipped when a folder size is unknown or the shares overlap.
      var known = 0, unknownSize = false;
      folders.forEach(function (f) { if (typeof f.bytes === 'number') known += f.bytes; else unknownSize = true; });
      var otherBytes = (d.used || 0) - known;
      if (!unknownSize && otherBytes > 0) {
        var oFrac = Math.max(0, Math.min(1, otherBytes / denom)), oDash = oFrac * C;
        circles += '<circle r="' + R + '" cx="90" cy="90" fill="transparent" stroke="#8e8e93" stroke-width="22" stroke-dasharray="' + oDash.toFixed(2) + ' ' + C.toFixed(2) + '" stroke-dashoffset="' + (-offset).toFixed(2) + '" transform="rotate(-90 90 90)"/>';
        legend += '<div class="legend-item"><div class="legend-left"><span class="legend-dot" style="background:#8e8e93"></span><b>Other</b></div><span>' + fmtBytes(otherBytes) + '</span></div>';
      }

      var usedPct = Math.round((d.used / denom) * 100);
      suiteBody.innerHTML =
        '<div class="disk-sum" style="display:grid;grid-template-columns:repeat(3,minmax(0,1fr));background:rgba(38,44,58,.52);padding:12px;border-radius:14px;border:1px solid rgba(255,255,255,.09);margin-bottom:16px;gap:8px;text-align:center">' +
          '<div><span style="color:var(--muted);font-size:11px;display:block">TOTAL</span><b style="font-size:15px">' + fmtBytes(d.total) + '</b></div>' +
          '<div><span style="color:var(--muted);font-size:11px;display:block">USED (' + usedPct + '%)</span><b style="font-size:15px;color:var(--orange)">' + fmtBytes(d.used) + '</b></div>' +
          '<div><span style="color:var(--muted);font-size:11px;display:block">AVAILABLE</span><b style="font-size:15px;color:var(--green)">' + fmtBytes(d.free) + '</b></div>' +
        '</div>' +
        '<div class="disk-grid">' +
          '<div class="donut-box">' +
            '<svg width="180" height="180" viewBox="0 0 180 180">' +
              '<circle r="' + R + '" cx="90" cy="90" fill="transparent" stroke="rgba(255,255,255,0.08)" stroke-width="22"/>' +
              circles +
            '</svg>' +
            '<div class="donut-center"><b>' + usedPct + '%</b><span>Used</span></div>' +
          '</div>' +
          '<div class="legend-list">' + legend + '</div>' +
        '</div>';
    }).catch(function (e) {
      suiteBody.innerHTML = '<div style="color:var(--red)">Error loading disk analytics: ' + esc(e.message) + '</div>';
    });
  });

  // 7C. Quick Snapshot / Backup to Zip
  document.getElementById('btnSysSnap').addEventListener('click', function () {
    var isHA = isHAEnv; // Home Assistant hay Docker (kể cả khi mở bằng tên miền Cloudflare, không qua Ingress)
    var htmlContent = '<p style="margin:0 0 12px;color:var(--muted);font-size:13.5px;line-height:1.45">Create an instant <code>.zip</code> backup directly inside your <code>/backup</code> folder.</p><div class="snap-stack">';

    if (isHA) {
      htmlContent += 
        '<button class="snap-card primary" data-target="config" type="button">' +
          '<div class="snap-ic">' + IC_SNAP + '</div>' +
          '<div class="snap-txt"><b>Backup Entire /config Folder</b><span>Compresses all YAML, custom_components &amp; storage (excludes heavy DB/logs)</span></div>' +
        '</button>' +
        '<button class="snap-card" data-target="automations" type="button">' +
          '<div class="snap-ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M19.1 4.9L17 7M7 17l-2.1 2.1"/></svg></div>' +
          '<div class="snap-txt"><b>Backup Automations &amp; Scripts Only</b><span>Fast lightweight snapshot of automations, scripts, scenes &amp; packages</span></div>' +
        '</button>';
    } else {
      htmlContent += 
        '<button class="snap-card primary" data-target="storage" type="button">' +
          '<div class="snap-ic">' + IC_SNAP + '</div>' +
          '<div class="snap-txt"><b>Backup Entire Storage Folder</b><span>Compresses all files in the /storage directory</span></div>' +
        '</button>' +
        '<button class="snap-card" data-target="current" type="button">' +
          '<div class="snap-ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg></div>' +
          '<div class="snap-txt"><b>Backup Current Directory</b><span>Compresses only the folder you are currently viewing: ' + esc(p) + '</span></div>' +
        '</button>';
    }

    // Thêm khung trạng thái và 2 nút Cancel / Start Backup
    htmlContent += 
      '</div>' +
      '<div id="snapStatus" style="padding:12px 14px;border-radius:12px;background:rgba(0,0,0,.38);border:1px solid rgba(255,255,255,.08);font-family:monospace;font-size:12.5px;color:var(--muted);word-break:break-word;margin-bottom:14px">Ready to create snapshot.</div>' +
      '<div style="display:flex;gap:8px;">' +
        '<button id="snapBtnCancel" class="act-btn" type="button" style="flex:1"><span>Cancel</span></button>' +
        '<button id="snapBtnCreate" class="act-btn" type="button" style="flex:1;background:var(--blue);border-color:var(--blue);color:#fff;box-shadow:0 6px 20px rgba(10,132,255,.38);font-weight:600"><span>Start Backup</span></button>' +
      '</div>';

    openSuiteModal(IC_SNAP + '<span>Quick Snapshot to Zip</span>', htmlContent);

    var selectedTarget = isHA ? 'config' : 'storage';
    var cards = [].slice.call(suiteBody.querySelectorAll('.snap-card'));

    // Xử lý khi click chọn thẻ Card
    cards.forEach(function(card) {
      card.addEventListener('click', function() {
        cards.forEach(function(c) { c.classList.remove('primary'); });
        this.classList.add('primary');
        selectedTarget = this.getAttribute('data-target');
        var st = document.getElementById('snapStatus');
        st.style.color = 'var(--muted)';
        st.textContent = 'Selected: ' + selectedTarget.toUpperCase() + '. Ready to backup.';
      });
    });

    // Nút Hủy
    document.getElementById('snapBtnCancel').addEventListener('click', function() {
      document.getElementById('suiteClose').click();
    });

    // Nút Bắt đầu Backup (Hiển thị bảng xác nhận)
    document.getElementById('snapBtnCreate').addEventListener('click', function() {
      var targetName = selectedTarget === 'config' ? '/config Folder' :
                       selectedTarget === 'automations' ? 'Automations & Scripts' :
                       selectedTarget === 'storage' ? '/storage Folder' :
                       'Current Directory (' + p + ')';
      
      showIosDialog({
        type: 'warn',
        title: 'Confirm Snapshot',
        message: 'Are you sure you want to compress <b>' + targetName + '</b>? This might take a while depending on the size.',
        buttons: [
          { label: 'Start Backup', role: 'primary', onClick: function () { triggerSnap(selectedTarget); } },
          { label: 'Cancel', role: 'cancel' }
        ]
      });
    });

    function triggerSnap(target) {
      var st = document.getElementById('snapStatus');
      st.style.color = '#58a6ff';
      st.textContent = 'Compressing files into /backup ... Please wait...';
      
      fetch(apiUrl('snapshot'), { 
        method: 'POST', 
        headers: { 'Content-Type': 'application/json' }, 
        body: JSON.stringify({ target: target, cwd: p }) 
      })
      .then(function (r) { return r.json(); })
      .then(function (res) {
        if (!res.ok) throw new Error(res.error || 'Snapshot failed');
        st.style.color = '#30d158';
        st.innerHTML = '✓ Snapshot saved: <b>' + esc(res.path) + '</b> (' + res.size_kb + ' KB)';
        showToast('Saved to ' + res.path);
      }).catch(function (e) {
        st.style.color = 'var(--red)';
        st.textContent = 'Error: ' + e.message;
      });
    }
  });

  // 7D. Multi-Protocol Connect Hub
  document.getElementById('btnSysConnect').addEventListener('click', function () {
    openSuiteModal(IC_GLOBE + '<span>Connect</span>', '<div style="text-align:center;padding:24px;color:var(--muted)">Loading active protocols...</div>');
    fetch(apiUrl('protocols')).then(function (r) { return r.json(); }).then(function (info) {
      var webHost = location.hostname || 'localhost';
      var lanHost = info.lan_ip || webHost;
      var smbPort = info.smb_port || 445;
      var sftpPort = info.sftp_port || 2222;
      var ftpPort = info.ftp_port || 2121;
      var extPort = info.ext_port || 8090;
      var user = info.default_user || 'admin';

      var webdavUrl = info.public_url ? (String(info.public_url).replace(/\/+$/, '') + '/') : ingressPrefix ? (location.protocol + '//' + lanHost + ':' + extPort + '/') : (location.origin + '/');
      var smbPortStr = (smbPort && smbPort !== 445) ? (':' + smbPort) : '';
      var smbUrl = 'smb://' + lanHost + smbPortStr + '/OmniDrive';
      var winUnc = '\\\\' + lanHost + (smbPort !== 445 ? ('@' + smbPort) : '') + '\\OmniDrive';
      var sftpUrl = 'sftp://' + user + '@' + lanHost + ':' + sftpPort + '/';
      var ftpUrl = 'ftp://' + user + '@' + lanHost + ':' + ftpPort + '/';

      suiteBody.innerHTML =
        '<p style="margin:0 0 12px;color:var(--muted);font-size:13px;line-height:1.45">Tap any protocol card below to copy its connection address. Direct TCP protocols (SMB/SFTP/FTP) use your LAN/Tailscale IP (<b>' + esc(lanHost) + '</b>), while WebDAV works over both LAN and Cloudflare Tunnel.</p>' +
        '<div class="snap-stack">' +
          '<button class="snap-card primary proto-copy" data-copy="' + esc(smbUrl) + '" type="button">' +
            '<div class="snap-ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><rect x="2" y="3" width="20" height="14" rx="2"/><line x1="8" y1="21" x2="16" y2="21"/><line x1="12" y1="17" x2="12" y2="21"/></svg></div>' +
            '<div class="snap-txt"><b>SMB / Samba • Port ' + esc(smbPort) + ' (' + (info.smb ? 'Active' : 'Disabled') + ')</b><span>macOS Finder, FE File Explorer &amp; Infuse: <code>' + esc(smbUrl) + '</code><br>Windows Explorer: <code>' + esc(winUnc) + '</code></span></div>' +
          '</button>' +
          '<button class="snap-card proto-copy" data-copy="' + esc(sftpUrl) + '" type="button">' +
            '<div class="snap-ic">' + IC_TERM + '</div>' +
            '<div class="snap-txt"><b>SFTP (SSH File Transfer) • Port ' + esc(sftpPort) + ' (' + (info.sftp ? 'Active' : 'Disabled') + ')</b><span>Termius, Cyberduck, FileZilla, FE File Explorer: <code>' + esc(sftpUrl) + '</code></span></div>' +
          '</button>' +
          '<button class="snap-card proto-copy" data-copy="' + esc(ftpUrl) + '" type="button">' +
            '<div class="snap-ic">' + IC_SHARE + '</div>' +
            '<div class="snap-txt"><b>FTP Server • Port ' + esc(ftpPort) + ' (' + (info.ftp ? 'Active' : 'Disabled') + ')</b><span>Standard FTP Clients &amp; Network Scanners: <code>' + esc(ftpUrl) + '</code></span></div>' +
          '</button>' +
          '<button class="snap-card proto-copy" data-copy="' + esc(webdavUrl) + '" type="button">' +
            '<div class="snap-ic">' + IC_GLOBE + '</div>' +
            '<div class="snap-txt"><b>WebDAV / HTTPS • Remote &amp; LAN (Active)</b><span>Cloudflare Tunnel &amp; WebDAV Clients: <code>' + esc(webdavUrl) + '</code></span></div>' +
          '</button>' +
        '</div>';

      [].slice.call(suiteBody.querySelectorAll('.proto-copy')).forEach(function (b) {
        b.addEventListener('click', function () {
          var val = this.getAttribute('data-copy');
          if (navigator.clipboard) navigator.clipboard.writeText(val);
          showToast('Copied: ' + val);
        });
      });
    });
  });

  // 7E. Signed-in devices, Audit Log & Active Share Links Manager
  function deviceLabel(ua) {
    ua = ua || '';
    var os = /iPhone/.test(ua) ? 'iPhone' : /iPad/.test(ua) ? 'iPad' : /Android/.test(ua) ? 'Android' : /Windows/.test(ua) ? 'Windows' :
             /Mac OS X|Macintosh/.test(ua) ? 'Mac' : /CrOS/.test(ua) ? 'ChromeOS' : /Linux/.test(ua) ? 'Linux' : 'Unknown device';
    var br = /Edg\//.test(ua) ? 'Edge' : /OPR\//.test(ua) ? 'Opera' : /Firefox\//.test(ua) ? 'Firefox' : /Chrome\//.test(ua) || /CriOS/.test(ua) ? 'Chrome' : /Safari\//.test(ua) ? 'Safari' : '';
    return os + (br ? ' \u2022 ' + br : '');
  }
  function agoText(ts) {
    var d = Math.max(0, Math.round(Date.now() / 1000 - (ts || 0)));
    if (d < 60) return 'just now';
    if (d < 3600) return Math.floor(d / 60) + 'm ago';
    if (d < 86400) return Math.floor(d / 3600) + 'h ago';
    return Math.floor(d / 86400) + 'd ago';
  }
  // New-device alert: popup ONLY when a device that never signed in before has logged in
  // and nobody has confirmed it yet. Nothing is shown in the normal case.
  var newDevAsked = {};
  function checkNewDevices() {
    if (document.hidden) return;
    var mask = document.getElementById('iosDialogMask');
    if (mask && mask.classList.contains('show')) return;
    fetch(apiUrl('sessions'), { credentials: 'same-origin' }).then(function (r) { return r.ok ? r.json() : null; }).then(function (res) {
      if (!res || !res.sessions) return;
      var x = null;
      for (var i = 0; i < res.sessions.length; i++) {
        var s = res.sessions[i];
        if (s.new && !s.ack && !s.current && !newDevAsked[s.sid]) { x = s; break; }
      }
      if (!x) return;
      newDevAsked[x.sid] = true;
      var post = function (route, body) {
        return fetch(apiUrl(route), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).then(function (r) { return r.json(); });
      };
      showIosDialog({
        type: 'danger',
        title: 'New device signed in',
        message: '<b>' + esc(deviceLabel(x.ua)) + '</b> signed in as <b>' + esc(x.user) + '</b> from IP <b>' + esc(x.ip || '?') + '</b> ' + esc(agoText(x.created)) + '.<br>This kind of device has never signed in before. Was it you?',
        buttons: [
          { label: 'Not me \u2013 sign it out', role: 'danger', onClick: function () {
            post('session_revoke', { sid: x.sid }).then(function () { showToast('Device signed out'); });
          }},
          { label: "It's me", role: 'primary', onClick: function () {
            post('session_ack', { sid: x.sid }).then(function () { showToast('Marked as trusted'); });
          }}
        ]
      });
    }).catch(function () {});
  }
  setTimeout(checkNewDevices, 2500);
  setInterval(checkNewDevices, 60000);

  // Home Assistant only: the API answers needs_restart when the add-on configuration still lists an old password.
  function askRestartAddon() {
    showIosDialog({
      type: 'warn',
      title: 'Restart the add-on?',
      message: 'Your new password is <b>already active</b> on every protocol. Home Assistant still shows the old password in the add-on configuration; restarting the add-on cleans that up.',
      buttons: [
        { label: 'Restart now', role: 'primary', onClick: restartAddonNow },
        { label: 'Later', role: 'cancel' }
      ]
    });
  }
  function restartAddonNow() {
    fetch(apiUrl('restart_addon'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: '{}' })
      .then(function (r) { return r.json(); })
      .then(function (res) {
        if (!res || !res.ok) { showToast((res && res.error) || 'Restart failed'); return; }
        showToast('Restarting the add-on...');
        var sawDown = false, tries = 0;
        (function poll() {
          tries++;
          setTimeout(function () {
            fetch(apiUrl('protocols'), { credentials: 'same-origin', cache: 'no-store' })
              .then(function (r) { if (!r.ok) throw 0; return r.json(); })
              .then(function () {
                if (sawDown || tries > 20) location.reload(); else poll();
              })
              .catch(function () {
                sawDown = true;
                if (tries < 90) poll(); else showToast('The add-on is taking long to restart. Reload this page in a moment.');
              });
          }, 1500);
        })();
      }).catch(function () { showToast('Network Error'); });
  }

  function openChangePasswordModal() {
    var lbl = 'display:block;font-size:12px;font-weight:600;color:var(--muted);text-transform:uppercase;letter-spacing:.04em';
    var inp = 'display:block;width:100%;height:42px;margin:5px 0 12px;border-radius:11px;border:1px solid var(--glass-border);background:rgba(0,0,0,.35);color:var(--text);padding:0 12px;font-size:16px;box-sizing:border-box';
    openSuiteModal(IC_SHIELD + '<span>Change Password</span>',
      '<p style="margin:0 0 12px;color:var(--muted);font-size:13.5px;line-height:1.45">The new password is hashed immediately and also applied to SMB, SFTP and FTP. Your other devices are signed out.</p>' +
      '<label style="' + lbl + '">Current password<input id="cpOld" type="password" autocomplete="current-password" maxlength="128" style="' + inp + '"></label>' +
      '<label style="' + lbl + '">New password (min. 8 characters)<input id="cpNew" type="password" autocomplete="new-password" maxlength="128" style="' + inp + '"></label>' +
      '<label style="' + lbl + '">Repeat new password<input id="cpNew2" type="password" autocomplete="new-password" maxlength="128" style="' + inp + '"></label>' +
      '<div id="cpMsg" style="min-height:18px;margin:-2px 0 12px;font-size:13px;color:var(--muted)"></div>' +
      '<button id="cpGo" class="act-btn primary" type="button" style="width:100%"><span>Change Password</span></button>');
    var msg = document.getElementById('cpMsg');
    function fail(t) { msg.style.color = 'var(--red)'; msg.textContent = t; }
    document.getElementById('cpGo').addEventListener('click', function () {
      var o = document.getElementById('cpOld').value, n = document.getElementById('cpNew').value, n2 = document.getElementById('cpNew2').value;
      if (!o) return fail('Enter your current password.');
      if (n.length < 8) return fail('The new password needs at least 8 characters.');
      if (n !== n2) return fail('The two new passwords do not match.');
      msg.style.color = 'var(--muted)'; msg.textContent = 'Changing Password...';
      fetch(apiUrl('change_password'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ old: o, new: n }) })
        .then(function (r) { return r.json(); })
        .then(function (res) {
          if (!res.ok) return fail(res.error || 'Failed');
          if (res.env_override || (res.warnings && res.warnings.length)) {
            msg.style.color = 'var(--text)';
            msg.innerHTML = 'Password Changed.' +
              (res.env_override ? '<br><b>Warning:</b> <code>OMNI_PASS</code> is still set in your compose file and will overwrite this password at the next restart. Remove it.' : '') +
              (res.warnings && res.warnings.length ? '<br><b>Warning:</b> ' + esc(res.warnings.join('; ')) : '');
          } else { showToast('Password Changed'); openAuditAndSharesModal(); }
          if (res.needs_restart) askRestartAddon();
        }).catch(function () { fail('Network Error'); });
    });
  }

  function openAuditAndSharesModal() {
    openSuiteModal(IC_SHIELD + '<span>Security</span>', '<div style="text-align:center;padding:24px;color:var(--muted)">Loading security records...</div>');
    Promise.all([
      fetch(apiUrl('shares')).then(function (r) { return r.json(); }),
      fetch(apiUrl('audit?limit=120')).then(function (r) { return r.json(); }),
      fetch(apiUrl('sessions')).then(function (r) { return r.json(); }).catch(function () { return { sessions: [] }; }),
      fetch(apiUrl('tokens')).then(function (r) { return r.ok ? r.json() : null; }).catch(function () { return null; }),
      fetch(apiUrl('homeos_link')).then(function (r) { return r.ok ? r.json() : null; }).catch(function () { return null; })
    ]).then(function (results) {
      var apiTokens = results[3] && results[3].tokens; // null = not an admin (section hidden)
      var hosLink = results[4]; // null = not an admin or an older server (section hidden)
      var shares = (results[0] && results[0].shares) || [];
      var sessions = (results[2] && results[2].sessions) || [];
      var logs = (results[1] && results[1].logs) || [];

      var sharesRows = shares.length ? shares.map(function (s) {
        var minsLeft = Math.max(0, Math.round((s.exp - Date.now() / 1000) / 60));
        var timeStr = minsLeft >= 60 ? (Math.round(minsLeft / 6) / 10) + 'h left' : minsLeft + 'm left';
        var extUrl = (ingressPrefix ? (location.protocol + '//' + location.hostname + ':8090') : location.origin) + '/s/' + s.token;
        var ingUrl = location.origin + ingressPrefix + '/s/' + s.token;
        return '<div class="ios-row">' +
          '<div class="ios-row-main">' +
            '<div class="ios-row-top">' +
              '<span class="badge-m badge-SHARE_CREATE">' + esc(timeStr) + '</span>' +
              '<span class="ios-row-title">' + esc(s.name) + '</span>' +
            '</div>' +
            '<div class="ios-row-sub">' + esc(s.path) + ' \u2022 ' + (s.max_uses ? (s.uses || 0) + '/' + s.max_uses + ' downloads' : (s.uses || 0) + ' downloads') + (s.has_password ? ' \u2022 <svg class="ic-inline" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="4" y="11" width="16" height="10" rx="2.5"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/></svg> Password' : '') + '</div>' +
          '</div>' +
          '<button class="ios-row-more share-opt-btn" data-name="' + esc(s.name) + '" data-tok="' + esc(s.token) + '" data-ext="' + esc(extUrl) + '" data-ing="' + esc(ingUrl) + '" type="button" title="Share Link Options">' + MORE_DOTS_SVG + '</button>' +
        '</div>';
      }).join('') : '<div class="ios-row"><div class="ios-row-sub" style="padding:4px 0">No active share links. Tap <b>⋯</b> on any folder or file to create an expiry link.</div></div>';

      var logsRows = logs.length ? logs.map(function (l) {
        var m = esc(l.method || 'INFO');
        var tClean = esc((l.time || '').replace('T', ' ').slice(0, 19));
        return '<div class="ios-row">' +
          '<div class="ios-row-main">' +
            '<div class="ios-row-top">' +
              '<span class="badge-m badge-' + m + '">' + m + '</span>' +
              '<span class="ios-row-title">' + esc(l.path || '/') + '</span>' +
            '</div>' +
            '<div class="ios-row-sub">' + tClean + ' • ' + esc(l.user || 'ingress') + ' • ' + esc(l.ip || 'local') + '</div>' +
          '</div>' +
        '</div>';
      }).join('') : '<div class="ios-row"><div class="ios-row-sub" style="padding:4px 0">No file modifications or downloads recorded yet.</div></div>';

      var X_SVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M18 6L6 18M6 6l12 12"/></svg>';
      var sessRows = sessions.length ? sessions.map(function (x) {
        var where = (x.last_ip && x.last_ip !== x.ip) ? esc(x.last_ip) + ' (login: ' + esc(x.ip || '?') + ')' : esc(x.ip || '?');
        return '<div class="ios-row">' +
          '<div class="ios-row-main">' +
            '<div class="ios-row-top">' +
              (x.current ? '<span class="badge-m badge-SHARE_CREATE">This device</span>' : '') +
              (x.new ? '<span class="badge-m" style="background:rgba(255,159,10,.18);color:#ff9f0a;border:1px solid rgba(255,159,10,.35)">NEW DEVICE</span>' : '') +
              (x.via === 'homeos' ? '<span class="badge-m badge-SHARE_CREATE">VIA HOME OS</span>' : '') +
              '<span class="ios-row-title">' + esc(deviceLabel(x.ua)) + '</span>' +
            '</div>' +
            '<div class="ios-row-sub">' + esc(x.user) + ' \u2022 ' + where + ' \u2022 active ' + esc(agoText(x.last_seen)) + '</div>' +
          '</div>' +
          '<button class="ios-row-more sess-revoke-btn" data-sid="' + esc(x.sid) + '" data-cur="' + (x.current ? '1' : '0') + '" data-label="' + esc(deviceLabel(x.ua)) + '" type="button" title="Sign out this device" style="color:var(--red)">' + X_SVG + '</button>' +
        '</div>';
      }).join('') : '<div class="ios-row"><div class="ios-row-sub" style="padding:4px 0">No tracked web sessions. (Logins from WebDAV / file apps using Basic Auth are not listed here.)</div></div>';

      var tokRows = !apiTokens ? '' : (apiTokens.length ? apiTokens.map(function (t) {
        return '<div class="ios-row">' +
          '<div class="ios-row-main">' +
            '<div class="ios-row-top"><span class="ios-row-title">' + esc(t.name) + '</span></div>' +
            '<div class="ios-row-sub">' + esc(t.user) + ' \u2022 created ' + esc(agoText(t.created)) + ' \u2022 ' + (t.last_used ? 'used ' + esc(agoText(t.last_used)) + (t.last_ip ? ' from ' + esc(t.last_ip) : '') : 'never used') + '</div>' +
          '</div>' +
          '<button class="ios-row-more tok-del-btn" data-id="' + esc(t.id) + '" data-name="' + esc(t.name) + '" type="button" title="Delete token" style="color:var(--red)">' + X_SVG + '</button>' +
        '</div>';
      }).join('') : '<div class="ios-row"><div class="ios-row-sub" style="padding:4px 0">No API tokens. Create one to show storage and folders in <b>Home OS</b> (read-only: it can never change files, use WebDAV or the terminal).</div></div>');

      suiteBody.innerHTML =
        (apiTokens ? '<div class="ios-sec-head">' +
          '<span class="ios-sec-title">API Tokens \u2014 Home OS (' + apiTokens.length + ')</span>' +
          '<button id="btnNewToken" class="ed-chip" type="button">+ New Token</button>' +
        '</div>' +
        '<div class="ios-group-card">' + tokRows + '</div>' : '') +
        (hosLink ? '<div class="ios-sec-head">' +
          '<span class="ios-sec-title">Sign-in from Home OS</span>' +
          '<button id="btnHosLink" class="ed-chip" type="button">' + (hosLink.enabled ? 'New code' : '+ Create code') + '</button>' +
        '</div>' +
        '<div class="ios-group-card" data-hos-link><div class="ios-row"><div class="ios-row-main">' +
          (hosLink.enabled
            ? '<div class="ios-row-top"><span class="badge-m badge-SHARE_CREATE">On</span><span class="ios-row-title">Signs in as ' + esc(hosLink.account) + '</span></div>' +
              '<div class="ios-row-sub">Files opens inside Home OS without asking for the password \u2022 code created ' + esc(agoText(hosLink.created)) + '</div>'
            : '<div class="ios-row-sub" style="padding:4px 0">Off. Create a sign-in code and paste it in <b>Home OS \u2192 Settings \u2192 Server \u2192 OmniDrive Pro</b>: the Files app then opens already signed in as you. Home OS signs a one-time ticket (valid for at most 2 minutes); nothing else is trusted.</div>') +
        '</div>' +
        (hosLink.enabled ? '<button class="ios-row-more" id="btnHosLinkOff" type="button" title="Turn off" style="color:var(--red)">' + X_SVG + '</button>' : '') +
        '</div></div>' : '') +
        '<div class="ios-sec-head">' +
          '<span class="ios-sec-title">Signed-in Devices (' + sessions.length + ')</span>' +
        '</div>' +
        '<div class="ios-group-card" style="margin-bottom:10px">' + sessRows + '</div>' +
        '<div class="sec-actions">' +
          (sessions.length > 1 ? '<button id="btnSignOutOthers" class="ed-chip danger" type="button">Sign out others</button>' : '') +
          '<button id="btnRotateKey" class="ed-chip danger" type="button">Sign Out All &amp; Rotate Key</button>' +
        '</div>' +
        '<div class="ios-sec-head">' +
          '<span class="ios-sec-title">Active Expiry Share Links (' + shares.length + ')</span>' +
        '</div>' +
        '<div class="ios-group-card">' + sharesRows + '</div>' +
        '<div class="ios-sec-head">' +
          '<span class="ios-sec-title">Recent Security Audit Log</span>' +
          '<button id="btnClearAudit" class="ed-chip danger" type="button">Clear Log</button>' +
        '</div>' +
        '<div class="ios-group-card" style="max-height:300px;overflow-y:auto;margin-bottom:0">' + logsRows + '</div>' +
        '<button id="btnChangePw" class="cp-btn-danger" type="button">Change Password</button>';

      [].slice.call(suiteBody.querySelectorAll('.share-opt-btn')).forEach(function (btn) {
        btn.addEventListener('click', function () {
          var name = this.getAttribute('data-name');
          var tok = this.getAttribute('data-tok');
          var extU = this.getAttribute('data-ext');
          var ingU = this.getAttribute('data-ing');
          openShareItemOptionsModal(name, tok, extU, ingU);
        });
      });

      [].slice.call(suiteBody.querySelectorAll('.sess-revoke-btn')).forEach(function (btn) {
        btn.addEventListener('click', function () {
          var sid = this.getAttribute('data-sid'), cur = this.getAttribute('data-cur') === '1', label = this.getAttribute('data-label');
          showIosDialog({
            type: 'danger',
            title: cur ? 'Sign out this device?' : 'Sign out ' + label + '?',
            message: cur ? 'You will be signed out of this browser right now.' : 'That device is signed out immediately and its login token stops working. It must sign in again with the password.',
            buttons: [
              { label: 'Sign out', role: 'danger', onClick: function () {
                fetch(apiUrl('session_revoke'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ sid: sid }) })
                  .then(function (r) { return r.json(); })
                  .then(function (res) {
                    if (!res.ok) throw new Error(res.error || 'Failed');
                    if (cur) { location.reload(); return; }
                    showToast('Device signed out'); openAuditAndSharesModal();
                  }).catch(function (e) { showToast('Failed: ' + e.message); });
              }},
              { label: 'Cancel', role: 'cancel' }
            ]
          });
        });
      });
      var outOthers = document.getElementById('btnSignOutOthers');
      if (outOthers) outOthers.addEventListener('click', function () {
        showIosDialog({
          type: 'danger',
          title: 'Sign out all other devices?',
          message: 'Every device except this one is signed out immediately and its login token is revoked.',
          buttons: [
            { label: 'Sign out others', role: 'danger', onClick: function () {
              fetch(apiUrl('session_revoke'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ all_others: true }) })
                .then(function (r) { return r.json(); })
                .then(function (res) { showToast('Signed out ' + (res.revoked || 0) + ' device(s)'); openAuditAndSharesModal(); });
            }},
            { label: 'Cancel', role: 'cancel' }
          ]
        });
      });

      var hosBtn = document.getElementById('btnHosLink');
      if (hosBtn) hosBtn.addEventListener('click', function () {
        showIosDialog({
          title: hosLink.enabled ? 'New sign-in code?' : 'Sign-in from Home OS',
          message: (hosLink.enabled ? 'The old code stops working: paste the new one in Home OS. ' : '') +
            'Home OS will open Files signed in as <b>your account</b> (an admin), without the password.',
          buttons: [
            { label: 'Cancel', role: 'cancel' },
            { label: 'Create', role: 'primary', onClick: function () {
              fetch(apiUrl('homeos_link_create'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: '{}' })
                .then(function (r) { return r.json(); })
                .then(function (res) {
                  if (!res.ok) throw new Error(res.error || 'Failed');
                  if (navigator.clipboard) navigator.clipboard.writeText(res.code).catch(function () {});
                  showIosDialog({
                    title: 'Copy the sign-in code now',
                    message: 'It is shown only once. Paste it in Home OS \u2192 Settings \u2192 Server \u2192 OmniDrive Pro \u2192 Sign-in code.<br><code data-new-token style="display:block;margin-top:10px;padding:10px;border-radius:12px;background:rgba(127,127,127,.15);word-break:break-all;user-select:all;font-size:13px">' + esc(res.code) + '</code>',
                    buttons: [{ label: 'Done', role: 'primary', onClick: function () { openAuditAndSharesModal(); } }]
                  });
                }).catch(function (e) { showToast('Failed: ' + e.message); });
            }}
          ]
        });
      });
      var hosOff = document.getElementById('btnHosLinkOff');
      if (hosOff) hosOff.addEventListener('click', function () {
        showIosDialog({
          type: 'danger',
          title: 'Turn off sign-in from Home OS?',
          message: 'The code stops working at once. Files inside Home OS asks for the password again (devices already signed in stay signed in).',
          buttons: [
            { label: 'Turn off', role: 'danger', onClick: function () {
              fetch(apiUrl('homeos_link_off'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: '{}' })
                .then(function (r) { return r.json(); })
                .then(function (res) { showToast(res.ok ? 'Sign-in from Home OS is off' : 'Failed'); openAuditAndSharesModal(); });
            }},
            { label: 'Cancel', role: 'cancel' }
          ]
        });
      });

      var newTok = document.getElementById('btnNewToken');
      if (newTok) newTok.addEventListener('click', function () {
        showIosDialog({
          title: 'New API Token',
          message: 'A read-only token for Home OS (storage, folder list). It acts as <b>you</b> but can never change files, use WebDAV or the terminal.',
          input: true, defaultValue: 'Home OS', placeholder: 'Token name',
          buttons: [
            { label: 'Cancel', role: 'cancel' },
            { label: 'Create', role: 'primary', onClick: function (name) {
              fetch(apiUrl('token_create'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: name }) })
                .then(function (r) { return r.json(); })
                .then(function (res) {
                  if (!res.ok) throw new Error(res.error || 'Failed');
                  if (navigator.clipboard) navigator.clipboard.writeText(res.token).catch(function () {});
                  showIosDialog({
                    title: 'Copy your token now',
                    message: 'It is shown only once. Paste it in Home OS \u2192 Settings \u2192 Server \u2192 OmniDrive Pro.<br><code data-new-token style="display:block;margin-top:10px;padding:10px;border-radius:12px;background:rgba(127,127,127,.15);word-break:break-all;user-select:all;font-size:13px">' + esc(res.token) + '</code>',
                    buttons: [{ label: 'Done', role: 'primary', onClick: function () { openAuditAndSharesModal(); } }]
                  });
                }).catch(function (e) { showToast('Failed: ' + e.message); });
            }}
          ]
        });
      });
      [].slice.call(suiteBody.querySelectorAll('.tok-del-btn')).forEach(function (btn) {
        btn.addEventListener('click', function () {
          var id = this.getAttribute('data-id'), name = this.getAttribute('data-name');
          showIosDialog({
            type: 'danger',
            title: 'Delete token "' + name + '"?',
            message: 'Apps using it (such as Home OS) stop seeing your storage and folders right away.',
            buttons: [
              { label: 'Delete', role: 'danger', onClick: function () {
                fetch(apiUrl('token_delete'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ id: id }) })
                  .then(function (r) { return r.json(); })
                  .then(function (res) { showToast(res.ok ? 'Token deleted' : 'Failed'); openAuditAndSharesModal(); });
              }},
              { label: 'Cancel', role: 'cancel' }
            ]
          });
        });
      });

      var cpBtn = document.getElementById('btnChangePw');
      if (cpBtn) cpBtn.addEventListener('click', openChangePasswordModal);
      var rotBtn = document.getElementById('btnRotateKey');
      if (rotBtn) rotBtn.addEventListener('click', function () {
        showIosDialog({
          type: 'danger',
          title: 'Sign out ALL Devices & Rotate Key?',
          message: 'Every device, <b>including this one</b>, is signed out and a brand-new session signing key is generated, so no old login token can ever be used again. Use this if you think a token leaked.',
          buttons: [
            { label: 'Sign Out All & Rotate', role: 'danger', onClick: function () {
              fetch(apiUrl('session_revoke'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ rotate: true }) })
                .then(function (r) { return r.json(); })
                .then(function () { location.href = '/.fancyindex/login.html?rd=' + encodeURIComponent(location.pathname); });
            }},
            { label: 'Cancel', role: 'cancel' }
          ]
        });
      });

      var clrBtn = document.getElementById('btnClearAudit');
      if (clrBtn) clrBtn.addEventListener('click', function () {
        showIosDialog({
          type: 'danger',
          title: 'Clear Audit Log?',
          message: 'Are you sure you want to permanently clear all security audit log records?',
          buttons: [
            { label: 'Clear All Logs', role: 'danger', onClick: function () {
              fetch(apiUrl('audit_clear'), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })
                .then(function () { openAuditAndSharesModal(); showToast('Audit log cleared'); });
            }},
            { label: 'Cancel', role: 'cancel' }
          ]
        });
      });
    });
  }

  function openShareItemOptionsModal(name, tok, extU, ingU) {
    var isHA = !!ingressPrefix;
    var secondBtnHtml = '';
    
    // Tự động tạo nút thứ 2 dựa trên môi trường
    if (isHA) {
      // Môi trường Home Assistant: Hiện nút Copy Ingress
      secondBtnHtml = '<button id="optCopyIng" class="snap-card" type="button">' +
        '<div class="snap-ic">' + IC_SHARE + '</div>' +
        '<div class="snap-txt"><b>Copy Home Assistant Ingress Link</b><span>Direct download link for logged-in HA sessions</span></div>' +
      '</button>';
    } else {
      // Môi trường Docker: Hiện nút Chia sẻ qua ứng dụng (Web Share API)
      secondBtnHtml = '<button id="optShareNative" class="snap-card" type="button">' +
        '<div class="snap-ic"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8"/><polyline points="16 6 12 2 8 6"/><line x1="12" y1="2" x2="12" y2="15"/></svg></div>' +
        '<div class="snap-txt"><b>Share via App...</b><span>Send to Zalo, Telegram, iMessage, AirDrop, Email...</span></div>' +
      '</button>';
    }

    // Tên nút Public linh hoạt
    var publicTitle = isHA ? 'Copy Public / Cloudflare Link' : 'Copy Public Share Link';

    openSuiteModal(IC_SHARE + '<span>Share Link Options</span>',
      '<div class="ios-group-card">' +
        '<div class="ios-row"><div class="ios-row-main"><div class="ios-row-title">' + esc(name) + '</div><div class="ios-row-sub">' + esc(extU) + '</div></div></div>' +
      '</div>' +
      '<div class="snap-stack">' +
        '<button id="optCopyExt" class="snap-card primary" type="button"><div class="snap-ic">' + IC_SHARE + '</div><div class="snap-txt"><b>' + publicTitle + '</b><span>Share with external users (no WebDAV password needed)</span></div></button>' +
        secondBtnHtml +
        '<button id="optRevoke" class="snap-card" style="border-color:rgba(255,69,58,.35)" type="button"><div class="snap-ic" style="background:rgba(255,69,58,.15);border-color:rgba(255,69,58,.35);color:var(--red)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6L6 18M6 6l12 12"/></svg></div><div class="snap-txt"><b style="color:var(--red)">Revoke Share Link Immediately</b><span>Disable this download token right now</span></div></button>' +
      '</div>' +
      '<button id="optBackAudit" class="act-btn" style="width:100%" type="button">← Back to Audit &amp; Share Links</button>'
    );
    
    document.getElementById('optCopyExt').addEventListener('click', function () {
      if (navigator.clipboard) navigator.clipboard.writeText(extU);
      showToast('Copied Public Share URL!');
    });

    // Gắn sự kiện cho nút thứ 2 tuỳ theo môi trường
    if (isHA) {
      var ingBtn = document.getElementById('optCopyIng');
      if (ingBtn) {
        ingBtn.addEventListener('click', function () {
          if (navigator.clipboard) navigator.clipboard.writeText(ingU);
          showToast('Copied Ingress Share URL!');
        });
      }
    } else {
      var natBtn = document.getElementById('optShareNative');
      if (natBtn) {
        natBtn.addEventListener('click', function () {
          // Sử dụng Web Share API của trình duyệt/thiết bị
          if (navigator.share) {
            navigator.share({
              title: 'OmniDrive Share: ' + name,
              text: 'Download file from OmniDrive Pro:',
              url: extU
            }).catch(function(err) {
              // Người dùng bấm Cancel trên bảng Share của iOS/Android thì không báo lỗi
              if (err.name !== 'AbortError') {
                if (navigator.clipboard) navigator.clipboard.writeText(extU);
                showToast('Link copied to clipboard!');
              }
            });
          } else {
            // Fallback cho các trình duyệt cũ không hỗ trợ Web Share API (như Chrome trên PC)
            if (navigator.clipboard) navigator.clipboard.writeText(extU);
            showToast('Browser does not support native share. Link copied to clipboard!');
          }
        });
      }
    }

    document.getElementById('optRevoke').addEventListener('click', function () {
      showIosDialog({
        type: 'danger',
        title: 'Revoke Share Link?',
        message: 'Anyone with the link for <b>' + esc(name) + '</b> will no longer be able to download it.',
        buttons: [
          { label: 'Revoke Link', role: 'danger', onClick: function () {
            fetch(apiUrl('share'), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action: 'revoke', token: tok }) })
              .then(function () { showToast('Share link revoked'); openAuditAndSharesModal(); });
          }},
          { label: 'Cancel', role: 'cancel' }
        ]
      });
    });
    
    document.getElementById('optBackAudit').addEventListener('click', openAuditAndSharesModal);
  }
  document.getElementById('btnSysAudit').addEventListener('click', openAuditAndSharesModal);

  // 8. Tạo File, Tạo Folder, Upload, Kéo-Thả & Dán Clipboard
  document.getElementById('btnNewFile').addEventListener('click', function () {
    if (!requireFolder()) return;
    showIosDialog({
      type: 'info',
      title: 'Create New File',
      message: 'Enter a name for the new file (e.g. <code>script.yaml</code>, <code>notes.md</code>):',
      input: true,
      placeholder: 'filename.yaml',
      buttons: [
        { label: 'Create & Edit', role: 'primary', onClick: function (name) {
          if (!name || !name.trim()) return;
          var clean = name.trim().replace(/^\/+/, ''), extMatch = /\.([a-z0-9]+)$/i.exec(clean), ext = extMatch ? extMatch[1].toLowerCase() : 'yaml';
          function createIt(finalName) {
            var fx = /\.([a-z0-9]+)$/i.exec(finalName), fext = fx ? fx[1].toLowerCase() : 'yaml';
            fetch(buildWebdavUrl(encodeURIComponent(finalName)), { method: 'PUT', credentials: 'same-origin', body: '' }).then(function (r) {
              if (r.ok || r.status === 201 || r.status === 204) openCodeEditor(finalName, encodeURIComponent(finalName), fext, true);
              else showToast('Error: HTTP ' + r.status);
            });
          }
          if (nameTaken(clean)) {
            var isD = existingIsDir(clean);
            showIosDialog({
              type: 'warn', title: 'Name already exists',
              message: (isD ? 'A folder named <b>' : 'A file named <b>') + esc(clean) + '</b> already exists here. Nothing has been changed.',
              buttons: [
                isD ? { label: 'Keep Both', role: 'primary', onClick: function () { createIt(uniqueName(clean, takenNames())); } }
                    : { label: 'Open Existing', role: 'primary', onClick: function () { openCodeEditor(clean, encodeURIComponent(clean), ext, false); } },
                isD ? { label: 'Cancel', role: 'cancel' } : { label: 'Keep Both', role: '', onClick: function () { createIt(uniqueName(clean, takenNames())); } },
                isD ? null : { label: 'Cancel', role: 'cancel' }
              ].filter(Boolean)
            });
            return;
          }
          createIt(clean);
        }},
        { label: 'Cancel', role: 'cancel' }
      ]
    });
  });

  document.getElementById('btnNewDir').addEventListener('click', function () {
    if (!requireFolder()) return;
    showIosDialog({
      type: 'info',
      title: 'Create New Folder',
      message: 'Enter a name for the new folder:',
      input: true,
      placeholder: 'New_Folder',
      buttons: [
        { label: 'Create Folder', role: 'primary', onClick: function (name) {
          if (!name || !name.trim()) return;
          var clean = name.trim().replace(/^\/+|\/+$/g, '');
          function mk(finalName) {
            fetch(buildWebdavUrl(encodeURIComponent(finalName) + '/'), { method: 'MKCOL', credentials: 'same-origin' }).then(function (r) {
              if (r.ok || r.status === 201) { showToast('Folder created'); setTimeout(function () { location.reload(); }, 400); }
              else if (r.status === 405) showToast('"' + finalName + '" already exists');
              else showToast('Error: HTTP ' + r.status);
            });
          }
          if (nameTaken(clean)) {
            showIosDialog({
              type: 'warn', title: 'Name already exists',
              message: (existingIsDir(clean) ? 'A folder named <b>' : 'A file named <b>') + esc(clean) + '</b> already exists here.',
              buttons: [
                { label: 'Keep Both', role: 'primary', onClick: function () { mk(uniqueName(clean, takenNames())); } },
                { label: 'Cancel', role: 'cancel' }
              ]
            });
            return;
          }
          mk(clean);
        }},
        { label: 'Cancel', role: 'cancel' }
      ]
    });
  });

  var fileInput = document.getElementById('fileInput'), uploadProg = document.getElementById('uploadProg'), uploadText = document.getElementById('uploadText'), progBar = document.getElementById('progBar');
  function uploadFileList(files) {
    if (!files || !files.length) return;
    if (!requireFolder()) return;
    resolveConflicts(files.map(function (f) { return { name: f.name, isDir: false }; }), function (mode) {
      if (mode === null) return;
      var taken = takenNames(), plan = [];
      files.forEach(function (f) {
        if (!nameTaken(f.name)) { plan.push({ file: f, name: f.name }); return; }
        if (mode === 'skip') return;
        if (mode === 'replace' && !existingIsDir(f.name)) { plan.push({ file: f, name: f.name }); return; }
        var n = uniqueName(f.name, taken); taken[n] = 1; plan.push({ file: f, name: n });
      });
      if (!plan.length) { showToast('Nothing uploaded (all skipped)'); return; }
      runUpload(plan);
    });
  }
  function runUpload(plan) {
    uploadProg.classList.add('show'); var idx = 0, failed = [], files = plan;
    function next() {
      if (idx >= files.length) {
        uploadProg.classList.remove('show');
        if (failed.length) {
          showToast('Uploaded ' + (files.length - failed.length) + ', FAILED: ' + failed.join(', '));
          setTimeout(function () { location.reload(); }, 3500);
        } else {
          showToast('Uploaded ' + files.length + ' file(s)!');
          setTimeout(function () { location.reload(); }, 400);
        }
        return;
      }
      var job = files[idx++], f = { name: job.name, file: job.file }, xhr = new XMLHttpRequest();
      xhr.open('PUT', buildWebdavUrl(encodeURIComponent(job.name)), true);
      xhr.upload.onprogress = function (e) {
        if (e.lengthComputable) { var pct = Math.round((e.loaded / e.total) * 100); uploadText.textContent = 'Uploading ' + f.name + ' (' + pct + '%)'; progBar.style.width = pct + '%'; }
      };
      xhr.onload = function () {
        if (xhr.status < 200 || xhr.status >= 300) failed.push(f.name + ' (HTTP ' + xhr.status + ')');
        next();
      };
      xhr.onerror = function () { failed.push(f.name + ' (network)'); next(); };
      xhr.send(job.file);
    }
    next();
  }
  document.getElementById('btnUpload').addEventListener('click', function () { fileInput.click(); });
  fileInput.addEventListener('change', function () { uploadFileList([].slice.call(this.files)); });

  window.addEventListener('dragover', function (e) { e.preventDefault(); document.body.classList.add('dragging'); });
  window.addEventListener('dragleave', function (e) { if (e.relatedTarget === null) document.body.classList.remove('dragging'); });
  window.addEventListener('drop', function (e) {
    e.preventDefault(); document.body.classList.remove('dragging');
    if (e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files.length) uploadFileList([].slice.call(e.dataTransfer.files));
  });
  window.addEventListener('paste', function (e) {
    if (editorModal.classList.contains('show') || suiteModal.classList.contains('show') || iosDialogMask.classList.contains('show') || document.activeElement === document.getElementById('q')) return;
    var items = e.clipboardData && e.clipboardData.files;
    if (items && items.length) uploadFileList([].slice.call(items));
  });

  // 9. iOS Action Sheet & Hộp thoại xác nhận Xoá / Đổi tên / Nhân bản
  var backdrop = document.getElementById('backdrop'), sheet = document.getElementById('sheet'), selectedItem = null;
  function openActionSheet(item) {
    selectedItem = item;
    document.getElementById('sheetTitle').textContent = item.name + (item.isDir ? '/' : '');
    document.getElementById('actEdit').style.display = item.isDir ? 'none' : 'flex';
    document.getElementById('actHex').style.display = item.isDir ? 'none' : 'flex';
    document.getElementById('actShareLink').style.display = 'flex';
    document.getElementById('actDownload').style.display = item.isDir ? 'none' : 'flex';
    backdrop.classList.add('show'); sheet.classList.add('show');
  }
  function closeActionSheet() { backdrop.classList.remove('show'); sheet.classList.remove('show'); }
  backdrop.addEventListener('click', closeActionSheet);
  document.getElementById('actCancelSheet').addEventListener('click', closeActionSheet);

  document.getElementById('actEdit').addEventListener('click', function () {
    if (!selectedItem) return; var item = selectedItem; closeActionSheet();
    var extMatch = /\.([a-z0-9]+)$/i.exec(item.name);
    openCodeEditor(item.name, item.href, extMatch ? extMatch[1].toLowerCase() : 'yaml', false);
  });
  document.getElementById('actHex').addEventListener('click', function () {
    if (!selectedItem) return; var item = selectedItem; closeActionSheet();
    openHexViewer(item.name, item.href);
  });
  document.getElementById('actShareLink').addEventListener('click', function () {
    if (!selectedItem) return; var item = selectedItem; closeActionSheet();
    var desc = item.isDir
      ? 'Generate a temporary download URL for folder <b>/' + esc(item.name) + '</b> (automatically packaged as a <code>.zip</code> archive on download).'
      : 'Generate a temporary direct download URL for <b>' + esc(item.name) + '</b> without exposing your password.';
    openSuiteModal(IC_SHARE + '<span>Create Expiry Share Link</span>',
      '<p style="margin:0 0 12px;color:var(--muted);font-size:13.5px;line-height:1.45">' + desc + '</p>' +
      '<div style="display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;margin-bottom:12px">' +
        '<label style="font-size:12px;font-weight:600;color:var(--muted);text-transform:uppercase;letter-spacing:.04em">Max downloads' +
          '<select id="shMax" style="display:block;width:100%;height:40px;margin-top:5px;border-radius:11px;border:1px solid var(--glass-border);background:rgba(0,0,0,.35);color:var(--text);padding:0 10px;font-size:15px">' +
            '<option value="0">Unlimited</option><option value="1">1 time</option><option value="3">3 times</option><option value="5">5 times</option><option value="10">10 times</option><option value="25">25 times</option><option value="100">100 times</option>' +
          '</select></label>' +
        '<label style="font-size:12px;font-weight:600;color:var(--muted);text-transform:uppercase;letter-spacing:.04em">Password (optional)' +
          '<input id="shPw" type="password" maxlength="128" autocomplete="new-password" placeholder="None" style="display:block;width:100%;height:40px;margin-top:5px;border-radius:11px;border:1px solid var(--glass-border);background:rgba(0,0,0,.35);color:var(--text);padding:0 12px;font-size:16px;box-sizing:border-box">' +
        '</label>' +
      '</div>' +
      '<div id="shTtlGroup" style="display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px;margin-bottom:12px">' +
        '<button class="act-btn ttl-btn" data-ttl="3600" type="button"><span>1 Hour</span></button>' +
        '<button class="act-btn ttl-btn" data-ttl="21600" type="button"><span>6 Hours</span></button>' +
        '<button class="act-btn primary ttl-btn" data-ttl="86400" type="button"><span>24 Hours</span></button>' +
        '<button class="act-btn ttl-btn" data-ttl="604800" type="button"><span>7 Days</span></button>' +
      '</div>' +
      '<input id="shDays" type="number" min="1" max="365" inputmode="numeric" placeholder="Custom days (1-365)" style="display:block;width:100%;height:40px;margin-bottom:14px;border-radius:11px;border:1px solid var(--glass-border);background:rgba(0,0,0,.35);color:var(--text);padding:0 12px;font-size:16px;box-sizing:border-box">' +
      '<div style="display:flex;gap:8px;margin-bottom:14px">' +
        '<button id="shBtnCancel" class="act-btn" type="button" style="flex:1"><span>Cancel</span></button>' +
        '<button id="shBtnCreate" class="act-btn" type="button" style="flex:1;background:var(--blue);border-color:var(--blue);color:#fff;box-shadow:0 6px 20px rgba(10,132,255,.38);font-weight:600"><span>Create Link</span></button>' +
      '</div>' +
      '<div id="shareResultBox" style="padding:12px 14px;border-radius:12px;background:rgba(0,0,0,.38);border:1px solid rgba(255,255,255,.08);font-size:13px;color:var(--muted)">Choose the limits above, then click Create Link.</div>'
    );
    
    var selectedTtl = 86400;
    var ttlBtns = [].slice.call(suiteBody.querySelectorAll('.ttl-btn'));
    var shDaysInput = document.getElementById('shDays');
    var box = document.getElementById('shareResultBox');

    ttlBtns.forEach(function(b) {
      b.addEventListener('click', function() {
        ttlBtns.forEach(function(x) { x.classList.remove('primary'); });
        this.classList.add('primary');
        selectedTtl = parseInt(this.getAttribute('data-ttl'), 10);
        shDaysInput.value = '';
      });
    });

    shDaysInput.addEventListener('input', function() {
      if (this.value.trim() !== '') {
        ttlBtns.forEach(function(x) { x.classList.remove('primary'); });
      } else {
        ttlBtns.forEach(function(x) {
          if (x.getAttribute('data-ttl') === selectedTtl.toString()) x.classList.add('primary');
        });
      }
    });

    document.getElementById('shBtnCancel').addEventListener('click', function() {
      document.getElementById('suiteClose').click();
    });

    document.getElementById('shBtnCreate').addEventListener('click', function() {
      var finalTtl = selectedTtl;
      var daysStr = shDaysInput.value.trim();
      if (daysStr !== '') {
        var days = parseInt(daysStr, 10);
        if (!(days >= 1 && days <= 365)) {
          box.style.color = 'var(--red)';
          box.textContent = 'Custom days must be between 1 and 365.';
          return;
        }
        finalTtl = days * 86400;
      }

      box.style.color = 'var(--muted)';
      box.textContent = 'Generating secure share token...';

      fetch(apiUrl('share'), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          action: 'create',
          path: decodeURIComponent(item.internalPath),
          ttl: finalTtl,
          max_uses: parseInt(document.getElementById('shMax').value, 10) || 0,
          password: document.getElementById('shPw').value
        })
      })
      .then(function(r) { return r.json(); })
      .then(function(res) {
        if (!res.ok) throw new Error(res.error || 'Failed');
        var externalShareUrl = (ingressPrefix ? (location.protocol + '//' + location.hostname + ':8090') : location.origin) + '/s/' + res.token;
        var currentOriginUrl = location.origin + ingressPrefix + '/s/' + res.token;
        openShareItemOptionsModal(res.name, res.token, externalShareUrl, currentOriginUrl);
        showToast('Link created' + (res.max_uses ? ' \u2022 ' + res.max_uses + ' download(s)' : '') + (res.has_password ? ' \u2022 password protected' : ''));
      })
      .catch(function(err) {
        box.style.color = 'var(--red)';
        box.textContent = 'Error: ' + err.message;
      });
    });
  });

  document.getElementById('actCopyPath').addEventListener('click', function () {
    if (!selectedItem) return; closeActionSheet();
    var cleanPath = decodeURIComponent(selectedItem.internalPath);
    if (navigator.clipboard) navigator.clipboard.writeText(cleanPath);
    showToast('Copied: ' + cleanPath);
  });
  document.getElementById('actDownload').addEventListener('click', function () {
    if (!selectedItem) return; closeActionSheet();
    var link = document.createElement('a'); link.href = buildWebdavUrl(selectedItem.href); link.download = selectedItem.name;
    document.body.appendChild(link); link.click(); link.remove();
  });
  // ---- Permissions (chmod / chown) ------------------------------------------------------------
  // mode bits: owner rwx = 0o700, group = 0o070, public = 0o007; special: setuid 04000, setgid 02000, sticky 01000.
  function permModeToSym(m) {
    var out = '', sp = [2048, 1024, 512];
    for (var i = 0; i < 3; i++) {
      var b = (m >> (6 - 3 * i)) & 7, x = b & 1, on = !!(m & sp[i]);
      out += (b & 4 ? 'r' : '-') + (b & 2 ? 'w' : '-');
      if (i < 2) out += on ? (x ? 's' : 'S') : (x ? 'x' : '-');
      else out += on ? (x ? 't' : 'T') : (x ? 'x' : '-');
    }
    return out;
  }
  function permSymToMode(str) {
    str = String(str || '').replace(/\s+/g, '');
    if (str.length === 10 && '-dlbcps'.indexOf(str.charAt(0)) !== -1) str = str.slice(1);   // accept "-rw-r--r--" / "drwxr-xr-x" too
    if (!/^[r-][w-][xsS-][r-][w-][xsS-][r-][w-][xtT-]$/.test(str)) return -1;
    var m = 0, sp = [2048, 1024, 512];
    for (var i = 0; i < 3; i++) {
      var r = str.charAt(i * 3), w = str.charAt(i * 3 + 1), x = str.charAt(i * 3 + 2), b = 0;
      if (r === 'r') b |= 4; if (w === 'w') b |= 2;
      if (x === 'x' || x === 's' || x === 't') b |= 1;
      if (x === 's' || x === 'S' || x === 't' || x === 'T') m |= sp[i];
      m |= b << (6 - 3 * i);
    }
    return m;
  }
  function permOctToMode(str) { str = String(str || '').trim(); return /^[0-7]{3,4}$/.test(str) ? parseInt(str, 8) : -1; }
  function permModeToOct(m) { var o = m.toString(8); while (o.length < 3) o = '0' + o; return (m & 3584) ? ('0000' + o).slice(-4) : o; }
  function permWords(b, isDir) {
    var a = []; if (b & 4) a.push(isDir ? 'list' : 'read'); if (b & 2) a.push(isDir ? 'create/delete' : 'write'); if (b & 1) a.push(isDir ? 'enter' : 'run');
    return a.length ? a.join(', ') : 'nothing';
  }

  function openPermDialog(item) {
    fetch(apiUrl('perm_info?path=' + encodeURIComponent(item.internalPath)), { credentials: 'same-origin' })
      .then(function (r) { return r.json().catch(function () { return { ok: false, error: 'HTTP ' + r.status }; }); })
      .then(function (info) {
        if (!info || !info.ok) { showToast((info && info.error) || 'Cannot read permissions'); return; }
        buildPermDialog(item, info);
      })
      .catch(function () { showToast('Cannot read permissions (network)'); });
  }

  function buildPermDialog(item, info) {
    var isDir = !!info.is_dir, cur = parseInt(info.mode, 8), start = cur;
    var rowsDef = [['Read', 4, isDir ? 'list' : ''], ['Write', 2, isDir ? 'edit' : ''], ['Execute', 1, isDir ? 'enter' : '']];
    var grid = '<table class="pm-grid"><tr><th></th><th>Owner</th><th>Group</th><th>Public</th></tr>';
    rowsDef.forEach(function (rw) {
      grid += '<tr><td>' + rw[0] + (rw[2] ? '<small>' + rw[2] + '</small>' : '') + '</td>';
      for (var c = 0; c < 3; c++) grid += '<td><input type="checkbox" data-b="' + (rw[1] << (6 - 3 * c)) + '" aria-label="' + ['Owner', 'Group', 'Public'][c] + ' ' + rw[0] + '"></td>';
      grid += '</tr>';
    });
    grid += '</table>';
    var html = '<div class="pm">' +
      '<div class="pm-info"><b>' + esc(info.name) + '</b> · ' + (isDir ? 'Folder' : 'File') + '<br>Owner <b>' + esc(info.owner) + '</b> · Group <b>' + esc(info.group) + '</b> · Now <code>' + esc(info.mode) + '</code> <code>' + esc(info.symbolic) + '</code></div>' +
      grid +
      '<div class="pm-special"><span style="color:var(--muted)">Special:</span>' +
        '<label><input type="checkbox" data-b="2048">SetUID</label><label><input type="checkbox" data-b="1024">SetGID</label><label><input type="checkbox" data-b="512">Sticky</label></div>' +
      '<div class="pm-fields"><label>Octal<input id="pmOct" inputmode="numeric" maxlength="4" autocomplete="off" spellcheck="false" placeholder="644"></label>' +
        '<label>Symbolic<input id="pmSym" maxlength="10" autocomplete="off" autocapitalize="off" spellcheck="false" placeholder="rw-r--r--"></label></div>' +
      '<div class="pm-presets">' + (isDir ? ['755', '750', '700', '775', '777'] : ['644', '640', '600', '664', '755', '666']).map(function (v) { return '<button type="button" data-p="' + v + '">' + v + '</button>'; }).join('') + '</div>' +
      '<div id="pmSum" class="pm-sum"></div><div id="pmWarn" class="pm-warn" style="display:none"></div>' +
      (isDir ? '<label class="pm-rec"><input id="pmRec" type="checkbox"> Apply to everything inside this folder</label>' +
               '<select id="pmScope" style="display:none"><option value="all">Files and folders</option><option value="files">Files only</option><option value="dirs">Folders only</option></select>' : '') +
      '<details><summary>Owner &amp; group</summary><div class="pm-own"><label>Owner<input id="pmOwner" autocomplete="off" spellcheck="false" value="' + esc(info.owner) + '"></label><label>Group<input id="pmGroup" autocomplete="off" spellcheck="false" value="' + esc(info.group) + '"></label></div></details>' +
      '</div>';

    showIosDialog({
      type: 'info', title: 'Permissions', message: html,
      buttons: [
        { label: 'Apply', role: 'primary', onClick: function () {
          var rec = isDir && document.getElementById('pmRec').checked;
          var payload = { path: item.internalPath, mode: permModeToOct(cur), recursive: rec, scope: rec ? document.getElementById('pmScope').value : 'all' };
          var ow = document.getElementById('pmOwner').value.trim(), gr = document.getElementById('pmGroup').value.trim();
          if (ow && ow !== info.owner) payload.owner = ow;
          if (gr && gr !== info.group) payload.group = gr;
          fetch(apiUrl('perm_set'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) })
            .then(function (r) { return r.json().catch(function () { return { ok: false, error: 'HTTP ' + r.status }; }); })
            .then(function (res) {
              if (!res || !res.ok) { showToast((res && res.error) || 'Failed to change permissions'); return; }
              if (!res.changed) { showToast('Not changed (read-only or not permitted)'); return; }
              showToast('✓ ' + res.mode + ' applied' + (res.changed > 1 ? ' to ' + res.changed + ' items' : '') + (res.failed ? ' (' + res.failed + ' failed)' : ''));
              setTimeout(function () { location.reload(); }, 900);
            })
            .catch(function () { showToast('Failed (network)'); });
        }},
        { label: 'Cancel', role: 'cancel' }
      ]
    });

    var box = iosDlgMsg, applyBtn = iosDlgBtns.querySelector('.primary');
    var oct = box.querySelector('#pmOct'), sym = box.querySelector('#pmSym'), sumEl = box.querySelector('#pmSum'), warnEl = box.querySelector('#pmWarn');
    var chks = [].slice.call(box.querySelectorAll('input[type=checkbox][data-b]'));
    var rec = box.querySelector('#pmRec'), scope = box.querySelector('#pmScope');
    function render(src) {
      chks.forEach(function (c) { c.checked = !!(cur & parseInt(c.getAttribute('data-b'), 10)); });
      if (src !== 'oct') { oct.value = permModeToOct(cur); oct.classList.remove('bad'); }
      if (src !== 'sym') { sym.value = permModeToSym(cur); sym.classList.remove('bad'); }
      var o = (cur >> 6) & 7, g = (cur >> 3) & 7, p = cur & 7;
      sumEl.textContent = 'Owner: ' + permWords(o, isDir) + ' · Group: ' + permWords(g, isDir) + ' · Public: ' + permWords(p, isDir);
      var w = [];
      if (p & 2) w.push('Anyone on the network can modify this.');
      if (cur & 2048) w.push('SetUID: runs with the owner\'s privileges.');
      if (cur & 1024) w.push('SetGID: runs with the group\'s privileges' + (isDir ? ' and new files inherit the group.' : '.'));
      if ((cur & 512) && isDir) w.push('Sticky: only the owner can delete files inside.');
      if (isDir && !(o & 1)) w.push('Without Execute (owner) this folder cannot be opened.');
      warnEl.style.display = w.length ? 'block' : 'none'; warnEl.innerHTML = w.map(esc).join('<br>');
      if (applyBtn) applyBtn.disabled = false;
    }
    chks.forEach(function (c) { c.addEventListener('change', function () { var b = parseInt(c.getAttribute('data-b'), 10); cur = c.checked ? (cur | b) : (cur & ~b); render(); }); });
    oct.addEventListener('input', function () {
      var m = permOctToMode(oct.value);
      if (m < 0) { oct.classList.add('bad'); if (applyBtn) applyBtn.disabled = true; return; }
      cur = m; render('oct');
    });
    sym.addEventListener('input', function () {
      var m = permSymToMode(sym.value);
      if (m < 0) { sym.classList.add('bad'); if (applyBtn) applyBtn.disabled = true; return; }
      cur = m; render('sym');
    });
    [].forEach.call(box.querySelectorAll('.pm-presets button'), function (b) {
      b.addEventListener('click', function () { cur = (cur & 3584 & 0) | parseInt(b.getAttribute('data-p'), 8); render(); });
    });
    if (rec) rec.addEventListener('change', function () { scope.style.display = rec.checked ? 'block' : 'none'; });
    render();
  }
  document.getElementById('actPerm').addEventListener('click', function () {
    if (!selectedItem) return; var item = selectedItem; closeActionSheet(); openPermDialog(item);
  });

  document.getElementById('actDup').addEventListener('click', function () {
    if (!selectedItem) return; var item = selectedItem; closeActionSheet();
    showIosDialog({
      type: 'info',
      title: 'Duplicate Item',
      message: 'Enter a name for the duplicate of <b>' + esc(item.name) + '</b>:',
      input: true,
      defaultValue: 'copy_' + item.name,
      buttons: [
        { label: 'Duplicate', role: 'primary', onClick: function (dupName) {
          if (!validName(dupName)) { showToast('Invalid name'); return; }
          var destInternal = p + encodeURIComponent(dupName.trim()) + (item.isDir ? '/' : '');
          fetch(buildWebdavUrl(item.href), { method: 'COPY', credentials: 'same-origin', headers: { 'Destination': buildDestinationHeader(destInternal), 'Overwrite': 'F' } }).then(function (r) {
            if (r.ok || r.status === 201 || r.status === 204) { showToast('Duplicated'); setTimeout(function () { location.reload(); }, 400); }
            else { reportDavError('Duplicate', r); }
          }).catch(function () { reportDavError('Duplicate', null); });
        }},
        { label: 'Cancel', role: 'cancel' }
      ]
    });
  });
  document.getElementById('actRename').addEventListener('click', function () {
    if (!selectedItem) return; var item = selectedItem; closeActionSheet();
    showIosDialog({
      type: 'info',
      title: 'Rename Item',
      message: 'Enter a new name for <b>' + esc(item.name) + '</b>:',
      input: true,
      defaultValue: item.name,
      buttons: [
        { label: 'Rename', role: 'primary', onClick: function (newName) {
          if (newName && newName.trim() === item.name) return;
          if (!validName(newName)) { showToast('Invalid name'); return; }
          var destInternal = p + encodeURIComponent(newName.trim()) + (item.isDir ? '/' : '');
          fetch(buildWebdavUrl(item.href), { method: 'MOVE', credentials: 'same-origin', headers: { 'Destination': buildDestinationHeader(destInternal), 'Overwrite': 'F' } }).then(function (r) {
            if (r.ok || r.status === 201 || r.status === 204) { showToast('Renamed'); setTimeout(function () { location.reload(); }, 400); }
            else { reportDavError('Rename', r); }
          }).catch(function () { reportDavError('Rename', null); });
        }},
        { label: 'Cancel', role: 'cancel' }
      ]
    });
  });
  document.getElementById('actDelete').addEventListener('click', function () {
    if (!selectedItem) return; var item = selectedItem; closeActionSheet();
    showIosDialog({
      type: 'danger',
      title: 'Delete Permanently?',
      message: 'Are you sure you want to delete <b>' + esc(item.name + (item.isDir ? '/' : '')) + '</b>? This action cannot be undone.',
      buttons: [
        { label: 'Delete Permanently', role: 'danger', onClick: function () {
          fetch(buildWebdavUrl(item.href), { method: 'DELETE', credentials: 'same-origin' }).then(function (r) {
            if (r.ok || r.status === 200 || r.status === 204) { showToast('Deleted ' + item.name); setTimeout(function () { location.reload(); }, 400); }
            else { reportDavError('Delete', r); }
          }).catch(function () { reportDavError('Delete', null); });
        }},
        { label: 'Cancel', role: 'cancel' }
      ]
    });
  });

  var clipBar = document.getElementById('clipBar'), clipModeEl = document.getElementById('clipMode'), clipNameEl = document.getElementById('clipName');
  function refreshClipBar() {
    try {
      var raw = ssGet('wpro_clip');
      if (!raw) { clipBar.classList.remove('show'); return; }
      var clip = JSON.parse(raw);
      clipModeEl.textContent = clip.mode === 'MOVE' ? 'READY TO MOVE' : 'COPIED TO CLIPBOARD';
      clipNameEl.textContent = clip.items.length === 1 ? clip.items[0].name : clip.items.length + ' items';
      clipBar.classList.add('show');
    } catch (e) { clipBar.classList.remove('show'); }
  }
  refreshClipBar();
  // Hide the Terminal button when the server runs with ENABLE_TERMINAL=false.
  fetch(apiUrl('protocols'), { credentials: 'same-origin' }).then(function (r) { return r.json(); }).then(function (info) {
    if (info && info.platform) isHAEnv = (info.platform === 'ha');
    if (info && info.terminal === false) {
      var tb = document.getElementById('btnSysTerm');
      if (tb) tb.remove();
      var sb = document.querySelector('.sys-bar');
      if (sb) sb.classList.add('no-term');
    }
  }).catch(function () {});
  function setClip(mode, items) { ssSet('wpro_clip', JSON.stringify({ mode: mode, items: items })); refreshClipBar(); }

  document.getElementById('actCopy').addEventListener('click', function () { if (selectedItem) { setClip('COPY', [selectedItem]); closeActionSheet(); showToast('Copied'); } });
  document.getElementById('actCut').addEventListener('click', function () { if (selectedItem) { setClip('MOVE', [selectedItem]); closeActionSheet(); showToast('Cut'); } });
  document.getElementById('btnBatchCancel').addEventListener('click', function () { if (selectMode) btnSelectMode.click(); });
  document.getElementById('btnBatchAll').addEventListener('click', function () {
    var items = rows.filter(rowVisible);
    var everything = items.length && selectedSet.length === items.length;
    selectedSet = [];
    items.forEach(function (r) {
      if (everything) r.classList.remove('selected'); else { selectedSet.push(r._item); r.classList.add('selected'); }
    });
    updateBatchUI();
  });
  // "37.1 KiB" -> bytes (null when unknown, e.g. folders show "-")
  function parseSizeText(t) {
    var m = /([0-9]+(?:[.,][0-9]+)?)\s*(B|KiB|MiB|GiB|TiB|KB|MB|GB|TB|K|M|G|T)?\b/i.exec(String(t || '').trim());
    if (!m) return null;
    var n = parseFloat(m[1].replace(',', '.')), u = (m[2] || 'B').toUpperCase().charAt(0);
    var mult = { B: 1, K: 1024, M: 1048576, G: 1073741824, T: 1099511627776 }[u];
    return mult ? Math.round(n * mult) : null;
  }
  // Few small files are simply downloaded one by one, without asking.
  var SEPARATE_MAX_FILES = 5, SEPARATE_MAX_BYTES = 1048576;
  function startZipDownload(items) {
    var paths = items.map(function (it) { return it.internalPath; });
    showToast('Preparing download...');
    fetch(apiUrl('zip_prepare'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ paths: paths }) })
      .then(function (r) { return r.json().catch(function () { return {}; }); })
      .then(function (j) {
        if (!j || !j.ok || !j.token) { showToast((j && j.error) || 'Download failed'); return; }
        var fr = document.createElement('iframe');
        fr.style.display = 'none';
        fr.src = apiUrl('zip_selected?token=' + encodeURIComponent(j.token));
        document.body.appendChild(fr);
        setTimeout(function () { if (fr.parentNode) fr.parentNode.removeChild(fr); }, 600000);
        showToast(j.items > 1 ? 'Downloading ' + j.items + ' items as a zip...' : 'Download started');
      }).catch(function () { showToast('Network Error'); });
  }
  // Separate downloads: one file after another (browsers may ask once to allow multiple downloads).
  function startSeparateDownloads(items) {
    showToast('Downloading ' + plural(items.length, 'file') + '...');
    items.forEach(function (it, i) {
      setTimeout(function () {
        var a = document.createElement('a');
        a.href = ingressPrefix + it.internalPath;
        a.download = it.name;
        a.style.display = 'none';
        document.body.appendChild(a); a.click();
        setTimeout(function () { if (a.parentNode) a.parentNode.removeChild(a); }, 1000);
      }, i * 800);
    });
  }
  document.getElementById('btnBatchDl').addEventListener('click', function () {
    if (!selectedSet.length) return;
    var items = selectedSet.slice();
    var onlyFiles = items.every(function (it) { return !it.isDir; });
    if (items.length === 1 && onlyFiles) { startSeparateDownloads(items); return; }
    var sizes = items.map(function (it) { return it.bytes; });
    var known = sizes.every(function (b) { return typeof b === 'number'; });
    var totalBytes = known ? sizes.reduce(function (a, b) { return a + b; }, 0) : 0;
    if (items.length > 1 && onlyFiles && known && items.length <= SEPARATE_MAX_FILES && totalBytes < SEPARATE_MAX_BYTES) {
      startSeparateDownloads(items); return;
    }
    if (items.length > 1 && onlyFiles) {
      showIosDialog({
        type: 'info',
        title: 'Download ' + items.length + ' files',
        message: 'Save them as <b>one zip file</b>, or download each file <b>separately</b>?',
        buttons: [
          { label: 'Download as Zip', role: 'primary', onClick: function () { startZipDownload(items); } },
          { label: 'Download ' + items.length + ' Files Separately', onClick: function () { startSeparateDownloads(items); } },
          { label: 'Cancel', role: 'cancel' }
        ]
      });
      return;
    }
    startZipDownload(items);   // folders are always packed into a zip
  });
  document.getElementById('btnBatchCopy').addEventListener('click', function () { if (selectedSet.length) { setClip('COPY', selectedSet.slice()); btnSelectMode.click(); } });
  document.getElementById('btnBatchMove').addEventListener('click', function () { if (selectedSet.length) { setClip('MOVE', selectedSet.slice()); btnSelectMode.click(); } });
  document.getElementById('btnBatchDel').addEventListener('click', function () {
    if (!selectedSet.length) return;
    var count = selectedSet.length;
    showIosDialog({
      type: 'danger',
      title: 'Delete ' + plural(count, 'Item') + '?',
      message: 'Are you sure you want to permanently delete the <b>' + count + ' selected item(s)</b>? This action cannot be undone.',
      buttons: [
        { label: 'Delete All Selected', role: 'danger', onClick: function () {
          Promise.all(selectedSet.map(function (it) {
            return fetch(ingressPrefix + it.internalPath, { method: 'DELETE', credentials: 'same-origin' }).catch(function () { return { ok: false, status: 0 }; });
          })).then(function (rs) {
            var bad = rs.filter(function (r) { return !r.ok; }).length;
            if (bad) { showToast(bad + ' of ' + rs.length + ' item(s) could not be deleted'); setTimeout(function () { location.reload(); }, 2200); }
            else location.reload();
          });
        }},
        { label: 'Cancel', role: 'cancel' }
      ]
    });
  });
  document.getElementById('btnCancelClip').addEventListener('click', function () { ssDel('wpro_clip'); refreshClipBar(); });
  document.getElementById('btnPaste').addEventListener('click', function () {
    var raw = ssGet('wpro_clip'); if (!raw) return;
    if (!requireFolder()) return;
    var clip; try { clip = JSON.parse(raw); } catch (e) { ssDel('wpro_clip'); refreshClipBar(); return; }
    var entries = clip.items.filter(function (it) { return (p + encodeURIComponent(it.name) + (it.isDir ? '/' : '')) !== it.internalPath; })
      .map(function (it) { return { name: it.name, isDir: it.isDir }; });
    resolveConflicts(entries, function (mode) {
      if (mode === null) return;
      var taken = takenNames(), jobs = [], skipped = 0;
      clip.items.forEach(function (it) {
        var destInternal = p + encodeURIComponent(it.name) + (it.isDir ? '/' : ''), name = it.name, ow = 'F';
        if (destInternal === it.internalPath) {
          if (clip.mode === 'MOVE') return;               // moving into the same folder: nothing to do
          name = uniqueName('copy_' + it.name, taken);   // copying into the same folder: auto-name, never overwrite
        } else if (nameTaken(it.name)) {
          if (mode === 'skip') { skipped++; return; }
          if (mode === 'replace' && existingIsDir(it.name) === it.isDir) ow = 'T';
          else name = uniqueName(it.name, taken);
        } else if (taken[it.name]) {
          name = uniqueName(it.name, taken);
        }
        taken[name] = 1;
        jobs.push({ src: it.internalPath, dest: p + encodeURIComponent(name) + (it.isDir ? '/' : ''), ow: ow });
      });
      if (!jobs.length) { if (skipped) showToast('Nothing pasted (all skipped)'); return; }
      // Overwrite is 'T' only when the user explicitly chose Replace; otherwise 'F' (server answers 412 instead of replacing).
      Promise.all(jobs.map(function (j) {
        return fetch(ingressPrefix + j.src, { method: clip.mode, credentials: 'same-origin', headers: { 'Destination': buildDestinationHeader(j.dest), 'Overwrite': j.ow } })
          .catch(function () { return { ok: false, status: 0 }; });
      })).then(function (rs) {
        var bad = rs.filter(function (r) { return !r.ok; });
        if (bad.length) {
          reportDavError(clip.mode === 'MOVE' ? 'Move' : 'Copy', bad[0]);
          setTimeout(function () { location.reload(); }, 2600);
          return;
        }
        if (clip.mode === 'MOVE' && !skipped) ssDel('wpro_clip');
        location.reload();
      });
    });
  });

  // 10. Search, Sort & Grid/List View
  var qInput = document.getElementById('q'), clearBtn = document.getElementById('clearBtn'), emptyEl = document.getElementById('empty');
  function filterRows() {
    var v = qInput.value.trim().toLowerCase(); clearBtn.classList.toggle('show', v.length > 0); var c = 0;
    rows.forEach(function (tr) { var n = tr.getAttribute('data-n'); if (n === null) return; if (!showHidden && tr.classList.contains('dotrow')) return; var m = !v || n.indexOf(v) !== -1; tr.style.display = m ? '' : 'none'; if (m) c++; });
    emptyEl.classList.toggle('show', c === 0 && rows.some(rowVisible));
  }
  qInput.addEventListener('input', filterRows);
  clearBtn.addEventListener('click', function () { qInput.value = ''; filterRows(); qInput.focus(); });

  var s = document.getElementById('sort'), cur = location.search.replace(/^\?/, '');
  if (cur) for (var i = 0; i < s.options.length; i++) if (s.options[i].value === cur) s.selectedIndex = i;
  s.addEventListener('change', function () { location.search = '?' + this.value; });

  var viewBtn = document.getElementById('viewBtn'), viewIcon = document.getElementById('viewIcon');
  var gridSvg = '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>';
  var listSvg = '<line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><circle cx="4" cy="6" r="1"/><circle cx="4" cy="12" r="1"/><circle cx="4" cy="18" r="1"/>';
  function applyView(mode) { var g = mode === 'grid'; document.body.classList.toggle('grid-mode', g); viewIcon.innerHTML = g ? listSvg : gridSvg; }
  var savedView = lsGet('wpro_view', 'list'); applyView(savedView);
  // Show / Hide hidden files (names starting with a dot). Remembered per browser.
  var eyeOn = '<path d="M1 12s4-7 11-7 11 7 11 7-4 7-11 7S1 12 1 12z"/><circle cx="12" cy="12" r="3"/>';
  var eyeOff = '<path d="M17.94 17.94A10.07 10.07 0 0 1 12 19c-7 0-11-7-11-7a18.45 18.45 0 0 1 5.06-5.94"/><path d="M9.9 4.24A9.12 9.12 0 0 1 12 5c7 0 11 7 11 7a18.5 18.5 0 0 1-2.16 3.19"/><line x1="1" y1="1" x2="23" y2="23"/>';
  var dotBtn = viewBtn.cloneNode(false); dotBtn.id = 'dotBtn'; dotBtn.type = 'button';
  var dotIcon = viewIcon.cloneNode(false); dotIcon.id = 'dotIcon'; dotBtn.appendChild(dotIcon);
  viewBtn.parentNode.insertBefore(dotBtn, viewBtn);
  function applyHidden(announce) {
    document.body.classList.toggle('show-hidden', showHidden);
    dotBtn.classList.toggle('on', showHidden);
    dotIcon.innerHTML = showHidden ? eyeOn : eyeOff;
    dotBtn.title = showHidden ? 'Hide hidden files' : 'Show hidden files';
    dotBtn.setAttribute('aria-label', dotBtn.title);
    if (!showHidden && selectMode) { selectedSet = selectedSet.filter(function (it) { return it.name.charAt(0) !== '.'; }); rows.forEach(function (r) { if (r.classList.contains('dotrow')) r.classList.remove('selected'); }); }
    updateSummary(); updateBatchUI(); filterRows();
    if (announce) { var n = rows.filter(function (r) { return r._item && r.classList.contains('dotrow'); }).length; showToast(showHidden ? (n ? 'Showing ' + n + ' hidden item' + (n === 1 ? '' : 's') : 'No hidden files in this folder') : 'Hidden files are hidden'); }
  }
  dotBtn.addEventListener('click', function () { showHidden = !showHidden; lsSet('wpro_hidden', showHidden ? '1' : '0'); applyHidden(true); });
  applyHidden(false);

  // Sort: the wide "Name A-Z" select is replaced by one icon; tapping it opens a small menu.
  var sortBtn = viewBtn.cloneNode(false); sortBtn.id = 'sortBtn'; sortBtn.type = 'button'; sortBtn.title = 'Sort';
  var sortIcon = viewIcon.cloneNode(false); sortIcon.id = 'sortIcon';
  sortIcon.innerHTML = '<line x1="4" y1="6" x2="20" y2="6"/><line x1="4" y1="12" x2="15" y2="12"/><line x1="4" y1="18" x2="10" y2="18"/>';
  sortBtn.appendChild(sortIcon);
  dotBtn.parentNode.insertBefore(sortBtn, dotBtn);
  var sortMenu = document.createElement('div'); sortMenu.className = 'sort-menu'; sortMenu.setAttribute('role', 'menu');
  var tick = '<svg class="tick" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><polyline points="20 6 9 17 4 12"/></svg>';
  [].forEach.call(s.options, function (o) {
    var b = document.createElement('button'); b.type = 'button'; b.setAttribute('data-v', o.value);
    b.innerHTML = '<span>' + esc(o.textContent) + '</span>' + tick;
    if (o.selected) b.className = 'cur';
    b.addEventListener('click', function () { closeSortMenu(); location.search = '?' + o.value; });
    sortMenu.appendChild(b);
  });
  sortBtn.parentNode.appendChild(sortMenu);
  function closeSortMenu() { sortMenu.classList.remove('show'); sortBtn.classList.remove('on'); }
  sortBtn.addEventListener('click', function (e) { e.stopPropagation(); var open = !sortMenu.classList.contains('show'); sortMenu.classList.toggle('show', open); sortBtn.classList.toggle('on', open); });
  document.addEventListener('click', function (e) { if (!sortMenu.contains(e.target)) closeSortMenu(); });
  document.addEventListener('keydown', function (e) { if (e.key === 'Escape') closeSortMenu(); });

  // Breadcrumbs: always scroll to the right end so the current (last) folder is fully visible.
  // Done again after layout settles (buttons above were added late, fonts load, rotation).
  function scrollCrumbs() { crumbsEl.scrollLeft = crumbsEl.scrollWidth; }
  scrollCrumbs();
  if (window.requestAnimationFrame) requestAnimationFrame(scrollCrumbs);
  setTimeout(scrollCrumbs, 120); setTimeout(scrollCrumbs, 500);
  window.addEventListener('load', scrollCrumbs);
  window.addEventListener('resize', scrollCrumbs);
  window.addEventListener('orientationchange', function () { setTimeout(scrollCrumbs, 250); });
  try { if (document.fonts && document.fonts.ready) document.fonts.ready.then(scrollCrumbs); } catch (e) {}
  viewBtn.addEventListener('click', function () { savedView = document.body.classList.contains('grid-mode') ? 'list' : 'grid'; lsSet('wpro_view', savedView); applyView(savedView); });

  // 11. Settings screen (separate file odp-settings.js): a small bridge to the page.
  window.ODP = {
    appTitle: appTitle, inHomeOS: !!homeosPrefix, ingress: !!ingressPrefix,
    apiUrl: apiUrl, toast: showToast, dialog: showIosDialog, esc: esc,
    getView: function () { return savedView; },
    setView: function (v) { savedView = v === 'grid' ? 'grid' : 'list'; lsSet('wpro_view', savedView); applyView(savedView); },
    getHidden: function () { return showHidden; },
    setHidden: function (on) { showHidden = !!on; lsSet('wpro_hidden', showHidden ? '1' : '0'); applyHidden(false); }
  };
  // The page is built: show it (odp-base.css keeps .container hidden until now, so the raw listing is never painted).
  document.documentElement.classList.add('odp-ready');
  if (window.ODP_PREFETCH) window.ODP_PREFETCH();
  var setSc = document.createElement('script');
  setSc.src = (window.ODP_BASE || (ingressPrefix + '/.fancyindex/')) + 'odp-settings.js' + (window.ODP_V || '');
  document.body.appendChild(setSc);
})();
