package main

// Share links (/s/<token>): the password page, the file or the folder as a zip, and the zip of a selection.

import (
	"context"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func contextTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

// pyEscape is html.escape(s) (quote=True).
func pyEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&#x27;").Replace(s)
}

const sharePageHead = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1, maximum-scale=1, user-scalable=no"><meta name="color-scheme" content="dark">
<title>Password Requires</title><style>
:root { --bg:#0b1933; --card:rgba(24,28,38,.74); --input:rgba(38,44,58,.82); --text:#fff; --muted:#94a3b8; --blue:#0a84ff; }
* { box-sizing: border-box; -webkit-tap-highlight-color: transparent; }
body { margin:0; min-height:100vh; display:grid; place-items:center; background-color:var(--bg); color:var(--text);
font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif; padding:20px; position:relative; overflow:hidden; }
.ambient { position:fixed; top:-120px; left:-120px; right:-120px; bottom:-120px; z-index:-1; pointer-events:none;
background: radial-gradient(circle at 50% 8%,rgba(14,165,233,.32),transparent 60%), radial-gradient(circle at 18% 35%,rgba(10,132,255,.28),transparent 58%), radial-gradient(circle at 82% 85%,rgba(139,92,246,.32),transparent 60%), linear-gradient(180deg,#0b1933 0%,#0d1f42 50%,#12163b 100%); }
.card { width:100%; max-width:380px; background:var(--card); -webkit-backdrop-filter:saturate(190%) blur(28px); backdrop-filter:saturate(190%) blur(28px);
border:1px solid rgba(255,255,255,.14); border-radius:26px; padding:30px 24px 26px; box-shadow:0 24px 60px rgba(0,0,0,.65); text-align:center; animation:popIn .32s cubic-bezier(.2,.9,.3,1); }
@keyframes popIn { from{opacity:0;transform:scale(.94) translateY(10px)} to{opacity:1;transform:scale(1) translateY(0)} }
h1 { font-size:20px; margin:0 0 6px; display:flex; align-items:center; justify-content:center; gap:8px; color:#fff; }
h1 svg { width:22px; height:22px; color:#e2e8f0; }
p { color:var(--muted); font-size:14px; margin:0 0 22px; word-break:break-word; }
.input-wrap { position:relative; display:flex; align-items:center; margin-bottom:20px; text-align:left; }
.input-wrap svg { position:absolute; left:13px; width:18px; height:18px; color:var(--muted); pointer-events:none; }
input { width:100%; height:46px; border-radius:13px; border:1px solid rgba(255,255,255,.1); background:var(--input);
color:#fff; font-size:16px; padding:0 16px 0 40px; outline:none; transition:border-color .15s, background .15s; }
input:focus { border-color:var(--blue); background:rgba(48,56,74,.95); }
button { width:100%; height:48px; border:0; border-radius:14px; background:var(--blue); color:#fff; font-size:16px; font-weight:600; cursor:pointer;
box-shadow:0 6px 20px rgba(10,132,255,.38); transition:transform .12s, opacity .15s; display:flex; align-items:center; justify-content:center; }
button:active { transform:scale(.98); }
.err { color:#ff6961; margin:0 0 12px; font-size:13px; }
</style></head><body><div class="ambient"></div><div class="card">
<h1><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg> Password Requires</h1>
<p>`

const sharePageTail = `
<form method="post" action="">
<div class="input-wrap">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg>
    <input type="password" name="password" placeholder="Enter Password" autocomplete="off" autofocus required>
</div>
<button type="submit">Download</button>
</form></div></body></html>`

func (q *apiReq) sharePage(info *omap, errMsg string, code int) {
	name := "file"
	if v, ok := info.get("name"); ok {
		name = pyStr(v)
	}
	e := ""
	if errMsg != "" {
		e = `<p class="err">` + pyEscape(errMsg) + `</p>`
	}
	page := sharePageHead + pyEscape(name) + "</p>" + e + sharePageTail
	h := q.w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'self'")
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer") // the address holds the link's token
	h.Set("Content-Length", strconv.Itoa(len(page)))
	q.w.WriteHeader(code)
	io.WriteString(q.w, page)
}

// sendFile streams one file as a download.
func (q *apiReq) sendFile(p, ctype, name string) {
	f, err := os.Open(p)
	if err != nil {
		q.shareGone(404, linkGone)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		q.shareGone(404, linkGone)
		return
	}
	h := q.w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Content-Disposition", contentDisposition(name))
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	q.w.WriteHeader(200)
	_, _ = io.Copy(q.w, f)
}

func (q *apiReq) serveShare(token string, info *omap) {
	a := q.a
	gone := func() { q.shareGone(404, linkGone) }
	owner := ""
	if v, _ := info.get("owner"); pyTruthy(v) {
		owner = pyStr(v)
	}
	pv, ok := info.get("path")
	if !ok {
		gone()
		return
	}
	full, err := a.safeResolve(pyStr(pv))
	if err != nil {
		gone()
		return
	}
	rel := strings.TrimLeft(full[len(a.c.Root):], "/")
	share := ""
	if rel != "" {
		share = strings.SplitN(rel, "/", 2)[0]
	}
	smap, _ := a.shareMap()
	si := smap[share]
	if si == nil || (owner != "" && !a.canAccessIn(smap, owner, share, false)) {
		gone()
		return
	}
	target := realpath(full)
	if si.Path != "/" && target != si.Path && !strings.HasPrefix(target, si.Path+"/") {
		gone()
		return
	}
	dir := isDir(target)
	if !(dir || isFile(target)) || !a.userCanRead(target) {
		gone()
		return
	}
	if dir {
		if dsz, ok := zipBytes(target, a.c.ShareZipMax); !ok || dsz > a.c.ShareZipMax {
			q.shareGone(413, "Folder is too large to download as a zip. Share individual files instead.")
			return
		}
	}
	// A use is counted only when there is something to send: for a folder after its zip was made
	counted := func() bool {
		if !a.consumeShareUse(token) {
			gone()
			return false
		}
		a.audit("share-link", "SHARE_DL", pyStr(pv), 200, q.ip)
		return true
	}
	if !dir {
		if !counted() {
			return
		}
		q.sendFile(target, "application/octet-stream", filepath.Base(target))
		return
	}
	folder := filepath.Base(strings.TrimRight(target, "/"))
	if folder == "" || folder == "/" {
		folder = "archive"
	}
	tmp, zipPath, err := a.makeZip(target, []string{"@ZIP@", ".", "-x", "*.db*", "*.log*"}, 90*time.Second)
	if err != nil {
		q.shareGone(zipStatus(err), err.Error())
		return
	}
	defer os.RemoveAll(tmp)
	if !counted() {
		return
	}
	q.sendFile(zipPath, "application/zip", folder+".zip")
}

func zipStatus(err error) int {
	switch err {
	case errZipBusy:
		return 503
	case errZipEmpty:
		return 404
	}
	return 500
}

func (q *apiReq) sharePost(route string) {
	a := q.a
	token := shareTokenOf(route)
	info, _ := a.loadShares().m[token].(*omap)
	if info == nil {
		q.shareGone(404, linkGone)
		return
	}
	key := "share|" + token + "|" + q.ip
	n, _ := strconv.ParseInt(q.r.Header.Get("Content-Length"), 10, 64)
	n = max(0, min(n, 4096))
	b, _ := io.ReadAll(io.LimitReader(q.r.Body, n))
	form, _ := url.ParseQuery(strings.ToValidUTF8(string(b), ""))
	pw := ""
	for _, v := range form["password"] {
		if v != "" {
			pw = v
			break
		}
	}
	good, locked := a.fails.attempt(key, func() (bool, bool) { return checkSharePw(info, pw), true })
	if locked {
		q.sharePage(info, "Too many wrong attempts. Try again in a few minutes.", 429)
		return
	}
	if !good {
		a.audit("share-link", "SHARE_PW_FAIL", info.str("path", ""), 403, q.ip)
		time.Sleep(400 * time.Millisecond)
		q.sharePage(info, "Wrong password.", 403)
		return
	}
	q.serveShare(token, info)
}

func (q *apiReq) serveZipSelection(user string, job *zipJob) {
	a := q.a
	pl, err := a.zipPlan(user, job.paths)
	if err != nil {
		q.shareGone(400, err.Error())
		return
	}
	relParent := pl.parent[len(a.c.Root):]
	if relParent == "" {
		relParent = "/"
	}
	a.audit(user, "DOWNLOAD_SELECTION", relParent+" ("+strconv.Itoa(len(pl.names))+" items)", 200, q.ip)
	if len(pl.names) == 1 {
		single := realpath(filepath.Join(pl.parent, pl.names[0]))
		if isFile(single) {
			q.sendFile(single, "application/octet-stream", pl.names[0])
			return
		}
	}
	args := []string{"-1", "@ZIP@"}
	for _, n := range pl.names {
		args = append(args, "./"+n)
	}
	tmp, zipPath, err := a.makeZip(pl.parent, args, 900*time.Second)
	if err != nil {
		q.shareGone(zipStatus(err), err.Error())
		return
	}
	defer os.RemoveAll(tmp)
	base := filepath.Base(pl.parent)
	if base == "" || base == "/" {
		base = "files"
	}
	q.sendFile(zipPath, "application/zip", base+"_"+strconv.Itoa(len(pl.names))+"_items.zip")
}
