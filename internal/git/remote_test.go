package git_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/git"
)

// misreadAddresses look like gitlab.acme.com's, or like a server's, and take git somewhere else or nowhere.
var misreadAddresses = []string{
	"https://evil.example#@gitlab.acme.com/acme/web/shop-api.git",
	"https://evil.example?@gitlab.acme.com/acme/web/shop-api.git",
	`https://evil.example\@gitlab.acme.com/acme/web/shop-api.git`,
	"ssh://evil.example%2Fx@gitlab.acme.com/acme/web/shop-api.git",
	"git+ssh://evil.example%2Fx@gitlab.acme.com/acme/web/shop-api.git",
	"ssh+git://evil.example%2Fx@gitlab.acme.com/acme/web/shop-api.git",
	"git://evil.example%2Fx@gitlab.acme.com/acme/web/shop-api.git",
	"[evil.example]x@gitlab.acme.com:acme/web/shop-api.git",
	"x@[evil.example]y@gitlab.acme.com:acme/web/shop-api.git",
	"ssh://[evil.example]x@gitlab.acme.com/acme/web/shop-api.git",
	"ssh://x@evil.example@gitlab.acme.com/acme/web/shop-api.git",
	"ssh://git@gitlab.acme.com%2eevil.example/acme/web/shop-api.git",
	"https://gitlab.acme.com:80a/acme/web/shop-api.git",
	"https://gitl\u0430b.acme.com/acme/web/shop-api.git",
	"https://gitlab.acme.com\x1b[2K/acme/web/shop-api.git",
	"git@gitlab.acme.com :acme/web/shop-api.git",
	"HTTPS://gitlab.acme.com/acme/web/shop-api.git",
	"svn://gitlab.acme.com/acme/web/shop-api.git",
	"ext::sh -c x gitlab.acme.com/acme/web/shop-api.git",
	"evil::gitlab.acme.com/acme/web/shop-api.git",
	"https://evil.example @gitlab.acme.com/acme/web/shop-api.git",
	"https://evil.example\t@gitlab.acme.com/acme/web/shop-api.git",
	"https://[evil.example]@gitlab.acme.com/acme/web/shop-api.git",
	"https://gitlab.acme.com:/acme/web/shop-api.git",
	"https://[gitlab.acme.com]80/acme/web/shop-api.git",
	"https://[2001:db8::1]:80a/acme/web/shop-api.git",
	":acme/web/shop-api.git",
	"https:///acme/web/shop-api.git",
	"git@:acme/web/shop-api.git",
	"ssh://git@[gitlab.acme.com/acme/web/shop-api.git",
	"git@[gitlab].acme.com:acme/web/shop-api.git",
	"ssh://git@[gitlab].acme.com/acme/web/shop-api.git",
	"https://[gitlab].acme.com/acme/web/shop-api.git",
	"ssh://git@[gitlab.acme.com:22]:33/acme/web/shop-api.git",
}

// readAddresses is each address cadre reads, with its server and the path on it.
var readAddresses = []struct{ address, host, path string }{
	{"git@gitlab.acme.com:acme/web/shop-api.git", "gitlab.acme.com", "acme/web/shop-api"},
	{"gitlab.acme.com:/acme/web/shop-api/", "gitlab.acme.com", "acme/web/shop-api"},
	{"ssh://git@GitLab.Acme.com:2222/acme/web/shop-api.git", "gitlab.acme.com", "acme/web/shop-api"},
	{"git+ssh://git@gitlab.acme.com/acme/web/shop-api.git", "gitlab.acme.com", "acme/web/shop-api"},
	{"ssh+git://git@gitlab.acme.com/acme/web/shop-api.git", "gitlab.acme.com", "acme/web/shop-api"},
	{"https://ada:token@gitlab.acme.com:8443/acme/web/shop-api.git/", "gitlab.acme.com", "acme/web/shop-api"},
	{"https://ada%40acme.com:token@gitlab.acme.com/acme/shop-api.git", "gitlab.acme.com", "acme/shop-api"},
	{"http://gitlab.acme.com/acme/shop-api", "gitlab.acme.com", "acme/shop-api"},
	{"git://gitlab.acme.com/acme/shop-api", "gitlab.acme.com", "acme/shop-api"},
	{"git@[gitlab.acme.com:2222]:acme/web/shop-api.git", "gitlab.acme.com", "acme/web/shop-api"},
	{"git@[gitlab.acme.com]:acme/web/shop-api.git", "gitlab.acme.com", "acme/web/shop-api"},
	{"https://[2001:db8::1]:8443/acme/shop-api", "2001:db8::1", "acme/shop-api"},
	{"ssh://git@[2001:db8::1]:2222/acme/shop-api", "2001:db8::1", "acme/shop-api"},
	{"git@[2001:db8::1]:acme/shop-api", "2001:db8::1", "acme/shop-api"},
	{"ssh://git@ssh.github.com:443/acme/shop-api.git", "github.com", "acme/shop-api"},
	{"ssh://git@altssh.gitlab.com:443/acme/shop-api.git", "gitlab.com", "acme/shop-api"},
	{"https://code.acme.com/git/acme/shop-api", "code.acme.com", "git/acme/shop-api"},
	{"git@gitlab_work:acme/shop-api.git", "gitlab_work", "acme/shop-api"},
	{"https://gitlab.acme.com/to/ken@acme/web/shop-api", "gitlab.acme.com", "to/ken@acme/web/shop-api"},
}

func TestParseRemote(t *testing.T) {
	for _, tc := range readAddresses {
		t.Run(tc.address, func(t *testing.T) {
			got, ok := git.ParseRemote(tc.address)
			if !ok || got.Host != tc.host || got.Path != tc.path {
				t.Errorf("ParseRemote = %q, %q, %v; want %q, %q, true", got.Host, got.Path, ok, tc.host, tc.path)
			}
		})
	}
}

func TestParseRemoteOfALocalFolder(t *testing.T) {
	for _, address := range []string{
		"/tmp/acme/shop-api.git", "../acme/shop-api", "./a:b/shop-api", "file:///tmp/acme/shop-api.git", "/tmp/what?/shop#api",
	} {
		t.Run(address, func(t *testing.T) {
			if got, ok := git.ParseRemote(address); !ok || got.Host != "" {
				t.Errorf("ParseRemote = %q, %v; want no host, true", got.Host, ok)
			}
		})
	}
}

func TestParseRemoteRefusesWhatGitReadsAnotherWay(t *testing.T) {
	for _, address := range misreadAddresses {
		t.Run(address, func(t *testing.T) {
			if got, ok := git.ParseRemote(address); ok {
				t.Errorf("ParseRemote = %q, %q, true; want false", got.Host, got.Path)
			}
		})
	}
}

// TestParseRemoteAgreesWithGit holds ParseRemote to git itself: for each address git takes to ssh, the host git names is
// the one ParseRemote reads, or ParseRemote doesn't read the address.
func TestParseRemoteAgreesWithGit(t *testing.T) {
	addresses := append([]string{}, misreadAddresses...)
	for _, tc := range readAddresses {
		addresses = append(addresses, tc.address)
	}
	compared := 0
	for _, address := range addresses {
		if strings.HasPrefix(address, "http") || strings.HasPrefix(address, "git://") || strings.HasPrefix(address, "ext::") {
			continue
		}
		t.Run(address, func(t *testing.T) {
			dialled := sshHost(t, address)
			got, ok := git.ParseRemote(address)
			if !ok {
				return
			}
			compared++
			if webName(dialled) != got.Host {
				t.Errorf("git connects to %q, and ParseRemote reads %q", dialled, got.Host)
			}
		})
	}
	if compared < 10 {
		t.Errorf("only %d addresses were compared with git", compared)
	}
}

// webName is the host git gives ssh, as ParseRemote names it.
func webName(host string) string {
	host = strings.ToLower(host)
	switch host {
	case "ssh.github.com":
		return "github.com"
	case "altssh.gitlab.com":
		return "gitlab.com"
	}
	return host
}

// sshHost is the host that git gives ssh for address, without its user. A fake ssh takes the call, so nothing leaves
// the machine.
func sshHost(t *testing.T, address string) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	fake := filepath.Join(dir, "ssh")
	// git puts the host right before the command to run, which is the last argument.
	script := "#!/bin/sh\nfor a; do before=$last; last=$a; done\nprintf '%s' \"$before\" > '" + log + "'\nexit 1\n"
	if err := os.WriteFile(fake, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "ls-remote", address)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_SSH_COMMAND="+fake, "GIT_SSH_VARIANT=ssh", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_SYSTEM="+os.DevNull)
	_ = cmd.Run() // The fake ssh always fails.
	raw, err := os.ReadFile(log)
	if err != nil {
		return ""
	}
	target := string(raw)
	return target[strings.LastIndex(target, "@")+1:]
}

// fakeSSH puts an ssh first on PATH that logs its arguments and runs answer. The log is empty while ssh hasn't run.
func fakeSSH(t *testing.T, answer string) (log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "log")
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\necho \"$*\" >> '"+log+"'\n"+answer+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// answering is what the real ssh -G prints around the server's name, which is on its hostname line.
func answering(server string) string {
	return "printf 'host typed.example\\nuser git\\nhostname " + server + "\\nport 22\\nhostkeyalias other.example\\nhostbasedauthentication no\\n'"
}

func serverOf(t *testing.T, address string) string {
	t.Helper()
	remote, ok := git.ParseRemote(address)
	if !ok {
		t.Fatalf("ParseRemote(%q) = false", address)
	}
	return remote.Server(context.Background())
}

func assertLog(t *testing.T, log, want string) {
	t.Helper()
	raw, err := os.ReadFile(log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(raw)); got != want {
		t.Errorf("ssh was asked %q, want %q", got, want)
	}
}

func TestServerIsWhatAnSSHAliasStandsFor(t *testing.T) {
	for _, tc := range []struct{ name, address, answer, server, asked string }{
		{"the scp form", "git@GitLab-Work:acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- git@GitLab-Work"},
		{"no user", "GitLab-Work:acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- GitLab-Work"},
		{"ssh", "ssh://git@GitLab-Work:2222/acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- git@GitLab-Work"},
		{"git+ssh", "git+ssh://git@GitLab-Work/acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- git@GitLab-Work"},
		{"ssh+git", "ssh+git://git@GitLab-Work/acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- git@GitLab-Work"},
		{"brackets", "git@[GitLab-Work:2222]:acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- git@GitLab-Work"},
		{"in another case", "git@work:acme/shop-api.git", "GitLab.Acme.com", "gitlab.acme.com", "-G -- git@work"},
		{"GitHub on port 443", "git@gh443:acme/shop-api.git", "ssh.github.com", "github.com", "-G -- git@gh443"},
		{"GitLab on port 443", "git@gl443:acme/shop-api.git", "altssh.gitlab.com", "gitlab.com", "-G -- git@gl443"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := fakeSSH(t, answering(tc.answer))

			if got := serverOf(t, tc.address); got != tc.server {
				t.Errorf("Server = %q, want %q", got, tc.server)
			}
			assertLog(t, log, tc.asked)
		})
	}
}

func TestServerIsTheNameTypedWhenSSHCantSay(t *testing.T) {
	for _, tc := range []struct{ name, answer string }{
		{"ssh fails", answering("gitlab.acme.com") + "\nexit 255"},
		{"no hostname line", "echo 'host gitlab.acme.com'"},
		{"an empty hostname", "echo 'hostname '"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeSSH(t, tc.answer)
			if got := serverOf(t, "git@gitlab-work:acme/shop-api.git"); got != "gitlab-work" {
				t.Errorf("Server = %q, want gitlab-work", got)
			}
		})
	}
	t.Run("ssh is missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if got := serverOf(t, "git@gitlab-work:acme/shop-api.git"); got != "gitlab-work" {
			t.Errorf("Server = %q, want gitlab-work", got)
		}
	})
}

// A host that starts with a dash is still a host to ssh, never an option.
func TestServerNeverGivesSSHAnOption(t *testing.T) {
	log := fakeSSH(t, "exit 255")
	if got := serverOf(t, "-work:acme/shop-api.git"); got != "-work" {
		t.Errorf("Server = %q, want -work", got)
	}
	assertLog(t, log, "-G -- -work")
}

func TestServerOfAWebAddressIsItsHost(t *testing.T) {
	log := fakeSSH(t, answering("gitlab.acme.com"))
	for _, address := range []string{
		"https://gitlab-work/acme/shop-api", "http://gitlab-work/acme/shop-api", "git://gitlab-work/acme/shop-api",
	} {
		if got := serverOf(t, address); got != "gitlab-work" {
			t.Errorf("Server of %s = %q, want gitlab-work", address, got)
		}
	}
	assertLog(t, log, "")
}
