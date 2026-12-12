# Chuyển bản Home Assistant (add-on) sang máy chủ Go — ghi chú cho phiên sau

Viết 2026-12-12, ngay khi bản Docker chuyển hẳn sang Go được đưa lên `main`. Đọc cùng `CLAUDE.md` và `docs/PLAN.md`.

## Bối cảnh

- Bản Docker (repo này) từ tháng 12/2026: **một chương trình Go** (`server/cmd/omnidrive`) thay nginx + FancyIndex +
  API Python. Image không còn nginx, không còn Python.
- Bản Home Assistant (add-on) ở **repo riêng**. README nhắc tới `ha-addons` (cùng `WORKFLOW_TOKEN`), nên có lẽ là
  `boystyle2010/ha-addons`, nhưng phiên 2026-12-12 không mở được repo đó: phiên sau cần thêm repo vào phiên rồi kiểm
  lại. Hiện add-on dùng **cùng giao diện** (`fancyindex/`, `vendor-fetch.sh`) với bản Docker **cũ** (nginx + API
  Python).
- Mục tiêu: add-on cũng dùng giao diện chung + máy chủ Go, **sửa máy chủ Go cho hợp với HA**. Một mã nguồn Go dùng
  cho cả hai bản (Docker / HA), khác nhau qua cờ / biến môi trường, không tách 2 bản code.

## Những gì giao diện đã có sẵn cho HA (đừng làm lại)

- Đường gốc Ingress `/api/hassio_ingress/<token>`: `header.html` (`window.ODP_BASE`, regex `^/api/hassio_ingress/[^/]+`),
  `js/odp-app.js` (`ingressPrefix`, `apiUrl()`, link, nút Sign Out ẩn trong Ingress, `injectTopBarIconClean()` dọn
  khung trang HA), `odp-settings.js` (`ODP.ingress` → "Home Assistant add-on" ở Giới thiệu → Platform).
- Snapshot nhanh (`odp-tools.js`, `isHAEnv`): trong HA có 2 lựa chọn "Backup /config" / "Automations & scripts";
  API Go đã có sẵn chế độ `automations` (`api.go`, tìm `cfgLink` = `<root>/config`).
- `nav_test.py` đã giả Ingress bằng nginx thường (thêm tiền tố `/api/hassio_ingress/<tok>`) và chạy giao diện qua
  máy chủ Go: điều hướng, tải trang, API qua tiền tố đều chạy.
- `api_store.go`: `secretEnv` đã giấu `SUPERVISOR_TOKEN`, `HASSIO_TOKEN`, `INGRESS_TOKEN` khỏi Terminal.

## Những chỗ cần sửa / kiểm tra khi chuyển (danh sách việc)

1. **`platform` trong `/__wpro_api/protocols`**: `odp-app.js` đọc `info.platform === 'ha'` để biết đang chạy trong HA,
   kể cả khi mở qua tên miền Cloudflare (không có tiền tố Ingress). API Python cũ của add-on có trả trường này; API
   Go **chưa trả** (`api.go`, đoạn trả `protocols`). Cần thêm (vd cờ `omnidrive api -platform ha`, hoặc tự nhận khi
   có biến `SUPERVISOR_TOKEN`) và giữ `docker` cho bản Docker.
2. **Đăng nhập trong Ingress**: HA đã xác thực người dùng trước khi tới Ingress. Máy chủ Go hiện **không biết Ingress**
   (không đọc `X-Ingress-Path`, không tin `172.30.32.2`): request không có cookie → về trang đăng nhập. Cần xem add-on
   cũ làm thế nào (nginx tin IP của Supervisor? tự đăng nhập?), rồi làm tương đương trong `auth_check` (API Go) **chỉ**
   cho request đến từ IP Ingress của Supervisor (`172.30.32.2`) và chỉ khi chạy ở chế độ HA. Không được để request
   từ cổng LAN / Cloudflare đi qua lối này (giả header là vào được). Viết test giống `webdav_real_test.py`.
3. **`/data/options.json` do Supervisor quản lý**: trong HA, Supervisor ghi file này từ phần Cấu hình của add-on.
   Bản Docker (`omnidrive users`, `api_json.go`) **ghi lại** file này (băm mật khẩu, xoá `password` chữ thường,
   `enabled` / `admin_only` của Shared folders, đổi mật khẩu trên giao diện). Trong HA: Supervisor sẽ ghi đè khi người
   dùng lưu Cấu hình, và ghi vào file có thể không có tác dụng lâu dài. Cần quyết định (hỏi chủ repo): giữ người dùng /
   share ở file riêng trong `/data/wpro/` (vd `-config /data/wpro/users.json`, khởi tạo từ options.json của HA), hay
   đọc options.json chỉ để đọc. `api.go` đã có cờ `-config` (mặc định `/data/options.json`), `entrypoint.sh` bước 3 /
   8 truyền đường. Kiểm tra mọi chỗ gọi `writeOptions` / `omnidrive users`.
4. **Thư mục của HA**: `/config` (hoặc `/homeassistant`, `/addon_configs`), `/share`, `/media`, `/backup`, `/ssl`
   — theo `map:` trong `config.yaml` của add-on. Bản Docker dựng thư mục gốc hợp nhất `/var/webdav_root` ở
   `entrypoint.sh` bước 2 (link tới `storage`, `media`, `share`, `backup`, `/mnt/*`, `host_system`). Add-on cần danh
   sách link riêng (có `config`: snapshot HA dựa vào `<root>/config`). Khoá thư mục gốc (`LOCK_ROOT`) vẫn dùng được.
5. **Cách khởi động**: add-on có thể dùng s6-overlay / bashio (`bashio::config`) thay `entrypoint.sh` của Docker.
   Máy chủ Go chỉ cần đúng cờ: xem `entrypoint.sh` bước 8 (`omnidrive api -listen 127.0.0.1:8098 -root … -data …
   -config …`) và bước 10 (`omnidrive -listen :<cổng> -root … -ui /usr/share/omnidrive/ui -api 127.0.0.1:8098 -audit …
   -max-upload … -props /data/wpro/webdav/props.db -trusted-proxies … -user/-group …`; danh sách đủ: `omnidrive -h`,
   `server/cmd/omnidrive/main.go`). API chạy bằng root, máy chủ web chạy bằng `PUID` (2 tiến trình, cùng một file).
   Cổng Ingress của add-on (`ingress_port` trong `config.yaml`) = `-listen`.
6. **Dockerfile của add-on**: lấy theo `Dockerfile` repo này: stage `css` (Tailwind: `tailwind.css` không commit),
   stage `web` (`golang`, `CGO_ENABLED=0 go build ./cmd/omnidrive`), rồi chép `fancyindex/` →
   `/usr/share/omnidrive/ui/`, `vendor-fetch.sh /usr/share/omnidrive/ui/vendor` (đường mặc định đã đổi từ chỗ cũ của
   nginx), thay `__ODP_BUILD__` trong header / footer, icon. Bỏ nginx, nginx-mod-fancyindex, dav-ext, python3. Base
   image của HA (`ghcr.io/home-assistant/{arch}-base`) là Alpine nên giống bản Docker.
7. **Cập nhật / phiên bản**: Giới thiệu → Kiểm tra cập nhật gọi `releases/latest` của repo **Docker** — trong HA phải
   tắt hoặc trỏ sang repo add-on (HA tự cập nhật add-on). Kiểm tra `odp-settings.js` (`odp_update`).
8. **Samba / SFTP / FTP trong add-on**: bản Docker sinh smb.conf ở `entrypoint.sh` bước 4 (`wpro_smbconf.sh`), Shared
   folders gọi `wpro_smbconf.sh --reload <share>` (`api_files.go`). Add-on cũ có thể khác; nếu add-on không chạy Samba
   thì `applyShareChange` phải bỏ qua bước smb.conf mà không báo lỗi.

## Cách thử (khi đã có repo add-on trong phiên)

- Toàn bộ "Kiểm tra trước khi push" trong `CLAUDE.md` (Go test, litmus, webdav_real_test, nav_test, server_test).
- Thêm test chế độ HA: request từ IP Ingress (giả) có / không có header, từ IP khác giả header Ingress → phải bị chặn;
  `protocols.platform == "ha"`; options.json của Supervisor không bị ghi hỏng.
- Không build được image trong sandbox (apk Alpine bị chặn) → chủ repo thử thật trên HA: mở qua Ingress (thanh bên),
  qua tên miền Cloudflare, WebDAV từ app iPhone, Snapshot /config.

## Những gì bản Go đã làm được (để so với add-on cũ)

- WebDAV Class 1 + 2 chạy trên `golang.org/x/net/webdav`, đã sửa thêm: ETag trên GET / HEAD; điều kiện `If` (ETag,
  `Not`, thẻ `<url>`) đúng RFC 4918; DELETE / MOVE / COPY đè thư mục không xoá được file con người khác đang khoá
  (`etag.go`); PROPPATCH thư mục (Windows Explorer) không còn lỗi 500; MKCOL song song không còn 423; PROPFIND
  thư mục lớn một lượt (`propfind.go`, 3000 file ~15–25 ms). Litmus: 82 bài, 77 qua; còn lại có lý do (`KNOWN` trong
  `webdav_litmus.py`).
- Chặn link thoát khỏi share (`inShare` / `paths.go`), khoá thư mục gốc, giới hạn tốc độ, khoá đăng nhập sai, nhật ký.
- Tài khoản lúc khởi động (`omnidrive users`), xoá OMNI_PASS khỏi compose (`omnidrive scrub-compose`) — 2 việc này
  là của bản Docker; add-on HA nhiều khả năng không cần `scrub-compose`.
