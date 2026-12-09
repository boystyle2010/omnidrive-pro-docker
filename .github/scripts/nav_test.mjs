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

function seed(root) {
  fs.rmSync(root, { recursive: true, force: true });
  fs.mkdirSync(path.join(root, 'Docs', 'Sub folder'), { recursive: true });
  fs.mkdirSync(path.join(root, 'Docs', 'Other'), { recursive: true });
  fs.mkdirSync(path.join(root, 'Docs', SPECIAL), { recursive: true });
  for (let i = 1; i <= 25; i++) fs.writeFileSync(path.join(root, 'Docs', `file_${i}.txt`), `file ${i}\n`);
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
  const onDisk = (rel) => fs.existsSync(path.join(root, rel));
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
    // 1. Open a folder
    await goto('Docs/');
    let s = await state();
    check(s.path === `/${T}/Docs/` || s.path.endsWith(`/${T}/Docs/`), 'open: right path', s.path);
    check(s.names.length === 28 && s.names.includes('Sub folder') && s.names.includes('file_25.txt'), 'open: all 28 items listed', s.names.length);
    check(/3 folders .* 25 files/.test(s.stat), 'open: stats "3 folders • 25 files"', s.stat);
    check(/^Docs\b/.test(s.title), 'open: title is the folder name', s.title);

    // 2. Tap a folder
    await afterReload(() => tapRow('Sub folder'));
    s = await state();
    check(s.path.endsWith(`/${T}/Docs/Sub folder/`) && s.names.join() === 'inside.txt', 'tap folder: opens it with its content', s);
    check(/0 folders .* 1 file\b/.test(s.stat), 'tap folder: stats follow', s.stat);

    // 3. Back / Forward
    await page.goBack(); await ready(); await page.waitForTimeout(400);
    s = await state();
    check(s.path.endsWith(`/${T}/Docs/`) && s.names.length === 28, 'Back: parent folder with its 28 items', s.path);
    await page.goForward(); await ready(); await page.waitForTimeout(400);
    s = await state();
    check(s.path.endsWith('/Docs/Sub folder/') && s.names.join() === 'inside.txt', 'Forward: sub folder again', s.path);

    // 4. Two quick taps: only the second folder may end up on screen
    await goto('Docs/');
    await page.evaluate(([a, b]) => { document.querySelector(a).click(); document.querySelector(b).click(); },
      [rowSel('Sub folder') + ' .nm', rowSel('Other') + ' .nm']);
    for (let i = 0; i < 20; i++) {   // the first navigation is cancelled by the second one: wait for whatever settles
      await page.waitForTimeout(300);
      try { if (await page.evaluate(() => document.readyState === 'complete' && document.documentElement.classList.contains('odp-ready'))) break; } catch (e) {}
    }
    await page.waitForTimeout(500); await ready();
    s = await state();
    check(s.path.endsWith('/Docs/Other/') && s.names.join() === 'other.txt', 'two quick taps: the folder tapped last is shown', s);

    // 5. Create a folder in a sub folder (must land in THAT folder)
    await goto('Docs/Sub folder/');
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
    await afterReload(() => tapRow('Other'));
    fs.writeFileSync(path.join(root, 'Docs', 'from-smb.txt'), 'x');
    await page.goBack(); await ready(); await page.waitForTimeout(1500); await ready();
    s = await state();
    check(s.names.includes('from-smb.txt'), 'Back after a change on another device: new file shown', s.names.length);

    // 10. Special names: open the folder and the file (content must be the right file)
    await goto('Docs/');
    await afterReload(() => tapRow(SPECIAL));
    s = await state();
    check(s.path.endsWith('/Docs/' + SPECIAL + '/') && s.names.join() === 'tên file #1 & 😀.txt', 'special names: folder opens', s);
    await tapRow('tên file #1 & 😀.txt');
    await page.waitForFunction(() => /special content 42/.test(window.ace && document.querySelector('.ace_editor') ? ace.edit(document.querySelector('.ace_editor')).getValue() : (document.getElementById('edArea') || {}).value || ''), null, { timeout: 10000 }).catch(() => {});
    const content = await page.evaluate(() => window.ace && document.querySelector('.ace_editor') ? ace.edit(document.querySelector('.ace_editor')).getValue() : (document.getElementById('edArea') || {}).value || '');
    check(/special content 42/.test(content), 'special names: file opens with its own content', content.slice(0, 40));

    // 11. Tools (js/odp-tools.js): they act on the folder that is open now
    await goto('Docs/Sub folder/');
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
