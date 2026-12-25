# OmniDrive Pro — kế hoạch tuần tới (từ 2026-12-07)

Ghi chú do Claude viết sau bản phát hành giao diện mới (v1.1.2 + v1.1.3, 2026-12-05).
Đánh dấu `[x]` khi xong.

## 🔒 SỬA LỖI BẢO MẬT 2026-12-25 (nhánh `claude/busy-carson-5awcvm`)

Sửa theo báo cáo rà soát + 2 lỗi tìm thêm (tái hiện trên bản cũ; daemon thật: Samba 4.23, OpenSSH 10.2, vsftpd 3.0.5):
- **Vượt quyền share (nặng nhất, tìm thêm):** `GET / PUT /#/../private/x` và `Destination: /private/x://h/../../media/f` —
  API và máy chủ web đọc cùng dòng request ra 2 đường dẫn khác nhau. Giờ API nhận đường dẫn đã chuẩn hoá. Cùng gốc:
  `Destination: /media/#/../../x` vượt khoá thư mục gốc, thay link share bằng file.
- Khoá đăng nhập bị vượt khi đoán song song → `lockout.attempt`.
- Samba `wide links` toàn cục → chỉ `[OmniDrive]`; `smb3 unix extensions = no`.
- SMB khoá theo tài khoản (`SMB_LOCKOUT`), SFTP `PerSourcePenalties`, FTP chậm lại + giới hạn kết nối.
- Danh sách gốc chỉ hiện share được mở; link ra ngoài share không lộ cỡ / giờ / loại của đích.
- Đợt 2 (cùng ngày): giới hạn tốc độ API, đệm `disk`, trần share link / phiên / thuộc tính WebDAV, xoay vòng audit log,
  zip đếm đủ hardlink + báo lỗi thật, token share 128 bit, bỏ tên người dùng trùng (giữ mục đầu), CSP + X-Frame-Options,
  trần output terminal, SFTP tắt mọi forwarding. CHANGELOG: bù 1.1.27 / 29 / 32 / 34; workflow bỏ sót cách một bản
  (nhầm commit phát hành của bot là sửa tay) + chỉ giữ 5 mục → đã sửa, giữ toàn bộ lịch sử.
- [x] Add-on Home Assistant (`ha-addons`, nhánh `claude/busy-carson-5awcvm`): `run.sh` có đủ các bản vá trên (Samba, sshd,
  vsftpd, quyền `/data/wpro`), tuỳ chọn mới `smb_lockout`, `frame_ancestors`, workflow CHANGELOG sửa như bản Docker.
  Bản cũ: tài khoản thường đọc được `secrets.yaml` và `/data/options.json` qua symlink trong share SMB.
- Dừng container (cả 2 bản): `smbd` gửi TERM cho cả nhóm tiến trình → `cleanup` chạy lồng, `wait` có lúc quay vô hạn
  (bash 5.3) tới khi bị SIGKILL → `trap '' TERM INT` ở đầu `cleanup` + `supervise`. Test: `shutdown_test.sh`.

## ⏭️ BỎ HẲN PYTHON + PROPFIND NHANH 2026-12-11 (phiên 4) — trên `dev`

**Yêu cầu chủ repo:** sửa PROPFIND chậm (so sánh cũ / mới: 3000 file Go ~210 ms, nginx ~10 ms) + thay 2 script
Python còn lại bằng Go ("chỉ 2 script nhỏ mà phải tải thêm môi trường không đáng").

**Đã làm:**
- PROPFIND: bộ nhớ đệm theo từng request trong `davFS` (`dav.go`): đường dẫn thật (`realCache`, `paths.go`
  `inShareCached`), lstat, `os.Stat`; file chỉ mở khi đọc nội dung (PROPFIND không mở file). 3000 file: ~190 →
  ~60 ms (lời gọi stat 168k → 6k). Phần còn lại là XML của `x/net/webdav`. Mkdir / RemoveAll / Rename xoá bộ nhớ
  đệm. Test: `inshare_test.go` (bản có đệm = bản thường, kể cả link ra ngoài share / sang share khác / link hỏng),
  `server_test.py` đo PROPFIND 3000 file sâu 4 thư mục (< 120 ms; bản cũ ~135 ms).
- PROPFIND Depth 1 một lượt (`propfind.go`, 2026-12-12): đọc thư mục 1 lần + ghi XML thẳng, không qua
  `x/net/webdav` → 3000 file ~60 → ~17 ms (nginx ~10). Cùng kiểm tra link ra ngoài share (`inShareCached`) +
  ẩn file chấm. Chuyển cho `x/net/webdav` (không đổi gì): Depth 0, thân request khác empty / allprop / prop
  (propname, include, XML lạ, > 64 KiB, namespace có ký tự đặc biệt), thư mục có thuộc tính PROPPATCH. Công tắc:
  `ODP_FAST_PROPFIND=false` (entrypoint → `-fast-propfind=false`). Test `propfind_test.go`: so với `x/net/webdav`
  trên cùng thư mục (tên có mọi loại ký tự, UTF-8 hỏng, link trong / ngoài share, file chấm; danh sách thuộc
  tính giống từng byte; allprop so theo nội dung vì x/net xếp thứ tự ngẫu nhiên) + 30 vòng tên ngẫu nhiên.
  **Gài lỗi thử (mutation test, theo yêu cầu chủ repo):** 77 lỗi gài vào `propfind.go` / `paths.go` / `dav.go` /
  `props.go` → 76 bị test bắt; còn 1 (`paths-slowloop`) là thay đổi tương đương. Các lỗ test tìm ra nhờ gài lỗi
  đã vá: test không đọc được danh sách thuộc tính (mọi so sánh thuộc tính trước đó vô tác dụng), múi giờ máy test
  là UTC (không lộ lỗi quên đổi giờ), thiếu tên chỉ có `&` / `<`, thiếu share tên trùng đầu (`a` / `ab`), link
  vòng, đường đi qua file, công tắc + `serveDAV` thật sự dùng đường nhanh, XML cắt cụt / gốc sai namespace.
- MKCOL chạy lần lượt (`server.mkcolMu`, 2026-12-12): CI (run 51) gặp `423 Locked` khi rclone tải 8 file cùng lúc vào
  1 thư mục — `x/net/webdav` tự khoá đường dẫn trong lúc MKCOL, các MKCOL cùng thư mục cha đụng nhau (lỗi có sẵn từ
  đợt 1, lộ ra do thời gian chạy đổi). Giờ: 201 rồi 405 (đã có), khoá thật của client vẫn chặn (423). Test
  `mkcol_race_test.go` (16 MKCOL cùng lúc × 50 vòng; trước khi sửa: 8/16 nhận 423).
- ETag + điều kiện If (`etag.go`, 2026-12-12, yêu cầu "làm thêm 4 bài" litmus bị bỏ qua): GET / HEAD gửi `ETag`
  (`"<giờ sửa ns hex><cỡ hex>"`, cùng giá trị `getetag` của PROPFIND + PUT; nginx cũ `etag off`) → litmus không bỏ
  qua 4 bài cond_put nữa: 82 bài, 77 qua (trước 73). `webdav_litmus.py` `REQUIRED`: 6 bài cond_put phải QUA (không
  chỉ "không lỗi"). Lỗi của `x/net/webdav` vá trong `reqLocks` (tạo mỗi request quanh memLS): (1) ETag trong If bị
  bỏ qua (ghi đè dù sai ETag), (2) `Not <token>` được tính như có token, (3) danh sách có thẻ `<url> (...)` chỉ
  kiểm khoá của url đó → token của file / thư mục khác cho ghi xuyên khoá của người khác; giờ đường ghi (nguồn,
  đích) luôn phải có token phủ nó hoặc không bị khoá. `ifTagsOK` (`dav.go`): thẻ chỉ được là đường của request /
  đích hoặc thư mục cha của chúng (litmus `lock_collection`), còn lại 412 — trước đó ETag của đường bất kỳ (ngoài
  share qua link, share không có quyền) dò được qua If. Kiểm tra khoá tạm vẫn zero-depth như x/net (DELETE thư mục
  có file con bị khoá: sửa ngay sau, xem dưới). Kèm sửa PROPPATCH lên thư mục: 500 (x/net mở thư mục để ghi;
  Windows Explorer gửi PROPPATCH khi tạo thư mục) → 207 (`proppatch_test.go`). Test `etag_test.go`. Gài lỗi: 48
  → 45 bị bắt; 3 tương đương (`et-inshare`: thẻ đã qua `ifTagsOK` + kiểm share của request; `tag-empty`: thẻ `/`
  luôn phủ mọi đường; `pp-dir-any`: x/net chỉ mở thư mục để ghi bằng O_RDWR).
- Khoá bên trong thư mục (2026-12-12, chủ repo hỏi "hạn chế delete có fix được không"): DELETE / MOVE thư mục,
  COPY / MOVE đè lên thư mục — trước đây x/net chỉ kiểm khoá của chính thư mục nên xoá / thay luôn file con đang bị
  người khác khoá. Giờ (RFC 4918 9.6.1): mọi khoá trong cây phải có token trong If (ở danh sách nào cũng được,
  thường là `<url file> (<token>)`), không có If → 423. `trackLS` (etag.go) ghi danh sách khoá của memLS (memLS
  không cho biết khoá nào nằm dưới 1 đường; hết hạn / gia hạn / mở khoá theo memLS); khoá tạm của x/net cho
  request không có If thành khoá cả cây. `ifTagsOK`: thẻ nằm trong cây request xoá / thay được phép (ETag ngoài
  share qua link vẫn không dò được: `currentETag` kiểm share). Test `deeplock_test.go`. Gài lỗi (cả phần ETag):
  80 → 77 bị bắt; 3 tương đương (`tag-empty`, `pp-dir-any`, `tree-pslash`: khoá đặt ngay trên đường đó đã bị
  khoá tạm chặn). Khoá của client vẫn ở lại sau khi file bị xoá / chuyển (như memLS cũ, hết hạn theo Timeout).
- `omnidrive users` (`server/cmd/omnidrive/users.go`) thay `wpro_users.py`; `omnidrive scrub-compose` thay
  `wpro_compose_scrub.py`; API gọi thẳng hàm (bỏ `-compose-scrub`). Dockerfile bỏ gói `python3`; CI bỏ theo dõi
  bản Python (dấu vân tay gói đổi → lần chạy đầu trên `main` coi là đổi gói, bình thường). Terminal trong app
  cũng không còn lệnh `python3`.
- So với bản Python (trích từ git, lệnh hệ thống giả): 16 tình huống (mặc định bị từ chối, OMNI_PASS mới / giữ /
  đổi, OMNI_PASS_FILE, tên sai / tài khoản hệ thống / tên lạ, hash cũ giữ lại, không có admin, PUID ghi
  /etc/passwd, tắt SMB, chpasswd lỗi) → giống từng byte: output, options.json, file danh sách, /etc/passwd,
  lệnh gọi + dữ liệu vào, quyền file. Chỉ khác câu lỗi hệ thống (file thiếu / JSON hỏng) — cùng mã thoát. Compose:
  8 tình huống giống từng byte (khác: Go giữ nguyên CRLF, Python đổi thành LF). `users_test.go` giữ các ca chính.

## ⏭️ ĐỢT 3 (DỌN) CODE XONG 2026-12-11 (phiên 3) — Go là máy chủ duy nhất

**Trạng thái:** nhánh `dev` (image `:dev`). Chủ repo đã thử thật lần 2 (đợt 2 + sửa 4 lỗi giao diện) và báo "ổn",
rồi yêu cầu làm đợt 3 ngay (không chờ vài bản beta như kế hoạch cũ). `beta` / `main` không đổi; gộp `dev` → `beta`
→ `main` do chủ repo quyết.

**Đã làm (phiên 3):**
- Image: bỏ gói `nginx`, `nginx-mod-http-dav-ext`, `nginx-mod-http-fancyindex` (+ `ARG NGINX_VERSION`). Giao diện
  chuyển từ `/usr/share/nginx/fancyindex` sang `/usr/share/omnidrive/ui` (URL `/.fancyindex/...` giữ nguyên).
  HEALTHCHECK chỉ nhận 2 tiến trình Go.
- `entrypoint.sh` (2685 → ~820 dòng): bỏ API Python (khối `PYEOF`), cấu hình nginx, kiểm tra module realip,
  `ODP_SERVER` / `ODP_API` (đặt `nginx` / `python` → chỉ cảnh báo, vẫn chạy Go). Bước mới: 8 API, 9 IP thật
  (`TRUSTED_PROXIES` / `REAL_IP_HEADER` như cũ), 10 máy chủ web.
- **Python giữ lại** (quyết lúc làm đợt 3; phiên 4 đã chuyển sang Go, xem trên): `wpro_users.py` (tạo / cập nhật tài khoản lúc khởi động: mật khẩu
  SFTP / FTP / SMB, ghi options.json) + `wpro_compose_scrub.py` (xoá mật khẩu khỏi compose). Chuyển sang Go là việc
  riêng, chỉ làm nếu muốn bỏ hẳn Python khỏi image (~40 MB).
- Test: chỉ chạy Go. `server_compare_test.py` → `server_test.py`: bảng `#list` so với **mẫu do nginx fancyindex
  sinh ra** (`.github/scripts/fixtures/fancyindex_listings.json`, ghi lúc nginx còn trong repo, giờ UTC) + mọi
  kiểm tra hành vi HTTP / Go cũ. `api_compare_test.py` (so với API Python) xoá: không còn API Python để so.
  `nav_test` vẫn dùng nginx thường (không module) để giả Ingress của Home Assistant (Ingress thật cũng là nginx).
  `webdav_litmus.py`: chỉ còn `KNOWN` của Go. `webdav_real_test.py`: sửa file giữ nguyên cỡ phải được `rclone sync`
  tải lên (bắt buộc).
- CI: `docker-beta.yml` build Go 1 lần rồi chạy mọi test (không cài module nginx). `docker-publish.yml` (chạy khi
  push `main`): bỏ theo dõi phiên bản nginx (badge, bản vá "Nginx ➡️", dòng "Nginx Engine") → dòng "Web Server: Go"
  (bản Go đọc từ `server/go.mod`); dấu vân tay gói Alpine bỏ 3 gói nginx (→ lần chạy đầu trên `main` sẽ coi là
  đổi gói, bình thường). README: badge "web server Go".
- Dọn: file `.pyc` lỡ commit trong `.github/scripts/__pycache__/` đã xoá khỏi repo.

**Đã thử ở sandbox:** `go vet` / `go test`, smoke test, nav_test, server_test (bảng giống mẫu nginx từng byte),
litmus, webdav_real_test (API thật + rclone), share_folders_test, tailwind / css_dead; chạy phần cuối của
`entrypoint.sh` thật (bước 8–10) với file Go: API + máy chủ web lên, trang đăng nhập 200, chưa đăng nhập → 302,
PROPFIND Basic → 207, cảnh báo `ODP_SERVER=nginx`. **Chưa thử:** build image thật (apk bị chặn trong sandbox; CI
`:dev` sẽ build), `docker-publish.yml` (chỉ chạy trên `main`).

**Bản Home Assistant Add-on:** việc tiếp theo (2026-12-12), kế hoạch trong `docs/HA_PORT.md`. Lúc đó chưa sửa (nếu add-on dùng chung
`vendor-fetch.sh`: đường mặc định đổi sang `/usr/share/omnidrive/ui/vendor`, add-on nào truyền đường riêng thì không ảnh hưởng).

## (cũ) ĐỢT 2 CODE XONG 2026-12-11 (phiên 2) — chủ repo đã thử thật lần 2: ổn

**Trạng thái:** nhánh `dev` (image `:dev`, bản `1.1.25-dev.N` sau push này). `beta` / `main` không đổi. Chưa gộp
`dev` → `beta`: chờ chủ repo thử thật lần 2 (mục "Chủ repo thử thật" bên dưới) rồi chủ repo quyết.

**Đã làm (phiên 2, 2026-12-11):**
- Việc nhỏ: bỏ dòng **Shared folders** khỏi nhóm Security trong Cài đặt (mở từ Connect như cũ, `page:shares` giữ).
- **API Go = `omnidrive api`** (cùng binary với máy chủ web; `server/cmd/omnidrive/api*.go`): làm TOÀN BỘ route của
  `wpro_api.py` — `auth_check` cho máy chủ web, login / logout (cookie `wpro_sess`, cùng `session.secret` +
  `sessions.json` → đổi qua lại Python ↔ Go không bị đăng xuất, đã test bằng phiên tạo trước), Basic auth, PBKDF2
  (2 phép băm đồng thời, đệm 5 phút), khoá 10 lần sai / 300 s (`ip|user`, `share|…`, `chpw|…`, `ip|token`,
  `ip|homeos`), CSRF, thiết bị mới, phiên (danh sách / ack / thu hồi / xoay khoá), API token + `v1/info|list|storage|image`,
  Sign-in from Home OS (vé HMAC v1, nonce 1 lần) + `v1/homeos_backup`, Shared folders (ghi options.json, link gốc,
  `wpro_smbconf.sh --reload`), link chia sẻ (mật khẩu, zip thư mục, trang mật khẩu giống từng byte), zip chọn nhiều,
  quyền (`perm_info` / `perm_set`), git_status (chạy bằng nobody), dung lượng, nhật ký, terminal (`sh -c` bằng
  PUID / PGID, 25 s, dừng cả nhóm tiến trình), snapshot, đổi mật khẩu (`openssl` / `chpasswd` / `smbpasswd` như cũ).
  `options.json` được đọc lại / ghi ra **giữ thứ tự khoá và định dạng y như Python** `json.dump(indent=2)` (test so từng byte).
- **Vì sao API là tiến trình riêng (không gộp vào máy chủ web):** máy chủ web đổi sang PUID / PGID ngay sau khi mở cổng
  (file tạo qua WebDAV phải thuộc người dùng), còn API cần root (đọc `options.json` 0600 có mã băm mật khẩu, đặt mật
  khẩu SFTP / FTP / SMB, sửa link gốc, `smbcontrol`). Go không đổi user theo từng luồng được → 2 tiến trình như nginx +
  Python trước đây, nhưng cả hai là Go: `auth_check` vẫn là 1 request nội bộ (Go ↔ Go, keep-alive), không còn Python.
- **Chọn bằng biến:** `ODP_SERVER` (máy chủ web) mặc định **`go`** trên `dev` từ giờ (`nginx` để quay lại);
  `ODP_API=go|python` (mặc định theo `ODP_SERVER`: go ↔ go, nginx ↔ python; đổi riêng được). Entrypoint bước 10 chạy
  `omnidrive api -check` rồi `supervise`; image thiếu Go → tự về Python. HEALTHCHECK nhận cả 2 kiểu tiến trình.
  `wpro_api.py` vẫn được ghi ra (để quay lại + để test so sánh) tới đợt 3.
- **Test:** `api_compare_test.py` (mới) chạy API Python + API Go trên 2 bản sao dữ liệu giống nhau, gửi cùng ~300
  request (mọi route, cả lỗi: sai mật khẩu, khoá, CSRF, JSON hỏng / quá lớn, vé Home OS hết hạn / dùng lại / sai chữ ký,
  symlink thoát share kể cả link tới file không tồn tại) → so mã, header, JSON (bỏ giá trị ngẫu nhiên), file tải về,
  danh sách zip; cuối cùng so options.json (từng byte), shares.json, sessions.json, tokens, audit.jsonl, thư mục
  backup, link gốc: **1930 kiểm tra giống hệt**. Đã thử "phá" Go 1 chỗ → test bắt được. `webdav_real_test` +
  `share_folders_test` chọn API bằng `start_api()` (`ODP_API`, mặc định theo `ODP_BACKEND`): **qua với Go web + Go API
  (không Python), nginx + Go API, nginx + Python API, Go web + Python API**. nav_test, litmus (nginx + Go),
  server_compare_test, smoke test, tailwind_check, css_dead, `go test` (thêm `realpath` giống Python) đều qua.
  Thử đầu-cuối bằng Playwright: Go web + Go API thật, đăng nhập qua login.html, danh sách, Cài đặt, Shared folders: OK.
- **Chưa test được ở sandbox:** image Docker thật (apk bị chặn) → entrypoint bước 10 với Go API, đổi PUID, `chpasswd`
  / `smbpasswd` / `smbcontrol` thật, Home Assistant Ingress, Home OS thật.

**Chủ repo thử thật lần 2 (image `:dev`, KHÔNG cần đặt biến — Go là mặc định):** đăng nhập web (iPhone Safari + PWA),
mở thư mục / tải lên / đổi tên / xoá, chia sẻ link (có mật khẩu), tải nhiều file (zip), Cài đặt → Security & Sharing
(thiết bị, token), đổi mật khẩu (sau đó SMB / SFTP dùng mật khẩu mới), Shared folders, Terminal, Quick Zip, trong Home OS
(đăng nhập tự động, sao lưu Home OS) + Home Assistant Ingress, app WebDAV / Finder / Windows như đợt 1. Quay lại:
`ODP_SERVER=nginx` (nginx + API Python) hoặc `ODP_API=python` (chỉ đổi API). Đổi qua lại không bị đăng xuất.

**Sau khi chủ repo thử OK:** gộp `dev` → `beta` (chủ repo quyết) → vài bản beta không lỗi → đợt 3 (dọn: xoá nginx +
`wpro_api.py` + nhánh nginx trong test).

## (cũ) ⏸️ TẠM DỪNG 2026-12-11 — đợt 1 xong

**Việc nhỏ chủ repo dặn (2026-12-11):** [x] bỏ dòng **Shared folders** khỏi nhóm Security trong Cài đặt (xong phiên 2).

## ⏭️ VIỆC TIẾP THEO — Go thay nginx + API Python (nhánh `dev`, chủ repo chốt 2026-12-11)

Mục tiêu: 1 binary Go (`net/http` + `golang.org/x/net/webdav`) thay **nginx + fancyindex + dav-ext + API Python**,
giao diện (`fancyindex/`) giữ nguyên, Samba / SFTP / FTP giữ nguyên. Lợi ích mong đợi: WebDAV đầy đủ hơn (khoá
`DAV: 1, 2`, PROPPATCH, ghi đè thư mục bằng COPY / MOVE), 1 tiến trình thay 2 (không còn `auth_request` = 1 request
HTTP nội bộ cho MỖI request file), cấu hình bằng code có test thay vì chuỗi nginx trong `entrypoint.sh`.

### Nguyên tắc
- Làm trên nhánh **`dev`** (tạo từ `beta`), image `:dev` riêng (`docker-beta.yml` nhận thêm nhánh `dev`, không Release,
  không đụng `:beta` / `:latest`). Chỉ gộp `dev` → `beta` khi qua hết tiêu chí đợt 2; chủ repo tự gộp `beta` → `main`.
- **Thước đo = test hiện có, chạy y nguyên trên cả 2 máy chủ** (chỉ nói HTTP): `nav_test` + smoke test (giao diện),
  `webdav_litmus.py`, `webdav_real_test.py` (API thật + rclone), bài chép 300 file. Thêm biến `ODP_BACKEND=nginx|go`
  cho các script; CI `dev` chạy cả hai, Go không được kém nginx ở bất kỳ kiểm tra nào.
- **Chuyển dần, luôn quay lại được:** trong thời gian chuyển, image chứa cả hai, `entrypoint.sh` chọn theo biến
  `ODP_SERVER=nginx|go` (mặc định `nginx` tới cuối đợt 2). Go đọc / ghi **đúng các file dữ liệu cũ** (`/data/options.json`,
  `/data/wpro/sessions.json`, `shares.json`, `audit.jsonl`, `homeos_link.json`, token…) → đổi qua lại không mất
  phiên, link chia sẻ, nhật ký.
- Mỗi bước 1 commit / push rõ ràng, tiêu đề dễ hiểu (thành changelog bản `:dev`).

### Những gì nginx đang làm (Go phải làm đủ — danh sách kiểm; [x] = Go đã làm, đợt 1)
- [x] Phục vụ `/.fancyindex/` (tĩnh, `?v=` → `Cache-Control` 1 năm immutable, không `?v` → `no-cache`; vendor 7 ngày),
  gzip cho html / css / js / json / svg; `login.html` riêng.
- [x] **Trang danh sách thư mục giống fancyindex từng chi tiết JS cần**: header.html + bảng `#list` (cột, class, link
  `../`, cỡ "exact_size off", ngày giờ local, sắp xếp `?C=N|M|S&O=A|D`, thư mục trước) + footer.html; thay
  `__ODP_BUILD__`; ẩn `fancyindex`; file chấm theo `SHOW_DOTFILES`. Test mới: so bảng `#list` của nginx và Go (bỏ
  khoảng trắng) trên cùng thư mục — phải giống.
- [x] Đăng nhập cho mọi request: trình duyệt chưa đăng nhập → 302 `login.html?rd=`, app file → 401 + `WWW-Authenticate:
  Basic realm="OmniDrive Pro WebDAV"` (theo `Accept: text/html`), như `@login_or_basic`.
- [x] Phân quyền như `auth_check`: share chỉ đọc / riêng / admin_only (`host_system`, `/mnt/*`), khoá gốc
  (`LOCK_ROOT`: không PUT / MKCOL / DELETE / MOVE ở gốc, không COPY / MOVE tới gốc), đích COPY / MOVE phải ghi được,
  **không thoát ra ngoài share qua symlink** (như `verify_user_path`: realpath phải nằm trong share; `webdav.Dir`
  mặc định đi theo symlink → phải tự kiểm tra), chuẩn hoá `..` / `%2e%2e` / `//`.
- [x] An toàn tải về: `Content-Disposition: attachment` cho html / svg / xml / js… (chống XSS cùng origin),
  `X-Content-Type-Options: nosniff`, `Cache-Control` theo loại (danh sách `no-cache, private`, file `no-store`).
- [x] Giới hạn: tải lên `MAX_UPLOAD` (0 = không giới hạn), tốc độ theo IP (đăng nhập / SSO / v1 20 r/s; file 100 r/s,
  đợt lớn làm chậm), `limit_req_status` 429 cho v1 / SSO / share.
- [x] Nhật ký `audit.jsonl` đúng định dạng nginx đang ghi (time, user, ip, method, path, status) cho PUT / DELETE /
  MKCOL / COPY / MOVE / GET (cửa sổ Thiết bị / nhật ký đọc nó).
- [x] Range (tua video / nhạc), HEAD, ETag tắt như cũ (hoặc bật nếu test chứng minh không hại), thư mục không có `/`
  → thêm `/`, redirect tương đối (`absolute_redirect off`, Home Assistant Ingress / Home OS proxy).
- [x] TLS khi có `SSL` (cert / key như entrypoint mục 7), `REAL_IP_CONF` (chỉ tin `X-Forwarded-For` từ proxy khai báo).
- [x] Tải lên lớn: ghi tạm rồi đổi tên (không để file dở khi mất mạng), `create_full_put_path` (tạo thư mục cha).

### Các bước — gộp thành 3 đợt (chủ repo 2026-12-11: làm gọn cho đỡ tốn thời gian)
Gộp vì: khung code riêng (G0 cũ) không có gì để thử; WebDAV đầy đủ (G2 cũ) nằm cùng chỗ code WebDAV của G1 cũ và
cùng bộ test (litmus + rclone + app thật) → thử 1 lần; đăng nhập (G3 cũ) và 31 route còn lại (G4 cũ) dùng chung
file dữ liệu / phiên / quyền và cùng thay API Python → làm 1 lần. Chủ repo chỉ cần thử thật 2 lần (sau đợt 1 và đợt 2)
thay vì 3. Không làm workflow riêng: `docker-beta.yml` nhận thêm nhánh `dev` → image `:dev` (không pre-release).

- [x] **Đợt 1 — Go thay nginx, WebDAV đầy đủ (code xong 2026-12-11, chờ thử thật — xem "tiến độ đợt 1") (API Python vẫn lo đăng nhập + các route `/__wpro_api`):**
  - Khung: thư mục `server/` (module Go, `cmd/omnidrive`), Go ổn định mới nhất ghim trong `go.mod`, chỉ thư viện chuẩn
    + `golang.org/x/net/webdav` (+ `x/time/rate`); stage `go` trong Dockerfile (`--platform=$BUILDPLATFORM`,
    `CGO_ENABLED=0`, `GOARCH` theo `TARGETPLATFORM`); CI `dev`: `go vet` + `go test ./...` + mọi test với
    `ODP_BACKEND=nginx` và `ODP_BACKEND=go`; `entrypoint.sh` chọn máy chủ bằng `ODP_SERVER` (mặc định `nginx`).
  - Go làm toàn bộ danh sách kiểm ở trên (tĩnh, trang danh sách giống fancyindex + test so bảng `#list`, đăng nhập /
    302 / 401, phân quyền + khoá gốc + chặn symlink, header an toàn, giới hạn, nhật ký, Range, TLS, tải lên lớn);
    quyền vẫn hỏi `auth_check` của Python (cùng header `X-Original-*`), `/__wpro_api/*` + `/s/*` proxy sang Python.
  - WebDAV đầy đủ ngay: khoá (`webdav.NewMemLS`, `DAV: 1, 2`), PROPPATCH (thuộc tính lưu ở `/data/wpro/props.db`,
    theo file khi đổi tên / xoá), COPY / MOVE ghi đè thư mục, `Depth: 0`, 409 thay 500 khi thiếu thư mục cha (trừ
    `create_full_put_path` cố ý); giờ sửa file cho rclone (kiểm chứng `vendor=other`; nếu cần thêm `X-OC-Mtime` kiểu
    ownCloud / Nextcloud) → bài "sửa giữ nguyên cỡ" thành kiểm tra bắt buộc; Finder `._*` / `.DS_Store` (quyết cùng
    chủ repo).
  - Đạt khi: nav_test + smoke test + webdav_real_test + chép 300 file qua với Go; litmus chạy cả phần locks, `KNOWN`
    của Go chỉ còn mục có lý do ghi rõ; đo tải lên / tải về file lớn + mở thư mục 3000 mục không kém nginx.
    → **Chủ repo thử thật lần 1** (app WebDAV iPhone qua Tailscale, Finder, Windows — xem dưới) với `ODP_SERVER=go`.
- [x] **Đợt 2 — Bỏ API Python: đăng nhập + 31 route sang Go (code xong 2026-12-11 phiên 2, chờ thử thật lần 2 — xem đầu file):**
  - Đăng nhập: phiên `wpro_sess` (cùng `session.secret` / `sessions.json`), PBKDF2 (`pbkdf2_sha512$it$salt$hash`,
    2 phép băm đồng thời, đệm 5 phút), khoá 10 lần sai / 300 s theo `ip|user`, CSRF `X-WPro-CSRF`, token chỉ đọc,
    vé Home OS (HMAC v1, nonce 1 lần), thiết bị mới.
  - Route theo nhóm (mỗi nhóm 1 commit + test API riêng): thông tin / dung lượng / giao thức; chia sẻ link + zip;
    quyền; phiên / thiết bị / nhật ký; `change_password` (`chpasswd` / `smbpasswd` như cũ); git_status; terminal
    `exec` (PUID / PGID như cũ); snapshot; v1 (`info`, `list`, `storage`, `image`, `homeos_backup`).
  - Cuối đợt: `ODP_SERVER=go` mặc định trên `dev` → gộp `dev` → `beta` (vẫn còn `nginx` để quay lại).
  - Đạt khi: mọi test qua với cả 2 máy chủ, đổi `ODP_SERVER` qua lại không bị đăng xuất / không mất link chia sẻ.
    → **Chủ repo thử thật lần 2** (toàn bộ: giao diện iPhone / PWA / Home OS / Home Assistant + app WebDAV).
- [x] **Đợt 3 — Dọn (xong 2026-12-11 phiên 3, xem đầu file):** xoá gói `nginx*` + `wpro_api.py` + nhánh `nginx` trong test;
  `wpro_users.py` giữ Python hoặc chuyển Go (quyết lúc đó); cập nhật `docker-publish.yml` (badge / theo dõi bản nginx),
  README, bản Home Assistant Add-on. Không cần chủ repo thử riêng (giống hệt bản đã thử ở đợt 2).

### Chủ repo thử thật (sau đợt 1 và đợt 2)
- iPhone: app WebDAV (Documents / FE File Explorer / Owlfiles) qua Tailscale: chép thư mục nhiều ảnh, file > 100 MB,
  sửa file rồi lưu lại.
- macOS Finder (`Kết nối máy chủ` → `http://…:8090`): ghi được (không bị mở chỉ đọc), kéo thả thư mục.
- Windows Explorer (Map network drive): chép vào / ra, đổi tên, xoá.
- Sau đợt 2 thêm: giao diện web như mọi bản beta (iPhone Safari, PWA, Home OS, Home Assistant Ingress).

### Rủi ro chính
- Lộ dữ liệu ngoài share qua symlink / chuẩn hoá đường dẫn → test riêng cho từng kiểu đường dẫn lạ (có sẵn một phần
  trong webdav_real_test) + rà soát bảo mật trước khi gộp vào `beta` (cuối đợt 2).
- Trang danh sách khác fancyindex một chi tiết nhỏ → giao diện hỏng âm thầm → test so bảng `#list` bắt buộc.
- Khoá file mất khi khởi động lại (khoá trong bộ nhớ) → chấp nhận (nginx dav-ext cũng vậy).
- Hiệu năng tải file lớn kém nginx (`sendfile`) → `http.ServeContent` + `io.Copy` dùng sendfile trên Linux; đo ở đợt 1.

## [x] Đã làm 2026-12-11: Tailwind v4 (chủ repo chốt 2026-12-10)
- 2026-12-10: chủ repo cho gộp `beta` → `main` (T1–T7, splash, số đo mở app). Tốc độ "đã quá tối ưu" theo chủ repo.
- Ngày mai làm **Tailwind v4** (mục 1 "Việc tuần tới" bên dưới) trên nhánh `beta`: stage `css` trong Dockerfile giống AppManager, `tailwind.input.css` → `tailwind.css` (không commit file build), chuyển dần `odp-base.css` / `odp-ui.css` / `odp-page.css` + `login.html` + các `style=` viết trong JS (~68 chỗ) sang class; giữ `@layer components` cho kính dùng chung. Dòng danh sách do nginx sinh → class cho dòng đặt trong JS (`decorRow`) hoặc giữ CSS thường. Chạy `nav_test` + smoke test sau mỗi bước; chụp so sánh trước / sau (tối + sáng, danh sách + lưới, Cài đặt, splash).
- Số đo thật của chủ repo (Giới thiệu → Last app start, beta.25): LAN Safari: máy chủ 33 ms, sẵn sàng 139 ms; Cloudflare PWA: máy chủ 370 ms, sẵn sàng 459 ms → máy (iPhone) chỉ ~90 ms, chênh lệch là đường Cloudflare. Từ beta.26 tách: Connection (DNS + bắt tay HTTPS) / Server / Download / This device. Gợi ý cho chủ repo (phía Cloudflare, không phải code): bật HTTP/3 + 0-RTT; không bật cache cho trang danh sách.
- Sau Tailwind: test WebDAV litmus trên CI (xong 2026-12-11, xem dưới) → Go (nhánh riêng).

### [x] Tailwind v4 — bước 1 (2026-12-11, nhánh `beta`)
- Build: stage `css` trong Dockerfile (node:lts-slim, tailwindcss 4.3.5, như AppManager) → `tailwind.css`, trang chỉ nạp 1 file CSS (trước 3). `tailwind-build.sh` cho CI / máy local, `tailwind_check.py` (CI) chặn tên class cũ trùng tiện ích Tailwind (hiện có `container`, `static` → `@source not inline`). Không preflight; 3 file CSS cũ vào cùng layer `components` → giao diện **giống hệt từng điểm ảnh** (so 34 ảnh Playwright trước / sau: tối + sáng, danh sách + lưới, menu +, menu ⋯, chọn nhiều, Cài đặt 4 trang, trình soạn, markdown, 5 cửa sổ Công cụ, chia sẻ link, hex).
- CSS: 116 KB / 26,1 KB nén (3 request) → 103 KB / 21,3 KB nén (1 request).
- Mọi `style="…"` cố định trong JS → class Tailwind (odp-tools / odp-app / odp-editor / odp-settings); còn `style=` động + `display:none` JS bật tắt.
- Rà hiệu suất / mượt (chủ repo yêu cầu 2026-12-11): thanh tiến trình mở thư mục chạy bằng `transform` (GPU, không khựng khi JS bận dựng thư mục lớn); tìm kiếm chỉ đổi dòng thay đổi trạng thái (không ghi style 3000 dòng mỗi phím); toast / nút đổi mật khẩu bỏ `transition: all`.
- Sửa lỗi cũ phát hiện khi test: **đổi sắp xếp** tải lại cả trang → giờ mở tại chỗ như thư mục; với kiểu sắp xếp khác mặc định fancyindex gắn `?C=…` vào link → thư mục bị coi là file + dòng "Parent directory" hiện như 1 mục → đã sửa (nav_test có bài sort). Chế độ sáng: nút thường trong cửa sổ Công cụ (Cancel, 1 Hour…) chữ trắng trên nền trắng, ô nhập chia sẻ link / đổi mật khẩu xám đậm, đường dẫn terminal trắng, nút Done + chip trong trình soạn / hex không thấy → đã sửa.
- Không làm (đổi thiết kế, chờ chủ repo quyết): bỏ làm mờ nền (backdrop-filter) riêng từng ô ở chế độ Lưới — nhẹ GPU hơn khi cuộn nhưng ô ở chế độ sáng bớt ánh màu (khác ~4 %).
- Chủ repo 2026-12-11: giữ làm mờ nền từng ô Lưới (ảnh hưởng hiệu suất không đáng kể so với thay đổi thiết kế).

### [x] Tailwind v4 — bước 2: dọn CSS cũ (2026-12-11, nhánh `beta`)
- 3 file CSS được viết chồng nhiều lớp (thiết kế cũ → odp-ui.css ghi đè bằng `html …` / `!important`): **270 khai báo không bao giờ có hiệu lực** (104 base, 48 ui, 118 page) + 29 rule rỗng → đã xoá bằng `.github/scripts/css_dead.mjs --fix` (phân tích cascade: cùng phần tử, cùng @media, thắng nhờ !important / độ ưu tiên / thứ tự; bảo thủ với dvh / color-mix…, class đặt trên `<html>`).
- Kiểm chứng: so **giá trị CSS tính toán của từng phần tử (+ ::before / ::after / placeholder / thanh cuộn)** trước / sau ở 165 trạng thái × 5 biến thể Giao diện (tối, sáng, tím + tròn + chữ lớn + gọn, cam + sắc + nền đen sáng, nền trơn + công cụ + kính 0 / 30 %): 124.320 phần tử giống hệt (chỉ khác độ rộng chữ số đo thời gian ở Giới thiệu = nội dung đổi mỗi lần). Trạng thái: danh sách, lưới, menu +, menu sắp xếp, tìm kiếm (có / không kết quả), file ẩn, chọn nhiều, menu ⋯, thanh dán, Cài đặt (4 trang + thanh chưa lưu), trình soạn, markdown, ảnh, video, nhạc, zip, yaml, chia sẻ link, hex, đổi tên, xoá, quyền, 5 cửa sổ Công cụ.
- CSS: 103 KB / 21,3 KB nén → 96 KB / 20,1 KB nén. CI chạy `css_dead.mjs`: thêm CSS bị ghi đè mới → lỗi.
- `login.html`: giữ CSS trong trang (1 request, `no-store`, không có lợi khi chuyển).
- Bước sau (khi cần): gộp các rule thiết kế cũ còn lại của odp-base / odp-page vào odp-ui.css theo từng phần (mỗi lần kiểm chứng bằng cùng bộ so sánh giá trị tính toán). → xong ở bước 3.

### [x] Tailwind v4 — bước 3: gộp hẳn CSS cũ (2026-12-11, nhánh `beta`, chủ repo yêu cầu)
- `odp-base.css` + `odp-page.css` → **xoá**, mọi CSS viết tay giờ ở 1 file `odp-ui.css` (3 phần: bố cục gốc / lớp UI / sheet + trình soạn + hộp thoại). Rule cũ nào tô CÙNG phần tử với 1 rule `html …` của lớp UI → khai báo chuyển vào rule đó (134 khai báo, 12 rule cũ hết sạch), chỉ khi không có rule nào khác cho cùng thuộc tính chen giữa thứ hạng cũ / mới; phần còn lại giữ chỗ trong thứ tự cascade.
- Kiểm chứng: cùng bộ so sánh giá trị CSS tính toán như bước 2 (165 trạng thái × 5 biến thể, 124.320 phần tử): **giống hệt** (chỉ khác độ rộng chữ số đo ở Giới thiệu). tailwind_check + css_dead + smoke test + nav_test qua.
- tailwind.css: 95,7 KB / 20,0 KB nén.

### [x] WebDAV litmus trên CI (2026-12-11, nhánh `beta`)
- `.github/scripts/webdav_litmus.py`: nginx thật, cấu hình y như entrypoint.sh (auth_request, giới hạn tốc độ nâng riêng trong test vì litmus gửi ~300 request liền), bộ `basic copymove props locks http`. CI beta chạy sau nav_test.
- Kết quả: 38 qua, 3 cảnh báo, 9 lỗi đã biết do module nginx (không phải cấu hình OmniDrive):
  - `DAV: 2` (dav-ext không ghi `1, 2`) → litmus coi như không phải máy chủ WebDAV, **bỏ qua toàn bộ test khoá (LOCK)**. App file đang dùng vẫn chạy được.
  - Không PROPPATCH (thuộc tính tuỳ ý) → 405; COPY / MOVE ghi đè lên thư mục có sẵn → 409; PROPFIND không kiểm tra namespace XML.
  - Bản litmus mới (Ubuntu 24.04 trên CI) có thêm test: PUT / MKCOL vào thư mục chưa có vẫn thành công (cố ý: `create_full_put_path on` để tải lên tạo thư mục con), COPY thư mục với `Depth: 0` vẫn chép cả nội dung (nginx dav). Bản litmus khác nhau → test đã biết mà qua chỉ ghi chú, không làm CI lỗi.
  - Cảnh báo: COPY / MOVE tới file mới trả 204 thay vì 201; COPY vào thư mục cha không tồn tại trả 500 thay vì 409; DELETE chấp nhận URL có `#`.
- **Giới hạn tốc độ (sửa 2026-12-11, chủ repo đồng ý):** trước đây `location /` (danh sách + WebDAV) dùng chung giới hạn đăng nhập 20 request/giây/IP, vượt 40 → 503: litmus và app chép thư mục nhiều file bị 503 giữa chừng (đã tái hiện). Giờ zone riêng `files_limit` 100 r/s, `burst=1000 delay=400` (đợt lớn được làm chậm, chỉ từ chối khi quá 1000 request chờ). Đăng nhập / SSO / API v1 giữ 20 r/s; mật khẩu sai vẫn bị API khoá theo IP + tài khoản. Test: litmus chạy với giới hạn thật + chép 300 file 8 luồng (602 request ~3,2 s, 0 lỗi).
- **API thật + rclone (2026-12-11, chủ repo yêu cầu, trước khi làm Go ở nhánh `dev`):** `webdav_real_test.py` (CI beta). 33 kiểm tra API (đăng nhập, khoá sau 10 lần sai cả WebDAV lẫn web, share chỉ đọc / riêng, khoá gốc, COPY / MOVE sang share khác, `../` / `%2e%2e`) + 11 kiểm tra rclone (206 file / 120 MB chép ~7 s, giống từng byte, sync sau sửa / thêm / xoá / đổi tên, move phía máy chủ, purge, alice không ghi được docs / không đọc được private). Tất cả qua. Phát hiện giới hạn nginx: sửa file mà kích thước không đổi → `rclone sync` không tải lên (không PROPPATCH nên máy chủ không giữ giờ sửa); test chỉ ghi chú; với Go xem đợt 1 (PROPPATCH chưa chắc đủ cho rclone `vendor=other`, có thể cần `X-OC-Mtime`).
- Test khoá file tự viết: bỏ (chủ repo đồng ý) — máy chủ Go khai báo `DAV: 1, 2` thì litmus tự chạy phần locks.
- Hướng sửa nếu cần (chưa làm, chờ chủ repo): ghi đè header `DAV: 1, 2` (cần module headers-more hoặc proxy nhỏ) để litmus chạy được test khoá; 500 → 409 cho COPY vào thư mục thiếu.


## Chuyển sang Go — tiến độ đợt 1 (nhánh `dev`, image `:dev`, 2026-12-11)
Code đợt 1 xong trên `dev` (tạo từ `beta`), chờ **chủ repo thử thật lần 1** với `ODP_SERVER=go`. Danh sách kiểm
"Những gì nginx đang làm" ở trên: Go làm đủ hết.
- Code: `server/cmd/omnidrive/` (Go 1.27, `golang.org/x/net/webdav` + `x/sys`; không cần `x/time/rate`: giới hạn tốc độ
  tự viết giống `limit_req` kể cả `delay=`): `main.go` (cờ, TLS 1.2+ / h2, đổi user sau khi mở cổng + log),
  `server.go` (thứ tự `location` như nginx, `auth_check` như `auth_request`, proxy `/__wpro_api/*` + `/s/*`, IP thật,
  audit.jsonl + log stdout), `listing.go` (danh sách giống từng byte fancyindex 0.5.2), `dav.go` (WebDAV),
  `props.go` (PROPPATCH), `paths.go` (chặn thoát share qua symlink), `static.go`, `mimetypes.go`. Dockerfile stage
  `web` (`golang:1.27-alpine`, `--platform=$BUILDPLATFORM`, build chéo) → `/usr/local/bin/omnidrive`.
- Bật: `ODP_SERVER=go` (hoặc `WEB_SERVER=go`) → entrypoint bước 12a (cùng biến: cổng, SSL, LOCK_ROOT, SHOW_DOTFILES,
  FANCY_UI, MAX_UPLOAD_SIZE, TRUSTED_PROXIES, PUID/PGID); mặc định vẫn nginx; Go thiếu trong image → tự về nginx.
- WebDAV: khoá `DAV: 1, 2` (MemLS); PROPPATCH lưu ở **`/data/wpro/webdav/props.db`** (khác kế hoạch
  `/data/wpro/props.db`: `/data/wpro` của root, Go ghi sau khi đã đổi sang PUID → thư mục con riêng), JSON, theo file
  khi MOVE / xoá, dọn mục mồ côi lúc khởi động, tối đa 64 KiB / giá trị; COPY / MOVE ghi đè thư mục; chỉ Depth 0/1
  (infinity → 403); tải lên ghi file tạm `.odp-upload-*` rồi đổi tên; PUT tạo thư mục cha (`create_full_put_path`),
  MKCOL / COPY thiếu cha → 409; `X-OC-Mtime` (kiểu ownCloud) → giữ giờ sửa cho rclone `vendor=owncloud`.
- Chặn symlink: đường dẫn thật (sau khi theo link) phải nằm trong share đầu tiên dưới gốc (share ở gốc là link → so
  với đích của link), áp cho GET / PROPFIND / PUT / COPY / MOVE (cả Destination). nginx hiện KHÔNG chặn.
- Test (không đổi nội dung test, chạy 2 máy chủ bằng `ODP_BACKEND=nginx|go`; `ODP_GO_BIN` = file Go đã build, không
  có thì tự `go build`): `nav_test.py`, `webdav_litmus.py` (Go có `KNOWN_GO` riêng), `webdav_real_test.py` (Go: rclone
  `vendor=owncloud`, bài "sửa giữ nguyên cỡ" bắt buộc). Thêm `server_compare_test.py <vendor>` = so bảng `#list` nginx
  vs Go từng byte (12 đường dẫn, mọi kiểu sắp xếp, tên khó) + hành vi HTTP hai bên + riêng Go: symlink, PROPPATCH qua
  MOVE + khởi động lại, X-OC-Mtime. CI: `docker-beta.yml` nhận `dev` → image `:dev` / `:dev-<sha>`, bản
  `X.Y.Z-dev.N`, không pre-release; chạy cả test nginx lẫn Go (`gofmt` / `go vet` / `go test` trước).
- `KNOWN_GO` (có lý do): `put_no_parent` / `mkcol_no_parent` (litmus mới: PUT tạo thư mục cha là cố ý như nginx
  `create_full_put_path`; mkcol_no_parent chỉ lỗi ở bản litmus mới — xem webdav_litmus.py),
  `props:propfind_invalid2` (x/net/webdav nhận namespace rỗng), `locks:lock_shared` (chỉ khoá độc quyền — app iPhone
  / Finder / Windows chỉ dùng khoá độc quyền).
- Kết quả 2026-12-11 (sandbox): với cả `ODP_BACKEND=nginx` và `go`: nav_test, webdav_litmus (chép 300 file /
  602 request: nginx 3,2 s, Go 3,9 s, 0 lỗi; Go chạy đủ phần locks — chỉ lỗi 2 mục KNOWN_GO có lý do ở trên),
  webdav_real_test (Go: "sửa giữ nguyên cỡ" qua — rclone giữ giờ sửa), smoke test, server_compare_test, go test đều
  QUA. Chưa thử: image Docker thật (không build được trong sandbox), app WebDAV iPhone / Finder / Windows.
- Đo (sandbox, máy ấm, trung vị): thư mục 3000 mục (gzip) nginx 6,3–7,0 ms / Go 7,9–8,5 ms; PUT 512 MB nginx
  0,31–0,34 s / Go 0,29–0,36 s; GET 512 MB nginx 0,60–0,74 s / Go 0,58–0,63 s → ngang nhau (khác 1–2 ms ở danh sách,
  không nhận thấy; Go stat song song nên có lợi khi đĩa chậm).
- Khác nginx (cố ý): Destination có host khác vẫn nhận (proxy Home OS / Ingress đổi host; quyền vẫn do auth_check);
  DELETE / MOVE thư mục gốc bị chặn; PROPFIND ẩn file chấm khi SHOW_DOTFILES=false.
- Finder `._*` / `.DS_Store` (chủ repo chọn 2026-12-11: **cho ghi, ẩn khỏi danh sách**): Go cho ghi / đọc / xoá
  khi chỉ phần cuối đường dẫn là file của Finder (`.env`, `.git/…` vẫn 403); ẩn khỏi trang danh sách + PROPFIND
  Depth 1 khi SHOW_DOTFILES=false (như mọi file chấm); `._tên` tự đi theo file khi đổi tên / xoá (kể cả từ giao diện
  web). nginx giữ như cũ (403) — sẽ bỏ ở đợt 3. Test: `server_compare_test.py` (phần go) + `go test` (`hiddenDot`).
- Còn lại (không chặn thử thật): không có khoá chia sẻ (`lock_shared`), `propfind_invalid2` (thư viện); x/net/webdav
  trả 404 thay 403 khi hệ thống file từ chối ghi (vd ổ chỉ đọc); gzip cho file `.html` người dùng (nginx có).
- Thử thật lần 1 (2026-12-11, chủ repo): Owlfiles (WebDAV, iPhone) tạo / xoá file OK. Ngoài lề (không thuộc Go):
  app Tệp iPhone qua SMB thấy share nhưng mở báo "Content Unavailable" (cả share gốc lẫn share thường) → thêm
  `vfs objects = catia fruit streams_xattr` + `fruit:*` (như add-on Samba Home Assistant, mặc định bật;
  `SMB_APPLE_COMPAT=false` để tắt cho ổ exFAT / NTFS không có xattr) + `log level = 1`; Terminal: báo lỗi thay vì
  im lặng, số cột vừa bề ngang (trước 80 cột → dòng bị cắt trên iPhone).
- SMB + app Tệp (2026-12-11, đã tìm ra): nguyên nhân thật KHÔNG phải cấu hình Samba mà là cổng — OmniDrive map
  `4450:445` vì máy chủ (Ubuntu / CasaOS) có `smbd` riêng giữ cổng 445; app Tệp bỏ qua `:4450`, nối vào Samba của
  máy (không có share OmniDrive) → "Content Unavailable" (log Samba của OmniDrive mức 3 không có dòng nào, không có
  kết nối). Chủ repo tắt smbd của máy + đổi `445:445` → mở được. Ghi chú trong docker-compose. Giữ `vfs_fruit` (như
  add-on Samba HA) + `SMB_LOG_LEVEL` (mặc định 1) để tìm lỗi lần sau.
- Cửa sổ **Shared folders** (2026-12-11, chủ repo yêu cầu): Cài đặt → Bảo mật → Shared folders (chỉ Quản trị, phiên
  web). Mỗi thư mục: bật / tắt + Read & Write / Read only, lưu ngay (`GET/POST /__wpro_api/share_folders`). API ghi
  `options.json` (`"enabled": false` khi tắt, `admin_only` cho `/mnt/*`), sửa link ở gốc, chạy
  `/usr/local/bin/wpro_smbconf.sh --reload` (entrypoint sinh script này; Samba đọc lại cấu hình, không khởi động lại).
  Danh sách = share trong options.json + `/mnt/*` (bật, chỉ Quản trị) + `/storage /media /share /backup` chưa khai báo
  (tắt). Mặc định giữ như cũ: ghi được mọi nơi trừ gốc. Test `share_folders_test.py` (API thật, nginx + Go, smb.conf +
  testparm). Chưa thử: SFTP / FTP (dùng cùng link gốc nhưng chưa test), Samba thật reload trong container.
  Sửa 2026-12-11 (chủ repo báo: đổi Read only / Read & Write qua SMB chỉ có tác dụng sau khi gỡ server và thêm lại):
  `reload-config` không đổi quyền của kết nối đang mở → `wpro_smbconf.sh --reload <share>` thêm
  `smbcontrol smbd close-share <share>`, app tự nối lại với quyền mới (thử trên Samba 4.19 thật: kết nối cũ bị cắt,
  kết nối mới bị chặn ghi khi Read only, ghi lại được khi Read & Write).
  Chủ repo thử: `close-share` làm app Tệp iPhone báo "Content Unavailable" tới khi thêm server lại (không tự nối lại
  sau khi share bị đóng) → đổi sang ngắt hẳn kết nối của client đang dùng share đó (`smbstatus -S --json` → pid →
  `kill -TERM`, như mất mạng ngắn; smbd chính không bị đụng). Sandbox: kết nối cũ báo CONNECTION_DISCONNECTED,
  kết nối mới đúng quyền. **Chủ repo thử thật (image `1.1.25-dev.45`): OK** — đổi Read only / Read & Write có tác
  dụng ngay; đôi khi app Tệp báo "Content Unavailable" một lần, bấm Try Again là nhận quyền mới (chấp nhận được).
- Trang Connect gọn lại (2026-12-11, chủ repo yêu cầu): bỏ hàng chip từng share; mỗi giao thức 1 dòng kiểu Cài đặt
  (WebDAV, SMB, SMB · Windows, SFTP, FTP; tắt → mờ + "Off"), 1 dòng ghi chú ngắn, nút Shared folders (admin,
  `ODP.openSettingsPage('shares')`).
- [~] **Chủ repo thử thật lần 1** (đã thử một phần: Owlfiles + app Tệp SMB, xem trên): image `ghcr.io/boystyle2010/omnidrive-pro-docker:dev` + `ODP_SERVER=go` — app
  WebDAV iPhone qua Tailscale, Finder, Windows (mục "Chủ repo thử thật" ở trên) + xem nhanh giao diện web. Quay lại:
  bỏ biến (về nginx) hoặc về image `:beta`.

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
  - [x] **Dạng lưới có khung / bóng lạ phía sau các ô (chủ repo báo 2026-12-09, có từ trước):** `tbody` vẫn bị quy tắc kính chung phủ ánh (`--glass-sheen` `!important`) + làm mờ nền, và `overflow:hidden` cắt bóng các ô ở mép khung. Sửa trong `odp-ui.css`: dạng lưới `tbody` không ánh / không mờ / `overflow: visible`. Chip "Home" cũng bị cắt bóng (`.crumbs` cuộn ngang): thêm đệm trên / phải / dưới + lề âm (bố cục giữ nguyên, không đè nút ‹ — đã kiểm tra `elementFromPoint`). Đã thử: Playwright 390×844 lưới / danh sách, sáng / tối, thư mục con; smoke + nav_test qua. Chưa thử: iPhone.
  - Ghi chú gốc: bấm vào thư mục → dòng được tô xanh đậm hơn nhưng màu tô có **các lằn cắt** (vạch đứt giữa các ô). Nhiều khả năng do `odp-page.css` tô nền cho CẢ `tr.odp-tap` LẪN từng `td` (`html #list tr.odp-tap, html #list tr.odp-tap td`) → các ô chồng màu / hở mép giữa các ô, nhất là khi dòng là thẻ bo góc. Hướng sửa: chỉ tô 1 lớp cho cả dòng (vd `box-shadow: inset 0 0 0 999px rgba(var(--acc-rgb), .16)` hoặc nền trên phần tử thẻ của dòng như `.odp-flash`), kiểm tra cả kiểu danh sách + lưới, sáng / tối, Ingress; chụp ảnh 390×844 trước / sau. `js/odp-app.js` phần "T4": `navigate(url, push, y)` fetch trang thư mục (`no-cache`, `redirect: manual`) → `DOMParser` → `showFolder()` (`readPath()` + `renderPath()` = tiêu đề / nút ‹ / breadcrumb, thay `#list tbody`, `setupRows`, `applyHidden`, `syncSort`, git, cuộn) → `pushState`. Bấm thư mục / dòng `../` / breadcrumb / nút ‹ đều qua đây; `popstate` (Back / vuốt lùi) tải tại chỗ + trả vị trí cuộn (`history.state.y`, `scrollRestoration = manual`). `AbortController` + `navCtl`: bấm thư mục khác thì huỷ cái trước, `refreshList` bỏ qua khi đang chuyển. Rơi về tải cả trang khi: chuyển hướng (hết phiên) / không 200 / mã build khác / không có `#list` / khác nguồn; Back khi đang mở hộp thoại, sheet ⋯, trình soạn, Cài đặt → tải lại trang (như trước T4, không để hộp thoại cũ thao tác nhầm thư mục). Mỗi mục giữ URL ĐẦY ĐỦ (`_item.href`) → luôn trỏ đúng thư mục của nó; tải lên giữ thư mục lúc bắt đầu. Chạm thư mục sáng ngay (`tr.odp-tap`), quá 150 ms có thanh mảnh trên cùng (`#odpNavBar`, `html.odp-nav-busy`); `html.odp-nav` = đang chuyển (test chờ nó). Đang chọn nhiều → thoát chọn; ô tìm kiếm xoá; sắp xếp theo URL (`?C=…` vẫn tải lại trang như cũ).
  - Đã thử: nav_test (nginx thật, trực tiếp + Ingress, 104 kiểm tra: mở tại chỗ, Back / Forward + cuộn, breadcrumb, nút ‹, Home, bấm nhanh 2 thư mục = 1 mục lịch sử, mã build khác → tải lại, Back khi mở sheet → tải lại, tạo / tải lên sau khi mở tại chỗ, hết phiên → đăng nhập, clipboard khi chọn nhiều), smoke test, Home OS giả (proxy Python chép đúng cách viết lại HTML + shim thật của Home OS): không còn iframe `load` khi vào thư mục / Back / Forward, đường dẫn không lộ `/proxy/<id>`, tạo thư mục đúng chỗ; bấm breadcrumb → danh sách ~56 ms. Chưa thử: Safari iPhone (vuốt lùi, bfcache sau khi rời trang), Home OS thật, Ingress thật.
- [ ] ~~T4 (mô tả gốc)~~ **Mở thư mục không tải lại trang (lợi ích lớn nhất)**
  - Bấm thư mục / chip đường dẫn / nút ‹ → `fetch` → thay `#list`, đường dẫn, thống kê, tiêu đề → `history.pushState`; `popstate` cho Back / vuốt lùi iPhone; nhớ vị trí cuộn từng thư mục.
  - `AbortController`: bấm thư mục khác khi đang tải → huỷ request cũ (không bao giờ hiện nhầm thư mục bấm trước).
  - Ban đầu lấy HTML fancyindex hiện có và `DOMParser` lấy phần bảng (không đổi máy chủ); T5 đổi sang JSON.
  - Tự rơi về tải lại cả trang khi: trả 401 / chuyển trang đăng nhập, mã build khác (`<meta name="odp-build">`), lỗi mạng, trang không có `#list`, đường dẫn không phải thư mục.
  - Mọi thứ phụ thuộc thư mục phải cập nhật theo: chọn nhiều (thoát chế độ chọn), clipboard dán (giữ), lọc tìm kiếm (xoá), sắp xếp / ẩn file (giữ theo cài đặt), kéo thả tải lên (đích = thư mục mới), huy hiệu git, menu ⋯, `ODP_BASE` / Ingress / Home OS proxy, nút ‹ Home OS.
- [x] **T6 + T7 — 2026-12-10, nhánh `beta`** (chủ repo: "làm luôn 2 cái còn lại để chuẩn bị Tailwind 4"; T5 JSON để riêng vì đổi máy chủ):
  - **T6** (`js/odp-app.js`, khối "T6"): bộ nhớ trong tab (chỉ RAM, 30 thư mục, ≤ 2.000 dòng / thư mục) giữ các dòng đúng như nginx gửi. Mở lại / Back thư mục đã xem < 60 s → hiện NGAY từ bộ nhớ (`data-odp-from="cache"`), rồi hỏi lại máy chủ (`refreshList(null, rows)`, thanh mảnh mờ `html.odp-reval`): giống hệt thì không đụng gì, khác thì thay dòng (giữ cuộn), hết phiên → tải lại → đăng nhập. Quá 60 s → tải bình thường. **Mọi request ghi** (fetch / XHR không phải GET / HEAD / OPTIONS / PROPFIND: tạo, tải lên, đổi tên, xoá, dán, giải nén, quyền, snapshot, lệnh terminal...) xoá cả bộ nhớ trước VÀ sau khi chạy; câu trả lời bắt đầu trước thay đổi không được lưu (`cacheGen`). Chạm (`pointerdown`) / rê chuột 90 ms vào thư mục, chip đường dẫn, nút ‹, dòng `../` → bắt đầu tải thư mục đó, lần bấm dùng lại đúng request (`data-odp-from="touch"`); tối đa 2, không khi Data Saver, chỉ trang thư mục. Bản tải lúc chạm < 2 s không kiểm tra lại lần nữa.
  - **T7**: `setupRows()` dựng DỮ LIỆU mọi dòng ngay (tên, URL, loại, cỡ → tìm kiếm / Chọn tất cả / trùng tên / đếm luôn đủ), chỉ VẼ (icon, tên, nút ⋯) 150 dòng đầu ngay, còn lại từng khối 250 dòng ngay sau (`decorRow`, `decorLater`, `html.odp-decor` khi còn vẽ); tìm kiếm có chữ → vẽ hết trước; chấm git vẽ dòng đó trước. Dòng ngoài màn hình không dàn trang / vẽ (`content-visibility: auto` + `contain-intrinsic-size`, odp-page.css). Lấy ô bằng `tr.cells` (không `querySelector` mỗi dòng), chuyển nút DOM đã phân tích sang trang (`putRows`, không phân tích HTML 2 lần), `scrollCrumbs` sau 1 khung hình (đọc `scrollWidth` ngay = dàn trang cả nghìn dòng).
  - Đo (Chromium, CPU ×4): thư mục 5.000 file **7,3 s → 1,4 s** (phần còn lại chủ yếu là phân tích HTML ~1,3 MB → T5 JSON sẽ giảm tiếp); Back về thư mục vừa xem với mạng trễ 80 ms **~130 ms → 30–60 ms**; thư mục nhỏ mở lần đầu không đổi.
  - Đã thử: nav_test 126 kiểm tra (trực tiếp + Ingress; thêm: Back từ bộ nhớ + thấy file máy khác thêm, thay đổi ở đây → Back tải từ máy chủ, chạm = 1 request, bộ nhớ > 60 s, thư mục 3.000 file: đủ mục / đếm / tìm mục cuối có nút ⋯ / vẽ hết / Chọn tất cả), smoke test, eslint `no-undef`, ảnh 390×844 thư mục 5.000 file (đầu, cuối, lưới). Chưa thử: Safari iPhone (`content-visibility` cần iOS 18+, máy cũ hơn chỉ bỏ qua), Home OS, Ingress thật.
  - Trước Tailwind còn: **T5** (danh sách JSON từ nginx), rồi Tailwind v4.
- [x] **T5 — 2026-12-10, nhánh `beta`** (làm khác kế hoạch, KHÔNG dùng JSON):
  - Vì sao không dùng `autoindex_format json`: nginx autoindex luôn giấu file chấm, mà OmniDrive mặc định hiện file ẩn (`SHOW_DOTFILES`) → danh sách sai; tự viết API Python thì phải làm lại y hệt cỡ / ngày / sắp xếp / quyền của fancyindex → 2 nguồn dễ lệch. Giữ trang fancyindex làm nguồn duy nhất.
  - Thay vào đó: thư mục > 300 mục chỉ ĐƯA VÀO TRANG 200 dòng đầu (mở tại chỗ: `putRows`; mở thẳng / F5: tách khỏi bảng trước khi dựng), phần còn lại nằm trong `waitRows` (dữ liệu vẫn dựng đủ ngay → đếm / tìm / Chọn tất cả đúng) và được thêm vào sau khi trang đã hiện (`attachLater`: chờ `odp-ready`, khối 250 → 500 → 1000). Tìm kiếm có chữ → thêm hết (`attachRest` = `ODPX.decorRest`); Back về vị trí xa → thêm đủ tới đó (`attachUntil`). Icon / nút ⋯ nhân bản từ `<template>` (không phân tích SVG mỗi dòng). `html[data-odp-first]` = số dòng đưa vào lúc đầu (để test).
  - Đo (Chromium, CPU ×4, 5.000 file): mở tại chỗ hiện **~900 → ~400 ms**, vẽ xong khung đầu **~1,45 s → ~0,55 s** (phần còn lại chạy nền ~2,5 s); mở thẳng: DOM xong **~1,7–2,0 s → ~1,35 s**.
- [x] **Mở app: splash + khung + số đo — 2026-12-10, nhánh `beta`** (chủ repo báo beta.23: ~1 s màn hình đen lúc mở app, mở thư mục thì siêu nhanh; ý tưởng splash có bật / tắt):
  - Nguyên nhân màn đen: từ T2, `.container` ẩn tới khi JS xong (chống nháy giữa 2 trang) → lúc mở app chỉ thấy nền. Từ T4 mở thư mục không tải lại trang nên việc ẩn này chỉ còn tác dụng lúc mở app. Bỏ luôn `<link rel="expect" blocking="render">` (Chrome không vẽ gì tới cuối trang → splash / khung không hiện được; Safari vốn không hỗ trợ).
  - **Splash** (Cài đặt → Giao diện → App start → Splash screen, mặc định bật, lưu `odp_ui.splash=false` khi tắt; nút Preview): 1 lần mỗi lần mở app (`sessionStorage.odp_sp`, F5 không hiện), không trong Home OS, không khi trang lấy từ bộ nhớ (Back). Bản 2 (chủ repo: chậm hơn, đẹp hơn vì đã có nút tắt): icon vẽ riêng cho splash (khối kính xanh, thư mục được vẽ nét rồi tô, huy hiệu ổ lưu trữ bật ra kèm vòng sóng, vệt sáng lướt), quầng màu trôi chậm, tên app hiện dần kèm ánh sáng, dòng "Multi-protocol storage hub"; thoát: icon phóng về phía người xem, màn hình mở tròn từ tâm icon (`mask` + `@property --sp-iris`), trang nổi lên. Ở lại tối thiểu 2 s + ~1 s thoát; vòng xoay chỉ hiện nếu app vẫn chưa xong sau 2,4 s; tự tắt sau 7 s nếu JS lỗi; giảm chuyển động theo `prefers-reduced-motion`. Code: `ODP_SPLASH_EL` / `ODP_SPLASH_PREVIEW` / `ODP_BOOT_DONE` (header.html), CSS mục 10 cuối `odp-ui.css`.
  - **Khung** (khi tắt splash hoặc F5): thanh trên + ô tìm + 6 dòng mờ, chỉ hiện nếu trang chậm hơn 150 ms (`#odpBoot`).
  - **Số đo**: Cài đặt → Giới thiệu → Last app start (máy chủ trả lời / nhận xong trang / sẵn sàng, cách mở: PWA / trình duyệt / Home OS), lưu `localStorage.odp_lt` ở mỗi lần tải cả trang.
  - Không làm: nạp sau JS trình soạn / công cụ — đo chỉ tốn ~3 ms (CPU ×4), không đáng.
  - Đo (Chromium, CPU ×4, mạng trễ 60 ms, chưa có đệm): vẽ lần đầu ~240 ms (trước: chỉ vẽ khi xong ~430 ms), sẵn sàng ~360 ms; có splash (bản 2): trang bấm được ~2,2 s, splash tắt hẳn ~3 s (cố ý, tắt được).
  - Cần chủ repo thử: iPhone PWA mở lại từ đầu → splash, Giới thiệu → Last app start (gửi số để biết chậm ở máy chủ hay máy).
- [x] ~~**T5. Danh sách dạng JSON (nhẹ + nhanh nhất)**~~ (làm kiểu khác, xem mục T5 ở trên): thêm `location ^~ /__wpro_list/` dùng `autoindex on; autoindex_format json;` của chính nginx (cùng `auth_request`, cùng gốc, cùng quy tắc ẩn file chấm / khoá thư mục gốc như `location /`), giao diện tự vẽ dòng. Kiểm tra kỹ bằng test: tên có dấu / khoảng trắng / `#` `?` `%` / emoji, symlink, file không đọc được, thư mục rỗng, > 10.000 mục; kết quả phải khớp từng dòng với trang fancyindex.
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
