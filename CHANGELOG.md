# Changelog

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
- **Update:** feat: Go web server, WebDAV and API replace nginx and Python
- **Security:** Rebuilt on the latest Alpine `3.25` security updates (Samba `4.23.10-r0`, OpenSSH `10.6_p2-r0`, vsftpd `3.0.5-r3`, OpenSSL).

---

## 1.1.23
_Released: 2026-12-10_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.22` ➡️ **`v1.1.23`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Nginx Engine:** `1.30.8-r4`
- **Protocol Stack:** `Samba 4.23.10-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3` • `Python 3.14.11-r0`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.23` (`sha256:5d8b6b2ce83fb9ea8d9b4bd6b44da60b3cc025b6999a17674da994692ca5a2cb`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** feat: app start timings split into connection, server, download and device

---

## 1.1.21
_Released: 2026-12-09_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.20` ➡️ **`v1.1.21`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Nginx Engine:** `1.30.8-r4`
- **Protocol Stack:** `Samba 4.23.10-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3` • `Python 3.14.10-r1`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.21` (`sha256:849ed10227ebdd84c6c16f69047e9cbcf655e084b0592b48bce6bddc79fd6cb0`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** perf(T1): gzip folder listings + UI files, cache UI files by build id, beta image workflow

---

## 1.1.20
_Released: 2026-12-08_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.19` ➡️ **`v1.1.20`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Nginx Engine:** `1.30.8-r4`
- **Protocol Stack:** `Samba 4.23.10-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3` • `Python 3.14.10-r1`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.20` (`sha256:16e83a91e221a9466727a7387f5eaaf9827f1e661afe33d1ad62a62274035ee1`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** docs: next steps after 0.11.1 / 0.32.0 / 1.1.19 releases [skip ci]
- **Web UI library:** `marked` `18.4.0` ➡️ **`18.4.1`**

---

## 1.1.19
_Released: 2026-12-06_

### 📦 Component & Version Matrix
- **Docker Image Release:** Bumped from `v1.1.18` ➡️ **`v1.1.19`**
- **Supported Architectures:** `linux/amd64` & `linux/arm64` *(Multi-Arch GHCR Manifest)*
- **Alpine Base Image:** `Alpine 3.25`
- **Nginx Engine:** `1.30.8-r4`
- **Protocol Stack:** `Samba 4.23.10-r0` • `OpenSSH 10.6_p2-r0` • `vsftpd 3.0.5-r3` • `Python 3.14.10-r1`

### 🔐 Package Integrity (GHCR Multi-Arch)
- **Image Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:1.1.19` (`sha256:a7d3101a45608ee027ae2c48eb5ac020370ce398035a05ff53263810f5e1b3da`)
- **Latest Tag:** `ghcr.io/boystyle2010/omnidrive-pro-docker:latest`

### 🚀 What's Changed
- **Update:** docs: plan for the week from 2026-12-07 (Tailwind v4 + folder speed, Go, fixes); update through Home OS
- **Web UI library:** `js-yaml` `5.5.0` ➡️ **`5.5.1`**
