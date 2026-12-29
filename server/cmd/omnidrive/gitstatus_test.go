package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Repositories in a share are written by whoever can write there: opening the folder must not run what their
// .git/config names. CI runs this file in Alpine too, with the git of the image (ODP_NEED_GIT=1: no skipping).

type gitEnv struct {
	t          *testing.T
	a          *apiServer
	share, dir string // the share, the repository in it
	mark       string // made by a command that ran
}

func newGitEnv(t *testing.T) *gitEnv {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil || os.Getuid() != 0 {
		if os.Getenv("ODP_NEED_GIT") != "" {
			t.Fatal("needs root and git")
		}
		t.Skip("needs root and git")
	}
	base, err := os.MkdirTemp("/tmp", "odp-git-") // t.TempDir is closed to nobody
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	os.Chmod(base, 0o755)
	e := &gitEnv{t: t, share: filepath.Join(base, "store"), mark: filepath.Join(base, "marks")}
	e.dir = filepath.Join(e.share, "repo")
	www, cfg := filepath.Join(base, "www"), filepath.Join(base, "options.json")
	for _, d := range []string{e.dir, www, e.mark} {
		os.MkdirAll(d, 0o755)
	}
	os.Chmod(e.mark, 0o777)
	os.Mkdir(filepath.Join(base, "tmp"), 0o755)
	t.Setenv("TMPDIR", filepath.Join(base, "tmp"))
	os.Symlink(e.share, filepath.Join(www, "media"))
	os.WriteFile(cfg, fmt.Appendf(nil, `{"users":[{"username":"bob","role":"admin","password":"x"}],"shares":[{"name":"media","path":%q}]}`, e.share), 0o600)
	if e.a, err = newAPIServer(apiConfig{Root: www, DataDir: filepath.Join(base, "data"), ConfigPath: cfg, RunAsRoot: true}); err != nil {
		t.Fatal(err)
	}
	e.git("init", "-q", "-b", "main")
	return e
}

func (e *gitEnv) git(args ...string) string {
	e.t.Helper()
	return e.gitIn(e.dir, args...)
}

func (e *gitEnv) gitIn(dir string, args ...string) string {
	e.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (e *gitEnv) write(files ...string) {
	e.t.Helper()
	put(e.t, e.dir, files...)
}

// commit, then change the time of every file: git has to read them again (and run the filter).
func (e *gitEnv) commit() {
	e.t.Helper()
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "x")
	filepath.Walk(e.dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil && fi.IsDir() && fi.Name() == ".git" {
			return filepath.SkipDir
		}
		if err == nil && fi.Mode().IsRegular() {
			old := time.Now().Add(-time.Hour)
			os.Chtimes(p, old, old)
		}
		return nil
	})
}

func (e *gitEnv) config(s string) {
	f, _ := os.OpenFile(filepath.Join(e.dir, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("\n" + strings.ReplaceAll(s, "MARK", e.mark+"/ran") + "\n")
	f.Close()
}

func (e *gitEnv) ran() bool {
	l, _ := os.ReadDir(e.mark)
	for _, x := range l {
		os.Remove(filepath.Join(e.mark, x.Name()))
	}
	return len(l) > 0
}

// status: branch and "name=kind" of what the folder shows.
func (e *gitEnv) status(rel string) (string, error) {
	res, err := e.a.gitStatus("bob", rel)
	if err != nil {
		return "", err
	}
	o := res["statuses"].(*omap)
	out := []string{fmt.Sprint(res["branch"])}
	for _, k := range o.keys {
		out = append(out, k+"="+fmt.Sprint(o.m[k]))
	}
	return strings.Join(out, " "), nil
}

func TestGitHostileConfig(t *testing.T) {
	for name, c := range map[string]struct{ config, attr string }{
		"clean filter":        {"[filter \"x\"]\n clean = \"touch MARK; cat\"\n", "* filter=x"},
		"process filter":      {"[filter \"x\"]\n process = \"touch MARK; exit 0\"\n required = true\n", "* filter=x"},
		"odd filter name":     {"[filter \"a=b.c d\"]\n clean = \"touch MARK; cat\"\n[filter \"y\"]\n clean = \"touch MARK; cat\"\n", "* filter=y"},
		"included config":     {"[include]\n path = ../evil\n", "* filter=x"},
		"fsmonitor":           {"[core]\n fsmonitor = \"touch MARK; false\"\n", ""},
		"conditional include": {"[includeIf \"gitdir:**\"]\n path = ../evil\n", "* filter=x"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newGitEnv(t)
			e.write("f.txt=one", "g.txt=two", "evil=[filter \"x\"]\n clean = \"touch "+e.mark+"/ran; cat\"\n")
			if c.attr != "" {
				e.write(".gitattributes=" + c.attr)
			}
			e.commit()
			e.config(c.config)
			// --no-optional-locks: else it notes in the index that the files are unchanged, and nothing is read again
			exec.Command("git", "-C", e.dir, "--no-optional-locks", "status", "--porcelain").Run()
			if !e.ran() {
				t.Fatal("the canary does not work with this git: plain git status did not run the command")
			}
			got, err := e.status("/media/repo")
			if e.ran() {
				t.Error("opening the folder ran a command of the repository")
			}
			if err != nil || got != "main" {
				t.Errorf("status %q, %v", got, err)
			}
			e.write("f.txt=other")
			if got, err := e.status("/media/repo"); err != nil || got != "main f.txt=modified" || e.ran() {
				t.Errorf("after a change: %q, %v", got, err)
			}
		})
	}
}

// A repository that lacks an object and names a server to fetch it from.
func TestGitHostileFetch(t *testing.T) {
	for _, kind := range []string{"http", "ext", "ssh"} {
		t.Run(kind, func(t *testing.T) {
			e := newGitEnv(t)
			e.write("f.txt=one")
			e.commit()
			tree := e.git("rev-parse", "HEAD^{tree}")
			os.Remove(filepath.Join(e.dir, ".git", "index")) // status has to read the tree
			os.Remove(filepath.Join(e.dir, ".git/objects", tree[:2], tree[2:]))
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			go func() {
				for {
					c, err := l.Accept()
					if err != nil {
						return
					}
					os.WriteFile(e.mark+"/connected", nil, 0o644)
					c.Close()
				}
			}()
			url := map[string]string{"http": "http://" + l.Addr().String() + "/x", "ext": "ext::sh -c touch% MARK", "ssh": "ssh://h/x"}[kind]
			e.config("[core]\n repositoryformatversion = 1\n sshCommand = \"touch MARK;\"\n[extensions]\n partialClone = o\n[protocol]\n allow = always\n" +
				"[protocol \"ext\"]\n allow = always\n[remote \"o\"]\n promisor = true\n partialclonefilter = blob:none\n url = " + url)
			cmd := exec.Command("git", "-C", e.dir, "--no-optional-locks", "status", "--porcelain")
			cmd.Run()
			if !e.ran() {
				t.Log("note: plain git status did not reach out with this git")
				if kind == "ext" {
					t.Error("canary does not work")
				}
			}
			e.status("/media/repo")
			time.Sleep(100 * time.Millisecond)
			if e.ran() {
				t.Error("opening the folder reached out")
			}
		})
	}
}

// A repository may not show names of one outside its share.
func TestGitOutsideShare(t *testing.T) {
	for _, kind := range []string{"git file", "git link", "index link", "work tree"} {
		t.Run(kind, func(t *testing.T) {
			e := newGitEnv(t)
			secret := filepath.Join(filepath.Dir(e.share), "private")
			put(t, secret, "topsecret.txt=1")
			e.gitIn(secret, "init", "-q", "-b", "hidden-branch")
			e.gitIn(secret, "add", "-A")
			e.gitIn(secret, "commit", "-q", "-m", "x")
			e.write("f.txt=one", "same=1") // same: the object the private index names is here too
			e.commit()
			g := filepath.Join(e.dir, ".git")
			switch kind {
			case "git file":
				os.RemoveAll(g)
				os.WriteFile(g, []byte("gitdir: "+secret+"/.git\n"), 0o644)
			case "git link":
				os.RemoveAll(g)
				os.Symlink(secret+"/.git", g)
			case "index link":
				os.Remove(g + "/index")
				os.Symlink(secret+"/.git/index", g+"/index")
			case "work tree":
				e.config("[core]\n worktree = " + secret)
			}
			if got, _ := e.status("/media/repo"); strings.Contains(got, "secret") || strings.Contains(got, "hidden") {
				t.Errorf("shows %q", got)
			}
		})
	}
}

// Nothing a repository holds keeps the request waiting.
func TestGitHang(t *testing.T) {
	e := newGitEnv(t)
	e.write("f.txt=one", ".gitattributes=* filter=x")
	e.commit()
	e.config("[filter \"x\"]\n clean = sleep 40\n")
	start := time.Now()
	e.status("/media/repo")
	if d := time.Since(start); d > 15*time.Second {
		t.Errorf("took %v", d)
	}
}

// A named pipe where git expects a file: git waits for a writer until it is stopped.
func TestGitPipe(t *testing.T) {
	e := newGitEnv(t)
	e.write("f.txt=one")
	e.commit()
	syscall.Mkfifo(filepath.Join(e.dir, ".gitignore"), 0o644)
	start := time.Now()
	e.status("/media/repo")
	if d := time.Since(start); d > 15*time.Second {
		t.Errorf("took %v", d)
	}
	if l, _ := filepath.Glob(filepath.Join(os.TempDir(), "odp-git-*", "refs")); len(l) != 0 {
		t.Errorf("left behind: %v", l)
	}
}

// What gitOut starts ends with it, also what git started itself.
func TestGitTimeoutEndsChildren(t *testing.T) {
	newGitEnv(t)
	long := fmt.Sprintf("47.%d", os.Getpid()) // not the one of a test running next to this
	start := time.Now()
	if _, err := gitOut(nil, []string{"-c", "alias.x=!sleep " + long, "x"}, 300*time.Millisecond); err == nil || time.Since(start) > 5*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
	time.Sleep(100 * time.Millisecond)
	l, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, p := range l {
		if b, _ := os.ReadFile(p); string(b) == "sleep\x00"+long+"\x00" {
			t.Errorf("still running: %q", b)
		}
	}
}

// Ordinary repositories show what plain git shows.
func TestGitOrdinary(t *testing.T) {
	check := func(e *gitEnv, rel, want string) {
		e.t.Helper()
		if got, err := e.status("/media/" + rel); err != nil || got != want {
			e.t.Errorf("%s: %q, %v; want %q", rel, got, err, want)
		}
	}
	t.Run("changes", func(t *testing.T) {
		e := newGitEnv(t)
		e.write("a b.txt=1", "keep=1", "gone=1", "mv=some longer content\n", "sub/x=1", "sub/deep/y=1", ".gitignore=*.log\n")
		os.Symlink("keep", filepath.Join(e.dir, "l"))
		e.commit()
		check(e, "repo", "main")
		e.write("a b.txt=2", "new.txt=1", "x.log=1", "private.txt=1", "sub/deep/y=2", "sub/z=1", ".git/info/exclude=private.txt\n")
		os.Remove(filepath.Join(e.dir, "gone"))
		e.git("mv", "mv", "moved")
		check(e, "repo", "main a b.txt=modified gone=modified moved=modified sub=modified new.txt=added")
		check(e, "repo/sub", "main deep=modified z=added")
		check(e, "repo/sub/deep/y", "main y=modified") // a file: its folder
		e.git("gc", "-q")
		check(e, "repo/sub", "main deep=modified z=added")
		e.git("checkout", "-q", "--detach")
		check(e, "repo/sub", "HEAD deep=modified z=added")
	})
	t.Run("settings", func(t *testing.T) {
		e := newGitEnv(t)
		e.config("[core]\n autocrlf = true\n filemode = false\n")
		e.write("t.txt=a\r\nb\r\n", "run=1", "k=1")
		e.commit() // stored with LF
		os.Chmod(filepath.Join(e.dir, "run"), 0o755)
		check(e, "repo", "main")
		e.config("[core]\n autocrlf = false\n filemode\n")
		check(e, "repo", "main run=modified t.txt=modified")
	})
	t.Run("sha256", func(t *testing.T) {
		e := newGitEnv(t)
		os.Rename(filepath.Join(e.dir, ".git"), filepath.Join(e.share, "unused"))
		e.git("init", "-q", "-b", "main", "--object-format=sha256")
		e.write("a=1", "b=1")
		e.commit()
		e.write("a=2")
		check(e, "repo", "main a=modified")
	})
	t.Run("work tree and submodule", func(t *testing.T) {
		e := newGitEnv(t)
		e.write("a=1", "b=1")
		e.commit()
		e.git("worktree", "add", "-q", "-b", "side", "../side")
		put(t, e.share, "side/a=2")
		check(e, "side", "side a=modified")
		check(e, "repo", "main")
		sup := filepath.Join(e.share, "super")
		os.Mkdir(sup, 0o755)
		e.gitIn(sup, "init", "-q", "-b", "main")
		e.gitIn(sup, "-c", "protocol.file.allow=always", "submodule", "add", "-q", e.dir, "mod")
		e.gitIn(sup, "commit", "-q", "-m", "x")
		put(t, e.share, "super/mod/b=2")
		check(e, "super/mod", "main b=modified")
		check(e, "super", "main")
	})
	t.Run("no repository", func(t *testing.T) {
		e := newGitEnv(t)
		if got, err := e.status("/media"); err == nil {
			t.Errorf("%q", got)
		}
	})
}

// Names git would quote: Vietnamese, spaces, quotes, line breaks, " -> "; one that is not UTF-8 hides no other.
func TestGitNames(t *testing.T) {
	e := newGitEnv(t)
	names := []string{"Tài liệu.txt", "a \"b\".txt", "two\nlines", "x -> y", " lead", "ảnh/Đà Nẵng.jpg"}
	for i, n := range names {
		e.write(n + "=" + fmt.Sprint(i))
	}
	e.write("đổi tên=some longer content of this file\n")
	e.commit()
	for _, n := range names {
		e.write(n + "=changed")
	}
	e.write("mới.txt=1", "bad\xff.txt=1")
	e.git("mv", "đổi tên", "đã đổi")
	res, err := e.a.gitStatus("bob", "/media/repo")
	if err != nil {
		t.Fatal(err)
	}
	got := res["statuses"].(*omap).m
	want := map[string]string{"Tài liệu.txt": "modified", "a \"b\".txt": "modified", "two\nlines": "modified", "x -> y": "modified",
		" lead": "modified", "ảnh": "modified", "mới.txt": "added", "đã đổi": "modified"}
	for n, k := range want {
		if got[n] != k {
			t.Errorf("%q: %v, want %s", n, got[n], k)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d names, want %d: %v", len(got), len(want), got)
	}
	if got, err := e.status("/media/repo/ảnh"); err != nil || got != "main Đà Nẵng.jpg=modified" {
		t.Errorf("%q, %v", got, err)
	}
}

// Objects of a repository outside the share are not used, even when the attacker knows a commit of it.
func TestGitObjectsOutsideShare(t *testing.T) {
	for _, kind := range []string{"alternates", "relative alternates", "alternates of alternates", "alternates link", "pack link", "folder links"} {
		t.Run(kind, func(t *testing.T) {
			e := newGitEnv(t)
			secret := filepath.Join(filepath.Dir(e.share), "private")
			put(t, secret, "topsecret.txt=1")
			e.gitIn(secret, "init", "-q", "-b", "main")
			e.gitIn(secret, "add", "-A")
			e.gitIn(secret, "commit", "-q", "-m", "x")
			commit := e.gitIn(secret, "rev-parse", "HEAD")
			e.write("f.txt=one")
			obj, sobj := filepath.Join(e.dir, ".git/objects"), secret+"/.git/objects"
			alt := filepath.Join(obj, "info/alternates")
			switch kind {
			case "alternates":
				os.WriteFile(alt, []byte("# x\n"+sobj+"\n"), 0o644)
			case "relative alternates":
				os.WriteFile(alt, []byte("../../../../private/.git/objects\n"), 0o644)
			case "alternates of alternates":
				put(t, e.share, "mid/info/alternates="+sobj+"\n")
				os.WriteFile(alt, []byte(e.share+"/mid\n"), 0o644)
			case "alternates link":
				os.WriteFile(filepath.Join(filepath.Dir(e.share), "list"), []byte(sobj+"\n"), 0o644)
				os.Symlink(filepath.Join(filepath.Dir(e.share), "list"), alt)
			case "pack link":
				e.gitIn(secret, "gc", "-q")
				os.Remove(obj + "/pack")
				os.Symlink(sobj+"/pack", obj+"/pack")
			case "folder links":
				l, _ := os.ReadDir(sobj)
				for _, d := range l {
					os.Symlink(sobj+"/"+d.Name(), obj+"/"+d.Name())
				}
			}
			os.WriteFile(filepath.Join(e.dir, ".git/HEAD"), []byte(commit+"\n"), 0o644)
			if out, _ := exec.Command("git", "-c", "safe.directory=*", "-C", e.dir, "--no-optional-locks", "status", "--porcelain").Output(); !strings.Contains(string(out), "topsecret") {
				t.Fatalf("the trick does not work with plain git: %q", out)
			}
			if got, err := e.status("/media/repo"); err == nil {
				t.Errorf("shows %q", got)
			}
		})
	}
	t.Run("inside the share", func(t *testing.T) { // git clone --shared
		e := newGitEnv(t)
		e.write("f.txt=one")
		e.commit()
		e.gitIn(e.share, "clone", "-q", "--shared", e.dir, "copy")
		put(t, e.share, "copy/f.txt=other")
		if got, err := e.status("/media/copy"); err != nil || got != "main f.txt=modified" {
			t.Errorf("%q, %v", got, err)
		}
	})
}

// config and info/exclude: only plain files of reasonable size inside the share, and nothing waits for them.
func TestGitOddFiles(t *testing.T) {
	for _, kind := range []string{"exclude outside", "exclude pipe", "exclude huge", "config outside", "config huge"} {
		t.Run(kind, func(t *testing.T) {
			e := newGitEnv(t)
			e.write("f.txt=one")
			e.commit()
			file := filepath.Join(e.dir, ".git/info/exclude")
			if strings.HasPrefix(kind, "config") {
				file = filepath.Join(e.dir, ".git/config")
			}
			old, _ := os.ReadFile(file)
			outside := filepath.Join(filepath.Dir(e.share), "outside")
			os.WriteFile(outside, old, 0o644)
			os.Remove(file)
			switch strings.Fields(kind)[1] {
			case "outside":
				os.Symlink(outside, file)
			case "pipe":
				syscall.Mkfifo(file, 0o644)
			case "huge":
				os.WriteFile(file, append(old, []byte(strings.Repeat("# filling\n", 200000))...), 0o644)
			}
			start := time.Now()
			if got, err := e.status("/media/repo"); err == nil {
				t.Errorf("used: %q", got)
			}
			if d := time.Since(start); d > 2*time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
	t.Run("link inside", func(t *testing.T) {
		e := newGitEnv(t)
		e.write("f.txt=one", "rules=*.tmp\n")
		e.commit()
		file := filepath.Join(e.dir, ".git/info/exclude")
		os.Remove(file)
		os.Symlink("../../rules", file)
		e.write("x.tmp=1", "y=1")
		if got, err := e.status("/media/repo"); err != nil || got != "main y=added" {
			t.Errorf("%q, %v", got, err)
		}
	})
}

// No attributes or settings of the machine or of a home folder anybody can write to (/tmp).
func TestGitNoOutsideSettings(t *testing.T) {
	newGitEnv(t)
	if got, err := gitOut(nil, []string{"var", "GIT_ATTR_GLOBAL"}, time.Second); strings.TrimSpace(got) != "/dev/null" {
		t.Errorf("attributes of the user: %q, %v", got, err)
	}
	for _, v := range []string{"GIT_ATTR_SYSTEM", "GIT_CONFIG_SYSTEM"} {
		if got, _ := gitOut(nil, []string{"var", v}, time.Second); strings.TrimSpace(got) != "" {
			t.Errorf("%s: %q", v, got)
		}
	}
}
