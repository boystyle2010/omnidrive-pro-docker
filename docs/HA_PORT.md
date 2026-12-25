# Chuyển bản Home Assistant (add-on) sang máy chủ Go — kế hoạch

Viết 2026-12-12 sau khi đọc repo add-on (`boystyle2010/ha-addons`, commit `b54a1cc`, add-on `omnidrive_pro`
bản `6.0.0`). Đọc cùng `CLAUDE.md` và `docs/PLAN.md`. Phiên làm: thêm repo `ha-addons` vào phiên (quyền push).

## Tiến độ (phiên 2026-12-12, nhánh `claude/sleepy-meitner-wp6629` ở cả 2 repo)

**Đã làm (repo này, mục B + D):**
- Máy chủ web: `ingress.go` — `-ingress-listen :8099` + `-ingress-from 172.30.32.2` (IP kết nối thật, không tính
  X-Forwarded-For; khác → 403). Bí mật = biến môi trường `INGRESS_TOKEN` (thiếu → không khởi động). Cổng Ingress:
  `/__wpro_api/*` gửi `X-WPro-Ingress` (không giới hạn tốc độ, v1 21 MB như cổng chính), `/s/` không mang header,
  WebDAV / danh sách vẫn hỏi API `auth_check` (kèm bí mật) → nhật ký ghi tên admin; khoá gốc + file chấm như cổng
  chính; `Cache-Control: no-store` cho mọi thứ trừ file giao diện có `?v=` (lưu đệm như cổng chính — khác nginx cũ,
  ở đó cả giao diện cũng no-store). IP thật lấy từ X-Forwarded-For của proxy Ingress. Cổng chính luôn xoá
  `X-WPro-Ingress` của client (cả khi proxy tới API).
- API: `api_ha.go` — `-platform ha` (`-users` mặc định `<data>/users.json`, `-supervisor http://supervisor`,
  `SUPERVISOR_TOKEN` / `INGRESS_TOKEN` từ môi trường). Như API Python của add-on: `options.json` với `users` thay
  bằng `users.json`; Ingress = admin đầu tiên (role "admin", không có thì tài khoản đầu); `change_password` qua
  Ingress chọn được tài khoản (`user`), báo `needs_restart`, câu lỗi riêng cho HA; `POST restart_addon`;
  `protocols.platform = "ha"`. Ingress được tính là phiên web (Shared folders, token, Home OS link).
  **Shared folders trong HA**: gửi toàn bộ options qua Supervisor `POST /addons/self/options`; nhận "ok" rồi mới
  ghi `/data/options.json` (đã đọc mã Supervisor: nó chỉ ghi file này lúc add-on khởi động, nên phải tự ghi để
  thấy ngay). Supervisor từ chối → lỗi, không đổi gì.
- `omnidrive users -platform ha` (`users_ha.go`) thay `wpro_users.py` của add-on. So với bản Python (trích từ
  `run.sh` 6.0.0, lệnh hệ thống giả): 20 tình huống / 27 lần khởi động (tạo, giữ `""` / `__KEEP__`, mật khẩu như
  lần trước = giữ mật khẩu đổi trên giao diện, đặt lại, mặc định bị từ chối, tên sai / tài khoản hệ thống, không
  admin, SMB tắt, không có openssl, users.json hỏng / không phải list, mật khẩu là số, khoá lạ + tiếng Việt / emoji)
  → giống từng byte: output, mã thoát, users.json (giá trị ngẫu nhiên che đi, kiểm bằng cách thử mật khẩu),
  clear_pw.json, admin/all_users.txt, quyền file, lệnh gọi + dữ liệu vào. Gài 1 lỗi vào bản Go → 17 bước báo khác
  (bộ so sánh có tác dụng). `users_ha_test.go` giữ các ca chính.
- Test: `ha_test.go` (API thật + máy chủ web + Supervisor giả). **Gài lỗi thử: 26 lỗi → 26 bị bắt** (lần đầu 20/26;
  vá test: mật khẩu khác mặc định trong cấu hình, Ingress không phải admin, Supervisor trả 502 chữ thường, câu lỗi
  HA, giới hạn tốc độ trên Ingress, bản Docker không có trường HA).
- Giao diện: Giới thiệu → Platform đọc `platform` của API (mở qua cổng 8090 / Cloudflare vẫn ghi "Home Assistant
  add-on"); trong HA ẩn Kiểm tra cập nhật (HA tự báo) + dòng image Docker; dòng giấy phép bỏ Nginx / Python.
- Đã chạy: `go vet` / `go test`, `server_test.py`, `webdav_litmus.py`, `webdav_real_test.py`,
  `share_folders_test.py`, eslint `no-undef`, `tailwind_check.py`, `css_dead.mjs` — đều qua. Chạy thật
  API + máy chủ web + nginx giả Ingress (`/api/hassio_ingress/<tok>/`): danh sách, Giới thiệu, nhật ký (user admin,
  IP từ X-Forwarded-For), cổng 8090 vẫn đòi đăng nhập.

**Đã làm (repo `ha-addons`, mục C, nhánh `claude/sleepy-meitner-wp6629`):** `Dockerfile` lấy `omnidrive` +
giao diện từ `ARG ODP_IMAGE` (mặc định `ghcr.io/boystyle2010/omnidrive-pro-docker:dev`), bỏ nginx / python3 /
`fancyindex/` / `vendor-fetch.sh`; `run.sh` 1967 → ~480 dòng (bước 3 `omnidrive users -platform ha`, bước 4
`wpro_smbconf.sh` như bản Docker + `vfs_fruit`, `enabled` / `admin_only`, `--reload`; bước 8–9 `omnidrive api
-platform ha` + `omnidrive -ingress-listen :8099`; sau khi xoá ô mật khẩu qua Supervisor thì ghi lại
`/data/options.json` cho khớp — nếu không, Shared folders gửi lại toàn bộ options sẽ đưa mật khẩu cũ trở lại);
`config.yaml` 7.0.0, bỏ `image:` (HA tự build), `shares[]` thêm `enabled: bool?`, `admin_only: bool?`;
`apparmor.txt` `/usr/share/omnidrive/**`. smb.conf mẫu qua `testparm`: hợp lệ.

**2026-12-12 (cuối phiên): ĐÃ GỘP vào `main` ở cả 2 repo** (chủ repo thử trên HA thật: "mọi thứ đã ổn").
Docker `1.1.26` (bản đầu có chế độ HA); add-on `1.0.0` ghim `ODP_IMAGE=…omnidrive-pro-docker:1.1.26`, có lại
`image:`. Trong Security của bản HA đã ẩn 2 mục Home OS (API tokens, mã đăng nhập; `ODPX.isHA()`).
Workflow: số đầu KHÔNG bao giờ tự tăng (cả Docker lẫn mọi add-on): Alpine / base mới → số giữa; còn lại → bản vá;
push tự sửa số bản → giữ nguyên số đó. Add-on `omnidrive_pro.yml` theo dõi bản phát hành mới nhất của repo Docker
(image đủ amd64 + arm64) → ghim `ODP_IMAGE` + bản vá; bỏ nginx / Python / script vendor. Còn mở: mục 4 (trang Cấu
hình) — các mục 1–3, 5, 5b, 6 dưới đây đã xong.

**Chưa làm / cần chủ repo (lịch sử):**
1. Image `:dev` phải có code Go này: gộp nhánh này vào `dev` của repo Docker (CI build `:dev`), rồi mới build
   add-on được (Dockerfile add-on kiểm `-ingress-listen`, thiếu → build lỗi rõ ràng).
2. Thử trên HA thật (kho `https://github.com/boystyle2010/ha-addons#claude/sleepy-meitner-wp6629`): Ingress,
   cổng 8090, WebDAV iPhone, SMB, đổi mật khẩu, Shared folders (xem trang Cấu hình của HA đổi theo), nâng từ 6.0.0.
3. Workflow add-on (`omnidrive_pro.yml`, `auto-update.yml`, script vendor): còn theo dõi nginx / Python / vendor;
   cần đổi sang ghim + theo dõi bản image Docker (`ODP_IMAGE`) trước khi gộp vào `main`. Gộp vào `main` thì thêm
   lại `image:`.
5. **Chủ repo yêu cầu (2026-12-12): sau khi thử xong và gộp vào `main` → cập nhật README** (add-on + Docker:
   7.0 dùng máy chủ Go, không còn nginx / Python, icon mới).
5b. **Số bản (chủ repo, 2026-12-12):** đây là bản làm lại hoàn toàn → khi gộp vào `main` của `ha-addons` đặt
   **`1.0.0`** (thay quyết định 7.0.0 ở dưới). Trong lúc thử trên nhánh: tăng như thường (7.0.1, 7.0.2…).
   Đã đọc mã Supervisor: `need_update` = `version != latest_version` (so khác, không so lớn hơn) → máy đang cài
   6.0.0 vẫn thấy cập nhật lên 1.0.0. Lúc gộp: kiểm tra workflow `omnidrive_pro.yml` (tự tăng bản vá mỗi push
   `main`) để bản phát hành đầu ra đúng 1.0.0, không thành 1.0.1; CHANGELOG ghi rõ 1.0.0 = viết lại trên Go.
6. Đã sửa sau lần thử đầu trên HA (chủ repo: "mọi thứ đã ok"): giao diện trong Ingress bị thụt xuống trên iPhone
   (iOS báo vùng an toàn tai thỏ cho cả khung Ingress) → `html.in-ha { --sat: 0 }` (header.html gắn `in-ha`).
   Icon + logo add-on vẽ lại từ `icon.svg` của app (bo góc, logo 640×256). Add-on 7.0.1 ghim `:dev-9e85ebb`.
4. Sắp xếp lại trang Cấu hình (mục dưới) — chưa làm, cần thử trên HA thật. `DOCS.md` / `README.md` /
   `translations/` chưa cập nhật.

## Bắt đầu phiên mới (chủ repo mở)

- Mở phiên Claude Code mới với **cả 2 repo**: `boystyle2010/omnidrive-pro-docker` (repo chính, code Go + giao diện)
  và `boystyle2010/ha-addons` (add-on). Nếu chỉ chọn được 1 repo: chọn `omnidrive-pro-docker`, Claude tự thêm
  `ha-addons` bằng `add_repo` với quyền **push** (quyền đọc thì có sẵn vì repo công khai).
- Câu mở đầu gợi ý: "Đọc CLAUDE.md và docs/HA_PORT.md rồi bắt đầu chuyển add-on HA sang Go".
- Nhánh làm việc:
  - `omnidrive-pro-docker`: code Go chế độ HA trên **`dev`** (CI build `:dev`, không phát hành). Chỉ đưa lên
    `main` khi add-on đã thử xong (mỗi push `main` = bản Docker mới, add-on lấy file Go từ bản đó).
  - `ha-addons`: chỉ có `main`, và **mỗi push `main` có đổi `omnidrive_pro/` = phát hành add-on** (workflow
    `omnidrive_pro.yml`). Làm trên nhánh **`dev`** của `ha-addons`. Thử trên HA thật: thêm kho
    `https://github.com/boystyle2010/ha-addons#dev` (HA nhận `#nhánh`); trên nhánh `dev` bỏ dòng `image:` trong
    `config.yaml` để HA tự build từ `Dockerfile` (không có image GHCR cho nhánh dev), hoặc thêm workflow build
    image `:dev` riêng — chọn khi bắt đầu. Khi thử xong mới merge `dev` → `main` (lúc đó thêm lại `image:`).

## Add-on hiện tại (đã đọc)

- `omnidrive_pro/`: `config.yaml` (bản `6.0.0`, `ingress: true`, `ingress_port: 8099`, cổng 8090 / 445 / 2222 / 2121
  / 21000–21009, `map:` `homeassistant_config`, `all_addon_configs`, `addons`, `backup`, `media`, `share`, `ssl`;
  options: `unified_root`, `smb/sftp/ftp_enabled`, `ssl`, `certfile`, `keyfile`, `max_upload_size`, `fancy_ui`,
  `show_dotfiles`, `log_level`, `root_access`, `enable_terminal`, `lock_root`, `lan_ip`, `public_url`,
  `ftp_pasv_address`, `ftp_tls`, `trusted_proxies` (mặc định `172.30.33.0/24,127.0.0.1`), `share_zip_max_mb`,
  `users[]` (username / password / role), `shares[]` (name / path / read_only / allowed_users)), `Dockerfile` (base
  `ghcr.io/home-assistant/base:3.24`, nginx + dav-ext + fancyindex + python3), `run.sh` (1967 dòng, bashio),
  `fancyindex/` (**giao diện cũ 3 file**: header / footer 179 KB / login, trước khi tách JS + Tailwind),
  `vendor-fetch.sh`, `translations/`, `apparmor.txt`, `DOCS.md`, `CHANGELOG.md`.
- Workflow `.github/workflows/omnidrive_pro.yml`: tự tăng `version` trong `config.yaml`, build image
  `ghcr.io/boystyle2010/omnidrive_pro-{arch}` (aarch64 + amd64), changelog. `auto-update.yml`,
  `update-actions.yml`, script vendor (`update_vendor.py`, `vendor_smoke_test.*`).
- `run.sh`, các bước: 1 đọc cấu hình (`bashio::config`, LAN IP từ `http://supervisor/network/info`, cổng thật
  từ `bashio::app.port`) → 2 thư mục gốc `/var/webdav_root` = link theo `shares[]` → 3 tài khoản (`wpro_users.py`
  nhúng) → 4 Samba → 5 SFTP → 6 FTP → 7 SSL → 8 FancyIndex → 9 API Python nhúng (`wpro_api.py`) → 10 nginx.
- **Cách HA khác bản Docker (phải giữ):**
  1. **Ingress không cần đăng nhập**: nginx có server thứ 2 trên `8099`, chỉ nhận `172.30.32.2` (IP Ingress của
     Supervisor, khác → 403), không kiểm đăng nhập; gửi tới API header `X-WPro-Ingress: <INGRESS_TOKEN>` (chuỗi
     ngẫu nhiên tạo mỗi lần khởi động, chỉ nginx + API biết). API: header khớp → người dùng = admin đầu tiên. Cổng
     8090 xoá header đó (không giả được). Ingress: `Cache-Control: no-store`, link chia sẻ `/s/` không mang header.
  2. **Tài khoản**: lấy từ `users[]` trong cấu hình add-on; mật khẩu băm lưu ở `/data/wpro/users.json` (API đọc
     `options.json` rồi thay `users` bằng `users.json`); sau khi băm, `run.sh` gọi Supervisor
     `POST /addons/self/options` để **xoá trắng ô mật khẩu** trong cấu hình (`clear_pw.json`,
     `cleared_users.json`). Không bao giờ ghi `/data/options.json` trực tiếp.
  3. **Đổi mật khẩu trên giao diện** khi cấu hình còn mật khẩu cũ → API trả `needs_restart`, giao diện hỏi khởi
     động lại → `POST /__wpro_api/restart_addon` (API gọi Supervisor `/addons/self/restart`). Giao diện mới
     (`js/odp-tools.js` `askRestartAddon` / `restartAddonNow`) **vẫn còn** phần này.
  4. `protocols` trả `"platform": "ha"` (+ `lan_ip`, `public_url`, cổng thật).
  5. nginx chạy `user root`; `root_access` quyết định thao tác file của API / Terminal (như bản Docker).
  6. Không có: Shared folders (bật / tắt share trên giao diện), `OMNI_PASS` / compose scrub, PUID/PGID tuỳ chỉnh.

## Máy chủ Go hiện thiếu gì cho HA

- API Go **không có**: header / cổng Ingress, `platform`, `users.json` riêng (Go đọc + ghi `options.json`),
  `needs_restart`, `restart_addon`, gọi Supervisor. (`lan_ip`, `public_url`, cổng thật: đã có, đọc biến môi
  trường `LAN_IP`, `PUBLIC_URL`, `SMB_PORT`… giống add-on.) `secretEnv` đã giấu `SUPERVISOR_TOKEN` / `INGRESS_TOKEN`.
- `omnidrive users` làm theo bản Docker (ghi hash vào `options.json`, `OMNI_PASS`): cần chế độ HA giống
  `wpro_users.py` của add-on (so 2 bản Python từng dòng trước khi viết: add-on `run.sh` dòng 166–372, bản Docker
  cũ trong git history của repo này).

## Kế hoạch (đề xuất)

**A. Một mã nguồn Go, chế độ HA bật bằng cờ.** Không chép `server/` sang repo add-on.
- Image add-on lấy file từ image Docker đã phát hành:
  `COPY --from=ghcr.io/boystyle2010/omnidrive-pro-docker:<bản> /usr/local/bin/omnidrive /usr/local/bin/` và
  `/usr/share/omnidrive/ui/` (giao diện đã build Tailwind + vendor + mã build). File Go build tĩnh
  (`CGO_ENABLED=0`) nên chạy được trên base HA (Alpine 3.24). Workflow add-on ghim `<bản>` và tự nâng khi Docker có
  Release mới (như cách nó đang theo dõi nginx). Bỏ khỏi add-on: `fancyindex/`, `vendor-fetch.sh`, nginx, python3,
  script vendor trong `.github/scripts` (giao diện + thư viện đã kiểm ở repo Docker).
  Phương án khác (nếu chủ repo muốn add-on build độc lập): workflow add-on checkout repo Docker và build cùng
  Dockerfile stage `css` + `web` — dài hơn, dễ lệch bản.

**B. Sửa Go (repo này), có test, gài lỗi thử như các đợt trước:**
1. Máy chủ web: cờ `-ingress-listen :8099` → listener thứ 2: chỉ nhận IP `172.30.32.2` (cờ
   `-ingress-from`, mặc định đó; khác → 403), không hỏi đăng nhập, gửi `X-WPro-Ingress` (bí mật đọc từ biến môi
   trường / file 0600) cho API; listener chính luôn xoá header này. `Cache-Control: no-store`. Cùng WebDAV / danh
   sách / file tĩnh / khoá gốc như cổng chính.
2. API: cờ `-platform ha` → `protocols.platform = "ha"`; `-users /data/wpro/users.json` → tài khoản đọc / ghi ở đó,
   `options.json` chỉ đọc (Shared folders: tắt trong HA, hoặc lưu trạng thái ở `/data/wpro/` — hỏi chủ repo);
   Ingress header → admin đầu tiên (so `hmac.Equal`); `change_password` → `needs_restart` khi ô mật khẩu trong cấu
   hình còn giá trị; `POST restart_addon` (admin) gọi Supervisor bằng `SUPERVISOR_TOKEN`.
3. `omnidrive users -platform ha`: như `wpro_users.py` của add-on (băm vào `users.json`, `clear_pw.json`, từ chối
   mật khẩu mặc định, luôn có 1 admin, Samba). So kết quả từng byte với bản Python (lấy từ `run.sh` add-on) như đã
   làm với bản Docker.
4. Test mới: Ingress (IP đúng / sai, header giả trên cổng 8090, `/s/` không mang header), users.json, platform,
   needs_restart (Supervisor giả), litmus + webdav_real_test chạy thêm qua cổng Ingress.

**C. Repo add-on:**
- `Dockerfile`: base HA + `samba openssh vsftpd git zip jq bash tzdata shadow openssl curl` + `COPY --from` ở A. Bỏ
  nginx / python3.
- `run.sh`: giữ bashio, bước 1–7 (Samba / SFTP / FTP / SSL như cũ, đối chiếu bản Docker `entrypoint.sh` để lấy các
  sửa mới: `vfs_fruit` cho app Tệp iPhone, `SMB_LOG_LEVEL`, `wpro_smbconf.sh`); thay bước 3 bằng
  `omnidrive users -platform ha`, bước 8–10 bằng `omnidrive api … -platform ha -users …` + `omnidrive -listen :8090
  -ingress-listen :8099 …` (cờ như `entrypoint.sh` bước 8 / 10 của repo này). `log_level` → access log.
- `config.yaml`: giữ options (người dùng không phải cấu hình lại); có thể thêm `fast_propfind`. Bản lớn: `7.0.0`.
- Workflow: bỏ theo dõi nginx / Python, thêm theo dõi bản image Docker; changelog nói rõ chuyển sang Go.
- `DOCS.md` / `README.md` / `translations/`: cập nhật.

**D. Giao diện:** dùng nguyên giao diện mới. Đã có cho HA: tiền tố Ingress (`header.html`, `odp-app.js`), ẩn Sign
Out trong Ingress, Snapshot `/config` (API Go chế độ `automations` dùng `<root>/config` — trong HA share tên
`config` → `/homeassistant`, khớp), hỏi khởi động lại sau đổi mật khẩu. Cần sửa: Giới thiệu → Kiểm tra cập nhật
(gọi Release repo Docker; trong HA nên ẩn — HA tự báo cập nhật add-on), Giới thiệu → Platform (đọc `platform`
thay vì chỉ `ODP.ingress`, để mở qua Cloudflare vẫn ghi "Home Assistant add-on"), Connect (không có Shared folders
nếu tắt trong HA).

## Đã chốt với chủ repo (2026-12-12)

1. **Docker và HA dùng chung giao diện, chỉ khác cách xử lý** → một mã nguồn Go + một bộ giao diện; HA = chế độ bật
   bằng cờ (`-platform ha` …). Image add-on lấy file Go + giao diện từ image Docker (phương án A).
2. **Shared folders: lưu trong cấu hình add-on** (chủ repo đồng ý 2026-12-12): share (tên, đường, chỉ đọc,
   người dùng) vốn đã khai trong `shares[]` của cấu hình add-on → bật / tắt / chỉ đọc trên giao diện cũng ghi vào đó,
   một nơi duy nhất, thấy được trong trang Cấu hình của HA, đi theo bản sao lưu của HA. Cách ghi: API Go (chế độ HA)
   gửi toàn bộ options qua Supervisor `POST /addons/self/options` (như `run.sh` đang làm để xoá ô mật khẩu), rồi đọc
   lại `/data/options.json`; không ghi file trực tiếp. `config.yaml`: thêm `enabled: bool?` và `admin_only: bool?`
   vào `shares[]` (tuỳ chọn, cấu hình cũ vẫn hợp lệ). Lý do không để trong `/data/wpro/`: cấu hình HA sẽ nói một đằng
   (vd `read_only: false`), giao diện nói một nẻo — dễ nhầm, và sao lưu / khôi phục cấu hình không mang theo.
3. **Số bản add-on**: tuỳ → dùng `7.0.0` (đổi lớn: nginx / Python → Go).

## Mục Cấu hình (Configuration) của add-on: sắp xếp lại cho gọn (chủ repo yêu cầu 2026-12-12)

Hiện tại: 22 mục phẳng, thứ tự lộn xộn (SSL giữa các giao thức, `lan_ip` / `public_url` lẫn với FTP), vài mục thừa.
Đề xuất cho `7.0.0`:

- **Bỏ**: `unified_root` (`run.sh` đọc nhưng không dùng: thư mục gốc hợp nhất luôn bật), `fancy_ui` (giao diện mới
  luôn bật; trang danh sách trơn không cần cho HA), `log_level` (cấp log của nginx — máy chủ Go chỉ có bật / tắt
  access log; nếu cần thì thay bằng `access_log: bool`).
- **Nhóm** (schema lồng nhau `dict` của Supervisor, giao diện HA hiện thành các mục thu gọn được — **phải thử trên
  HA thật trước khi chốt**, nếu giao diện HA không hiện gọn thì giữ phẳng nhưng xếp đúng thứ tự dưới đây):
  1. `users` — tài khoản (như cũ).
  2. `shares` — thư mục chia sẻ (như cũ + `enabled`, `admin_only` tuỳ chọn cho Shared folders).
  3. `protocols`: `smb`, `sftp`, `ftp`, `ftp_tls`, `ftp_pasv_address`.
  4. `web`: `ssl`, `certfile`, `keyfile`, `max_upload_size`, `share_zip_max_mb`, `show_dotfiles`, `lock_root`.
  5. `network`: `lan_ip`, `public_url`, `trusted_proxies`.
  6. `advanced`: `root_access`, `enable_terminal`.
- **Tên + mô tả ngắn** trong `translations/en.yaml` + `vi.yaml` (mô tả hiện quá dài, vd `users` gần 600 ký tự →
  chuyển phần giải thích dài sang `DOCS.md`).
- **Chuyển cấu hình cũ (bắt buộc kiểm)**: khi đổi tên / chuyển mục vào nhóm, Supervisor có thể bỏ giá trị cũ không
  còn trong schema → người dùng mất thiết lập (vd đã tắt FTP lại bật). Cách an toàn: `7.0.0` vẫn nhận khoá cũ (tuỳ
  chọn, `?`), `run.sh` lần đầu đọc khoá cũ → ghi cấu hình mới qua Supervisor `POST /addons/self/options` (bỏ khoá
  cũ), bản sau bỏ khoá cũ khỏi schema. `users` / `shares` giữ nguyên tên nên không mất. Thử trên HA thật: nâng từ
  `6.0.0` với cấu hình khác mặc định (FTP tắt, `lock_root: false`, share chỉ đọc) → giữ nguyên.

## Cách thử

- Repo này: toàn bộ "Kiểm tra trước khi push" trong `CLAUDE.md` + test HA mới.
- Không chạy được Supervisor thật trong sandbox: giả `http://supervisor` bằng server nhỏ; giả Ingress bằng IP
  nguồn (`-ingress-from 127.0.0.1` trong test).
- Chủ repo thử thật: mở add-on qua thanh bên HA (Ingress), qua tên miền Cloudflare (cổng 8090), WebDAV từ app
  iPhone, SMB, đổi mật khẩu (hỏi khởi động lại), Snapshot `/config`, nâng cấp từ `6.0.0` giữ nguyên tài khoản /
  phiên / link chia sẻ (cùng tên file trong `/data/wpro/`: `session.secret`, `sessions.json`, `shares.json`,
  `known_devices.json`, `audit.jsonl`; cần test đọc file do API Python của add-on ghi, vì 2 bản Python đã tách
  nhau một thời gian).
