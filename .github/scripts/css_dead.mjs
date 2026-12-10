// CSS dead-declaration check for odp-base.css -> odp-ui.css -> odp-page.css (one Tailwind layer, in this order).
//   node css_dead.mjs            report declarations that can never apply; exit 1 if there are any
//   node css_dead.mjs --fix      remove them (and rules left empty) in place
// A declaration is dead when another rule for the same elements (same selector, or the same with a leading "html ")
// always wins the cascade for that property: !important first, then specificity, then order. Conservative: same
// @media / @supports only, exact property names only, no "newer" values (dvh, color-mix...) that an old browser could
// drop, and ".x" vs "html .x" only when ".x" can never be <html> itself (classes set on <html> are listed below).
// Needs postcss + postcss-selector-parser (installed next to tailwindcss by tailwind-build.sh: TW_DIR).
import { createRequire } from 'module'; import fs from 'fs'; import path from 'path'; import os from 'os';
const TW = process.env.TW_DIR || path.join(process.env.TMPDIR || os.tmpdir(), 'odp-tailwind-' + (fs.readFileSync(new URL('../../Dockerfile', import.meta.url), 'utf8').match(/^ARG TAILWIND_VERSION=(\S+)/m) || [])[1]);
const require = createRequire(path.join(TW, 'node_modules') + '/');
const postcss = require('postcss'); const sp = require('postcss-selector-parser');
const FIX = process.argv.includes('--fix');
const inDir = new URL('../../fancyindex/', import.meta.url).pathname, outDir = inDir;
const FILES = ['odp-base.css', 'odp-ui.css', 'odp-page.css'];
const roots = FILES.map(f => postcss.parse(fs.readFileSync(path.join(inDir, f), 'utf8'), { from: f }));
function spec(sel) {
  let a = 0, b = 0, c = 0;
  const walk = (nodes) => { for (const n of nodes) {
    if (n.type === 'id') a++;
    else if (n.type === 'class' || n.type === 'attribute') b++;
    else if (n.type === 'tag' && n.value !== '*') c++;
    else if (n.type === 'pseudo') {
      const v = n.value.toLowerCase();
      if (v === ':where') continue;
      if ([':not', ':is', ':has', ':matches'].includes(v)) { let best = [0, 0, 0]; for (const s of n.nodes) { const t = spec(String(s)); if (cmp(t, best) > 0) best = t; } a += best[0]; b += best[1]; c += best[2]; }
      else if (v.startsWith('::') || [':before', ':after', ':first-line', ':first-letter'].includes(v)) c++;
      else b++;
    }
  } };
  sp(r => { r.each(s => walk(s.nodes)); }).processSync(sel);
  return [a, b, c];
}
function cmp(x, y) { for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i]; return 0; }
const canon = s => s.trim().replace(/\s+/g, ' ').replace(/\s*([>+~])\s*/g, ' $1 ').replace(/^html (?![>+~])/, '');
const ctxOf = n => { const c = []; for (let p = n.parent; p && p.type !== 'root'; p = p.parent) if (p.type === 'atrule') c.unshift('@' + p.name + ' ' + p.params); return c.join(' | '); };
const UNSAFE = /dvh|lvh|svh|dvw|svw|lvw|color-mix|oklch|oklab|\blab\(|\blch\(|\bcq[whib]\b|light-dark|\brem\b.*\bcap\b/i;
let order = 0; const entries = []; const byCanon = new Map();
roots.forEach((root, fi) => root.walkRules(rule => {
  if (rule.parent && rule.parent.type === 'atrule' && /keyframes/.test(rule.parent.name)) return;
  const ctx = ctxOf(rule), o = order++;
  for (const s of rule.selectors) {
    const e = { rule, sel: s, c: canon(s), spec: spec(s), ctx, order: o, fi };
    entries.push(e); if (!byCanon.has(e.c)) byCanon.set(e.c, []); byCanon.get(e.c).push(e);
  }
}));
const HTML_CLASSES = ['in-homeos','odp-decor','odp-nav','odp-nav-busy','odp-ready','odp-reval','odp-splash','odp-splash-out','pwa','standalone-web'];
function safeFirst(sel) {
  const first = sel.trim().split(/\s*[ >+~]\s*/)[0];
  if (/^#/.test(first)) return true;
  if (/^(body|div|span|a|b|i|p|table|tbody|thead|tr|td|th|button|input|select|textarea|label|svg|img|code|pre|small|ul|li|form|h[1-6]|audio|video|iframe|canvas|header|footer|nav)\b/.test(first)) return true;
  const m = first.match(/^\.([\w-]+)/); if (!m) return false;
  return !first.split('.').slice(1).some(c => HTML_CLASSES.includes(c.replace(/[:\[].*$/, '')));
}
const lastDecl = (rule, prop) => { let d = null; rule.each(n => { if (n.type === 'decl' && n.prop.toLowerCase() === prop) d = n; }); return d; };
const dead = [];
roots.forEach((root, fi) => root.walkDecls(decl => {
  const rule = decl.parent; if (rule.type !== 'rule') return;
  if (rule.parent && rule.parent.type === 'atrule' && /keyframes/.test(rule.parent.name)) return;
  const prop = decl.prop.toLowerCase(), imp = !!decl.important;
  // a later declaration of the same property in the same rule (fallback pattern) is left to the browser
  const mine = entries.filter(e => e.rule === rule);
  const deadForAll = mine.every(A => (byCanon.get(A.c) || []).some(B => {
    if (B.rule === rule) return false;
    // ".x" and "html .x" are the same elements only when the first part of ".x" can never be <html> itself
    if (!/^html\b/.test(A.sel.trim()) && /^html\s/.test(B.sel.trim()) && !safeFirst(A.sel)) return false;
    if (B.ctx && B.ctx !== A.ctx) return false;
    const d = lastDecl(B.rule, prop); if (!d) return false;
    if (UNSAFE.test(d.value)) return false;
    let anyUnsafe = false; B.rule.each(n => { if (n.type === 'decl' && n.prop.toLowerCase() === prop && UNSAFE.test(n.value)) anyUnsafe = true; });
    if (anyUnsafe) return false;
    const bi = !!d.important;
    if (bi !== imp) return bi && !imp;
    const sc = cmp(B.spec, A.spec);
    return sc > 0 || (sc === 0 && B.order > A.order);
  }));
  if (deadForAll) dead.push({ decl, sel: rule.selector, file: FILES[fi], line: decl.source.start.line });
}));
const per = {}; dead.forEach(d => per[d.file] = (per[d.file] || 0) + 1);
const list = dead.map(d => '  ' + d.file + ':' + d.line + '  ' + d.sel.replace(/\s+/g, ' ').slice(0, 70) + '  { ' + d.decl.prop + ' }').join('\n');
if (!FIX) {
  if (dead.length) { console.log('FAIL: ' + dead.length + ' CSS declarations can never apply (a later / stronger rule for the same elements sets the same property):\n' + list + '\n  -> remove them: node .github/scripts/css_dead.mjs --fix'); process.exit(1); }
  console.log('CSS DEAD CHECK PASSED'); process.exit(0);
}
for (const d of dead) d.decl.remove();
let emptied = 0;
roots.forEach(root => root.walkRules(rule => { if (!rule.nodes.some(n => n.type === 'decl' || n.type === 'rule' || n.type === 'atrule')) { rule.remove(); emptied++; } }));
roots.forEach(root => root.walkAtRules(a => { if (/media|supports/.test(a.name) && !a.nodes.length) a.remove(); }));
roots.forEach((root, i) => fs.writeFileSync(path.join(outDir, FILES[i]), root.toString().replace(/\\3c /g, '<')));
console.log('removed', dead.length, 'declarations', JSON.stringify(per), 'and', emptied, 'empty rules');
