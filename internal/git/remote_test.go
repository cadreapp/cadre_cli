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
	"https://[fe80::1%en0]/acme/web/shop-api.git",
	":acme/web/shop-api.git",
	"https:///acme/web/shop-api.git",
	"git@:acme/web/shop-api.git",
	"ssh://git@[gitlab.acme.com/acme/web/shop-api.git",
	"git@[gitlab].acme.com:acme/web/shop-api.git",
	"ssh://git@[gitlab].acme.com/acme/web/shop-api.git",
	"gitlab.acme.com:x/git@[evil.example]:22/acme/web/shop-api.git",
	"ssh://gitlab.acme.com/x@[evil.example]/acme/web/shop-api.git",
	"ssh://gitlab.acme.com/x%40[evil.example]/acme/web/shop-api.git",
	"ssh://gitlab.acme.com/x@%5Bevil.example]/acme/web/shop-api.git",
	"ssh://gitlab.acme.com/x%40%5bevil.example]/acme/web/shop-api.git",
	"git://gitlab.acme.com/x@[evil.example]/acme/web/shop-api.git",
	"git:@[gitlab.acme.com:22]:acme/web/shop-api.git",
	"ssh://git@gitlab.acme.com:65536/acme/web/shop-api.git",
	"https://[gitlab].acme.com/acme/web/shop-api.git",
	"ssh://git@[gitlab.acme.com:22]:33/acme/web/shop-api.git",
}

// readAddresses is each address cadre reads, with its server and the path on it.
var readAddresses = []struct{ address, host, path string }{
	{"git@gitlab.acme.com:acme/web/shop-api.git", "gitlab.acme.com", "acme/web/shop-api"},
	{"gitlab.acme.com:/acme/web/shop-api/", "gitlab.acme.com", "acme/web/shop-api"},
	{"git@gitlab.acme.com:acme/web/shop-api/.git", "gitlab.acme.com", "acme/web/shop-api"},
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
	{"git@evil.example:x/a]:/acme/shop-api.git", "evil.example", "x/a]:/acme/shop-api"},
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
	for _, tc := range []struct{ address, path string }{
		{"/tmp/acme/shop-api.git", "tmp/acme/shop-api"},
		{"/tmp/acme/shop-api/.git", "tmp/acme/shop-api"},
		{"../acme/shop-api", "../acme/shop-api"},
		{"./a:b/shop-api", "./a:b/shop-api"},
		{"file:///tmp/acme/shop-api.git", "tmp/acme/shop-api"},
		{"/tmp/what?/shop#api", "tmp/what?/shop#api"},
	} {
		t.Run(tc.address, func(t *testing.T) {
			if got, ok := git.ParseRemote(tc.address); !ok || got.Host != "" || got.Path != tc.path {
				t.Errorf("ParseRemote = %q, %q, %v; want no host, %q, true", got.Host, got.Path, ok, tc.path)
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
	for _, address := range addresses {
		if lower := strings.ToLower(address); strings.HasPrefix(lower, "http") || strings.HasPrefix(lower, "git://") {
			continue
		}
		t.Run(address, func(t *testing.T) {
			t.Parallel()
			dialled := sshHost(t, address)
			got, ok := git.ParseRemote(address)
			if !ok {
				return
			}
			if webName(dialled) != got.Host {
				t.Errorf("git connects to %q, and ParseRemote reads %q", dialled, got.Host)
			}
		})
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
	// Only ssh, so that git runs no helper that could reach the network, as git-remote-HTTPS on a disk that ignores case.
	cmd.Env = append(os.Environ(), "GIT_SSH_COMMAND='"+fake+"'", "GIT_SSH_VARIANT=ssh", "GIT_ALLOW_PROTOCOL=ssh",
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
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
	gitEnv(t)
	t.Setenv("GIT_SSH_COMMAND", "")
	t.Setenv("GIT_SSH", "")
	program, log := sshProgram(t, "ssh", answer)
	t.Setenv("PATH", filepath.Dir(program)+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

// sshProgram writes a program that logs its arguments and runs answer, in a folder whose name holds a space.
func sshProgram(t *testing.T, name, answer string) (program, log string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "a folder")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	program, log = filepath.Join(dir, name), filepath.Join(dir, "log")
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho \"$*\" >> '"+log+"'\n"+answer+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return program, log
}

// answering is what the real ssh -G prints around the server's name, which is on its hostname line.
func answering(server string) string {
	return "printf 'host typed.example\\nuser git\\nhostname " + server + "\\nport 22\\nhostkeyalias other.example\\nhostbasedauthentication no\\n'"
}

func serverOf(t *testing.T, address string) string {
	t.Helper()
	return serverIn(t, git.Checkout{Dir: t.TempDir()}, address)
}

func serverIn(t *testing.T, checkout git.Checkout, address string) string {
	t.Helper()
	remote, ok := git.ParseRemote(address)
	if !ok {
		t.Fatalf("ParseRemote(%q) = false", address)
	}
	return checkout.Server(context.Background(), remote)
}

// An alias can stand for one server to the ssh on PATH, and for another to the ssh that git is told to use.
func TestServerAsksTheSSHThatGitUses(t *testing.T) {
	const address = "git@gitlab-work:acme/shop-api.git"
	for _, tc := range []struct {
		name                     string
		command, config, program bool
		want                     string
	}{
		{"GIT_SSH_COMMAND first", true, true, true, "command.example"},
		{"then core.sshCommand", false, true, true, "config.example"},
		{"then GIT_SSH", false, false, true, "program.example"},
		{"then ssh", false, false, false, "path.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakeSSH(t, answering("path.example"))
			checkout := open(t, repo(t))
			command, asked := sshProgram(t, "command", answering("command.example"))
			config, configAsked := sshProgram(t, "config", answering("config.example"))
			program, programAsked := sshProgram(t, "program", answering("program.example"))
			if tc.command {
				t.Setenv("GIT_SSH_COMMAND", "'"+command+"' -F work")
			}
			if tc.config {
				if _, err := exec.Command("git", "-C", checkout.Dir, "config", "core.sshCommand", "'"+config+"' -F work").Output(); err != nil {
					t.Fatal(err)
				}
			}
			if tc.program {
				t.Setenv("GIT_SSH", program)
			}

			if got := serverIn(t, checkout, address); got != tc.want {
				t.Errorf("Server = %q, want %q", got, tc.want)
			}
			switch {
			case tc.command:
				assertLog(t, asked, "-F work -G -- git@gitlab-work")
			case tc.config:
				assertLog(t, configAsked, "-F work -G -- git@gitlab-work")
			case tc.program:
				assertLog(t, programAsked, "-G -- git@gitlab-work")
			}
		})
	}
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

// git runs ssh at the checkout's top level, wherever cadre was started, so a relative command is found from there.
func TestServerRunsSSHAtTheTopLevel(t *testing.T) {
	fakeSSH(t, "exit 255")
	dir := repo(t)
	program, _ := sshProgram(t, "ssh", answering("gitlab.acme.com"))
	if err := os.Rename(program, filepath.Join(dir, "myssh")); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "config", "core.sshCommand", "./myssh")
	folder := filepath.Join(dir, "apps")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}

	if got := serverIn(t, open(t, folder), "git@gitlab-work:acme/shop-api.git"); got != "gitlab.acme.com" {
		t.Errorf("Server = %q, want gitlab.acme.com", got)
	}
}

func TestServerIsWhatAnSSHAliasStandsFor(t *testing.T) {
	for _, tc := range []struct{ name, address, answer, server, asked string }{
		{"the scp form", "git@GitLab-Work:acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- git@GitLab-Work"},
		{"no user", "GitLab-Work:acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- GitLab-Work"},
		{"ssh", "ssh://git@GitLab-Work:2222/acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -p 2222 -- git@GitLab-Work"},
		{"git+ssh", "git+ssh://git@GitLab-Work/acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- git@GitLab-Work"},
		{"ssh+git", "ssh+git://git@GitLab-Work/acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -- git@GitLab-Work"},
		{"brackets", "git@[GitLab-Work:2222]:acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -p 2222 -- git@GitLab-Work"},
		{"an IPv6 address and a port", "ssh://git@[2001:db8::1]:2222/acme/shop-api.git", "gitlab.acme.com", "gitlab.acme.com", "-G -p 2222 -- git@2001:db8::1"},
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
		t.Setenv("GIT_SSH_COMMAND", "")
		t.Setenv("GIT_SSH", "")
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
