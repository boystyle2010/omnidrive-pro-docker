/* OmniDrive Pro: file viewer + code editor (Ace, PDF, hex, archive, media). Uses window.ODPX from js/odp-app.js; independent of folder navigation. */
(function () {
  var X = window.ODPX;
  var ACE_MODES = X.ACE_MODES,
    ARCH_EXT = X.ARCH_EXT,
    AUD_EXT = X.AUD_EXT,
    BIN_HEX_EXT = X.BIN_HEX_EXT,
    EDITABLE_EXT = X.EDITABLE_EXT,
    IMG_EXT = X.IMG_EXT,
    MAX_ARCHIVE_BYTES = X.MAX_ARCHIVE_BYTES,
    MAX_EDIT_BYTES = X.MAX_EDIT_BYTES,
    VID_EXT = X.VID_EXT,
    buildWebdavUrl = X.buildWebdavUrl,
    esc = X.esc,
    fmtBytes = X.fmtBytes,
    headSize = X.headSize,
    ingressPrefix = X.ingressPrefix,
    lsGet = X.lsGet,
    lsSet = X.lsSet,
    needLibs = X.needLibs,
    renderMarkdownSafe = X.renderMarkdownSafe,
    showIosDialog = X.showIosDialog,
    showToast = X.showToast,
    startBackgroundAudio = X.startBackgroundAudio;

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
        if (X.listChanged) X.listChanged();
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

  X.openSmartViewer = openSmartViewer;
  X.openCodeEditor = openCodeEditor;
  X.openHexViewer = openHexViewer;
})();
