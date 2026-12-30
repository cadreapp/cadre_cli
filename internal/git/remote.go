package git

import (
	"cmp"
	"context"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// How long ssh may take to read its configuration, which can run commands of the person's own, and how long to wait
// after that for what those commands left running.
var sshTimeout, sshWaitDelay = 5 * time.Second, time.Second

// The schemes of an address with a server, as git takes them. git gives the ssh ones to ssh, and decodes %xx in them
// and in git's own before it reads them.
var (
	sshSchemes = []string{"ssh", "git+ssh", "ssh+git"}
	webSchemes = []string{"https", "http"}
)

// webNames are the web names of the servers that answer ssh on port 443 under another one.
var webNames = map[string]string{"ssh.github.com": "github.com", "altssh.gitlab.com": "gitlab.com"}

// Remote is the server and the path that a remote's address names.
type Remote struct {
	// Host is the server's web name, in lower case, without user, port or brackets. A local folder has none.
	Host string
	// Path is without .git or the slashes around it. It can hold a password typed in the wrong place, so it is never
	// shown.
	Path string
	// sshTarget is the user and host git gives ssh, as typed, and empty for an address git doesn't take to ssh. sshPort
	// is the port it gives with them, or empty.
	sshTarget, sshPort string
}

// ParseRemote reads address as git does. It is false for an address it can't read for sure: git, or the curl and ssh it
// runs, could connect to another server than the one it seems to name.
func ParseRemote(address string) (Remote, bool) {
	if scheme, rest, ok := strings.Cut(address, "://"); ok {
		authority, path, _ := strings.Cut(rest, "/")
		switch {
		case scheme == "file":
			return Remote{Path: repoPath(path)}, true
		case slices.Contains(sshSchemes, scheme):
			return parseServer(authority, path, true)
		case scheme == "git" && !strings.Contains(authority, "%"), slices.Contains(webSchemes, scheme):
			return parseServer(authority, path, false)
		default:
			return Remote{}, false
		}
	}
	authority, path, ok := cutSCP(address)
	switch {
	case !ok:
		return Remote{Path: repoPath(address)}, true
	case strings.HasPrefix(path, ":"): // <helper>::<address>, which git gives to a program
		return Remote{}, false
	default:
		return parseServer(authority, path, true)
	}
}

// cutSCP splits the scp form, [user@]host:path, at its first colon outside brackets. Without one before the first
// slash, the address is a local folder.
func cutSCP(address string) (authority, path string, ok bool) {
	colon := strings.Index(address, ":")
	if bracket := strings.Index(address, "]:"); bracket >= 0 && !strings.Contains(address[:bracket], "/") {
		colon = bracket + 1
	}
	if colon < 0 || strings.Contains(address[:colon], "/") {
		return "", "", false
	}
	return address[:colon], address[colon+1:], true
}

// parseServer reads the part of an address before its path, and the path.
func parseServer(authority, path string, ssh bool) (Remote, bool) {
	at := strings.LastIndex(authority, "@")
	user, server := authority[:at+1], authority[at+1:]
	host, port, ok := splitPort(server)
	switch {
	case !ok, !plain(user), strings.Count(user, "@") > 1, holdsBracket(path):
		return Remote{}, false
	case ssh && !plainForSSH(authority, user):
		return Remote{}, false
	}
	remote := Remote{Host: webName(host), Path: repoPath(path)}
	if ssh {
		remote.sshTarget, remote.sshPort = user+host, port
	}
	return remote, true
}

// repoPath is path without the slashes around it and .git, which can be the folder inside a repository too.
func repoPath(path string) string {
	return strings.TrimRight(strings.TrimSuffix(strings.Trim(path, "/"), ".git"), "/")
}

// holdsBracket reports whether path holds an opening bracket, plain or encoded. git takes the host from the first @[ it
// finds in an address, its path included, once decoded.
func holdsBracket(path string) bool {
	return strings.Contains(path, "[") || strings.Contains(strings.ToLower(path), "%5b")
}

// plainForSSH reports whether git gives ssh the host where it seems to be: git decodes an ssh address first, and a colon
// in its user can end the host early.
func plainForSSH(authority, user string) bool {
	return !strings.Contains(authority, "%") && !strings.Contains(user, ":")
}

// plain reports whether user holds nothing that makes git or curl find the host before its end: brackets, ?, #, \, a
// space or a character that doesn't print.
func plain(user string) bool {
	return !strings.ContainsAny(user, `[]?#\ `) && !strings.ContainsFunc(user, func(r rune) bool { return !unicode.IsPrint(r) })
}

// splitPort splits server into its host and its port, or none. It is false for anything but a name in ASCII or, in
// brackets, an IPv6 address. Brackets can hold a name too, with its port inside or after them.
func splitPort(server string) (host, port string, ok bool) {
	inside, bracketed := strings.CutPrefix(server, "[")
	if !bracketed {
		return splitNamePort(server)
	}
	inside, after, closed := strings.Cut(inside, "]")
	if !closed || after != "" && (after[0] != ':' || !isPort(after[1:])) {
		return "", "", false
	}
	// A zone can be any text, and only means something on one computer.
	if ip, err := netip.ParseAddr(inside); err == nil {
		return inside, strings.TrimPrefix(after, ":"), ip.Zone() == ""
	}
	return splitNamePort(inside + after)
}

func splitNamePort(server string) (host, port string, ok bool) {
	host, port, hasPort := strings.Cut(server, ":")
	named := host != "" && !strings.ContainsFunc(host, func(r rune) bool { return !hostRune(r) })
	return host, port, named && (!hasPort || isPort(port))
}

func hostRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_'
}

// isPort is false for a number past the last port, which git leaves in the host.
func isPort(text string) bool {
	_, err := strconv.ParseUint(text, 10, 16)
	return err == nil
}

// webName is host in lower case, by its web name when it answers ssh under another.
func webName(host string) string {
	host = strings.ToLower(host)
	if name, ok := webNames[host]; ok {
		return name
	}
	return host
}

// Server is the web name of the server git connects to for remote. For an address git takes to ssh, that is the one
// ssh's configuration gives for the user, host and port as typed. The host can be an alias. When ssh doesn't say, it is
// remote.Host.
func (c Checkout) Server(ctx context.Context, remote Remote) string {
	if remote.sshTarget == "" {
		return remote.Host
	}
	ctx, cancel := context.WithTimeout(ctx, sshTimeout)
	defer cancel()
	args := []string{"-G"}
	if remote.sshPort != "" {
		args = append(args, "-p", remote.sshPort)
	}
	ssh := c.sshCommand(ctx, append(args, "--", remote.sshTarget)...)
	ssh.WaitDelay = sshWaitDelay
	// ssh has answered in full when only something it started still holds its output.
	out, err := ssh.Output()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return remote.Host
	}
	for line := range strings.Lines(string(out)) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "hostname "); ok {
			return webName(name)
		}
	}
	return remote.Host
}

// sshCommand is the ssh that git runs, with args. Another configuration, as in ssh -F work, can give an alias another
// server. As in git, GIT_SSH_COMMAND comes first, then core.sshCommand, both for a shell to read, then GIT_SSH, a
// program.
func (c Checkout) sshCommand(ctx context.Context, args ...string) *exec.Cmd {
	command := os.Getenv("GIT_SSH_COMMAND")
	if command == "" {
		// Unset, git config fails, and there is none.
		command, _ = run(ctx, c.Dir, "config", "--get", "core.sshCommand")
	}
	var ssh *exec.Cmd
	if command != "" {
		ssh = exec.CommandContext(ctx, "/bin/sh", append([]string{"-c", command + ` "$@"`, command}, args...)...)
	} else {
		ssh = exec.CommandContext(ctx, cmp.Or(os.Getenv("GIT_SSH"), "ssh"), args...)
	}
	ssh.Dir = c.Dir
	return ssh
}
