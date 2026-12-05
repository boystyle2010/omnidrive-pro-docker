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

## Cần chủ repo thử trên máy thật
- [ ] iPhone: xoá icon OmniDrive khỏi màn hình chính rồi **thêm lại** (iOS chỉ đọc kiểu thanh trạng thái lúc thêm) → kiểm tra không còn bị lẹm.
- [ ] Mở OmniDrive từ Home OS: tiêu đề "File Manager", nút ‹ Home OS, màu theo Home OS.
- [ ] Home Assistant Ingress: icon mini + tải trang không lỗi.
- [ ] Image thật (nginx + fancyindex) sau khi CI build: đăng nhập, tải lên, tạo thư mục, Cài đặt → Giới thiệu hiện đúng phiên bản.

## Việc tuần tới (theo thứ tự)
1. **Tailwind v4 (rủi ro thấp)** — thêm stage `css` trong Dockerfile giống AppManager (`tailwind.input.css` → `tailwind.css`, không commit file build). Chuyển dần `odp-ui.css` + khối `<style>` lớn trong `header.html` / `footer.html` sang class tiện ích; giữ `@layer components` cho phần kính dùng chung.
   **Làm luôn trong đợt này — độ mượt (chủ repo yêu cầu 2026-12-05; số đo 2026-12-05 trên server giả).** Chủ repo thử iPhone (v1.1.11): **cuộn đã mượt, chỉ chậm khi mở thư mục** → ưu tiên số 1 là mở thư mục không tải lại trang + thư viện tải khi cần; bớt blur / nền chỉ làm nếu đo thấy cần.
   - [ ] **Mở thư mục không tải lại trang**: bấm thư mục / breadcrumb / Back → `fetch` trang fancyindex của thư mục đó, lấy `#list` + breadcrumb thay vào, `history.pushState` (nút Back trình duyệt / vuốt lùi iPhone dùng `popstate`), giữ vị trí cuộn từng thư mục, hiệu ứng chuyển cảnh (View Transitions API nếu có, không thì fade/slide CSS). Gắn lại handler của danh sách (chọn nhiều, ⋯, kéo thả) sau khi thay. Lỗi / hết phiên đăng nhập → tải lại cả trang như cũ. Hiện mỗi lần mở thư mục = tải lại ~316 KB giao diện (`footer.html` 187 KB) + 8 file thư viện.
   - [ ] **Thư viện tải khi cần**: ace (+ ext-searchbox), xterm (+ css), jszip, marked + purify, js-yaml (~1,2 MB) hiện nạp ở MỌI trang (`header.html`, `async=false`) → chỉ nạp khi mở trình soạn code / terminal / nén-giải nén / xem Markdown (hàm `ODP.need('ace')` trả Promise). Smoke test phải vẫn qua (sửa `vendor_smoke_test.py` nếu nó kiểm tra file được nạp sẵn).
   - [ ] **Tải sẵn / lưu đệm (chủ repo hỏi 2026-12-05 "không tải thư viện về sẵn được à?")** — được, làm cùng bước này:
     - Hiện trạng (`entrypoint.sh`, khối `server`): `/.fancyindex/vendor/` đã lưu đệm 7 ngày (`max-age=604800`) → thư viện KHÔNG tải lại qua mạng, nhưng mỗi lần mở thư mục trình duyệt vẫn phải đọc + chạy lại ~1,2 MB JS (phần chậm trên iPhone). Còn `/.fancyindex/` (odp-ui.css 62 KB, odp-settings.js 36 KB, icon…) bị `Cache-Control: no-store` của cả server → **tải lại mỗi lần mở thư mục**.
     - Sửa: `/.fancyindex/` trả `Cache-Control: public, max-age=31536000, immutable` + link có `?v=<mã build>` (băm file lúc build image, giống `BUILD_ID` của AppManager) để cập nhật vẫn lấy file mới; HTML danh sách giữ `no-store`.
     - Service Worker (`sw.js`, chỉ chạy trên HTTPS / localhost; Home Assistant Ingress + Home OS proxy kiểm tra riêng): precache giao diện + thư viện theo mã build → mở lần đầu sau khi khởi động lại cũng nhanh; KHÔNG lưu đệm trang danh sách / API.
     - Tải trước lúc rảnh: sau khi danh sách hiện, `requestIdleCallback` → `<link rel="prefetch">` cho ace / xterm / jszip / marked → mở trình soạn code / terminal tức thì mà không làm chậm lúc mở thư mục (kết hợp mục "Thư viện tải khi cần").
     - Ghi nhớ: lưu đệm chỉ bỏ được phần tải qua mạng; phần đọc + chạy lại JS chỉ hết khi **mở thư mục không tải lại trang** (mục trên) → làm cả hai.
   - [ ] **Bớt làm mờ**: hiện 7 lớp `backdrop-filter` 40px cùng lúc (topbar, top-group, search, crumb-back, crumbs, controls, khung danh sách). Chỉ giữ blur ở phần nổi / cố định (topbar, thanh chọn, sheet, popup, thanh lưu); khung danh sách + ô tìm + chip dùng nền kính bán trong suốt + viền sáng, không blur. Thanh trượt Glass Blur vẫn áp dụng cho phần có blur.
   - [x] **Bỏ `background-attachment: fixed`** → nền là lớp cố định `body::before` giống `.ambient-bg` của AppManager (cùng màu / quầng sáng, v1.1.13).
   - [ ] Đo trước / sau bằng Playwright (thời gian mở thư mục, số lớp blur, FPS khi cuộn qua `requestAnimationFrame`) và nhờ chủ repo thử cuộn / mở thư mục trên iPhone.
2. **Tách `footer.html`** (rất dài) thành các file JS trong `fancyindex/js/` (danh sách / chọn nhiều / xem trước / trình soạn / tải lên / sheet) — nạp qua `ODP_BASE`. Smoke test (`.github/scripts/vendor_smoke_test.py`) phải vẫn qua.
3. **Đồng bộ token giao diện** với Home OS: đọc thêm `--radius-*`, sáng / tối từ Home OS khi nhúng (hiện chỉ lấy màu chủ đạo); thêm chế độ sáng.
4. **Đăng nhập một lần Home OS → OmniDrive** (vé ký HMAC như AppManager 0.29: mã liên kết, vé ≤ 120 s, nonce 1 lần) — làm cùng phía Home OS.
5. **Go (rủi ro cao, làm sau cùng / thử nghiệm riêng nhánh)** — thay API Python + nginx bằng 1 binary Go: `net/http` + `golang.org/x/net/webdav` cho WebDAV (phần rủi ro chính: khoá, quyền, tương thích Windows / macOS Finder / rclone), giữ Samba / SFTP / FTP như cũ. Chỉ chuyển khi có bộ test WebDAV tự động (litmus) chạy trên CI.

## Ghi chú kỹ thuật
- CSS giao diện mới: `fancyindex/odp-ui.css` (nạp sau `<style>` của header, selector có tiền tố `html`).
- Cài đặt: `fancyindex/odp-settings.js`, dùng `window.ODP` do `footer.html` cung cấp; lưu ở localStorage `odp_ui` (chỉ giá trị khác mặc định).
- Push lên `main` = CI tự tăng bản vá + phát hành (`docker-publish.yml`).
