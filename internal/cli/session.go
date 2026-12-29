package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/cadreapp/cadre_cli/internal/api"
	"github.com/cadreapp/cadre_cli/internal/config"
)

// session is what a command needs once the config is loaded and a login picked, or once CADRE_API_KEY gave its key.
type session struct {
	env     Env
	asJSON  bool
	cfgPath string
	login   config.Login
	baseURL string
	client  *api.Client
	keyFrom keySource
}

// keySource is where a session's key came from.
type keySource int

const (
	keyStored  keySource = iota // a login in the config file
	keyEnv                      // CADRE_API_KEY
	keyProxied                  // CADRE_API_KEY=proxy-injected: the session sends no key, and a proxy adds it
)

// proxyInjected is the CADRE_API_KEY that sends no key, for a Claude cloud environment whose network secret adds it.
const proxyInjected = "proxy-injected"

// apiKeyBase is the domain CADRE_API_KEY's organization address is on: the built-in default server's.
var apiKeyBase = baseOf(defaultServer)

type command func(ctx context.Context, s *session, args []string) int

// runCommand checks the argument count of the named command, then runs cmd against an organization's address with
// its key: with CADRE_API_KEY set, that key at the organization org or CADRE_ORG names, reading no config; otherwise
// the login that org names or the resolver finds.
func runCommand(env Env, asJSON bool, org, name string, args []string, wantArgs int, cmd command) int {
	if len(args) != wantArgs {
		return usageError(env, name)
	}
	ctx := context.Background()
	if _, ok := envAPIKey(env); ok {
		s, err := envKeySession(env, asJSON, org)
		if err != nil {
			return failPick(env, err)
		}
		return cmd(ctx, s, args)
	}

	cfgPath, cfg, err := loadConfig(env)
	if err != nil {
		return fail(env, err)
	}

	p, err := resolve(ctx, env, &cfg, cfgPath, org)
	if err != nil {
		return failPick(env, err)
	}
	if len(cfg.Logins) > 1 {
		announce(env, p)
	}
	return cmd(ctx, newSession(env, asJSON, cfgPath, p.login), args)
}

// envAPIKey is CADRE_API_KEY, trimmed, and whether it is set: empty counts as unset.
func envAPIKey(env Env) (string, bool) {
	key := strings.TrimSpace(env.Getenv("CADRE_API_KEY"))
	return key, key != ""
}

// envKeySession talks to https://<slug>.<apiKeyBase> with CADRE_API_KEY's key, the slug named by org or CADRE_ORG.
// The key proxy-injected sends none. No organization named is a usage error.
func envKeySession(env Env, asJSON bool, org string) (*session, error) {
	key, _ := envAPIKey(env)
	slug, _, err := namedOrganization(env, org)
	switch {
	case err != nil:
		return nil, err
	case slug == "":
		return nil, apiKeyNeedsOrg()
	}
	source := keyEnv
	if key == proxyInjected {
		key, source = "", keyProxied
	}
	s := newSession(env, asJSON, "", config.Login{Organization: slug, URL: "https://" + slug + "." + apiKeyBase, APIKey: key})
	s.keyFrom = source
	return s, nil
}

// announce says on stderr which login a command uses when --org didn't name it and it isn't the only one.
func announce(env Env, p picked) {
	switch p.from {
	case fromEnv:
		fmt.Fprintf(env.Stderr, "Using %s (CADRE_ORG).\n", p.login.Organization)
	case fromRepo:
		fmt.Fprintf(env.Stderr, "Using %s: it follows %s.\n", p.login.Organization, printable(p.repo))
	}
}

func loadConfig(env Env) (string, config.Config, error) {
	cfgPath, err := config.Path(env.Getenv)
	if err != nil {
		return "", config.Config{}, err
	}
	cfg, err := config.Load(cfgPath)
	return cfgPath, cfg, err
}

// newSession talks to login's address with login's key, and to no other address.
func newSession(env Env, asJSON bool, cfgPath string, login config.Login) *session {
	return &session{
		env:     env,
		asJSON:  asJSON,
		cfgPath: cfgPath,
		login:   login,
		baseURL: strings.TrimRight(login.URL, "/"),
		client:  loginClient(env, login),
	}
}

// loginClient talks to login's address with login's key, and to no other address.
func loginClient(env Env, login config.Login) *api.Client {
	return &api.Client{
		BaseURL:   strings.TrimRight(login.URL, "/"),
		APIKey:    login.APIKey,
		UserAgent: "cadre-cli/" + env.Version,
		HTTP:      env.HTTP,
	}
}

// failPick prints why no login was picked and returns 2 for a wrong call, else 1.
func failPick(env Env, err error) int {
	fmt.Fprintln(env.Stderr, err)
	if isPick(err, pickUsage) {
		return 2
	}
	return 1
}

// progress is where status lines go: stdout, or stderr when stdout carries JSON.
func (s *session) progress() io.Writer {
	if s.asJSON {
		return s.env.Stderr
	}
	return s.env.Stdout
}

// failAPI prints a failed API call to stderr and returns exit code 1.
func (s *session) failAPI(err error) int {
	var verr *api.ValidationError
	var limited *api.RateLimitedError
	switch {
	case errors.Is(err, api.ErrUnauthorized):
		fmt.Fprintln(s.env.Stderr, s.unauthorizedLine())
	case errors.As(err, &limited):
		fmt.Fprintf(s.env.Stderr, "Too many requests to %s from this address. %s\n", s.baseURL, tryAgain(limited.RetryAfter))
	case errors.As(err, &verr):
		for _, fe := range verr.Errors {
			fmt.Fprintf(s.env.Stderr, "%s: %s\n", printable(fe.Path), printable(fe.Message))
		}
	default:
		fmt.Fprintf(s.env.Stderr, "Could not complete the request to %s: %s\n", s.baseURL, printable(err.Error()))
	}
	return 1
}

// unauthorizedLine is what a 401 means for the session's key: a stored login's key line, or which key CADRE_API_KEY
// gave and where to make a new one. Nothing of the server's answer is shown.
func (s *session) unauthorizedLine() string {
	if s.keyFrom == keyStored {
		return keyRefused(s.login.Organization)
	}
	host := hostOf(s.baseURL)
	line := fmt.Sprintf("CADRE_API_KEY is not a valid key for %s. Make a new one on https://%s/keys.", s.login.Organization, host)
	if s.keyFrom == keyProxied {
		line += fmt.Sprintf(" Check the network secret for %s.", host)
	}
	return line
}

// printable is text without control or format characters, such as an escape sequence's ESC or a bidi override, so
// text a server sent can't drive the terminal or reorder what it shows. It keeps the two joiners that emoji, Persian
// and Indic text are written with, which do neither.
func printable(text string) string {
	return withoutControls(text, joiners)
}

// printableLines is printable for a text of several lines: it keeps new lines and tabs.
func printableLines(text string) string {
	return withoutControls(text, joiners+"\n\t")
}

// joiners are the zero width non-joiner and the zero width joiner.
const joiners = "\u200c\u200d"

// withoutControls is text without control or format characters, but for those in kept.
func withoutControls(text, kept string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(kept, r) {
			return r
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, text)
}

// printStored prints a document the server stored, such as a spec, to stdout. A terminal gets it printable, with its
// new lines and tabs; a pipe or a file gets it byte for byte.
func (s *session) printStored(text string) {
	if s.env.stdoutIsTerminal() {
		text = printableLines(text)
	}
	fmt.Fprint(s.env.Stdout, text)
}

func (e Env) stdoutIsTerminal() bool {
	if e.StdoutTerminal != nil {
		return e.StdoutTerminal()
	}
	file, ok := e.Stdout.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// tryAgain says when to retry, or only that it can be retried when the server did not say.
func tryAgain(after time.Duration) string {
	if after <= 0 {
		return "Try again later."
	}
	return fmt.Sprintf("Try again in %s.", after)
}

// fail prints err to stderr and returns exit code 1. The error can hold outside text, such as what a git host said.
func fail(env Env, err error) int {
	fmt.Fprintln(env.Stderr, printableLines(err.Error()))
	return 1
}
