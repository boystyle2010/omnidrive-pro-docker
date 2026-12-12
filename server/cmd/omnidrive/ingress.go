package main

// Home Assistant Ingress (the add-on's sidebar panel): the Supervisor proxies the panel to a second port (8099)
// after Home Assistant signed the person in, so that port asks for no password. Like the add-on's nginx did:
//   - only the Supervisor's proxy may connect (-ingress-from, 172.30.32.2); anyone else gets 403
//   - requests to the API carry X-WPro-Ingress: <INGRESS_TOKEN> (a random secret made at each start, known only to
//     this server and the API); the API then takes the request as the first admin. Share links (/s/) never carry it.
//   - the main port always removes the header, so it cannot be forged from outside
//   - no rate limits (every request comes through the Supervisor), and nothing is stored by the browser
//     (Cache-Control: no-store) except the UI files with a build id (?v=...), cached like on the main port.
// WebDAV, listings, root lock and hidden dotfiles work as on the main port; the sign-in check still asks the API
// (with the secret), so the audit log names the admin.

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
)

const ingressHeaderName = "X-WPro-Ingress"

type ingressKey struct{}

func isIngress(r *http.Request) bool {
	v, _ := r.Context().Value(ingressKey{}).(bool)
	return v
}

// ingressHandler serves the Ingress port: the connection must come from the Ingress proxy itself (not a forwarded IP).
func (s *server) ingressHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		if !inNets(s.ingFrom, host) {
			w.Header().Set("Cache-Control", noStore)
			errorPage(w, http.StatusForbidden)
			return
		}
		s.ServeHTTP(w, r.WithContext(contextWithIngress(r)))
	})
}

// ingressHeader sets the header the API trusts on a proxied request: the secret for Ingress API calls, nothing
// anywhere else (a client's own X-WPro-Ingress is always removed).
func (s *server) ingressHeader(in *http.Request, out http.Header) {
	out.Del(ingressHeaderName)
	if !isIngress(in) {
		return
	}
	if p, ok := cleanPath(in.URL.Path); ok && strings.HasPrefix(p, "/__wpro_api/") {
		out.Set(ingressHeaderName, s.c.IngressToken)
	}
}

// parseNets reads comma separated IPs / CIDRs ("none" and blanks are skipped).
func parseNets(list, what string) ([]*net.IPNet, error) {
	var out []*net.IPNet
	for _, p := range strings.Split(list, ",") {
		p = strings.TrimSpace(p)
		if p == "" || strings.EqualFold(p, "none") {
			continue
		}
		if !strings.Contains(p, "/") {
			if strings.Contains(p, ":") {
				p += "/128"
			} else {
				p += "/32"
			}
		}
		_, n, err := net.ParseCIDR(p)
		if err != nil {
			return nil, fmt.Errorf("%s %q: %v", what, p, err)
		}
		out = append(out, n)
	}
	return out, nil
}

func contextWithIngress(r *http.Request) context.Context {
	return context.WithValue(r.Context(), ingressKey{}, true)
}
