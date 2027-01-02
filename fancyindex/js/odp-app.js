/* OmniDrive Pro: file screen (was the inline script of footer.html). Runs at the end of the listing page. */
(function () {
  // Shared with js/odp-editor.js and js/odp-tools.js (filled in at the end of this file)
  var X = window.ODPX = window.ODPX || {};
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
    if (!segs.length) {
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

  // Copy text. navigator.clipboard first (started inside the tap, as Safari wants); if it is refused, the old
  // textarea + execCommand('copy') way; if that fails too, a dialog shows the text to copy by hand. The toast says
  // "copied" only after a copy really happened (it used to show even when Safari refused the copy).
  function copyByCommand(text) {
    var ok = false, ta = document.createElement('textarea'), ae = document.activeElement;
    ta.value = text; ta.contentEditable = 'true';
    ta.className = 'fixed top-0 left-0 w-px h-px p-0 border-0 opacity-0 text-[16px]';   // 16px: no iOS zoom on focus
    document.body.appendChild(ta);
    try {
      var r = document.createRange(); r.selectNodeContents(ta);
      var sel = window.getSelection(); sel.removeAllRanges(); sel.addRange(r);
      ta.setSelectionRange(0, text.length);
      ok = document.execCommand('copy');
    } catch (e) { ok = false; }
    try { window.getSelection().removeAllRanges(); } catch (e) {}
    ta.remove();
    if (ae && ae.focus && ae !== document.body) { try { ae.focus({ preventScroll: true }); } catch (e) {} }
    return ok;
  }
  function copyText(text, okMsg) {
    text = String(text == null ? '' : text);
    function done() { showToast(okMsg || 'Copied'); return true; }
    function fallback() {
      if (copyByCommand(text)) return done();
      showIosDialog({ title: 'Copy manually', message: 'This browser blocked copying. Select the text below and copy it:',
        input: true, defaultValue: text, buttons: [{ label: 'Done', role: 'primary' }] });
      return false;
    }
    if (navigator.clipboard && navigator.clipboard.writeText && window.isSecureContext !== false) {
      var pr;
      try { pr = navigator.clipboard.writeText(text); } catch (e) { pr = Promise.reject(e); }
      return pr.then(done, fallback);
    }
    return Promise.resolve(fallback());
  }
  // ---- Downloads in the iPhone home-screen app (PWA) ------------------------------------------------------------
  // There, a download link or iframe makes iOS open the file full screen (Quick Look) with no way back to the app.
  // So the app fetches the file itself, then offers it through the share sheet (Save to Files / AirDrop / ...),
  // which has its own close button. A normal browser keeps the plain download.
  var IS_PWA = document.documentElement.classList.contains('pwa');
  var PWA_SAVE_MAX = 500 * 1048576;   // the file is held in memory until shared
  function dispositionName(r, fallback) {
    var cd = r.headers.get('Content-Disposition') || '', m = /filename\*=UTF-8''([^;]+)/i.exec(cd);
    if (m) { try { return decodeURIComponent(m[1]); } catch (e) {} }
    m = /filename="?([^";]+)"?/i.exec(cd);
    return m ? m[1] : fallback;
  }
  function pwaOpenOutside(url, why) {
    showIosDialog({ type: 'warn', title: 'Open in Safari?', message: why + ' Safari can download it.',
      buttons: [{ label: 'Open in Safari', role: 'primary', onClick: function () { window.open(url, '_blank'); } }, { label: 'Cancel', role: 'cancel' }] });
  }
  // Fetch one file into memory -> File (null when it was handed to Safari instead).
  function pwaFetch(url, name, label) {
    var ctl = window.AbortController ? new AbortController() : null;
    return fetch(url, { credentials: 'same-origin', signal: ctl ? ctl.signal : undefined }).then(function (r) {
      if (!r.ok) throw new Error('HTTP ' + r.status);
      name = dispositionName(r, name);
      var total = parseInt(r.headers.get('Content-Length') || '0', 10) || 0;
      if (total > PWA_SAVE_MAX) { if (ctl) ctl.abort(); pwaOpenOutside(url, name + ' is ' + fmtBytes(total) + ', too large to save inside the app.'); return null; }
      var type = (r.headers.get('Content-Type') || 'application/octet-stream').split(';')[0];
      function done(blob) { try { return new File([blob], name, { type: type }); } catch (e) { return null; } }
      if (!r.body || !r.body.getReader) return r.blob().then(done);
      var reader = r.body.getReader(), parts = [], got = 0, shown = 0;
      return (function pump() {
        return reader.read().then(function (st) {
          if (st.done) return done(new Blob(parts, { type: type }));
          parts.push(st.value); got += st.value.length;
          if (got > PWA_SAVE_MAX) { reader.cancel(); pwaOpenOutside(url, name + ' is too large to save inside the app.'); return null; }
          var now = Date.now();
          if (now - shown > 700) { shown = now; showToast('Downloading ' + (label || name) + '... ' + (total ? Math.round(got * 100 / total) + '%' : fmtBytes(got))); }
          return pump();
        });
      })();
    });
  }
  // list = [{ url, name }]: fetched one after another, then offered together in one share sheet.
  function pwaSave(list) {
    var files = [], n = list.length;
    showToast(n > 1 ? 'Preparing ' + n + ' files...' : 'Preparing ' + list[0].name + '...');
    list.reduce(function (pr, it, k) {
      return pr.then(function (go) {
        if (!go) return false;
        return pwaFetch(it.url, it.name, n > 1 ? (k + 1) + '/' + n : '').then(function (f) { if (!f) return false; files.push(f); return true; });
      });
    }, Promise.resolve(true)).then(function (ok) {
      if (!ok) return;
      if (!files.length || files.indexOf(null) >= 0) { showToast('Download failed'); return; }
      var canShare = navigator.share && (!navigator.canShare || navigator.canShare({ files: files }));
      if (!canShare) {
        if (n === 1) pwaOpenOutside(list[0].url, 'This device cannot save files from inside the app.');
        else showToast('This device cannot save files from inside the app. Use Safari.');
        return;
      }
      var bytes = files.reduce(function (a, f) { return a + f.size; }, 0);
      clearTimeout(showToast._t); document.getElementById('toast').classList.remove('show');
      showIosDialog({ title: 'Ready to save',
        message: '<b>' + esc(n > 1 ? n + ' files' : files[0].name) + '</b> \u00b7 ' + fmtBytes(bytes) + '<br>Choose <b>Save to Files</b> in the next sheet.',
        buttons: [
          { label: 'Save / Share', role: 'primary', onClick: function () {
            navigator.share({ files: files }).catch(function (err) { if (!err || err.name !== 'AbortError') showToast('Could not share: ' + ((err && err.message) || 'error')); });
          } },
          { label: 'Cancel', role: 'cancel' }
        ] });
    }).catch(function (err) { if (!err || err.name !== 'AbortError') showToast('Download failed: ' + ((err && err.message) || 'network error')); });
  }
  // One file: plain download in a browser, share sheet in the home-screen app.
  function downloadFile(url, name) {
    if (IS_PWA) { pwaSave([{ url: url, name: name }]); return; }
    var a = document.createElement('a'); a.href = url; a.download = name; a.style.display = 'none';
    document.body.appendChild(a); a.click();
    setTimeout(function () { if (a.parentNode) a.parentNode.removeChild(a); }, 1000);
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

  // A change is only reported as done when the server says so (it may not have been able to save it).
  function savedJson(r) {
    return r.json().catch(function () { return {}; }).then(function (res) {
      if (!r.ok || !res.ok) throw new Error(res.error || 'The server answered ' + r.status);
      return res;
    });
  }
  function notDone(e) {
    showIosDialog({ type: 'warn', title: 'Not completed', message: esc((e && e.message) || 'Network error'), buttons: [{ label: 'OK', role: 'cancel' }] });
  }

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
  // The open folder (URL-encoded, "/a%20b/") and its decoded parts; read again from the URL after each in-page folder change (T4).
  var p = '/', segs = [];
  function readPath() {
    var q = location.pathname.replace(/^\/api\/hassio_ingress\/[^\/]+/, '');
    if (homeosPrefix) q = q.slice(homeosPrefix.length);
    q = q || '/';
    if (!/\/$/.test(q)) q += '/';
    p = q;
    segs = q.split('/').filter(Boolean).map(function (s) { try { return decodeURIComponent(s); } catch (e) { return s; } });
  }
  readPath();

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
            fetch('/__wpro_api/logout', { method: 'POST' }).then(savedJson).then(function () {
              location.replace('/.fancyindex/login.html');
            }).catch(notDone);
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
  var nav = document.getElementById('nav'), back = document.getElementById('back'), crumbsEl = document.getElementById('crumbs');
  var homeIcon = '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 10.5L12 3l9 7.5v9a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 19.5z"/></svg>';
  // Page title, back button and breadcrumbs of the open folder (links are relative to the folder URL).
  function renderPath() {
    document.title = segs.length ? segs[segs.length - 1] + ' \u2022 ' + appTitle : appTitle;
    back.querySelector('span').textContent = segs.length > 1 ? segs[segs.length - 2] : 'Home';
    nav.classList.toggle('show', segs.length > 0);
    var html = segs.length ? '<a href="' + up(segs.length) + '">' + homeIcon + 'Home</a>' : '<b data-copy="/">' + homeIcon + 'Home</b>';
    segs.forEach(function (s, i) {
      var last = i === segs.length - 1, fullPath = '/' + segs.slice(0, i + 1).join('/');
      html += '<span class="sep">›</span>' + (last ? '<b data-copy="' + esc(fullPath) + '">' + esc(s) + '</b>' : '<a href="' + up(segs.length - 1 - i) + '">' + esc(s) + '</a>');
    });
    crumbsEl.innerHTML = html; crumbsEl.scrollLeft = crumbsEl.scrollWidth;
  }
  renderPath();
  crumbsEl.addEventListener('click', function (e) {
    var a = e.target.closest('a[href]');
    if (a && plainClick(e)) { e.preventDefault(); navigate(a.href, true); return; }
    var b = e.target.closest('b[data-copy]');
    if (b) copyText(b.getAttribute('data-copy'), 'Copied path: ' + b.getAttribute('data-copy'));
  });

  // 4. Danh sách hàng, Multi-Select & Git Status Integration
  var rows = [];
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

  // Builds the rows of #list. Run at start and whenever new rows are put in (refresh, folder change).
  // T7 + T5 (large folders): the item data of EVERY row (name, URL, type, size -> rows / rowMapByName / counts) is set
  // up at once, so search, select all, duplicate-name checks, counts... always see the whole folder. But only the
  // first ROWS_NOW rows are in the page (drawn: icon, name, ⋯ button) when it shows; the others wait outside the page
  // (waitRows, in order) and are drawn + added in chunks right after, while the list is already on screen. Something
  // that needs every row on screen first calls attachRest() (search) / attachUntil(y) (Back to a scroll position).
  // The rows always come from the folder page nginx sends (fancyindex): the one true listing, nothing re-made here.
  var ROWS_NOW = 200, ROWS_DEFER = 300, ROWS_CHUNK = 250, attachSeq = 0, waitRows = [];
  // Icons are parsed once per kind and cloned for each row (parsing the SVG markup for every row was the slow part).
  var tplCache = {};
  function tpl(html) {
    var t = tplCache[html];
    if (!t) { t = document.createElement('template'); t.innerHTML = html; tplCache[html] = t; }
    return t.content.cloneNode(true);
  }
  function decorRow(tr) {
    if (tr._dec || !tr._item) return;
    tr._dec = 1;
    var it = tr._item, a = tr._a;
    a.textContent = '';
    a.appendChild(tpl(CHECK_ICON));
    a.appendChild(tpl(it.isDir ? FOLDER : fileIcon(it.name)));
    var nm = document.createElement('span'), nt = document.createElement('span');
    nm.className = 'nm'; nt.className = 'nm-txt'; nt.textContent = it.name;
    nm.appendChild(nt); a.appendChild(nm);
    var moreBtn = tpl('<button type="button" class="more-btn">' + MORE_DOTS_SVG + '</button>');
    tr.appendChild(moreBtn);
  }
  function attachChunk(n) {   // draws and adds the next n waiting rows to the page
    var chunk = waitRows.splice(0, n), frag = document.createDocumentFragment();
    for (var i = 0; i < chunk.length; i++) { decorRow(chunk[i]); frag.appendChild(chunk[i]); }
    listBody.appendChild(frag);
    if (!waitRows.length) document.documentElement.classList.remove('odp-decor');
  }
  function attachRest() { ++attachSeq; if (waitRows.length) attachChunk(waitRows.length); }
  function attachUntil(y) {   // enough rows in the page to scroll to y
    var need = y + window.innerHeight + 200;
    while (waitRows.length && document.documentElement.scrollHeight < need) attachChunk(ROWS_CHUNK);
  }
  function attachLater() {
    var my = ++attachSeq;
    if (!waitRows.length) { document.documentElement.classList.remove('odp-decor'); return; }
    document.documentElement.classList.add('odp-decor');   // rows still being added (tests wait for it to go)
    // each chunk after the browser has drawn a frame: the first rows are on screen before anything else is added
    var later = function (fn) { if (window.requestAnimationFrame) requestAnimationFrame(function () { setTimeout(fn, 0); }); else setTimeout(fn, 16); };
    var n = ROWS_CHUNK;   // chunks grow (250, 500, 1000): the first ones keep the screen responsive, then fewer frames
    var step = function () {
      if (my !== attachSeq || !waitRows.length) return;   // new rows came in, or everything was added at once
      if (!document.documentElement.classList.contains('odp-ready')) { later(step); return; }   // page first (the other scripts still loading)
      attachChunk(n); n = Math.min(n * 2, 1000);
      if (waitRows.length) later(step);
    };
    later(step);
  }
  X.decorRest = attachRest;
  // Resolves the row links (relative names fancyindex writes, "a%20b/") against the folder URL without new URL() per row.
  var dirHref = '';
  // Fast path only for characters the URL parser keeps as they are (no scheme, no dot segments); anything else: new URL().
  var SAFE_HREF = /^[A-Za-z0-9_~!$&'()*+,;=@%-][A-Za-z0-9._~!$&'()*+,;=@%\/-]*$/;
  function rowHref(h) { return SAFE_HREF.test(h) && !/(^|\/)\.\.?(\/|$)/.test(h) ? dirHref + h : new URL(h, location.href).href; }
  function setupRows() {
  rows = [].slice.call(listBody ? listBody.rows : document.querySelectorAll('#list tbody tr')).concat(waitRows);
  nd = 0; nf = 0; rowMapByName = {};
  var d = new URL(location.href); d.hash = ''; d.search = ''; dirHref = d.href.replace(/[^\/]*$/, '');
  rows.forEach(function (tr) {
    var c = tr.cells, link = c && c[0] && c[0].classList.contains('link') ? c[0] : tr.querySelector('td.link');
    var a = link && link.querySelector('a');
    if (!a) return;
    var href = a.getAttribute('href') || '', name = (a.getAttribute('title') || a.textContent || '').trim();
    // with a sort other than the default, fancyindex adds it to folder links ("B/?C=M&O=D", "../?C=M&O=D"): the item is
    // the path without it (otherwise folders looked like files and "Parent directory" like an item)
    var qi = href.indexOf('?'); if (qi !== -1) href = href.slice(0, qi);
    if (tr.classList.contains('parent') || href === '../') { tr.classList.add('parent'); return; }
    var isDir = /\/$/.test(href), label = name.replace(/\/$/, '');
    if (label === '.fancyindex') { tr.classList.add('sysrow'); return; }   // add-on internal assets, never shown
    if (label.charAt(0) === '.') tr.classList.add('dotrow');
    if (isDir) { tr.classList.add('dir'); nd++; } else { nf++; }
    tr.setAttribute('data-n', label.toLowerCase());
    rowMapByName[label] = tr;
    // Full URL: an item keeps pointing at its own folder even after the page moved to another folder (T4).
    var itemObj = { name: label, href: rowHref(href), isDir: isDir, internalPath: p + encodeURIComponent(label) + (isDir ? '/' : '') };
    tr._item = itemObj; tr._a = a; tr._dec = 0;
    var szCell = c && c[1] && c[1].classList.contains('size') ? c[1] : tr.querySelector('td.size');
    itemObj.bytes = szCell ? parseSizeText(szCell.textContent) : null;
    if (tr.parentNode === listBody) decorRow(tr);
  });
  attachLater();
  }
  var listBody = document.querySelector('#list tbody');
  var firstRows = listBody ? listBody.innerHTML : '';   // the page as nginx sent it (T6 cache), before drawing
  if (listBody && listBody.rows.length > ROWS_DEFER) {   // big folder opened directly: the page shows with ROWS_NOW rows
    waitRows = [].slice.call(listBody.rows, ROWS_NOW);
    waitRows.forEach(function (tr) { listBody.removeChild(tr); });
  }
  if (listBody) document.documentElement.setAttribute('data-odp-first', String(listBody.rows.length));   // rows in the page when it shows (tests)
  setupRows();

  // One click listener for the whole list (event delegation): rows can be replaced without re-binding.
  if (listBody) listBody.addEventListener('click', function (e) {
    var tr = e.target.closest ? e.target.closest('tr') : null, itemObj = tr && tr._item;
    if (!itemObj) {   // parent row ("../") opens in place too; system rows: plain links
      var pa = tr && tr.classList.contains('parent') && e.target.closest('a[href]');
      if (pa && plainClick(e)) { e.preventDefault(); tr.classList.add('odp-tap'); navigate(pa.href, true); }
      return;
    }
    e.preventDefault();
    if (e.target.closest('.more-btn')) { e.stopPropagation(); openActionSheet(itemObj); return; }
    if (selectMode) {
      var idx = selectedSet.indexOf(itemObj);
      if (idx === -1) { selectedSet.push(itemObj); tr.classList.add('selected'); }
      else { selectedSet.splice(idx, 1); tr.classList.remove('selected'); }
      updateBatchUI(); return;
    }
    if (itemObj.isDir) { tr.classList.add('odp-tap'); navigate(itemObj.href, true); } else openSmartViewer(itemObj);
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

  var gitSeq = 0;
  function loadGitStatus() {
  var my = ++gitSeq, pill0 = document.getElementById('gitRepoPill');
  fetch(apiUrl('git_status?path=' + encodeURIComponent(p))).then(function (r) { return r.json(); }).then(function (data) {
    if (my !== gitSeq) return;   // another folder is open by now
    if (!data || !data.is_git) { pill0.classList.remove('show'); return; }
    var pill = document.getElementById('gitRepoPill');
    document.getElementById('gitBranchName').textContent = data.branch || 'git';
    pill.classList.add('show');
    var st = data.statuses || {};
    Object.keys(st).forEach(function (fname) {
      var tr = rowMapByName[fname];
      if (!tr) return;
      decorRow(tr);
      var nmSpan = tr.querySelector('.nm');
      if (!nmSpan || nmSpan.querySelector('.git-dot')) return;
      var dot = document.createElement('span');
      var isMod = st[fname] === 'modified';
      dot.className = 'git-dot ' + (isMod ? 'mod' : 'add');
      dot.title = isMod ? 'Git: Modified' : 'Git: Added / Untracked';
      nmSpan.appendChild(dot);
    });
  }).catch(function () {});
  }
  loadGitStatus();

  // Refresh the open folder in place after a change made here (create, upload, rename, delete, paste...): the new
  // rows replace the old ones, search / hidden files / selection are kept, no page reload. Anything unexpected
  // (signed out, error, other build, no list) -> a normal reload, as before.
  var refreshSeq = 0;
  // shownRows: the rows now on screen came from the T6 cache as this HTML -> an identical answer changes nothing.
  function refreshList(flashName, shownRows) {
    if (navCtl) return Promise.resolve();   // a folder change is loading: it brings the fresh list
    var my = ++refreshSeq, gen = cacheGen, key = cacheKey(location.href);
    return fetch(location.pathname + location.search, { cache: 'no-cache', credentials: 'same-origin', redirect: 'manual', headers: { 'Accept': 'text/html' } })
      .then(function (r) {
        if (r.type === 'opaqueredirect' || r.status !== 200) throw new Error('reload');
        return r.text();
      })
      .then(function (html) {
        if (my !== refreshSeq) return;   // a newer refresh is on its way
        var doc = new DOMParser().parseFromString(html, 'text/html');
        var nb = doc.querySelector('#list tbody'), bm = doc.querySelector('meta[name="odp-build"]'), cm = document.querySelector('meta[name="odp-build"]');
        if (!nb || !listBody || (bm && cm && bm.content !== cm.content)) throw new Error('reload');
        var raw = cachePut(key, nb, gen);
        if (shownRows != null && raw === shownRows) return;   // checked: what is on screen is still right
        var keep = selectMode ? selectedSet.map(function (it) { return it.name; }) : [];
        putRows(nb);
        setupRows();
        selectedSet = [];
        keep.forEach(function (n) { var tr = rowMapByName[n]; if (tr && tr._item) { selectedSet.push(tr._item); tr.classList.add('selected'); } });
        applyHidden(false);   // summary, batch bar, search filter
        loadGitStatus();
        var fl = flashName && rowMapByName[flashName];
        if (fl) { fl.classList.add('odp-flash'); setTimeout(function () { fl.classList.remove('odp-flash'); }, 1400); }
      })
      .catch(function () { location.reload(); })
      .then(function () { if (my === refreshSeq) document.documentElement.classList.remove('odp-reval'); });
  }
  X.listChanged = function (name) { return refreshList(name); };   // used by js/odp-editor.js after a save

  // ---- T6: folders already seen open at once; touching a folder starts loading it --------------------------------
  // Cache (in this tab only, in memory, never stored): the rows of the last NAV_MAX folders as nginx sent them.
  // Opening / Back to a folder seen < NAV_FRESH ago shows those rows AT ONCE, then asks the server again and puts in
  // the server's answer if anything changed (scroll kept; a thin bar shows while checking; not for a copy < 2 s old,
  // i.e. the one the touch just loaded); a signed-out answer
  // reloads -> sign-in page, like before. Older entries are not shown (normal load). ANY change made from this page
  // (every request that is not GET / HEAD / OPTIONS / PROPFIND, fetch or XHR: create, upload, rename, delete, move,
  // copy, unzip, chmod, snapshot, terminal command...) empties the whole cache, before and after it runs, and an
  // answer that left before such a change is not stored (cacheGen). Changes from other devices show on the re-check.
  // Prefetch: a finger / mouse button going down on a folder (or a mouse resting on it) starts loading that folder;
  // the tap then uses the request already on its way. At most 2 at once, none with Data Saver, only folder pages (GET).
  var NAV_MAX = 30, NAV_FRESH = 60000, NAV_JUST = 2000, NAV_ROWS_MAX = 2000;
  var navCache = {}, navOrder = [], cacheGen = 0, pending = {}, pendingN = 0;
  function cacheKey(u) { var x = new URL(u, location.href); x.hash = ''; return x.href; }
  function cacheDrop() { cacheGen++; navCache = {}; navOrder = []; }
  // Stores a folder's rows (a parsed <tbody> or the raw HTML); returns the raw HTML. Big folders are not kept.
  function cachePut(key, tbody, gen, touch) {
    var raw = typeof tbody === 'string' ? tbody : tbody.innerHTML;
    if (gen !== cacheGen) return raw;   // a change was made while this was loading: may be out of date
    var n = typeof tbody === 'string' ? -1 : tbody.rows.length;
    if (n > NAV_ROWS_MAX || (n < 0 && raw.length > NAV_ROWS_MAX * 400)) return raw;
    if (navCache[key]) navOrder.splice(navOrder.indexOf(key), 1);
    navCache[key] = { rows: raw, t: Date.now(), touch: !!touch }; navOrder.push(key);
    while (navOrder.length > NAV_MAX) delete navCache[navOrder.shift()];
    return raw;
  }
  function cacheFresh(key) { var c = navCache[key]; return c && Date.now() - c.t < NAV_FRESH ? c : null; }
  (function watchWrites() {
    var SAFE = /^(GET|HEAD|OPTIONS|PROPFIND)$/i;
    var of = window.fetch;
    if (of) window.fetch = function (input, init) {
      var m = (init && init.method) || (input && typeof input === 'object' && input.method) || 'GET';
      var r = of.apply(window, arguments);
      if (!SAFE.test(m)) { cacheDrop(); r.then(cacheDrop, cacheDrop); }
      return r;
    };
    var XP = window.XMLHttpRequest && XMLHttpRequest.prototype;
    if (XP) {
      var xo = XP.open, xs = XP.send;
      XP.open = function (m) { this._odpWrite = !SAFE.test(String(m || 'GET')); return xo.apply(this, arguments); };
      XP.send = function () { if (this._odpWrite) { cacheDrop(); this.addEventListener('loadend', cacheDrop); } return xs.apply(this, arguments); };
    }
  })();
  // GET a folder page -> Promise of {ok, html}. ok false = not a plain 200 page (signed out -> redirect, error...).
  function getFolder(url, signal) {
    return fetch(url, { cache: 'no-cache', credentials: 'same-origin', redirect: 'manual', headers: { 'Accept': 'text/html' }, signal: signal })
      .then(function (r) {
        if (r.type === 'opaqueredirect' || r.status !== 200) return { ok: false };
        return r.text().then(function (html) { return { ok: true, html: html }; });
      });
  }
  function prefetch(url) {
    var key;
    try { key = cacheKey(url); } catch (e) { return; }
    if (!/\/$/.test(new URL(key).pathname) || key.indexOf(location.origin + '/') !== 0) return;   // folder pages only
    if (key === cacheKey(location.href) || pending[key] || cacheFresh(key) || pendingN >= 2) return;
    var cn = navigator.connection; if (cn && cn.saveData) return;
    var gen = cacheGen, t = Date.now();
    pendingN++;
    var pr = getFolder(key).then(function (res) {
      if (res.ok) {   // keep it for the tap that is probably coming
        var doc = new DOMParser().parseFromString(res.html, 'text/html'), nb = doc.querySelector('#list tbody');
        var bm = doc.querySelector('meta[name="odp-build"]'), cm = document.querySelector('meta[name="odp-build"]');
        if (nb && !(bm && cm && bm.content !== cm.content) && (!bm) === (!cm)) cachePut(key, nb, gen, true);
      }
      return res;
    }, function () { return { ok: false }; });
    pending[key] = { p: pr, gen: gen, t: t };
    pr.then(function () { pendingN--; if (pending[key] && pending[key].p === pr) delete pending[key]; });
  }
  function folderHref(el) {   // the folder a touched element opens (row, parent row, breadcrumb, back button) or null
    var tr = el.closest && el.closest('#list tbody tr');
    if (tr) {
      if (tr._item) return tr._item.isDir && !selectMode ? tr._item.href : null;
      var pa = tr.classList.contains('parent') && tr.querySelector('a[href]');
      return pa ? pa.href : null;
    }
    var a = el.closest && (el.closest('#crumbs a[href]') || el.closest('#back'));
    return a ? a.href : null;
  }
  document.addEventListener('pointerdown', function (e) {
    if (e.button > 0 || e.target.closest('.more-btn')) return;
    var h = folderHref(e.target); if (h) prefetch(h);
  }, { passive: true, capture: true });
  var hoverT = 0;
  document.addEventListener('pointerover', function (e) {
    if (e.pointerType !== 'mouse') return;
    clearTimeout(hoverT);
    var h = folderHref(e.target); if (h) hoverT = setTimeout(function () { prefetch(h); }, 90);
  }, { passive: true });

  // ---- T4: open folders without reloading the page ---------------------------------------------------------------
  // Tapping a folder / breadcrumb / back fetches the folder's listing (same HTML page nginx sends), swaps the rows,
  // path, title and stats, and adds a history entry (pushState). Back / Forward / iPhone swipe-back -> popstate -> the
  // same in-place load. Always correct over fast: a newer tap cancels the older request (AbortController), and
  // anything unexpected (signed out -> redirect, error, other build, no list, cross-origin) falls back to a normal
  // page load of that URL, exactly as before T4. A dialog / editor / settings screen open during Back -> normal load.
  var navCtl = null, navSlow = 0, sortSel = null;   // sortSel: the sort <select> (section 10)
  var navBar = document.createElement('div'); navBar.id = 'odpNavBar'; navBar.setAttribute('aria-hidden', 'true');
  document.body.appendChild(navBar);
  function plainClick(e) { return !(e.defaultPrevented || e.button > 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey); }
  function overlayOpen() {
    var dlg = document.getElementById('iosDialogMask'), ed = document.getElementById('editorModal'), su = document.getElementById('suiteModal'), sh = document.getElementById('sheet');
    return [dlg, ed, su, sh].some(function (el) { return el && el.classList.contains('show'); }) || document.body.classList.contains('odp-set-open');
  }
  // Background scroll lock while an overlay is open (action sheet, dialogs, editors, Settings): iOS scrolls the
  // page under a fixed sheet otherwise. html.odp-lock = overflow hidden; a touch drag is only let through inside
  // something in the overlay that can scroll itself. (Not position:fixed — that would reset the saved scroll.)
  function scrollerIn(el, overlay) {
    for (; el && el !== overlay && el !== document.body; el = el.parentElement) {
      var cs = getComputedStyle(el);
      if (/(auto|scroll)/.test(cs.overflowY) && el.scrollHeight > el.clientHeight + 1) return el;
      if (/(auto|scroll)/.test(cs.overflowX) && el.scrollWidth > el.clientWidth + 1) return el;
    }
    return null;
  }
  function openOverlayEl(t) {
    var ids = ['sheet', 'iosDialogMask', 'editorModal', 'suiteModal', 'odpSettings'];
    for (var i = 0; i < ids.length; i++) { var o = document.getElementById(ids[i]); if (o && o.contains(t)) return o; }
    return null;
  }
  function syncScrollLock() { document.documentElement.classList.toggle('odp-lock', overlayOpen()); }
  document.addEventListener('touchmove', function (e) {
    if (!document.documentElement.classList.contains('odp-lock') || e.touches.length > 1) return;
    var ov = openOverlayEl(e.target);
    if (!ov || !scrollerIn(e.target, ov)) e.preventDefault();
  }, { passive: false });
  try {
    var lockObs = new MutationObserver(syncScrollLock);
    ['iosDialogMask', 'editorModal', 'suiteModal', 'sheet'].forEach(function (id) {
      var el = document.getElementById(id); if (el) lockObs.observe(el, { attributes: true, attributeFilter: ['class'] });
    });
    lockObs.observe(document.body, { attributes: true, attributeFilter: ['class'] });
  } catch (e) {}
  function saveScroll() {
    try { history.replaceState({ odp: 1, y: window.scrollY || 0 }, '', location.href); } catch (e) {}
  }
  var scrollT = 0;
  window.addEventListener('scroll', function () { clearTimeout(scrollT); scrollT = setTimeout(function () { if (!navCtl) saveScroll(); }, 200); }, { passive: true });
  try { if ('scrollRestoration' in history) history.scrollRestoration = 'manual'; } catch (e) {}
  function navEnd() {
    clearTimeout(navSlow); navCtl = null;
    document.documentElement.classList.remove('odp-nav-busy', 'odp-nav');
    [].forEach.call(document.querySelectorAll('#list tr.odp-tap'), function (tr) { tr.classList.remove('odp-tap'); });
  }
  function syncSort() {
    var cur = location.search.replace(/^\?/, ''), si = 0;
    for (var i = 0; i < sortSel.options.length; i++) if (sortSel.options[i].value === cur) si = i;
    sortSel.selectedIndex = si;
    [].forEach.call(document.querySelectorAll('.sort-menu button'), function (b) { b.classList.toggle('cur', b.getAttribute('data-v') === sortSel.options[si].value); });
  }
  // New rows into #list: a <tbody> of a parsed page (its rows are moved over: no second HTML parse) or an HTML string.
  // (the first ROWS_NOW rows go in now; with more than ROWS_DEFER the others wait, see setupRows / attachLater)
  function putRows(src) {
    if (typeof src === 'string') { var t = document.createElement('template'); t.innerHTML = '<table><tbody>' + src + '</tbody></table>'; src = t.content.querySelector('tbody'); }
    var all = [].slice.call(src.rows), now = all.length > ROWS_DEFER ? all.slice(0, ROWS_NOW) : all;
    ++attachSeq;
    waitRows = all.length > ROWS_DEFER ? all.slice(ROWS_NOW) : [];
    var frag = document.createDocumentFragment();
    for (var i = 0; i < now.length; i++) frag.appendChild(now[i]);
    listBody.textContent = '';
    listBody.appendChild(frag);
    document.documentElement.setAttribute('data-odp-first', String(now.length));
  }
  // Puts the folder now in the URL on screen: rows from the fetched page, path, title, stats, git, sort.
  function showFolder(tbody, y) {
    if (selectMode) btnSelectMode.click();   // leave select mode (selection belonged to the old folder)
    if (qInput.value) { qInput.value = ''; }
    readPath(); renderPath();
    putRows(tbody);
    setupRows();
    applyHidden(false);   // summary, batch bar, search filter
    syncSort();
    loadGitStatus();
    if (y) attachUntil(y);   // Back: the rows down to the saved position must be in the page
    window.scrollTo(0, y || 0);
    requestAnimationFrame(scrollCrumbs);   // reading the width now would lay out every new row at once (slow in big folders)
    // header.html checks pages shown from a cache against this time (sign-out guard), per URL
    try { sessionStorage.setItem('odp_t:' + location.pathname, String(Date.now())); } catch (e) {}
  }
  function navigate(url, push, y) {
    var target;
    try { target = new URL(url, location.href); } catch (e) { location.href = url; return; }
    target.hash = '';
    if (target.origin !== location.origin || !listBody || !window.history || !history.pushState) { location.href = target.href; return; }
    if (push && target.href === location.href && !navCtl) { refreshList(); return; }   // same folder: refresh only
    if (navCtl) navCtl.abort();
    ++refreshSeq;   // a refresh of the old folder still on its way is dropped
    document.documentElement.classList.remove('odp-reval');
    var key = cacheKey(target.href), hit = cacheFresh(key), pend = pending[key];
    if (hit && !(pend && pend.gen === cacheGen && pend.t > hit.t)) {   // seen a moment ago: show now, then check (T6)
      if (navCtl) navEnd();
      if (push) { saveScroll(); history.pushState({ odp: 1, y: 0 }, '', target.href); }
      showFolder(hit.rows, y);
      document.documentElement.setAttribute('data-odp-from', 'cache');   // where the rows came from (tests read it)
      if (hit.touch && Date.now() - hit.t < NAV_JUST) return;   // loaded by the touch that led to this tap: no re-check
      document.documentElement.classList.add('odp-reval');
      refreshList(null, hit.rows);
      return;
    }
    var ctl = window.AbortController ? new AbortController() : { abort: function () {}, signal: undefined };
    navCtl = ctl;
    clearTimeout(navSlow);
    document.documentElement.classList.add('odp-nav');   // loading a folder (tests wait for it to go); the visible bar comes after 150 ms
    navSlow = setTimeout(function () { if (navCtl === ctl) document.documentElement.classList.add('odp-nav-busy'); }, 150);
    var gen = cacheGen;
    // a load started by the touch (prefetch) and no change made since -> use it; otherwise a new request
    var load = pend && pend.gen === cacheGen ? pend.p : getFolder(target.href, ctl.signal);
    load
      .then(function (res) {
        if (!res.ok) throw new Error('full');
        if (navCtl !== ctl) return;   // a newer tap won
        var doc = new DOMParser().parseFromString(res.html, 'text/html');
        var nb = doc.querySelector('#list tbody'), bm = doc.querySelector('meta[name="odp-build"]'), cm = document.querySelector('meta[name="odp-build"]');
        if (!nb || (bm && cm && bm.content !== cm.content) || (!bm) !== (!cm)) throw new Error('full');
        if (load !== (pend && pend.p)) cachePut(key, nb, gen);
        if (push) { saveScroll(); history.pushState({ odp: 1, y: 0 }, '', target.href); }
        navEnd();
        showFolder(nb, y);
        document.documentElement.setAttribute('data-odp-from', load === (pend && pend.p) ? 'touch' : 'net');
      })
      .catch(function (e) {
        if (navCtl !== ctl) return;   // cancelled by a newer tap
        navEnd();
        if (push) location.href = target.href; else location.reload();
      });
  }
  if (listBody) cachePut(cacheKey(location.href), firstRows, cacheGen);
  firstRows = null;
  window.addEventListener('popstate', function (e) {
    if (overlayOpen()) { location.reload(); return; }
    navigate(location.href, false, e.state && e.state.y);
  });
  back.addEventListener('click', function (e) {
    if (!plainClick(e)) return;
    e.preventDefault(); navigate(back.href, true);
  });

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

  // Viewer / editor live in js/odp-editor.js (window.ODPX); these names stay callable from this file.
  var editorModal = document.getElementById('editorModal');
  function openSmartViewer(item) { return window.ODPX.openSmartViewer(item); }
  function openCodeEditor(label, href, ext, isNew) { return window.ODPX.openCodeEditor(label, href, ext, isNew); }
  function openHexViewer(label, href) { return window.ODPX.openHexViewer(label, href); }
  function openAuditAndSharesModal() { return window.ODPX.openAuditAndSharesModal(); }   // js/odp-tools.js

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
        '<button id="optRevoke" class="snap-card [border-color:rgba(255,69,58,.35)]" type="button"><div class="snap-ic [background:rgba(255,69,58,.15)] [border-color:rgba(255,69,58,.35)] text-(color:--red)"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M18 6L6 18M6 6l12 12"/></svg></div><div class="snap-txt"><b class="text-(color:--red)">Revoke Share Link Immediately</b><span>Disable this download token right now</span></div></button>' +
      '</div>' +
      '<button id="optBackAudit" class="act-btn w-full" type="button">← Back to Audit &amp; Share Links</button>'
    );
    
    document.getElementById('optCopyExt').addEventListener('click', function () {
      copyText(extU, 'Copied Public Share URL!');
    });

    // Gắn sự kiện cho nút thứ 2 tuỳ theo môi trường
    if (isHA) {
      var ingBtn = document.getElementById('optCopyIng');
      if (ingBtn) {
        ingBtn.addEventListener('click', function () {
          copyText(ingU, 'Copied Ingress Share URL!');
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
                copyText(extU, 'Link copied to clipboard!');
              }
            });
          } else {
            // Fallback cho các trình duyệt cũ không hỗ trợ Web Share API (như Chrome trên PC)
            copyText(extU, 'Browser does not support native share. Link copied to clipboard!');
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
              .then(savedJson).then(function () { showToast('Share link revoked'); openAuditAndSharesModal(); }).catch(notDone);
          }},
          { label: 'Cancel', role: 'cancel' }
        ]
      });
    });
    
    document.getElementById('optBackAudit').addEventListener('click', openAuditAndSharesModal);
  }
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
              if (r.ok || r.status === 201 || r.status === 204) { refreshList(finalName); openCodeEditor(finalName, encodeURIComponent(finalName), fext, true); }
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
              if (r.ok || r.status === 201) { showToast('Folder created'); refreshList(finalName); }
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
    // Folder captured now: the page may move to another folder while files are still uploading (T4).
    var dirUrl = location.pathname.replace(/\/?$/, '/');
    uploadProg.classList.add('show'); var idx = 0, failed = [], files = plan;
    function next() {
      if (idx >= files.length) {
        uploadProg.classList.remove('show');
        if (failed.length) {
          showToast('Uploaded ' + (files.length - failed.length) + ', FAILED: ' + failed.join(', '));
          refreshList();
        } else {
          showToast('Uploaded ' + files.length + ' file(s)!');
          refreshList(files.length === 1 ? files[0].name : null);
        }
        return;
      }
      var job = files[idx++], f = { name: job.name, file: job.file }, xhr = new XMLHttpRequest();
      xhr.open('PUT', dirUrl + encodeURIComponent(job.name), true);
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
      '<p class="m-0 mb-3 text-(color:--muted) text-[13.5px] leading-[1.45]">' + desc + '</p>' +
      '<div class="grid grid-cols-2 gap-2 mb-3">' +
        '<label class="text-[12px] font-semibold text-(color:--muted) uppercase tracking-[.04em]">Max downloads' +
          '<select class="block w-full h-[40px] mt-[5px] rounded-[11px] [border:1px_solid_var(--glass-border)] [background:rgba(0,0,0,.35)] light:[background:rgba(255,255,255,.7)] text-(color:--text) [padding:0_10px] text-[15px]" id="shMax">' +
            '<option value="0">Unlimited</option><option value="1">1 time</option><option value="3">3 times</option><option value="5">5 times</option><option value="10">10 times</option><option value="25">25 times</option><option value="100">100 times</option>' +
          '</select></label>' +
        '<label class="text-[12px] font-semibold text-(color:--muted) uppercase tracking-[.04em]">Password (optional)' +
          '<input class="block w-full h-[40px] mt-[5px] rounded-[11px] [border:1px_solid_var(--glass-border)] [background:rgba(0,0,0,.35)] light:[background:rgba(255,255,255,.7)] text-(color:--text) [padding:0_12px] text-[16px] box-border" id="shPw" type="password" maxlength="128" autocomplete="new-password" placeholder="None">' +
        '</label>' +
      '</div>' +
      '<div class="grid grid-cols-2 gap-2 mb-3" id="shTtlGroup">' +
        '<button class="act-btn ttl-btn" data-ttl="3600" type="button"><span>1 Hour</span></button>' +
        '<button class="act-btn ttl-btn" data-ttl="21600" type="button"><span>6 Hours</span></button>' +
        '<button class="act-btn primary ttl-btn" data-ttl="86400" type="button"><span>24 Hours</span></button>' +
        '<button class="act-btn ttl-btn" data-ttl="604800" type="button"><span>7 Days</span></button>' +
      '</div>' +
      '<input class="block w-full h-[40px] mb-[14px] rounded-[11px] [border:1px_solid_var(--glass-border)] [background:rgba(0,0,0,.35)] light:[background:rgba(255,255,255,.7)] text-(color:--text) [padding:0_12px] text-[16px] box-border" id="shDays" type="number" min="1" max="365" inputmode="numeric" placeholder="Custom days (1-365)">' +
      '<div class="flex gap-2 mb-[14px]">' +
        '<button id="shBtnCancel" class="act-btn flex-1" type="button"><span>Cancel</span></button>' +
        '<button id="shBtnCreate" class="act-btn flex-1 [background:var(--blue)] [border-color:var(--blue)] text-white [box-shadow:0_6px_20px_rgba(10,132,255,.38)] font-semibold" type="button"><span>Create Link</span></button>' +
      '</div>' +
      '<div class="py-3 px-[14px] rounded-[12px] [background:rgba(0,0,0,.38)] [border:1px_solid_rgba(255,255,255,.08)] light:[background:rgba(255,255,255,.7)] light:[border-color:var(--glass-border)] text-[13px] text-(color:--muted)" id="shareResultBox">Choose the limits above, then click Create Link.</div>'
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
    copyText(cleanPath, 'Copied: ' + cleanPath);
  });
  document.getElementById('actDownload').addEventListener('click', function () {
    if (!selectedItem) return; closeActionSheet();
    downloadFile(buildWebdavUrl(selectedItem.href), selectedItem.name);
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
      '<div class="pm-special"><span class="text-(color:--muted)">Special:</span>' +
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
              refreshList(item.name);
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
            if (r.ok || r.status === 201 || r.status === 204) { showToast('Duplicated'); refreshList(dupName.trim()); }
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
            if (r.ok || r.status === 201 || r.status === 204) { showToast('Renamed'); refreshList(newName.trim()); }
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
            if (r.ok || r.status === 200 || r.status === 204) { showToast('Deleted ' + item.name); refreshList(); }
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
        if (IS_PWA) { pwaSave([{ url: apiUrl('zip_selected?token=' + encodeURIComponent(j.token)), name: 'download.zip' }]); return; }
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
    if (IS_PWA) { pwaSave(items.map(function (it) { return { url: ingressPrefix + it.internalPath, name: it.name }; })); return; }
    showToast('Downloading ' + plural(items.length, 'file') + '...');
    items.forEach(function (it, i) {
      setTimeout(function () { downloadFile(ingressPrefix + it.internalPath, it.name); }, i * 800);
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
            if (bad) showToast(bad + ' of ' + rs.length + ' item(s) could not be deleted');
            else showToast('Deleted ' + plural(rs.length, 'item'));
            if (selectMode) btnSelectMode.click();
            refreshList();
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
          refreshList();
          return;
        }
        // Done with the clipboard: a copy is cleared once pasted; a move only when every item went (skipped ones stay to paste elsewhere).
        if (clip.mode === 'COPY' || !skipped) { ssDel('wpro_clip'); refreshClipBar(); }
        showToast(clip.mode === 'MOVE' ? 'Moved' : 'Pasted');
        refreshList(jobs.length === 1 ? decodeURIComponent(jobs[0].dest.replace(/\/$/, '').split('/').pop()) : null);
      });
    });
  });

  // 10. Search, Sort & Grid/List View
  var qInput = document.getElementById('q'), clearBtn = document.getElementById('clearBtn'), emptyEl = document.getElementById('empty');
  function filterRows() {
    var v = qInput.value.trim().toLowerCase(); clearBtn.classList.toggle('show', v.length > 0); var c = 0;
    if (v && waitRows.length) attachRest();   // matches far down the folder show at once, drawn
    rows.forEach(function (tr) { var n = tr.getAttribute('data-n'); if (n === null) return; if (!showHidden && tr.classList.contains('dotrow')) return; var m = !v || n.indexOf(v) !== -1; if (tr._off !== !m) { tr._off = !m; tr.style.display = m ? '' : 'none'; } if (m) c++; });   // only rows that change are touched (no style work for 3000 rows per key)
    emptyEl.classList.toggle('show', c === 0 && rows.some(rowVisible));
  }
  qInput.addEventListener('input', filterRows);
  clearBtn.addEventListener('click', function () { qInput.value = ''; filterRows(); qInput.focus(); });

  var s = document.getElementById('sort'), cur = location.search.replace(/^\?/, '');
  if (cur) for (var i = 0; i < s.options.length; i++) if (s.options[i].value === cur) s.selectedIndex = i;
  // Sort = the same folder with fancyindex's sort query, opened in place like any folder (no page reload)
  function sortTo(v) { navigate(location.pathname + '?' + v, true); }
  s.addEventListener('change', function () { sortTo(this.value); });
  sortSel = s;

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
    b.addEventListener('click', function () { closeSortMenu(); sortTo(o.value); });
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
  var setSc = document.createElement('script');
  setSc.src = (window.ODP_BASE || (ingressPrefix + '/.fancyindex/')) + 'odp-settings.js' + (window.ODP_V || '');
  // Called by footer.html once js/odp-editor.js and js/odp-tools.js have run too: the page is built, show it
  // (odp-ui.css keeps .container hidden until now, so the raw listing is never painted).
  var started = false;
  X.done = function () {
    if (started) return;
    started = true;
    document.documentElement.classList.add('odp-ready');
    if (window.ODP_BOOT_DONE) window.ODP_BOOT_DONE();   // header.html: close the splash / skeleton, keep the timings
    document.body.appendChild(setSc);
    if (window.ODP_PREFETCH) window.ODP_PREFETCH();
  };
  // ---- Shared with js/odp-editor.js and js/odp-tools.js (loaded right after this file) ------------------------
  // Functions and constants only; the open folder is read through X.path() at call time, never copied.
  X.ACE_MODES = ACE_MODES;
  X.ARCH_EXT = ARCH_EXT;
  X.AUD_EXT = AUD_EXT;
  X.BIN_HEX_EXT = BIN_HEX_EXT;
  X.EDITABLE_EXT = EDITABLE_EXT;
  X.IC_DISK = IC_DISK;
  X.IC_GLOBE = IC_GLOBE;
  X.IC_SHARE = IC_SHARE;
  X.IC_SHIELD = IC_SHIELD;
  X.IC_SNAP = IC_SNAP;
  X.IC_TERM = IC_TERM;
  X.IMG_EXT = IMG_EXT;
  X.MAX_ARCHIVE_BYTES = MAX_ARCHIVE_BYTES;
  X.MAX_EDIT_BYTES = MAX_EDIT_BYTES;
  X.MORE_DOTS_SVG = MORE_DOTS_SVG;
  X.VID_EXT = VID_EXT;
  X.apiUrl = apiUrl;
  X.buildWebdavUrl = buildWebdavUrl;
  X.esc = esc;
  X.fmtBytes = fmtBytes;
  X.headSize = headSize;
  X.ingressPrefix = ingressPrefix;
  X.isHA = function () { return isHAEnv; }; // read on use: protocols can switch it on after load (port 8090 of the add-on)
  X.lsGet = lsGet;
  X.lsSet = lsSet;
  X.needLibs = needLibs;
  X.openShareItemOptionsModal = openShareItemOptionsModal;
  X.openSuiteModal = openSuiteModal;
  X.renderMarkdownSafe = renderMarkdownSafe;
  X.showIosDialog = showIosDialog;
  X.showToast = showToast;
  X.savedJson = savedJson;
  X.notDone = notDone;
  X.copyText = copyText;
  X.startBackgroundAudio = startBackgroundAudio;
  X.suiteBody = suiteBody;
  X.path = function () { return p; };
  X.editorModal = editorModal;
})();
