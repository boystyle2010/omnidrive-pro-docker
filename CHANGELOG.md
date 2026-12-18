# Changelog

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

## 1.1.25
_Released: 2026-12-12_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.24` ➡️ **`v1.1.25`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Web Server:** OmniDrive web server + API in Go (`go 1.24.0`, built in)
- **Protocol Stack:** `Samba 4.23.10-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.25` (`sha256:9f499d8f2ec4419d29515bb95f66fc6303c83c63a422a9d63248d7ebcd426da9`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
**The web server, WebDAV server and API are now one Go program.** nginx, FancyIndex and the Python API are gone (the image no longer contains Python); the web UI, data files and settings stay the same, nothing to change in your compose file.

- **Go web server + API:** folder pages, WebDAV, UI files, sign-in, sessions, share links and every `/__wpro_api` route in Go, with the same answers and data files as before (checked route by route against the old API). Account setup at start-up and the automatic `OMNI_PASS` removal from the compose file are in Go too.
- **Faster WebDAV:** big folders list much faster (3000 files: about 200 ms → about 20 ms). `ODP_FAST_PROPFIND=false` turns the fast path off if a WebDAV app ever misbehaves.
- **WebDAV locking done right:** files now have an ETag (GET / HEAD), conditional writes (`If` headers with ETags and `Not`) are honoured, and a file locked by one app cannot be overwritten, moved or deleted by another, including as part of a folder. 77 of 82 tests of the `litmus` WebDAV test suite pass; the rest are documented.
- **WebDAV fixes:** no more `423 Locked` when an app uploads many files into a new folder at once, no more `503` when copying many files, setting properties on a folder (Windows Explorer) no longer fails, macOS Finder can write its `._name` / `.DS_Store` files (hidden from listings), and rclone keeps modification times (`X-OC-Mtime`).
- **Security:** links that point outside a share are blocked for every WebDAV request, and an `If` header can no longer probe files in other shares.
- **Shared folders (Settings → Tools → Connect → Shared folders, admins):** turn each folder on / off, read only or read & write; SMB apps that are already connected pick up the change at once.
- **SMB:** Apple compatibility (`vfs_fruit`) so the iPhone Files app can open shares; `SMB_LOG_LEVEL` to find connection problems; Connect lists the SMB server and one link per share.
- **Web UI:** one Tailwind CSS v4 stylesheet (3 files → 1, smaller); light-mode fixes (buttons, inputs, Rename dialog, Settings cards); changing the sort no longer reloads the page; copying links works on iPhone; downloads in the home-screen app go through the share sheet; Web Terminal shows command errors and fits the screen.
- **Tests (CI):** WebDAV litmus suite, real sign-in API + rclone sync test, folder-listing comparison with the old FancyIndex pages, Shared folders + Samba config test, and the `:dev` image built from the `dev` branch.
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.10-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).
