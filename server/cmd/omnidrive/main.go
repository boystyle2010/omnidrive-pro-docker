// omnidrive: the OmniDrive Pro web server and, as "omnidrive api", its API (api*.go), in one Go binary. They
// replaced nginx (+ fancyindex, dav-ext) and the Python API (Go migration, 2026-12); the web server does:
//   - WebDAV on / (PROPFIND, PUT, MKCOL, COPY, MOVE, DELETE, LOCK, UNLOCK, OPTIONS)
//   - folder listings in the exact HTML nginx fancyindex writes (header.html + table + footer.html)
//   - the UI files under /.fancyindex/ (gzip, one-year cache for ?v=<build id>)
//   - /__wpro_api/* and /s/* proxied to the API, sign-in checked by the API's /__wpro_api/auth_check (one
//     internal request, like nginx auth_request did)
//   - audit log (audit.jsonl), rate limits, root lock, hidden dotfiles, real client IP, TLS
//
// The behaviour follows the nginx configuration entrypoint.sh used to write (comments say "like nginx" where it
// matters). Tests: go test, and .github/scripts (server_test.py: listings byte for byte as nginx fancyindex wrote
// them + HTTP behaviour; webdav_litmus.py; webdav_real_test.py with the real API and rclone; nav_test.py).
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type config struct {
	Listen       string
	Root         string
	UIDir        string
	API          string
	AuditFile    string
	AccessLog    bool
	MaxUpload    int64
	ShowDotfiles bool
	Fancy        bool
	LockRoot     bool
	TLSCert      string
	TLSKey       string
	TrustedProxy string
	RealIPHeader string
	User         string
	Group        string
	FilesRate    float64
	Props        string
	FastPropfind bool

	FrameAncestors string // sites that may show the UI in a frame (CSP); empty = 'self'

	// Home Assistant Ingress (ingress.go): a second listener, no sign-in, only from the Supervisor's proxy
	IngressListen string
	IngressFrom   string
	IngressToken  string
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "api":
			runAPI(os.Args[2:])
			return
		case "users": // accounts from options.json at container start (was wpro_users.py)
			runUsers(os.Args[2:])
			return
		case "scrub-compose": // OMNI_PASS out of the mounted docker-compose.yml (was wpro_compose_scrub.py)
			scrubCompose(os.Stdout)
			return
		}
	}
	c := config{}
	var maxUp string
	flag.StringVar(&c.Listen, "listen", ":8090", "address to listen on")
	flag.StringVar(&c.Root, "root", "/var/webdav_root", "folder served over WebDAV")
	flag.StringVar(&c.UIDir, "ui", "/usr/share/omnidrive/ui", "UI files served at /.fancyindex/")
	flag.StringVar(&c.API, "api", "127.0.0.1:8098", "API address (omnidrive api)")
	flag.StringVar(&c.AuditFile, "audit", "", "audit log (JSON lines); empty = off")
	flag.BoolVar(&c.AccessLog, "access-log", true, "access log on stdout")
	flag.StringVar(&maxUp, "max-upload", "0", "largest request body (nginx size: 0 = no limit, 500m, 10g)")
	flag.BoolVar(&c.ShowDotfiles, "show-dotfiles", false, "list and serve names starting with a dot")
	flag.BoolVar(&c.Fancy, "fancy", true, "OmniDrive listing (false = plain index)")
	flag.BoolVar(&c.LockRoot, "lock-root", false, "no create / rename / delete directly at the root")
	flag.StringVar(&c.TLSCert, "tls-cert", "", "TLS certificate (HTTPS when set)")
	flag.StringVar(&c.TLSKey, "tls-key", "", "TLS key")
	flag.StringVar(&c.TrustedProxy, "trusted-proxies", "", "comma separated IPs / CIDRs allowed to set the client IP header")
	flag.StringVar(&c.RealIPHeader, "real-ip-header", "X-Forwarded-For", "client IP header from trusted proxies")
	flag.StringVar(&c.User, "user", "", "user to run as after listening (name or uid)")
	flag.StringVar(&c.Group, "group", "", "group to run as (name or gid)")
	flag.Float64Var(&c.FilesRate, "files-rate", 100, "requests a second per client IP on / (nginx zone files_limit; 0 = no limit)")
	flag.BoolVar(&c.FastPropfind, "fast-propfind", true, "answer PROPFIND Depth 1 in one pass (propfind.go); false = x/net/webdav only")
	flag.StringVar(&c.FrameAncestors, "frame-ancestors", "", "sites allowed to show the UI in a frame, e.g. \"'self' https://home.example.com\" (default 'self')")
	flag.StringVar(&c.Props, "props", "", "file keeping WebDAV properties (PROPPATCH); empty = in memory only")
	flag.StringVar(&c.IngressListen, "ingress-listen", "", "Home Assistant Ingress address (e.g. :8099); empty = off")
	flag.StringVar(&c.IngressFrom, "ingress-from", "172.30.32.2", "comma separated IPs / CIDRs of the Ingress proxy (others get 403)")
	check := flag.Bool("check", false, "check the settings and exit (like nginx -t)")
	flag.Parse()
	// The secret the API trusts for Ingress requests (X-WPro-Ingress); from the environment like the add-on's nginx had it
	c.IngressToken = os.Getenv("INGRESS_TOKEN")

	n, err := parseSize(maxUp)
	if err != nil {
		log.Fatalf("max-upload: %v", err)
	}
	c.MaxUpload = n

	srv, err := newServer(c)
	if err != nil {
		log.Fatalf("settings: %v", err)
	}
	if *check {
		fmt.Println("omnidrive: settings are valid")
		return
	}

	ln, err := net.Listen("tcp", c.Listen)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}
	if c.TLSCert != "" {
		cert, err := tls.LoadX509KeyPair(c.TLSCert, c.TLSKey)
		if err != nil {
			log.Fatalf("tls: %v", err)
		}
		ln = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12,
			NextProtos: []string{"h2", "http/1.1"}})
	}
	var ingLn net.Listener
	if c.IngressListen != "" {
		if ingLn, err = net.Listen("tcp", c.IngressListen); err != nil {
			log.Fatalf("ingress listen: %v", err)
		}
	}
	// Log files and the TLS key are opened as root (like the nginx master), then the user is switched
	if err := srv.openLogs(); err != nil {
		log.Fatalf("audit log: %v", err)
	}
	if err := dropPrivileges(c.User, c.Group); err != nil {
		log.Fatalf("user: %v", err)
	}

	hs := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 60 * time.Second,
		IdleTimeout:       65 * time.Second, // nginx keepalive_timeout 65
		MaxHeaderBytes:    64 << 10,
		ErrorLog:          log.New(quietErrors{}, "", 0),
	}
	var is *http.Server
	if ingLn != nil {
		is = &http.Server{Handler: srv.ingressHandler(), ReadHeaderTimeout: hs.ReadHeaderTimeout, IdleTimeout: hs.IdleTimeout,
			MaxHeaderBytes: hs.MaxHeaderBytes, ErrorLog: hs.ErrorLog}
		go func() {
			log.Printf("omnidrive Ingress listening on %s (from %s)", c.IngressListen, c.IngressFrom)
			if err := is.Serve(ingLn); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Fatalf("ingress serve: %v", err)
			}
		}()
	}
	done := make(chan struct{})
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
		<-sig
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if is != nil {
			_ = is.Shutdown(ctx)
		}
		_ = hs.Shutdown(ctx)
		close(done)
	}()
	log.Printf("omnidrive listening on %s (root %s, api %s)", c.Listen, c.Root, c.API)
	if err := hs.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
	<-done
}

// parseSize reads an nginx size: "0", "1024", "500k", "100m", "10g".
func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return 0, nil
	}
	mult := int64(1)
	switch s[len(s)-1] {
	case 'k':
		mult = 1 << 10
	case 'm':
		mult = 1 << 20
	case 'g':
		mult = 1 << 30
	}
	if mult != 1 {
		s = s[:len(s)-1]
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid size %q", s)
	}
	return n * mult, nil
}

// quietErrors drops the http.Server noise nginx would not print (TLS handshake errors from scanners...).
type quietErrors struct{}

func (quietErrors) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "TLS handshake error") {
		return len(p), nil
	}
	return os.Stderr.Write(p)
}
