// Run by nav_test.py: node nav_test.mjs <base url> [<base url>...]   (env NAV_WWW = folder served at "/", NAV_COOKIE)
// Every base gets its own folder tree, so the direct and the Ingress run do not see each other's changes.
import { createRequire } from 'module';
import fs from 'fs';
import path from 'path';
const require = createRequire(import.meta.url);
const { chromium } = require('playwright');

const WWW = process.env.NAV_WWW;
const [cName, cValue] = (process.env.NAV_COOKIE || 'wpro_s=navtest').split('=');
const failures = [];
const check = (ok, msg, extra) => {
  console.log((ok ? '  ok   ' : '  FAIL ') + msg + (ok || extra === undefined ? '' : '  -> ' + JSON.stringify(extra)));
  if (!ok) failures.push(msg);
};
const SPECIAL = 'Đặc biệt #?%& 😀';
const BIG = 3000;

function seed(root) {
  fs.rmSync(root, { recursive: true, force: true });
  fs.mkdirSync(path.join(root, 'Docs', 'Sub folder'), { recursive: true });
  fs.mkdirSync(path.join(root, 'Docs', 'Other'), { recursive: true });
  fs.mkdirSync(path.join(root, 'Docs', SPECIAL), { recursive: true });
  for (let i = 1; i <= 25; i++) fs.writeFileSync(path.join(root, 'Docs', `file_${i}.txt`), `file ${i}\n`);
  fs.mkdirSync(path.join(root, 'Big'), { recursive: true });   // T7: large folder
  for (let i = 0; i < BIG; i++) fs.writeFileSync(path.join(root, 'Big', `img_${String(i).padStart(5, '0')}.jpg`), '');
  fs.writeFileSync(path.join(root, 'Docs', 'Sub folder', 'inside.txt'), 'inside\n');
  fs.writeFileSync(path.join(root, 'Docs', 'Other', 'other.txt'), 'other\n');
  fs.writeFileSync(path.join(root, 'Docs', SPECIAL, 'tên file #1 & 😀.txt'), 'special content 42\n');
}

const browser = await chromium.launch();
let run = 0;
for (const base of process.argv.slice(2)) {
  const T = 'T' + (run++), root = path.join(WWW, T);
  seed(root);
  console.log('== ' + base + '/' + T + '/');
  const url = (rel) => base + '/' + T + '/' + rel.split('/').map(s => s && encodeURIComponent(s)).join('/');
  const host = new URL(base).hostname;
  const ctx = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: process.env.NAV_SHOT ? 2 : 1 });
  await ctx.addCookies([{ name: cName, value: cValue, domain: host, path: '/' }]);
  const page = await ctx.newPage();
  const errs = [];
  page.on('pageerror', e => errs.push(e.message));
  // Playwright's own version uses eval in the page, which the page's Content-Security-Policy refuses
  page.waitForFunction = async (fn, arg, { timeout = 30000 } = {}) => {
    for (const end = Date.now() + timeout; ;) {
      if (await page.evaluate(fn, arg).catch(e => { if (/closed/.test(e.message)) throw e; return false; })) return;
      if (Date.now() > end) throw new Error('waitForFunction: timeout ' + timeout + ' ms: ' + String(fn).slice(0, 120));
      await new Promise(r => setTimeout(r, 50));
    }
  };
  page.on('console', m => { if (/Content Security Policy/i.test(m.text())) errs.push(m.text().slice(0, 200)); });
  page.on('dialog', d => d.dismiss());

  const ready = () => page.waitForFunction(() => document.documentElement.classList.contains('odp-ready'), null, { timeout: 10000 });
  const state = () => page.evaluate(() => ({
    path: decodeURIComponent(location.pathname),
    names: [...document.querySelectorAll('#list tbody tr')].filter(r => r._item).map(r => r._item.name).sort(),
    stat: (document.getElementById('stat') || {}).textContent || '',
    title: document.title,
    crumbs: [...document.querySelectorAll('#nav .crumb, #nav a, #nav button')].map(e => e.textContent.trim()).filter(Boolean)
  }));
  const rowSel = (name) => `#list tbody tr[data-n="${name.toLowerCase().replace(/"/g, '\\"')}"]`;
  const tapRow = async (name) => { await page.click(rowSel(name) + ' .nm'); };
  const goto = async (rel) => { await page.goto(url(rel)); await ready(); };
  const dialogInput = async (text, button) => {
    await page.waitForSelector('#iosDlgInput.show', { timeout: 5000 });
    await page.fill('#iosDlgInput', text);
    await page.click(`#iosDlgBtns .ios-dlg-btn:has-text("${button}")`);
  };
  const afterReload = async (fn) => { await Promise.all([page.waitForEvent('load', { timeout: 10000 }), fn()]); await ready(); };
  // T4: folders open in place (no page load): the marker survives, the URL and the list follow.
  const navInPlace = async (fn, pathEnd) => {
    await page.evaluate(() => { window.__odpNoReload = 1; });
    await fn();
    await page.waitForFunction((end) => decodeURIComponent(location.pathname).endsWith(end) &&
      !document.documentElement.classList.contains('odp-nav') && !document.documentElement.classList.contains('odp-reval'), pathEnd, { timeout: 10000 });
    await page.waitForTimeout(150);
    return page.evaluate(() => window.__odpNoReload === 1);
  };
  const onDisk = (rel) => fs.existsSync(path.join(root, rel));
  const from = () => page.evaluate(() => document.documentElement.getAttribute('data-odp-from'));
  // Create / upload / rename / delete must update the list in place: no page load, the marker survives.
  const inPlace = async (fn, pred, arg) => {
    await page.evaluate(() => { window.__odpNoReload = 1; });
    await fn();
    await page.waitForFunction(([src, a]) => {
      const names = [...document.querySelectorAll('#list tbody tr')].filter(r => r._item).map(r => r._item.name);
      return (0, eval)('(' + src + ')')(names, a);
    }, [pred.toString(), arg], { timeout: 10000 });
    return page.evaluate(() => window.__odpNoReload === 1);
  };
  const has = (names, n) => names.includes(n);
  const hasNot = (names, n) => !names.includes(n);

  try {
    // 0. App start: splash on the first load of the tab, gone once the list is ready; timings kept for Settings -> About
    await page.goto(url('Docs/'));
    check(await page.evaluate(() => !!document.getElementById('odpSplash')), 'app start: splash shown on the first load');
    await ready();
    await page.waitForFunction(() => !document.getElementById('odpSplash') && !document.documentElement.classList.contains('odp-splash'), null, { timeout: 5000 });
    const lt = await page.evaluate(() => { try { return JSON.parse(localStorage.getItem('odp_lt')); } catch (e) { return null; } });
    check(lt && lt.ready > 0 && lt.splash === true, 'app start: splash gone after the list is ready, timings kept', JSON.stringify(lt));
    check(await page.evaluate(() => getComputedStyle(document.querySelector('.container')).transform === 'none'), 'app start: no transform left on the page');
    await page.reload(); await ready();
    check(await page.evaluate(() => !document.getElementById('odpSplash') && !document.getElementById('odpBoot')), 'app start: no splash on a reload, skeleton gone');
    {
      const p2 = await ctx.newPage();
      await p2.addInitScript(() => { const u = JSON.parse(localStorage.getItem('odp_ui') || '{}'); u.splash = false; localStorage.setItem('odp_ui', JSON.stringify(u)); });
      await p2.goto(url('Docs/'));
      const st = await p2.evaluate(() => ({ sp: !!document.getElementById('odpSplash'), sk: !!document.getElementById('odpBoot') || document.documentElement.classList.contains('odp-ready') }));
      check(!st.sp && st.sk, 'app start: splash off -> skeleton instead', JSON.stringify(st));
      await p2.evaluate(() => { const u = JSON.parse(localStorage.getItem('odp_ui') || '{}'); delete u.splash; localStorage.setItem('odp_ui', JSON.stringify(u)); });
      await p2.close();
    }

    // 1. Open a folder
    await goto('Docs/');
    let s = await state();
    check(s.path === `/${T}/Docs/` || s.path.endsWith(`/${T}/Docs/`), 'open: right path', s.path);
    check(s.names.length === 28 && s.names.includes('Sub folder') && s.names.includes('file_25.txt'), 'open: all 28 items listed', s.names.length);
    check(/3 folders .* 25 files/.test(s.stat), 'open: stats "3 folders • 25 files"', s.stat);
    check(/^Docs\b/.test(s.title), 'open: title is the folder name', s.title);

    // 1b. Sort: the same folder with fancyindex's sort query, opened in place (no page load), menu tick follows
    {
      const names0 = s.names;
      await page.evaluate(() => { window.__odpNoReload = 1; });
      await page.evaluate(() => { document.getElementById('sortBtn').click(); document.querySelector('.sort-menu button[data-v="C=N&O=D"]').click(); });
      await page.waitForFunction(() => location.search === '?C=N&O=D' && !document.documentElement.classList.contains('odp-nav'), null, { timeout: 10000 });
      await page.waitForTimeout(150);
      const st = await page.evaluate(() => ({ kept: window.__odpNoReload === 1, dirs: [...document.querySelectorAll('#list tbody tr')].filter(r => r._item && r._item.isDir).length, names: [...document.querySelectorAll('#list tbody tr')].filter(r => r._item).map(r => r._item.name),
        cur: (document.querySelector('.sort-menu button.cur') || {}).getAttribute && document.querySelector('.sort-menu button.cur').getAttribute('data-v') }));
      check(st.kept, 'sort: changes in place (no page load)');
      check(st.names.length === names0.length && st.names.join() !== names0.join() && st.names.slice().sort().join() === names0.slice().sort().join(), 'sort: same items, new order', st.names.slice(0, 4));
      check(st.cur === 'C=N&O=D', 'sort: menu marks the new order', st.cur);
      check(st.dirs === 3, 'sort: folders stay folders (fancyindex adds the sort to their links)', st.dirs);
      await goto('Docs/');
      s = await state();
    }

    // 2. Tap a folder (opens in place: no page load)
    // First let the page height settle: rows get an estimated height, then their real one, and the browser moves the
    // scroll position with them (300 became 260, on a slow machine)
    await page.evaluate(async () => {
      const de = document.documentElement;
      for (let h = 0, same = 0, n = 0; same < 10 && n < 200; n++) {
        same = de.scrollHeight === h ? same + 1 : 0; h = de.scrollHeight;
        await new Promise(r => setTimeout(r, 30));
      }
      window.scrollTo(0, 300);
    });
    let kept0 = await navInPlace(() => page.evaluate((sel) => document.querySelector(sel).click(), rowSel('Sub folder') + ' .nm'), `/${T}/Docs/Sub folder/`);
    s = await state();
    check(kept0, 'tap folder: opens in place (no page load)');
    check(s.path.endsWith(`/${T}/Docs/Sub folder/`) && s.names.join() === 'inside.txt', 'tap folder: opens it with its content', s);
    check(/0 folders .* 1 file\b/.test(s.stat), 'tap folder: stats follow', s.stat);
    check(/^Sub folder\b/.test(s.title), 'tap folder: title follows', s.title);
    check(await page.evaluate(() => document.getElementById('nav').classList.contains('show') && /Docs/.test(document.getElementById('crumbs').textContent) && /Sub folder/.test(document.getElementById('crumbs').textContent)), 'tap folder: breadcrumbs follow');
    check(await page.evaluate(() => window.ODPX.path()).then(v => v.endsWith('/Docs/Sub%20folder/')), 'tap folder: ODPX.path() follows');
    check(await page.evaluate(() => window.scrollY) === 0, 'tap folder: new folder starts at the top');

    // 3. Back / Forward (popstate, in place; Back returns to the scroll position)
    kept0 = await navInPlace(() => page.goBack(), `/${T}/Docs/`);
    s = await state();
    check(kept0, 'Back: in place (no page load)');
    check(s.path.endsWith(`/${T}/Docs/`) && s.names.length === 28, 'Back: parent folder with its 28 items', s.path);
    check(Math.abs(await page.evaluate(() => window.scrollY) - 300) < 5, 'Back: scroll position restored', await page.evaluate(() => window.scrollY));
    kept0 = await navInPlace(() => page.goForward(), '/Docs/Sub folder/');
    s = await state();
    check(kept0 && s.path.endsWith('/Docs/Sub folder/') && s.names.join() === 'inside.txt', 'Forward: sub folder again, in place', s.path);

    // 3b. Breadcrumb + back button open in place; select mode and search do not leak into the next folder
    kept0 = await navInPlace(() => page.click('#crumbs a:has-text("Docs")'), `/${T}/Docs/`);
    s = await state();
    check(kept0 && s.names.length === 28, 'breadcrumb: parent opens in place', s.path);
    await page.fill('#q', 'oth');
    await page.click('#btnSelectMode');
    await page.evaluate((sel) => document.querySelector(sel).click(), rowSel('Other') + ' .nm');
    await page.waitForTimeout(400);
    check((await state()).path.endsWith(`/${T}/Docs/`) && await page.evaluate((sel) => document.querySelector(sel).classList.contains('selected'), rowSel('Other')), 'select mode: tapping a folder selects it (does not open)');
    const why = await page.evaluate(() => { const b = document.getElementById('btnSelectMode').getBoundingClientRect(); const el = document.elementFromPoint(b.left + b.width / 2, b.top + b.height / 2); return el && (el.id || el.className); });
    if (why && !/btnSelectMode|select-toggle/.test(String(why))) console.log('  (note) select button covered by', why);
    await page.evaluate(() => document.getElementById('btnSelectMode').click());
    kept0 = await navInPlace(() => tapRow('Other'), '/Docs/Other/');
    check(kept0 && await page.evaluate(() => document.getElementById('q').value === '' && !document.body.classList.contains('select-mode')), 'folder change: search cleared, not in select mode');
    s = await state();
    check(s.names.join() === 'other.txt', 'folder change: rows visible after the search was cleared', s.names);
    kept0 = await navInPlace(() => page.click('#back'), `/${T}/Docs/`);
    check(kept0 && (await state()).names.length === 28, 'back button: parent opens in place');
    kept0 = await navInPlace(() => page.click('#crumbs a:has-text("Home")'), '/');
    check(kept0 && await page.evaluate(() => !document.getElementById('nav').classList.contains('show')), 'Home crumb: root opens in place, back button hidden');

    // 4. Two quick taps: only the second folder may end up on screen
    await goto('Docs/');
    await page.evaluate(([a, b]) => { document.querySelector(a).click(); document.querySelector(b).click(); },
      [rowSel('Sub folder') + ' .nm', rowSel('Other') + ' .nm']);
    await page.waitForFunction(() => decodeURIComponent(location.pathname).endsWith('/Docs/Other/') && !document.documentElement.classList.contains('odp-nav') && !document.documentElement.classList.contains('odp-reval'), null, { timeout: 10000 }).catch(() => {});
    await page.waitForTimeout(800);
    s = await state();
    check(s.path.endsWith('/Docs/Other/') && s.names.join() === 'other.txt', 'two quick taps: the folder tapped last is shown', s);
    kept0 = await navInPlace(() => page.goBack(), `/${T}/Docs/`);
    check(kept0 && (await state()).names.length === 28, 'two quick taps: one history entry (Back = Docs)');

    // 4b. Fallbacks to a normal page load: other build (image updated meanwhile), dialog open during Back
    await goto('Docs/');
    await page.evaluate(() => { document.querySelector('meta[name="odp-build"]').content = 'old-build'; window.__odpNoReload = 1; });
    await afterReload(() => tapRow('Other'));
    check(await page.evaluate(() => window.__odpNoReload !== 1 && decodeURIComponent(location.pathname).endsWith('/Docs/Other/')), 'other build: normal page load of the folder');
    await page.click(rowSel('other.txt') + ' .more-btn');
    await page.evaluate(() => { window.__odpNoReload = 1; });
    await afterReload(() => page.goBack());
    check(await page.evaluate(() => window.__odpNoReload !== 1 && decodeURIComponent(location.pathname).endsWith('/Docs/') && document.querySelectorAll('#list tbody tr').length > 20), 'Back with the ⋯ sheet open: normal page load (no stale sheet)');

    // 4c. Clipboard bar steps aside while selecting
    await page.evaluate(() => sessionStorage.setItem('wpro_clip', JSON.stringify({ mode: 'COPY', items: [{ name: 'x', internalPath: '/x', isDir: false }] })));
    await goto('Docs/');
    const clipVis = () => page.evaluate(() => getComputedStyle(document.getElementById('clipBar')).display !== 'none');
    const c1 = await clipVis(); await page.click('#btnSelectMode'); const c2 = await clipVis(); await page.click('#btnSelectMode'); const c3 = await clipVis();
    check(c1 && !c2 && c3, 'clipboard bar: hidden while selecting, back on Done', [c1, c2, c3]);
    await page.evaluate(() => sessionStorage.removeItem('wpro_clip'));

    // 5. Create a folder in a sub folder (must land in THAT folder, also when it was opened in place)
    await goto('Docs/');
    await navInPlace(() => tapRow('Sub folder'), '/Docs/Sub folder/');
    await page.click('#btnAdd'); await page.click('#btnNewDir');
    let kept = await inPlace(() => dialogInput('Made here', 'Create Folder'), has, 'Made here');
    s = await state();
    check(kept, 'create folder: list updated without reloading the page');
    check(onDisk('Docs/Sub folder/Made here') && !onDisk('Docs/Made here'), 'create folder: created in the open folder (on disk)');
    check(s.names.includes('Made here'), 'create folder: listed', s.names);
    check(/1 folder .* 1 file\b/.test(s.stat), 'create folder: stats follow', s.stat);

    // 6. Upload into the open folder
    const up = path.join(path.dirname(root), T + '-upload.txt');
    fs.writeFileSync(up, 'uploaded\n');
    kept = await inPlace(() => page.setInputFiles('#fileInput', up), has, `${T}-upload.txt`);
    s = await state();
    check(kept, 'upload: list updated without reloading the page');
    check(onDisk(`Docs/Sub folder/${T}-upload.txt`), 'upload: stored in the open folder (on disk)');
    check(s.names.includes(`${T}-upload.txt`), 'upload: listed', s.names);

    // 7. Rename through the ⋯ sheet
    await page.click(rowSel(`${T}-upload.txt`) + ' .more-btn');
    await page.click('#actRename');
    kept = await inPlace(() => dialogInput('renamed.txt', 'Rename'), has, 'renamed.txt');
    s = await state();
    check(kept, 'rename: list updated without reloading the page');
    if (process.env.NAV_SHOT) await page.screenshot({ path: process.env.NAV_SHOT });   // optional: renamed row mid-highlight
    check(onDisk('Docs/Sub folder/renamed.txt') && !onDisk(`Docs/Sub folder/${T}-upload.txt`), 'rename: renamed on disk');
    check(s.names.includes('renamed.txt') && !s.names.includes(`${T}-upload.txt`), 'rename: list updated', s.names);

    // 8. Delete through the ⋯ sheet
    await page.click(rowSel('renamed.txt') + ' .more-btn');
    await page.click('#actDelete');
    await page.waitForSelector('#iosDlgBtns .ios-dlg-btn.danger', { timeout: 5000 });
    kept = await inPlace(() => page.click('#iosDlgBtns .ios-dlg-btn.danger'), hasNot, 'renamed.txt');
    s = await state();
    check(kept, 'delete: list updated without reloading the page');
    check(!onDisk('Docs/Sub folder/renamed.txt'), 'delete: removed on disk');
    check(!s.names.includes('renamed.txt'), 'delete: list updated', s.names);

    // 8b. New file: listed right away (behind the editor) and still there after closing the editor
    await page.click('#btnAdd'); await page.click('#btnNewFile');
    kept = await inPlace(() => dialogInput('fresh.md', 'Create & Edit'), has, 'fresh.md');
    check(kept && onDisk('Docs/Sub folder/fresh.md'), 'new file: created and listed without reloading the page');
    await page.waitForSelector('#edClose', { state: 'visible', timeout: 10000 });
    await page.click('#edClose'); await page.waitForTimeout(300);
    s = await state();
    check(s.names.includes('fresh.md') && await page.evaluate(() => window.__odpNoReload === 1), 'new file: still listed after closing the editor', s.names);

    // 9. A change made by another device (SMB / SFTP) is shown when coming Back
    await goto('Docs/');
    await navInPlace(() => tapRow('Other'), '/Docs/Other/');
    fs.writeFileSync(path.join(root, 'Docs', 'from-smb.txt'), 'x');
    await navInPlace(() => page.goBack(), `/${T}/Docs/`);
    s = await state();
    check(await from() === 'cache', 'Back to a folder seen a moment ago: shown from memory (T6)', await from());
    check(s.names.includes('from-smb.txt'), 'Back after a change on another device: new file shown (re-check after the memory copy)', s.names.length);

    // 9b. T6: a change made HERE empties the memory: Back is then loaded from the server, never the old copy
    await goto('Docs/');
    await navInPlace(() => tapRow('Other'), '/Docs/Other/');
    await page.click('#btnAdd'); await page.click('#btnNewDir');
    await inPlace(() => dialogInput('t6dir', 'Create Folder'), has, 't6dir');
    await navInPlace(() => page.goBack(), `/${T}/Docs/`);
    check(await from() === 'net', 'after a change here: Back loads from the server (memory emptied)', await from());
    // ...and a folder deleted here is not shown again from memory
    await navInPlace(() => tapRow('Other'), '/Docs/Other/');
    check((await state()).names.includes('t6dir'), 'after a change here: the changed folder shows the change', await from());

    // 9c. T6: touching a folder starts loading it; the tap uses that same request (one request for the folder)
    await goto('Docs/');
    let reqs = 0;
    const onReq = (r) => { if (decodeURIComponent(r.url()).endsWith('/Docs/Sub folder/')) reqs++; };
    page.on('request', onReq);
    const box = await page.locator(rowSel('Sub folder') + ' .nm').boundingBox();
    await page.mouse.move(box.x + 5, box.y + 5); await page.mouse.down();
    await page.waitForTimeout(250);
    await navInPlace(async () => { await page.mouse.up(); }, '/Docs/Sub folder/');
    page.off('request', onReq);
    check(reqs === 1 && ['touch', 'cache'].includes(await from()), 'touch: loading starts on touch, the tap reuses it (1 request)', [reqs, await from()]);
    s = await state();
    check(s.names.includes('inside.txt') && s.path.endsWith('/Docs/Sub folder/'), 'touch: right folder shown', s);

    // 9d. T6: entries older than 60 s are not shown from memory
    await page.evaluate(() => { const t0 = Date.now(); Date.now = () => t0 + 61000; });
    await navInPlace(() => page.goBack(), `/${T}/Docs/`);
    check(await from() === 'net', 'memory copy older than 60 s: loaded from the server', await from());

    // 9e. T7: large folder: every item is known at once, drawing finishes, search finds the last one
    await goto('');
    await navInPlace(() => tapRow('Big'), '/Big/');
    const inPage = await page.evaluate(() => +document.documentElement.getAttribute('data-odp-first'));
    check(new RegExp(`${BIG} files`).test((await state()).stat), `large folder: all ${BIG} items counted right away`, (await state()).stat);
    check(inPage > 0 && inPage <= 400, 'large folder: shown with the first rows only, the rest added after', inPage);
    const last = `img_${String(BIG - 1).padStart(5, '0')}.jpg`;
    await page.fill('#q', last.slice(0, 9));
    const found = await page.evaluate((sel) => { const tr = document.querySelector(sel); return !!tr && tr.style.display !== 'none' && !!tr.querySelector('.nm') && !!tr.querySelector('.more-btn'); }, rowSel(last));
    check(found, 'large folder: search finds an item at the very end, drawn with its ⋯ button');
    await page.fill('#q', '');
    await page.waitForFunction(() => !document.documentElement.classList.contains('odp-decor'), null, { timeout: 15000 }).catch(() => {});
    const undrawn = await page.evaluate(() => [...document.querySelectorAll('#list tbody tr')].filter(r => r._item && !r.querySelector('.more-btn')).length);
    check(undrawn === 0, 'large folder: every row drawn shortly after', undrawn);
    const nItems = await page.evaluate(() => [...document.querySelectorAll('#list tbody tr')].filter(r => r._item).length);
    check(nItems === BIG, `large folder: all ${BIG} rows in the page shortly after`, nItems);
    const order = await page.evaluate(() => { const n = [...document.querySelectorAll('#list tbody tr')].filter(r => r._item).map(r => r._item.name); return n.every((x, i) => i === 0 || n[i - 1] < x); });
    check(order, 'large folder: rows in the same order as the server page');
    await page.click('#btnSelectMode'); await page.click('#btnBatchAll');
    check(await page.evaluate(() => document.querySelectorAll('#list tbody tr.selected').length) === BIG, 'large folder: Select All selects every item');
    await page.click('#btnSelectMode');
    // Back to a position far down a large folder: the rows down there are put in first
    await page.evaluate(() => window.scrollTo(0, 60000)); await page.waitForTimeout(400);
    const yBig = await page.evaluate(() => window.scrollY);
    await navInPlace(() => page.evaluate(() => document.getElementById('back').click()), `/${T}/`);
    await navInPlace(() => page.goBack(), '/Big/');
    await page.waitForTimeout(200);
    const yBack = await page.evaluate(() => window.scrollY);
    check(yBig > 40000 && Math.abs(yBack - yBig) < 5, 'large folder: Back returns to the same place far down the list', [yBig, yBack]);
    await page.goto(url('Big/')); await ready();
    check(await page.evaluate(() => +document.documentElement.getAttribute('data-odp-first')) <= 400, 'large folder opened directly: page shows with the first rows only');
    await page.waitForFunction(() => !document.documentElement.classList.contains('odp-decor'), null, { timeout: 15000 }).catch(() => {});
    check(await page.evaluate(() => [...document.querySelectorAll('#list tbody tr')].filter(r => r._item && r.querySelector('.more-btn')).length) === BIG, 'large folder opened directly: every row added and drawn after');

    // 10. Special names: open the folder and the file (content must be the right file)
    await goto('Docs/');
    await navInPlace(() => tapRow(SPECIAL), '/Docs/' + SPECIAL + '/');
    s = await state();
    check(s.path.endsWith('/Docs/' + SPECIAL + '/') && s.names.join() === 'tên file #1 & 😀.txt', 'special names: folder opens', s);
    await tapRow('tên file #1 & 😀.txt');
    await page.waitForFunction(() => /special content 42/.test(window.ace && document.querySelector('.ace_editor') ? ace.edit(document.querySelector('.ace_editor')).getValue() : (document.getElementById('edArea') || {}).value || ''), null, { timeout: 10000 }).catch(() => {});
    const content = await page.evaluate(() => window.ace && document.querySelector('.ace_editor') ? ace.edit(document.querySelector('.ace_editor')).getValue() : (document.getElementById('edArea') || {}).value || '');
    check(/special content 42/.test(content), 'special names: file opens with its own content', content.slice(0, 40));

    // 11. Tools (js/odp-tools.js): they act on the folder that is open now
    await goto('Docs/');
    await navInPlace(() => tapRow('Sub folder'), '/Docs/Sub folder/');   // tools must follow an in-place folder change
    await page.evaluate(() => document.getElementById('btnSysTerm').click());
    await page.waitForSelector('#suiteModal.show', { timeout: 10000 }).catch(() => {});
    const termText = await page.evaluate(() => (document.getElementById('suiteBody') || {}).textContent || '');
    // (the path is shown URL-encoded, as before the split: "Sub%20folder")
    check(termText.includes(`/${T}/Docs/Sub%20folder/`), 'terminal: shows the open folder', termText.slice(0, 80));
    for (const id of ['btnSysDisk', 'btnSysSnap', 'btnSysConnect', 'btnSysAudit']) {
      await page.evaluate(() => { const m = document.getElementById('suiteModal'); if (m) m.classList.remove('show'); });
      await page.evaluate((i) => document.getElementById(i).click(), id);
      await page.waitForTimeout(400);
      check(await page.evaluate(() => document.getElementById('suiteModal').classList.contains('show')), `tool ${id}: opens`);
    }

    // 12. Session expired: tapping a folder must end on the sign-in page, never show a listing
    await goto('Docs/');
    await ctx.clearCookies();
    await Promise.all([page.waitForURL(/login\.html/, { timeout: 10000 }).catch(() => {}), tapRow('Other')]);
    await page.waitForTimeout(500);
    check(/login\.html/.test(page.url()), 'expired session: sign-in page', page.url());
    check(!(await page.evaluate(() => !!document.querySelector('#list tbody tr'))), 'expired session: no listing on screen');
  } catch (e) {
    check(false, 'unexpected error: ' + e.message.split('\n')[0]);
  }
  check(errs.length === 0, 'no JavaScript errors', errs);
  await ctx.close();
}
await browser.close();
console.log(failures.length ? `NAV TEST FAILED (${failures.length})` : 'NAV TEST PASSED');
process.exit(failures.length ? 1 : 0);
