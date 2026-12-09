# OmniDrive Pro — kế hoạch tuần tới (từ 2026-12-07)

Ghi chú do Claude viết sau bản phát hành giao diện mới (v1.1.2 + v1.1.3, 2026-12-05).
Đánh dấu `[x]` khi xong.

## Đã có trong v1.1.2 – v1.1.6
- Giao diện đồng bộ Home OS / AppManager: nền tối `#090f1d` + quầng sáng, thẻ kính, nút gradient theo màu chủ đạo, thanh trên cùng dính đầu trang, nút `+` gom Tạo file / Tạo thư mục / Tải lên.
- Màn hình Cài đặt (bánh răng): Công cụ, Bảo mật, Giao diện (màu chủ đạo, cỡ chữ, bo góc, nền, mật độ dòng, kiểu xem, hiện file ẩn), Giới thiệu + bản quyền © boystyle2010.
- PWA thanh trạng thái đặc (`black`), icon mới cùng phong cách, manifest.
- Trong Home OS: tiêu đề "File Manager", màu theo Home OS, không đệm thêm vùng trên.
- Trang đăng nhập cùng bộ màu.
- v1.1.3: Bo góc "Tròn" = mọi ô nhập / ô chọn / nút chữ hình viên thuốc; trang đăng nhập theo Cài đặt Giao diện (bo góc + màu chủ đạo, localStorage `odp_ui`).
- v1.1.4: menu ⋯ của file / thư mục kiểu hàng Cài đặt (ô icon màu bên trái, kính, theo bo góc / màu chủ đạo).
- v1.1.5 – v1.1.6: cửa sổ Công cụ (Dung lượng, Snapshot, Kết nối, Bảo mật, Đổi mật khẩu) theo bo góc + màu chủ đạo; icon bút chì vẽ lại (Safari vẽ hỏng path cũ); ổ khoá vector thay emoji ở link chia sẻ có mật khẩu.

## Đã xong 2026-12-06 (v1.1.19, cùng Home OS 0.11.1 + AppManager 0.32.0)
- Cài đặt → Giới thiệu → **Update now** khi mở trong Home OS: OmniDrive gửi `homeos:update` cho Home OS (postMessage cùng nguồn), Home OS ra lệnh cho AppManager cập nhật container (AppManager làm mọi bước: sao lưu, tải, tạo lại, kiểm tra, tự quay về bản cũ), tiến trình gửi lại `homeos:update-progress` → hiện bước + thanh tiến trình ngay trong Giới thiệu (`hos` / `hosUpdateBlock()` trong `odp-settings.js`). Ngoài Home OS vẫn như cũ (kiểm tra GitHub + link ghi chú phát hành).
- Đã thử: header / footer thật dưới proxy Home OS giả + AppManager giả (Playwright). Chưa thử: cập nhật thật qua AppManager, iPhone.

## Tuần sau (từ 2026-12-07) — chủ repo chốt 2026-12-06
> Trạng thái 2026-12-08: đã phát hành hết (OmniDrive 1.1.19, Home OS 0.11.1, AppManager 0.32.0), chưa có gì chờ phát hành. Bắt đầu từ mục 1.
1. **Tailwind v4** + **tốc độ mở thư mục T1–T10** + **tách `footer.html`** (bước 1 + 2 bên dưới, làm cùng nhau).
2. **Go** (bước 5 bên dưới): thay API Python + nginx bằng 1 binary Go, nhánh riêng, chỉ chuyển khi có test WebDAV (litmus) trên CI.
3. **Sửa lỗi các bản hiện tại** (OmniDrive / Home OS / AppManager) nếu chủ repo báo khi thử 1.1.19 / 0.11.1 / 0.32.0 trên iPhone.

## Cần chủ repo thử trên máy thật
- [ ] iPhone: xoá icon OmniDrive khỏi màn hình chính rồi **thêm lại** (iOS chỉ đọc kiểu thanh trạng thái lúc thêm) → kiểm tra không còn bị lẹm.
- [ ] Mở OmniDrive từ Home OS: tiêu đề "File Manager", nút ‹ Home OS, màu theo Home OS.
- [ ] Home Assistant Ingress: icon mini + tải trang không lỗi.
- [ ] Image thật (nginx + fancyindex) sau khi CI build: đăng nhập, tải lên, tạo thư mục, Cài đặt → Giới thiệu hiện đúng phiên bản.

## Việc tuần tới (theo thứ tự)
1. **Tailwind v4 (rủi ro thấp)** — ⏭️ chủ repo dời sang TUẦN SAU (2026-12-05), làm cùng bước 2 + T1–T10 — thêm stage `css` trong Dockerfile giống AppManager (`tailwind.input.css` → `tailwind.css`, không commit file build). Chuyển dần `odp-ui.css` + khối `<style>` lớn trong `header.html` / `footer.html` sang class tiện ích; giữ `@layer components` cho phần kính dùng chung.
   **Làm luôn trong đợt này: toàn bộ mục "Tốc độ mở thư mục" bên dưới** (chủ repo yêu cầu 2026-12-05: nhanh nhất có thể nhưng phải luôn đúng). Đã xong: [x] nền là lớp cố định `body::before` giống `.ambient-bg` của AppManager, bỏ `background-attachment: fixed` (v1.1.12).
2. **Tách `footer.html`** (rất dài) thành các file JS trong `fancyindex/js/` (danh sách / chọn nhiều / xem trước / trình soạn / tải lên / sheet) — nạp qua `ODP_BASE`. Smoke test (`.github/scripts/vendor_smoke_test.py`) phải vẫn qua. **Đây cũng là bước T2 của "Tốc độ mở thư mục" → làm cùng bước 1.**
3. [x] **Đồng bộ token giao diện** với Home OS: màu (1.1.2), sáng / tối (1.1.7), kính (1.1.11), bo góc (2026-12-05: `window.ODP_RADIUS()` đọc `--radius-card` của Home OS: ≥ 24 px = Tròn, ≤ 8 px = Sắc, còn lại = Mềm; `data-radius-src="homeos"`).
4. [x] **Đăng nhập một lần Home OS → OmniDrive** (xong 2026-12-05, cùng Home OS sau 0.9.3): Bảo mật → Sign-in from Home OS → mã `hos_…` (`homeos_link.json`, đăng nhập bằng tài khoản quản trị tạo mã); Home OS ký vé v1 (HMAC-SHA256, ≤ 120 s, lệch giờ 30 s, nonce 1 lần) → `/__wpro_api/homeos_sso?ticket&next` (nginx không qua `auth_request`), phiên đã có cùng tài khoản thì dùng lại; phiên có `via: homeos` (không cảnh báo thiết bị mới, nhãn VIA HOME OS). Cùng vé: `POST /__wpro_api/v1/homeos_backup?folder=` (header `X-HomeOS-Ticket`, ≤ 20 MB JSON, giữ 10 bản `home-os-backup-*.json`). Token chỉ đọc thêm `GET /v1/image?path=` (ảnh ≤ 15 MB, không SVG) cho trình chọn ảnh nền / icon của Home OS.
5. **Go (rủi ro cao, làm sau cùng / thử nghiệm riêng nhánh)** — thay API Python + nginx bằng 1 binary Go: `net/http` + `golang.org/x/net/webdav` cho WebDAV (phần rủi ro chính: khoá, quyền, tương thích Windows / macOS Finder / rclone), giữ Samba / SFTP / FTP như cũ. Chỉ chuyển khi có bộ test WebDAV tự động (litmus) chạy trên CI.

## Tốc độ mở thư mục (ưu tiên cao nhất — làm cùng bước 1 Tailwind v4)
Chủ repo (iPhone, v1.1.11–1.1.12): **cuộn mượt, chỉ chậm khi mở thư mục**. Yêu cầu: dùng mọi cách giúp mở thư mục nhanh nhất có thể, **nhưng luôn hiển thị đúng** (không bao giờ thấy danh sách cũ sai, không mất thao tác, không lộ dữ liệu khi hết phiên).

### Mục tiêu (đo bằng Playwright + chủ repo thử iPhone)
- Thư mục vừa mở / Back / Forward: **< 50 ms** tới khi thấy danh sách (từ bộ nhớ, rồi tự kiểm tra lại).
- Thư mục mới trong mạng nhà: **< 300 ms** (trước đây = tải lại cả trang). Chạm vào thư mục phải có phản hồi ngay (< 100 ms) dù mạng chậm.
- Thư mục 5.000 mục: hiện phần đầu < 300 ms, cuộn vẫn mượt.

### Hiện trạng đã đo (2026-12-05)
- Mỗi lần mở thư mục = **tải lại cả trang**: HTML danh sách chứa luôn `header.html` + `footer.html` (~218 KB, không lưu đệm được vì nằm trong trang) + `odp-ui.css` / `odp-settings.js` (~98 KB, bị `no-store` của cả server nên **tải lại mỗi lần**) + đọc và chạy lại ~1,2 MB thư viện (đã lưu đệm 7 ngày nhưng vẫn phải chạy lại).
- HTML danh sách **không nén** (gzip chỉ bật cho `/.fancyindex/vendor/`).
- Mọi request vào `location /` (kể cả mỗi lần mở thư mục) đều qua `auth_request` → Python `/__wpro_api/auth_check`, không lưu đệm.
- `Cache-Control: no-store` trên HTML làm Safari **không dùng bfcache** → nút Back cũng tải lại cả trang.
- Sau khi trang hiện còn gọi `git_status?path=` (huy hiệu nhánh / chấm vàng) — phải chắc là không chặn việc hiện danh sách.

### Các bước (theo thứ tự lợi ích / rủi ro — mỗi bước đo trước / sau, push riêng)
- [x] **T1. Nén + lưu đệm đúng cách** — 2026-12-09 trên nhánh `beta` (image `:beta`, chưa lên `main`). Đã làm:
  - `gzip` cho trang danh sách (`text/html` ở `location /`) + CSS / JS / JSON / SVG ở `/.fancyindex/`: danh sách 227 KB → 58 KB (thư mục rỗng), 275 KB → 62 KB (300 file). File người dùng ≥ 1 KB dạng `.html` cũng được nén (mất `Range` cho riêng loại này); file khác, `Range`, PROPFIND như cũ.
  - Mã build (Dockerfile: băm mọi file trong `fancyindex/` kể cả vendor) → `<meta name="odp-build">`, `window.ODP_V = '?v=<mã>'` cho `odp-ui.css`, `odp-settings.js`, thư viện vendor. Có `?v` → `public, max-age=31536000, immutable`; không có `?v` → `no-cache` (vendor không `?v`, ví dụ file con của ace / pdf.js: 7 ngày như cũ); `login.html` vẫn `no-store`. Mở thư mục thứ 2 không còn request CSS / JS nào.
  - Danh sách (URI kết thúc `/`): `no-cache, private` (map `$wpro_cc`); file người dùng vẫn `no-store`.
  - **Phát hiện khi thử**: Back / Forward lấy trang danh sách từ bộ nhớ HTTP **không hỏi máy chủ** (Chromium; Safari có bfcache) → sau đăng xuất bấm Back vẫn thấy danh sách. Sửa trong `header.html`: trang hiện từ bộ nhớ (`navigation.type == back_forward` + `transferSize == 0`, hoặc `pageshow.persisted`) → tải lại danh sách ở nền, phiên hết / khác nội dung → tải lại trang; `login.html` ghi `odp_lo` = lúc hiện trang đăng nhập → trang cũ hơn bị ẩn ngay tới khi máy chủ xác nhận.
  - **Không làm `open_file_cache`**: nginx giữ fd của file cũ tới 2 s → vừa tải lên / sửa file rồi mở ngay có thể thấy nội dung cũ (sai "luôn đúng"), lợi ích nhỏ.
  - Đã thử: nginx 1.24 + fancyindex + dav-ext thật (Ubuntu) với cấu hình sinh từ `entrypoint.sh` + API giả, Playwright 390×844: header Cache-Control / gzip từng loại, Range 206, Back khi còn phiên (hiện ngay, không tải lại), Back sau đăng xuất / phiên hết → trang đăng nhập, Back sau khi thư mục đổi trên đĩa → tự làm mới, smoke test vendor qua. Chưa thử: image Alpine thật, Safari iPhone (bfcache thật), Home OS / Ingress.
  - `gzip on` cho `text/html` + `application/json` ở `location /` (chỉ trang danh sách / JSON; tải file vẫn như cũ, `Range` không bị ảnh hưởng). Cân nhắc `brotli` nếu Alpine có `nginx-mod-http-brotli`.
  - `/.fancyindex/` (trừ `login.html`) → `Cache-Control: public, max-age=31536000, immutable` + link `?v=<mã build>` (băm file lúc build image, giống `BUILD_ID` của AppManager); cập nhật image = mã mới = trình duyệt lấy file mới.
  - HTML danh sách: đổi `no-store` → `no-cache, private` (vẫn luôn hỏi lại máy chủ, nhưng Safari được dùng bfcache cho Back / Forward). Kiểm tra: đăng xuất rồi bấm Back KHÔNG được hiện danh sách cũ (nếu Safari vẫn hiện từ bfcache → bắt `pageshow` với `event.persisted` và kiểm tra phiên, sai thì chuyển trang đăng nhập).
  - `open_file_cache max=2000 inactive=20s; open_file_cache_valid 2s;` (chỉ lưu thông tin file, 2 s là đủ đúng cho danh sách; tắt nếu thấy sai lệch với thay đổi qua SMB / SFTP).
- [x] **T2 (phần 1) — 2026-12-09, nhánh `beta`** (T1 đã phát hành trong 1.1.21 qua PR #6):
  - `header.html` `<style>` → `odp-base.css`; `footer.html` `<style>` → `odp-page.css`; script footer → `js/odp-app.js` (giữ nguyên 1 khối, chưa chia nhỏ). Nạp bằng `document.write` (đường dẫn phụ thuộc `ODP_BASE`) để CSS chặn lần vẽ đầu như `<style>` cũ và JS chạy đúng chỗ như script cũ; thứ tự CSS giữ nguyên: base → ui → page. Tất cả `?v=<mã build>`.
  - HTML mỗi thư mục: header + footer 224 KB → 34 KB (chưa nén); mở thư mục thứ 2 (thư mục rỗng, có nén) 58 KB → 9,9 KB.
  - Click dòng: 1 trình nghe trên `#list tbody` (event delegation) thay vì gắn từng dòng + nút ⋯.
  - **Hết nháy khi đổi thư mục** (chủ repo báo trên 1.1.21): trước đây trình duyệt vẽ trang thô (bảng fancyindex chưa được JS sửa, tiêu đề "Multi-Protocol Storage Hub", dòng "Parent directory/") rồi mới vẽ trang đúng. Giờ `.container` ẩn tới khi `js/odp-app.js` xong (`html.odp-ready`, lưới an toàn: tự hiện sau 2 s nếu JS lỗi) + `<link rel="expect" href="#odp-end" blocking="render">` (Chromium giữ trang cũ tới khi trang mới xong). Đã quay từng khung (Chromium, CPU ×6): trước 3 trạng thái, sau 1 lần chuyển thẳng.
  - Đã thử: nginx thật + Playwright (smoke test CI, bấm file mở trình soạn, nút ⋯, chọn nhiều, bấm thư mục, Back / đăng xuất / phiên hết / thư mục đổi). Chưa thử: Safari iPhone (không có `blocking=render`; chỉ dựa vào ẩn tới khi xong), Home OS, Ingress.
  - Còn lại cho T2/T3: chia `js/odp-app.js` theo phần (trình soạn, xem trước, tải lên, sheet...) để nạp khi cần.
- [ ] **T2. Tách giao diện ra khỏi HTML danh sách** (= bước 2 "Tách `footer.html`"): `header.html` / `footer.html` chỉ còn khung + `<script src=".../js/*.js?v=">` + `<link rel=stylesheet>`; CSS / JS lưu đệm vĩnh viễn → HTML mỗi thư mục chỉ còn vài KB + các dòng. Dùng **một** trình nghe sự kiện cho cả danh sách (event delegation trên `#list`), không gắn từng dòng → thay danh sách không cần gắn lại.
- [x] **T3 — 2026-12-09, nhánh `beta`**: `header.html` không còn nạp 7 thư viện mỗi trang; `window.ODP_NEED('ace' | 'md' | 'yaml' | 'zip' | 'term')` → Promise (mỗi file 1 lần, lỗi thì báo + công cụ chạy chế độ thường). Trình soạn (ace + yaml + md nếu là Markdown), xem zip, terminal gọi `needLibs()` trong `js/odp-app.js`; trình soạn bỏ qua kết quả nếu đã mở file khác. `ODP_PREFETCH()` sau `odp-ready`, lúc rảnh: tải trước 8 file thư viện, từng file một, ưu tiên thấp, 1 lần mỗi tab + build (`sessionStorage.odp_pf`), không chạy khi `saveData`. Smoke test CI kiểm tra thêm: trang danh sách chưa có thư viện nào + `ODP_NEED` nạp đủ; các bước trình soạn / zip đi qua đường nạp khi cần.
  - Đo (Chromium, CPU ×4, mỗi lần mở thư mục): JS chạy ~70 ms → ~17–46 ms, bộ nhớ JS 10 MB → 3 MB. Đã thử nginx thật: YAML mở khi chưa tải trước (lint đúng), Markdown xem trước, zip, terminal, tải trước 1 lần / tab, smoke test (cả Ingress). Chưa thử: Safari iPhone, Home OS.
- [ ] ~~T3 (mô tả gốc)~~ **Thư viện tải khi cần + tải trước lúc rảnh**: ace, xterm, jszip, marked + purify, js-yaml chỉ nạp khi dùng (`ODP.need('ace')` → Promise, nạp 1 lần); sau khi danh sách hiện, `requestIdleCallback` → `<link rel="prefetch">` để lúc mở trình soạn / terminal đã có sẵn. Sửa `vendor_smoke_test.py` cho đúng cách nạp mới (vẫn kiểm tra đủ file + không lỗi JS khi mở từng công cụ).
- [x] **Chuẩn bị T4 — 2026-12-09, nhánh `beta`** (chủ repo chốt: tách phần không liên quan, T4 riêng để dễ soát lỗi; Tailwind để sau T4–T7):
  - Bước 1: `.github/scripts/nav_test.py` + `nav_test.mjs` — nginx thật (cấu hình đúng như `entrypoint.sh` sinh ra, fancyindex + WebDAV) + API giả + Ingress giả; 28 mục × 2 (trực tiếp + Ingress): mở, bấm thư mục, Back / Forward, bấm nhanh 2 thư mục, tạo thư mục / tải lên / đổi tên / xoá (kiểm tra trên đĩa đúng thư mục), file đổi từ máy khác, tên đặc biệt, công cụ, phiên hết hạn. Chạy trong CI beta.
  - Bước 2: `js/odp-app.js` (2.599 dòng) → `odp-app.js` 1.360 (phần T4 sẽ sửa) + `odp-editor.js` 660 + `odp-tools.js` 690. Tách bằng script theo phân tích cú pháp (acorn) + `eslint no-undef` kiểm tra; hành vi không đổi (smoke test + nav test qua). Công cụ đọc thư mục bằng `ODPX.path()` lúc bấm (sẵn cho T4).
  - Thấy khi test (có từ trước, chưa sửa): terminal hiện đường dẫn dạng mã hoá URL (`Sub%20folder`).
- [x] **Sửa trước T4 — 2026-12-09, beta.16** (chủ repo báo: tạo file mới không hiện, đổi tên / xoá chậm): `refreshList(tên)` trong `odp-app.js` lấy lại trang thư mục đang mở (`cache: no-cache`) → `DOMParser` → thay `#list tbody` → `setupRows()` + `applyHidden` + `loadGitStatus()`, dòng vừa đổi sáng `.odp-flash` (odp-page.css). Dùng cho tạo file / thư mục, tải lên, đổi tên, nhân bản, xoá (1 + nhiều), dán, đổi quyền, lưu trong trình soạn (`ODPX.listChanged`). Rơi về `location.reload()` khi chuyển trang đăng nhập / không 200 / mã build khác. nav_test kiểm tra không tải lại trang (70 kiểm tra). Chủ repo đã thử iPhone: tất cả ổn.
  - Sửa tiếp (commit `[skip ci]`, **chưa build, chưa thử máy thật**): sao chép → dán xong thanh "Copied to clipboard" không biến mất → giờ dán bản sao chép xong là xoá clipboard; di chuyển thì xoá khi không bỏ qua mục nào. Phiên sau: chạy CI beta (dispatch) để chủ repo thử.
  - [x] Thanh clipboard đè lên thanh "N selected" khi đang chọn nhiều → 2026-12-09 (1.1.23-beta): đang chọn thì ẩn thanh clipboard (`body.select-mode .clip-bar`), bấm Done hiện lại (clipboard vẫn giữ).
  - **Chủ repo báo 2026-12-09: trong Home OS vẫn nháy khi vào thư mục, mở trực tiếp (ngoài Home OS) thì ổn.** Đã điều tra (2026-12-09): proxy Home OS (`internal/proxy/proxy.go`) bỏ `Accept-Encoding` (không nén), chèn `<script src=…/__homeos_shim.js>` chặn vẽ với `Cache-Control: no-cache` vào ĐẦU mỗi trang (thêm 1 request mỗi lần vào thư mục), và mỗi lần vào thư mục là iframe tải trang mới — Safari không giữ khung cũ trong iframe như ở trang chính → thấy nền trống giữa 2 trang. **Sửa bằng T4** (iframe không còn chuyển trang; test Home OS giả: số lần iframe `load` giữ nguyên 1). Còn có thể làm phía Home OS (chưa làm): shim cho lưu đệm theo phiên bản. Hướng kiểm tra cũ:
    - Proxy Home OS (`/proxy/<id>/`) có giữ `Cache-Control` / `Content-Encoding` / `ETag` của nginx không → nếu bỏ thì CSS / JS `?v=` bị tải lại mỗi lần (đo bằng Playwright mở qua Home OS, xem `transferSize`).
    - Màu / chủ đề / kính / bo góc lấy từ Home OS (`ODP_THEME`, `ODP_GLASS`, `ODP_RADIUS`, `--accent`) có được đặt **trước** lần vẽ đầu không, hay sau (MutationObserver / đọc root của Home OS) → nháy màu.
    - Nền iframe giữa 2 trang (khung trắng / đen của Home OS lộ ra lúc iframe chuyển trang); `rel=expect blocking=render` + ẩn `.container` có tác dụng trong iframe không; shim `window.__homeosShim` chạy lúc nào.
    - T4 (mở thư mục không tải lại trang) sẽ bỏ hẳn việc iframe chuyển trang → nhiều khả năng hết nháy; vẫn nên tìm nguyên nhân cho lần mở đầu / Back.
  - T4 dùng lại được `refreshList` / `setupRows` (phần thay danh sách đã có, T4 thêm `pushState` / `popstate` / đổi đường dẫn + tiêu đề + `p`).
- [x] **T4 — 2026-12-09, nhánh `beta` (1.1.23-beta.19). Chủ repo đã thử máy thật: không có lỗi nghiêm trọng.**
  - [x] **Lằn cắt khi tô dòng thư mục (chủ repo báo, iPhone, beta.19) — sửa 2026-12-09:** nguyên nhân đúng như đoán: `odp-page.css` tô nền cả `tr.odp-tap` lẫn từng `td` → chỗ có ô bị tô 2 lần. Giờ chỉ 1 lớp `box-shadow: inset 0 0 0 999px rgba(acc,.16)` trên dòng (theo bo góc, ô lưới giữ nền kính + ánh + bóng). Đã thử: nginx thật + Playwright 390×844 trước / sau, danh sách + lưới, tối + sáng; smoke test + nav_test qua. Chưa thử: iPhone.
  - Ghi chú gốc: bấm vào thư mục → dòng được tô xanh đậm hơn nhưng màu tô có **các lằn cắt** (vạch đứt giữa các ô). Nhiều khả năng do `odp-page.css` tô nền cho CẢ `tr.odp-tap` LẪN từng `td` (`html #list tr.odp-tap, html #list tr.odp-tap td`) → các ô chồng màu / hở mép giữa các ô, nhất là khi dòng là thẻ bo góc. Hướng sửa: chỉ tô 1 lớp cho cả dòng (vd `box-shadow: inset 0 0 0 999px rgba(var(--acc-rgb), .16)` hoặc nền trên phần tử thẻ của dòng như `.odp-flash`), kiểm tra cả kiểu danh sách + lưới, sáng / tối, Ingress; chụp ảnh 390×844 trước / sau. `js/odp-app.js` phần "T4": `navigate(url, push, y)` fetch trang thư mục (`no-cache`, `redirect: manual`) → `DOMParser` → `showFolder()` (`readPath()` + `renderPath()` = tiêu đề / nút ‹ / breadcrumb, thay `#list tbody`, `setupRows`, `applyHidden`, `syncSort`, git, cuộn) → `pushState`. Bấm thư mục / dòng `../` / breadcrumb / nút ‹ đều qua đây; `popstate` (Back / vuốt lùi) tải tại chỗ + trả vị trí cuộn (`history.state.y`, `scrollRestoration = manual`). `AbortController` + `navCtl`: bấm thư mục khác thì huỷ cái trước, `refreshList` bỏ qua khi đang chuyển. Rơi về tải cả trang khi: chuyển hướng (hết phiên) / không 200 / mã build khác / không có `#list` / khác nguồn; Back khi đang mở hộp thoại, sheet ⋯, trình soạn, Cài đặt → tải lại trang (như trước T4, không để hộp thoại cũ thao tác nhầm thư mục). Mỗi mục giữ URL ĐẦY ĐỦ (`_item.href`) → luôn trỏ đúng thư mục của nó; tải lên giữ thư mục lúc bắt đầu. Chạm thư mục sáng ngay (`tr.odp-tap`), quá 150 ms có thanh mảnh trên cùng (`#odpNavBar`, `html.odp-nav-busy`); `html.odp-nav` = đang chuyển (test chờ nó). Đang chọn nhiều → thoát chọn; ô tìm kiếm xoá; sắp xếp theo URL (`?C=…` vẫn tải lại trang như cũ).
  - Đã thử: nav_test (nginx thật, trực tiếp + Ingress, 104 kiểm tra: mở tại chỗ, Back / Forward + cuộn, breadcrumb, nút ‹, Home, bấm nhanh 2 thư mục = 1 mục lịch sử, mã build khác → tải lại, Back khi mở sheet → tải lại, tạo / tải lên sau khi mở tại chỗ, hết phiên → đăng nhập, clipboard khi chọn nhiều), smoke test, Home OS giả (proxy Python chép đúng cách viết lại HTML + shim thật của Home OS): không còn iframe `load` khi vào thư mục / Back / Forward, đường dẫn không lộ `/proxy/<id>`, tạo thư mục đúng chỗ; bấm breadcrumb → danh sách ~56 ms. Chưa thử: Safari iPhone (vuốt lùi, bfcache sau khi rời trang), Home OS thật, Ingress thật.
- [ ] ~~T4 (mô tả gốc)~~ **Mở thư mục không tải lại trang (lợi ích lớn nhất)**
  - Bấm thư mục / chip đường dẫn / nút ‹ → `fetch` → thay `#list`, đường dẫn, thống kê, tiêu đề → `history.pushState`; `popstate` cho Back / vuốt lùi iPhone; nhớ vị trí cuộn từng thư mục.
  - `AbortController`: bấm thư mục khác khi đang tải → huỷ request cũ (không bao giờ hiện nhầm thư mục bấm trước).
  - Ban đầu lấy HTML fancyindex hiện có và `DOMParser` lấy phần bảng (không đổi máy chủ); T5 đổi sang JSON.
  - Tự rơi về tải lại cả trang khi: trả 401 / chuyển trang đăng nhập, mã build khác (`<meta name="odp-build">`), lỗi mạng, trang không có `#list`, đường dẫn không phải thư mục.
  - Mọi thứ phụ thuộc thư mục phải cập nhật theo: chọn nhiều (thoát chế độ chọn), clipboard dán (giữ), lọc tìm kiếm (xoá), sắp xếp / ẩn file (giữ theo cài đặt), kéo thả tải lên (đích = thư mục mới), huy hiệu git, menu ⋯, `ODP_BASE` / Ingress / Home OS proxy, nút ‹ Home OS.
- [ ] **T5. Danh sách dạng JSON (nhẹ + nhanh nhất)**: thêm `location ^~ /__wpro_list/` dùng `autoindex on; autoindex_format json;` của chính nginx (cùng `auth_request`, cùng gốc, cùng quy tắc ẩn file chấm / khoá thư mục gốc như `location /`), giao diện tự vẽ dòng. Kiểm tra kỹ bằng test: tên có dấu / khoảng trắng / `#` `?` `%` / emoji, symlink, file không đọc được, thư mục rỗng, > 10.000 mục; kết quả phải khớp từng dòng với trang fancyindex.
- [ ] **T6. Tải trước theo ý định + bộ nhớ đệm có kiểm tra lại**
  - Chạm / rê vào thư mục (`pointerdown`, sớm hơn `click` ~100–300 ms) → bắt đầu tải ngay.
  - Bộ nhớ trong tab (LRU ~30 thư mục): mở lại / Back → **hiện ngay bản đã có, đồng thời tải lại**; khác thì cập nhật đúng dòng thay đổi (giữ vị trí cuộn / mục đang chọn), có chấm nhỏ "đang cập nhật". Bản quá 60 s thì hiện kèm trạng thái tải, không coi là mới.
  - Sau mọi thao tác ghi (tải lên, tạo, đổi tên, xoá, di chuyển, sao chép, giải nén, đổi quyền, snapshot) → **xoá bộ nhớ của thư mục nguồn + đích + thư mục cha** rồi tải lại; thao tác từ máy khác (SMB / SFTP / WebDAV) được bắt khi kiểm tra lại.
  - Không tải trước khi `navigator.connection.saveData`; tối đa 2 request song song; không bao giờ tải trước link tải file / thao tác có tác dụng phụ (chỉ GET danh sách).
- [ ] **T7. Thư mục lớn**: vẽ ~150 dòng đầu ngay, phần còn lại theo từng khối lúc rảnh; `content-visibility: auto` + `contain-intrinsic-size` cho dòng; sắp xếp / lọc trên dữ liệu (không đọc lại DOM); icon / ảnh thu nhỏ `loading="lazy"` + `decoding="async"`.
- [ ] **T8. Máy chủ: kiểm tra đăng nhập nhanh hơn**
  - Đo thời gian `auth_check` (Python) trên máy thật. Nếu đáng kể: lưu đệm kết quả `auth_request` trong nginx theo cookie phiên (`proxy_cache` khoá = cookie, **≤ 5 s**, chỉ lưu 200) — đăng xuất / thu hồi thiết bị có hiệu lực tối đa sau 5 s (ghi rõ trong Bảo mật); hoặc làm `auth_check` chỉ tra bộ nhớ (không đọc file / băm mật khẩu mỗi lần).
  - API Python chạy đa luồng (`ThreadingHTTPServer`) để `git_status` / `disk` chậm không chặn `auth_check`.
  - `git_status` chạy sau khi danh sách đã hiện, có thời hạn, lỗi thì bỏ qua (không ảnh hưởng danh sách).
- [ ] **T9. Cảm giác nhanh**: dòng được chạm sáng lên ngay; quá 150 ms mới hiện thanh tiến trình mảnh trên cùng (không nháy); chuyển cảnh nhẹ (View Transitions API nếu có, không thì trượt / mờ CSS ≤ 180 ms); khung danh sách giữ chiều cao lúc chờ để trang không nhảy.
- [ ] **T10. Service Worker (sau T1–T4, chỉ khi HTTPS / localhost)**: precache giao diện + thư viện theo mã build (mở app lần đầu sau khi tắt mở vẫn nhanh); **không** lưu đệm danh sách / API / file người dùng; mã build mới → tự xoá bản cũ. Kiểm tra riêng với Home Assistant Ingress + Home OS proxy (Home OS tắt Service Worker trong proxy — chỉ áp dụng khi mở trực tiếp).

### Luôn đúng — bộ test bắt buộc trước mỗi lần push phần này
- Playwright trên server giả (đổi `scratchpad/odp/mock.py` thành `.github/scripts/nav_test.py` chạy trong CI): mở thư mục → đúng đường dẫn / số mục / thống kê; bấm 2 thư mục liên tiếp nhanh → chỉ hiện thư mục sau; Back / Forward / vuốt lùi; tải lên / xoá / đổi tên rồi quay lại thư mục cha → thấy thay đổi; đổi file từ "máy khác" (sửa thư mục trên đĩa) → lần kiểm tra lại hiện đúng; phiên hết hạn (401) → về trang đăng nhập, không hiện dữ liệu cũ; mã build đổi → tải lại cả trang; Ingress / Home OS (`ODP_BASE`) đúng link; tên file đặc biệt (dấu, khoảng trắng, `#?%&`, emoji).
- Đo và ghi vào PR / commit: thời gian từ chạm → thấy danh sách (lần đầu / lần sau / Back), số byte tải, số request — trước và sau mỗi bước.
- Image thật (nginx + fancyindex) sau khi CI build: chủ repo thử iPhone (PWA + Safari), Home OS, Home Assistant.

## Nhánh beta (từ 2026-12-09)
- Thử nghiệm trên nhánh `beta` cùng repo: mỗi push `beta` → `.github/workflows/docker-beta.yml` build image `ghcr.io/boystyle2010/omnidrive-pro-docker:beta` (+ `:beta-<sha7>`), phiên bản hiện trong app `X.Y.Z-beta.<số lần chạy>`. Không tăng bản, không commit, không Release, không đụng `:latest`.
- Thử: đổi `image:` trong compose thành `...:beta`, `docker compose pull && docker compose up -d`. Xong thì merge `beta` → `main` để phát hành.
- Push từ phiên Claude KHÔNG tự chạy workflow (GitHub bỏ qua) → sau khi push `beta`, Claude chạy tay: `gh api -X POST repos/boystyle2010/omnidrive-pro-docker/actions/workflows/docker-beta.yml/dispatches -f ref=beta`. Không tạo PR (PR #6 đã đưa T1 thẳng vào `main` → 1.1.21).
- `:beta` không phải Release ("Kiểm tra cập nhật" trong app chỉ thấy Release trên `main`). AppManager Pro thấy kênh BETA qua tag `:beta` trên GHCR, nhưng chỉ khi nhãn phiên bản của image beta **cao hơn** bản `latest` (`registry_checker.py` `_detect_channels`) → beta mang số bản vá kế tiếp: `1.1.21` → `1.1.22-beta.N`.
- Changelog beta (từ 2026-12-09): CI tạo GitHub **pre-release** `v1.1.22-beta.N` (không phải Latest) với các tiêu đề commit từ bản ổn định gần nhất → AppManager hiện changelog cho kênh BETA (`fetch_github_release` tìm `releases/tags/v<phiên bản>`). Chỉ giữ 5 pre-release beta mới nhất.

## Ghi chú kỹ thuật
- CSS giao diện mới: `fancyindex/odp-ui.css` (nạp sau `<style>` của header, selector có tiền tố `html`).
- Cài đặt: `fancyindex/odp-settings.js`, dùng `window.ODP` do `footer.html` cung cấp; lưu ở localStorage `odp_ui` (chỉ giá trị khác mặc định).
- Push lên `main` = CI tự tăng bản vá + phát hành (`docker-publish.yml`).
