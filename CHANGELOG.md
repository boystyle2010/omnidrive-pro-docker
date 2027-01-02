# Changelog

## 1.1.41
_Released: 2027-01-02_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.40` ➡️ **`v1.1.41`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.15-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.41` (`sha256:7fd0119535f512b2795e053f3451cbf6c936a51bb8d20f8435e35fe52960dd69`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** fix: the limits of WebDAV properties count what is really sent
- **Update:** fix: one small PROPFIND cannot make an answer of gigabytes, and named pipes cannot hang a download
- **Update:** fix: WebDAV writes honour If-Match, If-None-Match and If-Unmodified-Since
- **Update:** fix: properties cannot be set in a read-only share, and files can be copied out of one
- **Update:** fix: WebDAV locks cannot be guessed, always end, and go away with what they lock
- **Web UI library:** `js-yaml` `5.6.2` ➡️ **`5.7.0`**

---

## 1.1.40
_Released: 2026-12-31_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.39` ➡️ **`v1.1.40`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.15-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.40` (`sha256:fc82e2da81ee5fdee1a3244da217728a185d4a30548f73521a5f2d1adc685e77`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.15-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).
- **Web UI library:** `dompurify` `3.5.2` ➡️ **`3.5.3`**

---

## 1.1.39
_Released: 2026-12-30_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.38` ➡️ **`v1.1.39`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.15-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.39` (`sha256:1ba07da86478bc9c69c8ee1d28de3f1f2fee97182c0d6e603c845bc958e9989d`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** fix: the token of a share link no longer shows in error lines or old revoke entries
- **Update:** fix: API tokens cannot read host_system, logs no longer hold share link tokens
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.15-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).

---

## 1.1.38
_Released: 2026-12-29_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.37` ➡️ **`v1.1.38`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.15-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.38` (`sha256:a87686494107b3e6f4af45d1d5e46784a0ae05c02a0af8848e32b220c0739005`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** fix: git marks for names with accents; a repository may not borrow files from outside its share
- **Update:** fix: opening a folder never runs commands of a git repository in it
- **Update:** fix: guessing passwords can no longer fill the memory of the server or unlock an account
- **Update:** fix: WebDAV COPY and MOVE never delete the source or a destination that cannot be replaced

---

## 1.1.37
_Released: 2026-12-29_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.36` ➡️ **`v1.1.37`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.15-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.37` (`sha256:5f0fb384e3e2b8b53071dd73b701b6c180f972938e729ef2f0fd15d138a8cdcd`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Web UI library:** `marked` `18.4.4` ➡️ **`18.4.5`**
- **Web UI library:** `js-yaml` `5.6.1` ➡️ **`5.6.2`**

---

## 1.1.36
_Released: 2026-12-25_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.35` ➡️ **`v1.1.36`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.15-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.36` (`sha256:b7530f891ab568ba115bce6b273ef0067447538e92bd5b2e87da9d7253329f98`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** Test images: the finished image is started and checked (refused without an admin, sign-in, FTP, SMB, stop)
- **Update:** Shared folders test: works on machines that already have a group named admin (GitHub runners)
- **Update:** Releases: tests run before the build, the changelog lists every commit, :latest moves only after the commit
- **Update:** FTP: up to ten data ports with FTP_PASV_MAX_PORT
- **Update:** smb.conf: with an empty admin list the admins' shares are left out instead of opened to every account
- **Update:** Shares named OmniDrive, global, homes or printers, listed twice or without a path are skipped with a warning; stopping no longer waits for a crashed service
- **Update:** Without a usable admin account the start is refused instead of turning the first user into an admin

---

## 1.1.35
_Released: 2026-12-25_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.34` ➡️ **`v1.1.35`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.15-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.35` (`sha256:1f3840a59663077289e44a8f7c146665467b9855e769f59125cd82e834238ec9`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** Stopping the container ends cleanly again instead of sometimes hanging until it is killed

---

## 1.1.34
_Released: 2026-12-22_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.33` ➡️ **`v1.1.34`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.34` (`sha256:4e8704e235e745b7f6246e2b5cedd457d1542ba5d85f55905336debfba14f2e4`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.14-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).
- **Web UI library:** `marked` `18.4.2` ➡️ **`18.4.4`**

---

## 1.1.33
_Released: 2026-12-21_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.32` ➡️ **`v1.1.33`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.33` (`sha256:e29dac50afb2aeddc92f67c9de1bcf1a7f4aec897fe0fee5c111bc9da82d3e6f`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** chore(release): v1.1.32 (Alpine 3.25) [skip ci]
- **Web UI library:** `dompurify` `3.5.1` ➡️ **`3.5.2`**

---

## 1.1.32
_Released: 2026-12-19_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.31` ➡️ **`v1.1.32`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.32` (`sha256:29106353cbac1ab8edf4af0b097706fabc6028bf26619861b331de750c6d7ebd`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Web UI library:** `js-yaml` `5.6.0` ➡️ **`5.6.1`**

---

## 1.1.31
_Released: 2026-12-18_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.30` ➡️ **`v1.1.31`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.27.5`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.31` (`sha256:1d981aaf4bb218535f0130dc7dcf920941dbc071e764883738102be42ab2e32e`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** Go server: Go 1.27.5 toolchain, golang.org/x/net v0.65.0, x/sys v0.51.0

---

## 1.1.30
_Released: 2026-12-18_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.29` ➡️ **`v1.1.30`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.24.0`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.30` (`sha256:a33fdcc23230cf52140625518c1c3ebcd754a5c9e1575e6d34a677ecb259a690`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** Lock the page scroll while the action sheet or a dialog is open

---

## 1.1.29
_Released: 2026-12-18_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.28` ➡️ **`v1.1.29`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.24.0`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.29` (`sha256:0a068563ce6ebd954e7c9352f6b12d99dcb4e6f08ff8b2305d81dc1d0c8c90b1`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.14-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).

---

## 1.1.28
_Released: 2026-12-16_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.27` ➡️ **`v1.1.28`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.24.0`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.28` (`sha256:06a5cd6cc0516180421de3948362599a212894f7ba2b09f76aaaf5e19b837f00`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** chore(release): v1.1.27 (Alpine 3.25) [skip ci]
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.14-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).

---

## 1.1.27
_Released: 2026-12-16_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.26` ➡️ **`v1.1.27`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.24.0`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.27` (`sha256:a7fe7781ae36562a8ff48e7e97c1cb96712eb2f9f379ab99af3e8a6c7509a72e`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.14-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).
- **Web UI library:** `marked` `18.4.1` ➡️ **`18.4.2`**

---

## 1.1.26
_Released: 2026-12-12_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.25` ➡️ **`v1.1.26`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.24.0`, built in)
- **Protocol Stack:** `Samba 4.23.14-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.26` (`sha256:292bd3cdb6302bbaf0cb07ddc537348841e01cd6225c182243c17c97bed11e48`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** Home Assistant add-on mode in the Go server; keep version numbers from racing
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.14-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).

---

## [1.0.29] - 2026-11-10
- **Standalone Linux Docker Port:** Ported **OmniDrive Pro** from Home Assistant OS Add-on to a standalone, multi-architecture Linux Docker container (`linux/amd64` & `linux/arm64`) running on official Alpine Linux `3.24` and Nginx `1.30.6-r0`.
- **Removed `bashio` Dependency:** Replaced Home Assistant `bashio` calls with a pure POSIX/Bash `entrypoint.sh` initializer supporting both Docker Environment Variables (`OMNI_USER`, `OMNI_PASS`, `SMB_ENABLED`, `SFTP_ENABLED`, `FTP_ENABLED`, `FTP_PASV_ADDRESS`) and persistent `/data/options.json` configuration.
- **Full Host Filesystem Access (`/host_system`):** Added automatic detection for `- /:/host_root:rw` mounts, exposing the entire Linux host filesystem under `/host_system` across Web UI, WebDAV, SMB, SFTP, and FTP.
- **Zero-Config `/mnt/*` Auto-Discovery:** Automatically links and provisions Samba shares for any host directory mounted under `/mnt/<name>` (such as `/DATA`, `/home`, `/etc`, `/opt`) without requiring manual configuration edits.
- **CasaOS & Portainer Integration:** Added OCI container metadata, `x-casaos` 1-click import definitions, and embedded `icon.png` for CasaOS dashboards and iOS/PWA home screen icons.
- **Automated CI/CD Upstream Tracking:** Added GitHub Actions workflows (`auto-update-base.yml` and `docker-publish.yml`) to automatically query official Alpine Linux `APKINDEX` packages daily, commit new Alpine/Nginx versions, and push multi-arch images to `ghcr.io`.

## [1.0.28] - 2026-11-10
- **Maintenance & Improvements:** Updated documentation and refined standalone Web UI layout spacing for Safari and mobile browsers.

## [1.0.20 - 1.0.27] - 2026-11-10
- **UI & Responsive Refinements:** Polished iOS Glassmorphism cards, header/footer layout spacing, and standalone logout button visibility when accessed outside an iframe.
- **Multi-Protocol Connect Hub:** Added interactive 1-tap copy cards for SMB (`445`), SFTP (`2222`), FTP (`2121`), and WebDAV (`8090`).

## [1.0.10 - 1.0.19] - 2026-11-10
- **Hybrid Auth & iOS Glass Login Page:** Introduced `login.html` with `HMAC-SHA256` 30-day session cookies for web browsers while preserving seamless HTTP Basic Auth for native OS WebDAV clients.
- **Multi-Protocol Engine:** Integrated Samba v3 (`smbd`), OpenSSH SFTP (`sshd`), and `vsftpd` alongside Nginx `dav-ext`.

## [1.0.2 - 1.0.9] - 2026-11-09
- **Pro System Suite:** Added integrated Web Terminal (`xterm.js`), Storage Analytics Donut Chart, 1-Tap Quick Zip Snapshot, Temporary Expiry Share Links (`/s/<token>`), and real-time Security Audit Log.
- **Advanced Viewers & IDE Enhancements:** Added `PDF.js` canvas viewer, Hex/Binary inspector, Apple Music-style background audio mini-player, Git status badges, and Ace Editor code minimap.

## [1.0.0] - 2026-11-08
- **Initial Release:** Launched core WebDAV Server & Cloud Code IDE with One Dark syntax highlighting, real-time YAML linting, Archive Inspector, and iOS Dark File Manager UI.
