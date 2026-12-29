package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// Git status of a folder in a share. The repository is written by whoever can write there, and "git status" does what
// its .git/config says: run filters (filter.*.clean / process), fetch missing objects from a server (partial clone:
// any URL, core.sshCommand), include other files. Switching those off one by one would mean knowing every name, now and
// in later versions. So git never compares files under the repository's own configuration: it gets a git directory made
// here, with only the settings below, and just the index and the objects of the repository.

// gitSettings: what is taken over from the repository's config (how files are compared, nothing that names a command,
// a file or a server), with the values allowed.
var gitSettings = map[string][]string{
	"core.filemode":   gitBool,
	"core.ignorecase": gitBool,
	"core.symlinks":   gitBool,
	"core.trustctime": gitBool,
	"core.checkstat":  {"default", "minimal"},
	"core.autocrlf":   append([]string{"input"}, gitBool...),
	"core.eol":        {"lf", "crlf", "native"},
}

var gitBool = []string{"true", "false", "yes", "no", "on", "off", "1", "0"}

const (
	nobody       = 65534
	maxGitOutput = 16 << 20
)

type cappedBuffer struct{ b []byte }

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if len(c.b)+len(p) > maxGitOutput {
		return 0, errors.New("too much output")
	}
	c.b = append(c.b, p...)
	return len(p), nil
}

// gitOut runs git as nobody, without hooks, fsmonitor, network or questions. At the timeout everything it started
// ends too.
func gitOut(env, args []string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	full := append([]string{"-c", "safe.directory=*", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null",
		"-c", "core.untrackedCache=false", "--no-optional-locks"}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	p := os.Getenv("PATH")
	if p == "" {
		p = "/usr/sbin:/usr/bin:/sbin:/bin"
	}
	cmd.Env = append([]string{"PATH=" + p, "HOME=/tmp", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=none"}, env...)
	cmd.Dir = "/tmp"
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true,
		Credential: &syscall.Credential{Uid: nobody, Gid: nobody, Groups: []uint32{}}}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var out cappedBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	if !utf8.Valid(out.b) {
		return "", errors.New("not UTF-8")
	}
	return string(out.b), nil
}

// readRepo: top folder, branch and "status --porcelain" of the repository target is in. allowed says whether a real
// path may be read for this request: a .git file or link can point at any repository on the disk.
func readRepo(target string, allowed func(string) bool) (top, branch, porcelain string, err error) {
	// rev-parse only looks for the repository: it runs no filter and reads no file of the work tree
	out, err := gitOut(nil, []string{"-C", target, "rev-parse", "--path-format=absolute", "--show-toplevel", "--absolute-git-dir",
		"--git-common-dir", "--git-path", "index", "--git-path", "objects", "--git-path", "info/exclude",
		"--show-object-format", "HEAD", "--abbrev-ref", "HEAD"}, 4*time.Second)
	if err != nil {
		return "", "", "", err
	}
	l := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(l) != 9 { // e.g. a line break in a folder name
		return "", "", "", errors.New("unexpected answer of git rev-parse")
	}
	top, common, index, objects, exclude, format, head := l[0], l[2], l[3], l[4], l[5], l[6], l[7]
	for _, p := range []string{top, l[1], common, index, objects} {
		if !filepath.IsAbs(p) || !allowed(realpath(p)) {
			return "", "", "", errors.New("the repository is not inside the share")
		}
	}
	if strings.Trim(head, "0123456789abcdef") != "" || format != "sha1" && format != "sha256" {
		return "", "", "", errors.New("unexpected answer of git rev-parse")
	}

	dir, err := os.MkdirTemp("", "odp-git-")
	if err != nil {
		return "", "", "", err
	}
	defer os.RemoveAll(dir)
	conf := "[core]\n\tbare = false\n\trepositoryformatversion = 1\n[extensions]\n\tobjectFormat = " + format + "\n"
	for _, s := range repoSettings(filepath.Join(common, "config")) {
		conf += "[core]\n\t" + s + "\n"
	}
	for _, d := range []string{"objects", "refs"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0o755); err != nil {
			return "", "", "", err
		}
	}
	for name, data := range map[string]string{"config": conf, "HEAD": head + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			return "", "", "", err
		}
	}
	if err := os.Chmod(dir, 0o755); err != nil { // git reads it as nobody
		return "", "", "", err
	}
	porcelain, err = gitOut([]string{"GIT_DIR=" + dir, "GIT_WORK_TREE=" + top, "GIT_INDEX_FILE=" + index, "GIT_OBJECT_DIRECTORY=" + objects},
		[]string{"-C", top, "-c", "core.excludesFile=" + exclude, "status", "--porcelain", "-uall", "--ignore-submodules=all"}, 5*time.Second)
	return top, l[8], porcelain, err
}

// repoSettings: the gitSettings a config file has, as "name = value". Reading them runs nothing, and includes are not
// followed.
func repoSettings(file string) []string {
	out, err := gitOut(nil, []string{"config", "--file", file, "--no-includes", "--null", "--list"}, 4*time.Second)
	if err != nil {
		return nil
	}
	var set []string
	for _, item := range strings.Split(out, "\x00") {
		k, v, ok := strings.Cut(item, "\n")
		if !ok {
			v = "true" // "filemode" alone
		}
		for _, a := range gitSettings[k] {
			if strings.EqualFold(v, a) {
				set = append(set, fmt.Sprintf("%s = %s", strings.TrimPrefix(k, "core."), a))
			}
		}
	}
	return set
}

// sameShare: real is inside the share that full (from verifyUserPath) belongs to.
func (a *apiServer) sameShare(full, real string) bool {
	base := a.c.Root
	if rel := strings.Trim(strings.TrimPrefix(full, a.c.Root), "/"); rel != "" {
		base = filepath.Join(base, strings.SplitN(rel, "/", 2)[0])
	}
	base = realpath(base)
	return base == "/" || real == base || strings.HasPrefix(real, base+"/")
}
