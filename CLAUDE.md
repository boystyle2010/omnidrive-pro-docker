# CLAUDE.md — OmniDrive Pro (Docker)

Ghi chú bàn giao cho phiên Claude mới. **Đọc `docs/PLAN.md` trước** (kế hoạch tuần từ 2026-12-07).

## Chủ dự án & cách làm việc
- Chủ repo **boystyle2010**: trả lời **tiếng Việt**, ngắn gọn, nói rõ đã test thật gì / chưa test gì; gửi ảnh Playwright 390×844, deviceScaleFactor 2.
- Chủ repo dùng **iPhone (Safari)**: ưu tiên mobile; thư mục `.github/` bị ẩn trên iPhone → tài liệu để trong `docs/`.
- Được push thẳng `main`. **Mỗi push `main` = CI tự tăng bản vá + build + tạo Release** (`.github/workflows/docker-publish.yml`, chỉ bỏ qua `README.md`). Thay đổi chỉ tài liệu → thêm `[skip ci]` vào commit. Không sửa tay `APP_VERSION` / `CHANGELOG.md` (bot quản lý). Không force-push.
- Thử nghiệm: nhánh **`beta`** → image `:beta` (`.github/workflows/docker-beta.yml`, không Release, không đụng `:latest`). Push từ Claude: 2026-12-09 thấy CI tự chạy (run 17) — kiểm tra `actions/runs` trước, chỉ khi không có run mới chạy tay `gh api -X POST .../actions/workflows/docker-beta.yml/dispatches -f ref=beta` (tránh 2 bản beta). Mỗi bản beta: số = bản vá kế tiếp (`1.1.22-beta.N`, để AppManager thấy kênh BETA) + GitHub **pre-release** `v…-beta.N` có changelog (tiêu đề commit từ bản ổn định gần nhất; AppManager hiện nó; giữ 5 bản beta gần nhất) → tiêu đề commit trên `beta` phải dễ hiểu. Không tạo PR; chủ repo tự merge vào `main` khi thử xong.
- Icon chỉ SVG, không emoji trong giao diện. Code / commit / changelog: tiếng Anh.

## Kiến trúc
- nginx + fancyindex: `fancyindex/header.html` + `footer.html` bọc bảng danh sách `#list`. API Python sinh trong `entrypoint.sh` (`/__wpro_api/...`). File tĩnh `/.fancyindex/` (công khai).
- File giao diện (1.1.22+, T2): header/footer chỉ còn khung; CSS `odp-base.css` → `odp-ui.css` → `odp-page.css`, JS `js/odp-app.js`, nạp bằng `document.write` với `ODP_BASE` + `ODP_V` (`?v=<mã build>`, Dockerfile thay `__ODP_BUILD__`; nginx cho lưu 1 năm). `.container` ẩn tới `html.odp-ready` (chống nháy). Click dòng = 1 trình nghe trên `#list tbody`. Mở thư mục KHÔNG tải lại trang (T4, beta): `navigate()` / `showFolder()` / `popstate` trong `js/odp-app.js`; `p` / `segs` đọc lại sau mỗi lần đổi (`readPath()`), mục giữ URL đầy đủ; mọi thứ phụ thuộc thư mục phải cập nhật trong `showFolder()`. Bộ nhớ thư mục + tải khi chạm (T6): `navCache` / `cachePut` / `prefetch` / `watchWrites` (mọi request ghi xoá bộ nhớ) — thêm cách ghi mới không qua `fetch` / XHR (vd WebSocket) thì gọi `cacheDrop()`. Thư mục lớn (T7): dữ liệu mọi dòng dựng ngay, phần vẽ dòng sau 150 làm sau (`decorRow` / `decorRest`) — code cần `.nm` / `.more-btn` của 1 dòng phải gọi `decorRow(tr)` trước. JS chia 3 file (nạp theo thứ tự trong footer, rồi `ODPX.done()` hiện trang): `js/odp-app.js` (danh sách, điều hướng, tạo / tải lên / menu ⋯ / chọn nhiều / tìm kiếm / cửa sổ chung + chia sẻ link — **phần T4 động tới**), `js/odp-editor.js` (xem file + trình soạn), `js/odp-tools.js` (terminal, dung lượng, snapshot, kết nối, thiết bị / nhật ký). Dùng chung qua `window.ODPX` (chỉ hàm + hằng; thư mục đang mở luôn đọc bằng `ODPX.path()`). Kiểm tra biến chưa khai báo: `eslint` quy tắc `no-undef`. Thư viện (ace, marked+purify, js-yaml, jszip, xterm) chỉ nạp khi cần: `ODP_NEED('ace', …)` (header.html) / `needLibs([...])` (odp-app.js), tải trước lúc rảnh `ODP_PREFETCH()`; pdf.js nạp riêng bằng `import()` như cũ.
- Giao diện mới (1.1.2+): `fancyindex/odp-ui.css` (token giống AppManager glass.css, selector tiền tố `html`), `fancyindex/odp-settings.js` (màn hình Cài đặt: Công cụ / Bảo mật / Giao diện / Giới thiệu; dùng `window.ODP` do footer cung cấp; localStorage `odp_ui` chỉ lưu giá trị khác mặc định → `html[data-accent|data-text|data-radius|data-bg|data-density|data-tools]`). `login.html` cũng đọc `odp_ui` (bo góc + màu + sáng/tối).
- Sáng / Tối (1.1.7): `odp_ui.theme` = dark (mặc định) / light / auto; `window.ODP_THEME()` trong header.html đặt `html[data-theme="light"]` (trong Home OS theo `colorScheme` của trang Home OS, `data-theme-src="homeos"`, theo dõi bằng MutationObserver). CSS sáng ở cuối `odp-ui.css` (token + các màu viết cứng trong header/footer); trình soạn code, trình phát media, terminal cố ý giữ tối. Thanh trạng thái PWA vẫn `black` (nginx phục vụ file tĩnh nên không đổi theo cookie như AppManager).
- Kính (1.1.11): chất liệu `.liquid-glass` của Home OS (nền trắng trong `--glass-a`, viền sáng `--glass-edge`, ánh `--glass-sheen`, `--glass-blur`). Cài đặt → Giao diện → Glass material: Glass Blur 0–64 px (40) + Surface Opacity 4–30 % (10), `window.ODP_GLASS()` trong header.html (trong Home OS theo `--glass-blur` / `--glass-opacity` trên root của Home OS, `data-glass-src="homeos"`).
- Giao diện chỉnh như bản nháp (giống Home OS): thanh "N unsaved changes · Discard · Save", bấm chữ để xem danh sách cũ → mới; đóng Cài đặt khi chưa lưu → hỏi Save and close / Discard changes / Keep editing (`saved` / `ui`, `changedKeys()`, `renderSave()` trong odp-settings.js). Kiểu xem + file ẩn vẫn lưu ngay.
- Đăng nhập từ Home OS (1.1.13): mã `hos_…` (Bảo mật → Sign-in from Home OS, `homeos_link.json`, chỉ Quản trị phiên web), vé v1 HMAC như AppManager `homeos_link.py` → `GET /__wpro_api/homeos_sso` (location nginx riêng, không `auth_request`; vé sai chữ ký tính vào khoá `ip|homeos`); cùng vé cho `POST /__wpro_api/v1/homeos_backup` (Home OS lưu bản sao lưu vào thư mục). API Token vẫn chỉ đọc (+ `v1/image` cho trình chọn ảnh). Bo góc trong Home OS theo `--radius-card` (`window.ODP_RADIUS()`).
- Cập nhật qua Home OS (1.1.19): trong Home OS, Giới thiệu → Update now → postMessage `homeos:update-info` / `homeos:update` → Home OS gọi API cập nhật của AppManager (AppManager sao lưu / kiểm tra / tự quay về bản cũ) → `homeos:update-progress {phase, percent, stage, label, note, error}` hiện trong Giới thiệu (`hos` trong odp-settings.js).
- Giới thiệu → Kiểm tra cập nhật: trình duyệt gọi `api.github.com/repos/boystyle2010/omnidrive-pro-docker/releases/latest`, so với `v1/info.version`, lưu `odp_update` 6 giờ.
- Đường dẫn gốc: Home Assistant Ingress `/api/hassio_ingress/<tok>`, Home OS `/proxy/<id>/` (shim `window.__homeosShim`) → `window.ODP_BASE`. Trong Home OS: tiêu đề "File Manager", màu theo `--accent` của Home OS, `html.in-homeos{--sat:0}` (Home OS tự đệm vùng trên).
- PWA: thanh trạng thái đặc `black` (không dùng `black-translucent`), `manifest.json`, icon `icon.svg` → `icon.png` 512.

## Kiểm tra trước khi push
```bash
node --check fancyindex/odp-settings.js
bash vendor-fetch.sh <thư mục vendor>   # một lần
NODE_PATH=$(npm root -g) python3 .github/scripts/vendor_smoke_test.py <thư mục vendor>   # CI chạy đúng test này
NODE_PATH=$(npm root -g) python3 .github/scripts/nav_test.py <thư mục vendor>   # điều hướng trên nginx thật (cần nginx + libnginx-mod-http-fancyindex + dav-ext)
```
Không build được image trong sandbox (apk Alpine bị chặn) → giao diện thử bằng server giả phục vụ header + bảng fancyindex giả + footer.

## Liên quan
- Home OS (`boystyle2010/home-os`, `docs/DEV_NOTES.md` → "📅 Plan for next week"): OmniDrive là app lõi *Files*.
- AppManager Pro (`boystyle2010/appmanager-pro`, `CLAUDE.md`): nguồn token thiết kế.
