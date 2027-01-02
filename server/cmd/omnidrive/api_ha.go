package main

// The API as the Home Assistant add-on runs it ("omnidrive api -platform ha"). Same routes and data files as the
// Docker image, with what the add-on's Python API (run.sh of boystyle2010/ha-addons 6.0.0) did differently:
//   - accounts: the add-on configuration (/data/options.json, written by the Supervisor) lists users with a
//     password field that is emptied after the first start; the hashes live in users.json (-users). The API reads
//     options.json with "users" replaced by users.json, and writes password changes to users.json only.
//   - Ingress: a request carrying X-WPro-Ingress = INGRESS_TOKEN (sent only by the web server's Ingress port) is the
//     first admin of users.json (Home Assistant signed the person in).
//   - change_password answers needs_restart when the configuration still holds a password the add-on will apply
//     at the next start; POST restart_addon asks the Supervisor to restart the add-on.
//   - protocols says "platform": "ha".
//   - Settings -> Shared folders: the shares are part of the add-on configuration, so a change is sent to the
//     Supervisor (POST /addons/self/options, the whole options) and, once it is accepted, written to
//     /data/options.json too: the Supervisor writes that file only when the add-on starts.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// haDefaults checks -platform and fills the Home Assistant settings from the environment.
func (c *apiConfig) haDefaults() error {
	switch c.Platform {
	case "", "docker":
		c.Platform = "docker"
		c.UsersFile = ""
		return nil
	case "ha":
	default:
		return fmt.Errorf("platform %q: docker or ha", c.Platform)
	}
	if c.UsersFile == "" {
		c.UsersFile = filepath.Join(c.DataDir, "users.json")
	}
	c.IngressToken = os.Getenv("INGRESS_TOKEN")
	c.SupervisorToken = os.Getenv("SUPERVISOR_TOKEN")
	if c.SupervisorToken == "" {
		c.SupervisorToken = os.Getenv("HASSIO_TOKEN")
	}
	return nil
}

func (a *apiServer) isHA() bool { return a.c.Platform == "ha" }

// ingressOK: the request carries the Ingress secret (compared in constant time; never without a secret).
func (a *apiServer) ingressOK(r *http.Request) bool {
	tok := a.c.IngressToken
	if !a.isHA() || tok == "" {
		return false
	}
	return hmac.Equal([]byte(r.Header.Get("X-WPro-Ingress")), []byte(tok))
}

// ingressUser: the first account whose role is "admin", else the first account (like the add-on's Python API).
func (a *apiServer) ingressUser() string {
	users := a.users()
	for _, u := range users {
		if r, _ := u.get("role"); r == any("admin") {
			if n, ok := u.m["username"].(string); ok {
				return n
			}
		}
	}
	if len(users) > 0 {
		if n, ok := users[0].m["username"].(string); ok {
			return n
		}
	}
	return ""
}

// readUsersFile: users.json as a list of accounts (nil when missing or not a list).
func (a *apiServer) readUsersFile() []any {
	data, err := os.ReadFile(a.c.UsersFile)
	if err != nil {
		return nil
	}
	v, err := decodeOrdered(data)
	if err != nil {
		return nil
	}
	list, _ := v.([]any)
	return list
}

// overlayUsers: options.json with "users" replaced by users.json. Without a good users.json there are NO accounts: the
// ones in options.json have plain passwords (also "__KEEP__" and old ones), which would all open the door.
func (a *apiServer) overlayUsers(cfg *omap) (*omap, error) {
	data, err := os.ReadFile(a.c.UsersFile)
	list := []any{}
	if err == nil {
		var v any
		v, err = decodeOrdered(data)
		if l, ok := v.([]any); ok && err == nil {
			list = l
		} else {
			err = errShape
		}
	}
	out := newOmap()
	for _, k := range cfg.keys {
		out.set(k, cfg.m[k])
	}
	out.set("users", list)
	return out, err
}

// haChangePassword writes the new hashes to users.json (options.json belongs to the Supervisor).
func (a *apiServer) haChangePassword(username, hash, crypt string) error {
	list := a.readUsersFile()
	var target *omap
	for _, x := range list {
		if u, ok := x.(*omap); ok {
			if n, ok := u.m["username"].(string); ok && n == username {
				target = u
				break
			}
		}
	}
	if target == nil {
		return fmt.Errorf("user not found")
	}
	target.set("password_hash", hash)
	target.set("crypt_hash", crypt)
	target.del("password")
	return writeFileAtomic(a.c.UsersFile, pyDumpIndent2(list), 0o600)
}

// configPasswordPending (config_password_pending): the configuration still holds the default password for this
// account and it was not emptied at start, so the next start would apply it over the one just set.
func (a *apiServer) configPasswordPending(username string) bool {
	if data, err := os.ReadFile(filepath.Join(a.c.DataDir, "cleared_users.json")); err == nil {
		var cleared []any
		if json.Unmarshal(data, &cleared) == nil {
			for _, n := range cleared {
				if n == any(username) {
					return false
				}
			}
		}
	}
	cfg, err := a.freshConfig()
	if err != nil {
		return false
	}
	for _, u := range objList(cfg, "users") {
		if n, ok := u.m["username"].(string); ok && n == username {
			pw, _ := u.get("password")
			s := ""
			if pyTruthy(pw) {
				s = pyStr(pw)
			}
			return s == defaultPassword
		}
	}
	return false
}

// haSaveConfig stores the add-on options: through the Supervisor first (the configuration the person sees in Home
// Assistant, kept in its backups), then in /data/options.json for this run.
func (a *apiServer) haSaveConfig(cfg *omap) error {
	body := newOmap()
	body.set("options", cfg)
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if err := a.supervisorPost("/addons/self/options", b, 20*time.Second); err != nil {
		return fmt.Errorf("Home Assistant did not accept the configuration: %v", err)
	}
	return writeFileAtomic(a.c.ConfigPath, pyDumpIndent2(cfg), 0o600)
}

// supervisorPost calls the Supervisor API with the add-on's token; an answer other than {"result": "ok"} is an error.
func (a *apiServer) supervisorPost(p string, body []byte, timeout time.Duration) error {
	if a.c.SupervisorToken == "" {
		return fmt.Errorf("no SUPERVISOR_TOKEN")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(a.c.SupervisorURL, "/")+p, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+a.c.SupervisorToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	var out struct {
		Result  string `json:"result"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(data, &out)
	if res.StatusCode != 200 || (out.Result != "" && out.Result != "ok") {
		msg := out.Message
		if msg == "" {
			msg = strings.TrimSpace(string(data))
		}
		return fmt.Errorf("%s: %s", res.Status, truncRunes(msg, 200))
	}
	return nil
}
