/* OmniDrive Pro: system tools (terminal, disk usage, snapshot, connect, devices / audit / share links). Uses window.ODPX from js/odp-app.js; the open folder is X.path(). */
(function () {
  var X = window.ODPX;
  var IC_DISK = X.IC_DISK,
    IC_GLOBE = X.IC_GLOBE,
    IC_SHARE = X.IC_SHARE,
    IC_SHIELD = X.IC_SHIELD,
    IC_SNAP = X.IC_SNAP,
    IC_TERM = X.IC_TERM,
    MORE_DOTS_SVG = X.MORE_DOTS_SVG,
    apiUrl = X.apiUrl,
    esc = X.esc,
    fmtBytes = X.fmtBytes,
    ingressPrefix = X.ingressPrefix,
    haMode = X.isHA,
    needLibs = X.needLibs,
    openShareItemOptionsModal = X.openShareItemOptionsModal,
    openSuiteModal = X.openSuiteModal,
    showIosDialog = X.showIosDialog,
    showToast = X.showToast,
    savedJson = X.savedJson,
    notDone = X.notDone,
    suiteBody = X.suiteBody;

  // 7A. Web Terminal
  document.getElementById('btnSysTerm').addEventListener('click', function () { needLibs(['term']).then(openWebTerminal); });
  function openWebTerminal() {
    openSuiteModal(IC_TERM + '<span>Web Terminal</span>',
      '<div class="flex justify-between items-center mb-2.5 gap-2 flex-wrap">' +
        '<span class="text-[12.5px] text-(color:--muted)">Path: <b class="text-white light:text-(color:--text-primary)">' + esc(X.path()) + '</b></span>' +
        '<div class="flex gap-1.5 flex-wrap">' +
          '<button id="btnQuickDf" class="ed-chip" type="button">df -h</button>' +
          '<button id="btnQuickLs" class="ed-chip" type="button">ls -la</button>' +
          '<button id="btnQuickGit" class="ed-chip" type="button">git status</button>' +
          '<button id="btnQuickGitPull" class="ed-chip" type="button">git pull</button>' +
        '</div>' +
      '</div>' +
      '<div class="term-frame">' +
        '<div class="w-full h-[310px] p-2" id="xtermBox"></div>' +
        '<form class="flex [border-top:1px_solid_#30363d] [background:#0d1117]" id="termCmdForm">' +
          '<span class="py-[9px] px-2.5 text-[#30d158] font-[family-name:monospace] font-bold">$</span>' +
          '<input class="flex-1 min-w-0 [background:transparent] [border:0] text-white font-[family-name:monospace] text-[14px] [outline:none]" id="termCmdInput" type="text" placeholder="Enter command (e.g. df -h, git pull)..." autocomplete="off" autocorrect="off" autocapitalize="off" spellcheck="false">' +
          '<button type="submit" class="ed-btn save rounded-none h-[38px]">Run</button>' +
        '</form>' +
      '</div>'
    );

    var box = document.getElementById('xtermBox');
    var term = window.Terminal ? new Terminal({ cursorBlink: true, fontSize: 12.5, rows: 17, theme: { background: '#000000' } }) : null;
    if (term) {
      term.open(box);
      // Fit the columns to the box (xterm defaults to 80: lines were cut off on a phone)
      var fitCols = function () {
        if (!document.body.contains(box)) { window.removeEventListener('resize', fitCols); return; }
        var cs = getComputedStyle(box);
        var avail = box.clientWidth - parseFloat(cs.paddingLeft) - parseFloat(cs.paddingRight) - 2;
        var dims = term._core && term._core._renderService && term._core._renderService.dimensions;
        var cw = dims && dims.css && dims.css.cell && dims.css.cell.width;   // cell width as xterm draws it
        if (!cw) { var scr = box.querySelector('.xterm-screen'); cw = scr ? scr.getBoundingClientRect().width / term.cols : 7.5; }
        var cols = Math.floor(avail / cw);
        if (cols >= 20 && cols !== term.cols) term.resize(cols, term.rows);
      };
      fitCols();
      window.addEventListener('resize', fitCols);
      term.writeln('\x1b[1;36mOmniDrive Pro System Shell\x1b[0m');
      term.writeln('Working directory: \x1b[1;33m' + X.path() + '\x1b[0m');
    } else {
      box.className = 'h-[310px] overflow-auto p-2.5 font-[family-name:monospace] whitespace-pre-wrap text-[#e6edf3] text-[12.5px]';
      box.textContent = 'OmniDrive Pro System Shell\nWorking directory: ' + X.path() + '\n';
    }

    function runCmd(cmd) {
      if (!cmd) return;
      if (term) term.writeln('\r\n\x1b[1;32mroot@omnidrive:' + X.path() + '# \x1b[0m' + cmd);
      else box.textContent += '\nroot@omnidrive:' + X.path() + '# ' + cmd + '\n';
      fetch(apiUrl('exec'), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ cmd: cmd, cwd: X.path() }) })
        .then(function (r) {
          // Not JSON (proxy / sign-in error page): show the status instead of failing silently
          return r.text().then(function (t) {
            try { return JSON.parse(t); } catch (e) {
              return { output: 'HTTP ' + r.status + ': ' + t.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim().slice(0, 300) + '\n' };
            }
          });
        })
        .catch(function (e) { return { output: 'Request failed: ' + (e && e.message || e) + '\n' }; })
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
    openSuiteModal(IC_DISK + '<span>Storage Analytics</span>', '<div class="text-center p-[30px] text-(color:--muted)">Calculating folder sizes...</div>');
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
        legend += '<div class="legend-item"><div class="legend-left"><span class="legend-dot [background:#8e8e93]"></span><b>Other</b></div><span>' + fmtBytes(otherBytes) + '</span></div>';
      }

      var usedPct = Math.round((d.used / denom) * 100);
      suiteBody.innerHTML =
        '<div class="disk-sum grid grid-cols-3 [background:rgba(38,44,58,.52)] p-3 rounded-[14px] [border:1px_solid_rgba(255,255,255,.09)] mb-4 gap-2 text-center">' +
          '<div><span class="text-(color:--muted) text-[11px] block">TOTAL</span><b class="text-[15px]">' + fmtBytes(d.total) + '</b></div>' +
          '<div><span class="text-(color:--muted) text-[11px] block">USED (' + usedPct + '%)</span><b class="text-[15px] text-(color:--orange)">' + fmtBytes(d.used) + '</b></div>' +
          '<div><span class="text-(color:--muted) text-[11px] block">AVAILABLE</span><b class="text-[15px] text-(color:--green)">' + fmtBytes(d.free) + '</b></div>' +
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
      suiteBody.innerHTML = '<div class="text-(color:--red)">Error loading disk analytics: ' + esc(e.message) + '</div>';
    });
  });

  // 7C. Quick Snapshot / Backup to Zip
  document.getElementById('btnSysSnap').addEventListener('click', function () {
    var isHA = haMode(); // Home Assistant hay Docker (kể cả khi mở bằng tên miền Cloudflare, không qua Ingress)
    var htmlContent = '<p class="m-0 mb-3 text-(color:--muted) text-[13.5px] leading-[1.45]">Create an instant <code>.zip</code> backup directly inside your <code>/backup</code> folder.</p><div class="snap-stack">';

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
          '<div class="snap-txt"><b>Backup Current Directory</b><span>Compresses only the folder you are currently viewing: ' + esc(X.path()) + '</span></div>' +
        '</button>';
    }

    // Thêm khung trạng thái và 2 nút Cancel / Start Backup
    htmlContent += 
      '</div>' +
      '<div class="py-3 px-[14px] rounded-[12px] [background:rgba(0,0,0,.38)] [border:1px_solid_rgba(255,255,255,.08)] font-[family-name:monospace] text-[12.5px] text-(color:--muted) [word-break:break-word] mb-[14px]" id="snapStatus">Ready to create snapshot.</div>' +
      '<div class="flex gap-2">' +
        '<button id="snapBtnCancel" class="act-btn flex-1" type="button"><span>Cancel</span></button>' +
        '<button id="snapBtnCreate" class="act-btn flex-1 [background:var(--blue)] [border-color:var(--blue)] text-white [box-shadow:0_6px_20px_rgba(10,132,255,.38)] font-semibold" type="button"><span>Start Backup</span></button>' +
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
                       'Current Directory (' + X.path() + ')';
      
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
        body: JSON.stringify({ target: target, cwd: X.path() }) 
      })
      .then(function (r) { return r.json(); })
      .then(function (res) {
        if (!res.ok) throw new Error(res.error || 'Snapshot failed');
        st.style.color = '#30d158';
        st.innerHTML = '✓ Snapshot saved: <b>' + esc(res.path) + '</b> (' + res.size_kb + ' KB)' + (res.warning ? '<br>' + esc(res.warning) : '');
        showToast('Saved to ' + res.path);
      }).catch(function (e) {
        st.style.color = 'var(--red)';
        st.textContent = 'Error: ' + e.message;
      });
    }
  });

  // 7D. Multi-Protocol Connect Hub
  document.getElementById('btnSysConnect').addEventListener('click', function () {
    openSuiteModal(IC_GLOBE + '<span>Connect</span>', '<div class="text-center p-6 text-(color:--muted)">Loading active protocols...</div>');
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
      // Server address: the file app then lists every shared folder (which ones, and read only or not, is set in
      // Settings -> Shared folders). "OmniDrive" is the root, read-only while the root lock is on.
      var smbUrl = 'smb://' + lanHost + smbPortStr + '/';
      var winUnc = '\\\\' + lanHost + (smbPort !== 445 ? ('@' + smbPort) : '');
      var sftpUrl = 'sftp://' + user + '@' + lanHost + ':' + sftpPort + '/';
      var ftpUrl = 'ftp://' + user + '@' + lanHost + ':' + ftpPort + '/';
      var COPY = '<svg class="chev w-[17px] h-[17px]" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="12" height="12" rx="2.5"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>';
      var IC_PC = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/></svg>';
      var IC_WIN = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 5.5l7-1v7H3zM13 4l8-1.2V11.5h-8zM3 13.5h7v7l-7-1zM13 13.5h8v8.7L13 21z"/></svg>';
      function protoRow(icon, tone, name, sub, url, on) {
        return '<button type="button" class="odp-row proto-copy' + (on ? '' : ' opacity-50') + '" data-copy="' + esc(url) + '" aria-label="Copy ' + esc(name) + ' address">' +
          '<span class="tile ' + tone + '">' + icon + '</span>' +
          '<span class="txt min-w-0"><b>' + name + (on ? '' : ' <span class="odp-tag warn">Off</span>') + '</b>' +
          '<small class="truncate font-mono text-[12.5px]">' + esc(url) + '</small>' +
          '<small class="text-[12px]">' + sub + '</small></span>' + COPY + '</button>';
      }
      var shares = info.shares || [];
      var foot = shares.length ? (shares.length + ' shared folder' + (shares.length === 1 ? '' : 's') + ': ' + esc(shares.slice(0, 4).join(', ')) + (shares.length > 4 ? ' +' + (shares.length - 4) : '') + '. ') : '';
      foot += info.root_locked ? 'Add files inside a folder: the top level is read only. ' : '';
      foot += smbPort !== 445 ? 'The iPhone / iPad Files app only uses SMB port 445. ' : '';
      suiteBody.innerHTML =
        '<p class="m-0 mb-3 text-(color:--muted) text-[13px] leading-[1.45]">Tap to copy. WebDAV works from anywhere; SMB, SFTP and FTP on your LAN or Tailscale (<b>' + esc(lanHost) + '</b>).</p>' +
        '<div class="odp-group mb-0">' +
          protoRow(IC_GLOBE, 't-blue', 'WebDAV', 'Owlfiles, Documents, rclone', webdavUrl, true) +
          protoRow(IC_PC, 't-purple', 'SMB', 'iPhone Files, Mac Finder, Infuse', smbUrl, info.smb) +
          protoRow(IC_WIN, 't-indigo', 'SMB · Windows', 'File Explorer address bar', winUnc, info.smb) +
          protoRow(IC_TERM, 't-gray', 'SFTP', 'Termius, FileZilla, Cyberduck', sftpUrl, info.sftp) +
          protoRow(IC_SHARE, 't-orange', 'FTP', 'FTP apps and network scanners', ftpUrl, info.ftp) +
        '</div>' +
        (foot ? '<p class="mt-3 mb-0 text-(color:--muted) text-[12.5px] leading-[1.45]">' + foot + '</p>' : '') +
        (info.role === 'admin' && window.ODP && ODP.openSettingsPage ? '<div class="odp-group mt-3 mb-0"><button type="button" class="odp-row" id="btnConnShares">' +
          '<span class="tile t-green"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg></span>' +
          '<span class="txt"><b>Shared folders</b><small>Which folders, read only or not</small></span>' +
          '<svg class="chev" viewBox="0 0 8 14" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 1l6 6-6 6"/></svg></button></div>' : '');
      var cs = document.getElementById('btnConnShares');
      if (cs) cs.addEventListener('click', function () { document.getElementById('suiteClose').click(); ODP.openSettingsPage('shares'); });

      [].slice.call(suiteBody.querySelectorAll('.proto-copy')).forEach(function (b) {
        b.addEventListener('click', function () {
          var val = this.getAttribute('data-copy');
          X.copyText(val, 'Copied: ' + val);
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
        return fetch(apiUrl(route), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) }).then(savedJson);
      };
      showIosDialog({
        type: 'danger',
        title: 'New device signed in',
        message: '<b>' + esc(deviceLabel(x.ua)) + '</b> signed in as <b>' + esc(x.user) + '</b> from IP <b>' + esc(x.ip || '?') + '</b> ' + esc(agoText(x.created)) + '.<br>This kind of device has never signed in before. Was it you?',
        buttons: [
          { label: 'Not me \u2013 sign it out', role: 'danger', onClick: function () {
            post('session_revoke', { sid: x.sid }).then(function () { showToast('Device signed out'); }).catch(notDone);
          }},
          { label: "It's me", role: 'primary', onClick: function () {
            post('session_ack', { sid: x.sid }).then(function () { showToast('Marked as trusted'); }).catch(notDone);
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
    var lbl = 'block text-[12px] font-semibold text-(color:--muted) uppercase tracking-[.04em]';
    var inp = 'block w-full h-[42px] [margin:5px_0_12px] rounded-[11px] [border:1px_solid_var(--glass-border)] [background:rgba(0,0,0,.35)] light:[background:rgba(255,255,255,.7)] text-(color:--text) [padding:0_12px] text-[16px] box-border';
    openSuiteModal(IC_SHIELD + '<span>Change Password</span>',
      '<p class="m-0 mb-3 text-(color:--muted) text-[13.5px] leading-[1.45]">The new password is hashed immediately and also applied to SMB, SFTP and FTP. Your other devices are signed out.</p>' +
      '<label class="' + lbl + '">Current password<input id="cpOld" type="password" autocomplete="current-password" maxlength="128" class="' + inp + '"></label>' +
      '<label class="' + lbl + '">New password (min. 8 characters)<input id="cpNew" type="password" autocomplete="new-password" maxlength="128" class="' + inp + '"></label>' +
      '<label class="' + lbl + '">Repeat new password<input id="cpNew2" type="password" autocomplete="new-password" maxlength="128" class="' + inp + '"></label>' +
      '<div class="min-h-[18px] [margin:-2px_0_12px] text-[13px] text-(color:--muted)" id="cpMsg"></div>' +
      '<button id="cpGo" class="act-btn primary w-full" type="button"><span>Change Password</span></button>');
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
    openSuiteModal(IC_SHIELD + '<span>Security</span>', '<div class="text-center p-6 text-(color:--muted)">Loading security records...</div>');
    Promise.all([
      fetch(apiUrl('shares')).then(function (r) { return r.json(); }),
      fetch(apiUrl('audit?limit=120')).then(function (r) { return r.json(); }),
      fetch(apiUrl('sessions')).then(function (r) { return r.json(); }).catch(function () { return { sessions: [] }; }),
      // Home OS sections (API tokens, sign-in code) are not used in the Home Assistant add-on: not asked, so hidden.
      haMode() ? null : fetch(apiUrl('tokens')).then(function (r) {
        if (r.status === 500) showToast('The API tokens cannot be read on the server');
        return r.ok ? r.json() : null;
      }).catch(function () { return null; }),
      haMode() ? null : fetch(apiUrl('homeos_link')).then(function (r) { return r.ok ? r.json() : null; }).catch(function () { return null; })
    ]).then(function (results) {
      var apiTokens = results[3] && results[3].tokens; // null = not an admin (section hidden)
      var hosLink = results[4]; // null = not an admin or an older server (section hidden)
      var shares = (results[0] && results[0].shares) || [];
      if (results[0] && results[0].error) showToast(results[0].error);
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
      }).join('') : '<div class="ios-row"><div class="ios-row-sub py-1 px-0">No active share links. Tap <b>⋯</b> on any folder or file to create an expiry link.</div></div>';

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
      }).join('') : '<div class="ios-row"><div class="ios-row-sub py-1 px-0">No file modifications or downloads recorded yet.</div></div>';

      var X_SVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M18 6L6 18M6 6l12 12"/></svg>';
      var sessRows = sessions.length ? sessions.map(function (x) {
        var where = (x.last_ip && x.last_ip !== x.ip) ? esc(x.last_ip) + ' (login: ' + esc(x.ip || '?') + ')' : esc(x.ip || '?');
        return '<div class="ios-row">' +
          '<div class="ios-row-main">' +
            '<div class="ios-row-top">' +
              (x.current ? '<span class="badge-m badge-SHARE_CREATE">This device</span>' : '') +
              (x.new ? '<span class="badge-m [background:rgba(255,159,10,.18)] text-[#ff9f0a] [border:1px_solid_rgba(255,159,10,.35)]">NEW DEVICE</span>' : '') +
              (x.via === 'homeos' ? '<span class="badge-m badge-SHARE_CREATE">VIA HOME OS</span>' : '') +
              '<span class="ios-row-title">' + esc(deviceLabel(x.ua)) + '</span>' +
            '</div>' +
            '<div class="ios-row-sub">' + esc(x.user) + ' \u2022 ' + where + ' \u2022 active ' + esc(agoText(x.last_seen)) + '</div>' +
          '</div>' +
          '<button class="ios-row-more sess-revoke-btn text-(color:--red)" data-sid="' + esc(x.sid) + '" data-cur="' + (x.current ? '1' : '0') + '" data-label="' + esc(deviceLabel(x.ua)) + '" type="button" title="Sign out this device">' + X_SVG + '</button>' +
        '</div>';
      }).join('') : '<div class="ios-row"><div class="ios-row-sub py-1 px-0">No tracked web sessions. (Logins from WebDAV / file apps using Basic Auth are not listed here.)</div></div>';

      var tokRows = !apiTokens ? '' : (apiTokens.length ? apiTokens.map(function (t) {
        return '<div class="ios-row">' +
          '<div class="ios-row-main">' +
            '<div class="ios-row-top"><span class="ios-row-title">' + esc(t.name) + '</span></div>' +
            '<div class="ios-row-sub">' + esc(t.user) + ' \u2022 created ' + esc(agoText(t.created)) + ' \u2022 ' + (t.last_used ? 'used ' + esc(agoText(t.last_used)) + (t.last_ip ? ' from ' + esc(t.last_ip) : '') : 'never used') + '</div>' +
          '</div>' +
          '<button class="ios-row-more tok-del-btn text-(color:--red)" data-id="' + esc(t.id) + '" data-name="' + esc(t.name) + '" type="button" title="Delete token">' + X_SVG + '</button>' +
        '</div>';
      }).join('') : '<div class="ios-row"><div class="ios-row-sub py-1 px-0">No API tokens. Create one to show storage and folders in <b>Home OS</b> (read-only: it can never change files, use WebDAV or the terminal).</div></div>');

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
            : '<div class="ios-row-sub py-1 px-0">Off. Create a sign-in code and paste it in <b>Home OS \u2192 Settings \u2192 Server \u2192 OmniDrive Pro</b>: the Files app then opens already signed in as you. Home OS signs a one-time ticket (valid for at most 2 minutes); nothing else is trusted.</div>') +
        '</div>' +
        (hosLink.enabled ? '<button class="ios-row-more text-(color:--red)" id="btnHosLinkOff" type="button" title="Turn off">' + X_SVG + '</button>' : '') +
        '</div></div>' : '') +
        '<div class="ios-sec-head">' +
          '<span class="ios-sec-title">Signed-in Devices (' + sessions.length + ')</span>' +
        '</div>' +
        '<div class="ios-group-card mb-2.5">' + sessRows + '</div>' +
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
        '<div class="ios-group-card max-h-[300px] overflow-y-auto mb-0">' + logsRows + '</div>' +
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
                  .then(savedJson)
                  .then(function () {
                    if (cur) { location.reload(); return; }
                    showToast('Device signed out'); openAuditAndSharesModal();
                  }).catch(notDone);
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
                .then(savedJson)
                .then(function (res) { showToast('Signed out ' + (res.revoked || 0) + ' device(s)'); openAuditAndSharesModal(); }).catch(notDone);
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
                    message: 'It is shown only once. Paste it in Home OS \u2192 Settings \u2192 Server \u2192 OmniDrive Pro \u2192 Sign-in code.<br><code class="block mt-2.5 p-2.5 rounded-[12px] [background:rgba(127,127,127,.15)] break-all select-all text-[13px]" data-new-token>' + esc(res.code) + '</code>',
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
                .then(savedJson)
                .then(function () { showToast('Sign-in from Home OS is off'); openAuditAndSharesModal(); }).catch(notDone);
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
                    message: 'It is shown only once. Paste it in Home OS \u2192 Settings \u2192 Server \u2192 OmniDrive Pro.<br><code class="block mt-2.5 p-2.5 rounded-[12px] [background:rgba(127,127,127,.15)] break-all select-all text-[13px]" data-new-token>' + esc(res.token) + '</code>',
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
                  .then(savedJson)
                  .then(function () { showToast('Token deleted'); openAuditAndSharesModal(); }).catch(notDone);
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
        var toLogin = function () { location.href = '/.fancyindex/login.html?rd=' + encodeURIComponent(location.pathname); };
        showIosDialog({
          type: 'danger',
          title: 'Sign out ALL Devices & Rotate Key?',
          message: 'Every device, <b>including this one</b>, is signed out and a brand-new session signing key is generated, so no old login token can ever be used again. Use this if you think a token leaked.',
          buttons: [
            { label: 'Sign Out All & Rotate', role: 'danger', onClick: function () {
              fetch(apiUrl('session_revoke'), { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ rotate: true }) })
                .then(savedJson).then(toLogin).catch(function (e) { // signed out here in any case
                  showIosDialog({ type: 'warn', title: 'Not completed', message: esc(e.message), buttons: [{ label: 'Sign in', role: 'primary', onClick: toLogin }] });
                });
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
                .then(savedJson).then(function () { openAuditAndSharesModal(); showToast('Audit log cleared'); }).catch(notDone);
            }},
            { label: 'Cancel', role: 'cancel' }
          ]
        });
      });
    });
  }

  document.getElementById('btnSysAudit').addEventListener('click', openAuditAndSharesModal);

  X.openAuditAndSharesModal = openAuditAndSharesModal;
})();
