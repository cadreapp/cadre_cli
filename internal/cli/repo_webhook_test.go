package cli_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/cadreapp/cadre_cli/internal/cli"
)

const (
	setWebhook     = `{"repo":"shop","platform":"webhook","name":"api","settings":{},"tracked":false,"account":null,"status_url":null,"status_url_note":null}`
	setWebhookText = "Connected shop's app api: its own deploy tells Cadre which commit it runs.\n"
	tokenNextText  = "Its PRs read Deployed from its first report. For its token and the call to add to its deploy, run cadre repo token shop --name api in your own terminal.\n"

	webhookTarget    = `{"platform":"webhook","name":"api","settings":{},"tracked":true,"account":null}`
	refusedOwnDeploy = "colette-api's own deploy releases it, then tells Cadre.\n"
)

func TestRepoSetWebhook(t *testing.T) {
	withURL := strings.Replace(setWebhook, `"status_url":null`, `"status_url":"https://api.example.com/up"`, 1)
	for _, tc := range []struct {
		name, body, want string
	}{
		{"before its first report", setWebhook, setWebhookText + tokenNextText},
		{"with a status URL", withURL, setWebhookText + "Status URL: https://api.example.com/up\n" + tokenNextText},
		{"once it reported", strings.Replace(setWebhook, `"tracked":false`, `"tracked":true`, 1),
			setWebhookText + "This changes no token. For a new one, run cadre repo token shop --name api in your own terminal.\n"},
		{"names that drive the terminal", `{"repo":"shop\u001b[2J","platform":"webhook","name":"api\nFake: line","settings":{},"tracked":true}`,
			"Connected shop [2J's app api Fake: line: its own deploy tells Cadre which commit it runs.\n" +
				"This changes no token. For a new one, run cadre repo token shop [2J --name api Fake: line in your own terminal.\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got linkRequest
			h := newHarness(t, linkServer(t, 200, tc.body, &got), colette(), nil)

			code := cli.Run([]string{"repo", "set", "shop", "--platform", "webhook", "--name", "api"}, h.deps)

			h.assertOutput(t, code, 0, tc.want, "")
		})
	}
}

func TestRepoSetWebhookSendsItsNameAndStatusURL(t *testing.T) {
	const url = "https://api.example.com/up"
	for _, tc := range []struct {
		args []string
		want map[string]any // the body, besides its empty settings
	}{
		{[]string{"--platform", "webhook"}, map[string]any{}},
		{[]string{"--platform", "webhook", "--name", "api"}, map[string]any{"name": "api"}},
		{[]string{"--platform", "webhook", "--status-url", url}, map[string]any{"status_url": url}},
		{[]string{"--platform", "webhook", "--no-status-url"}, map[string]any{"status_url": nil}},
		{[]string{"--platform", "Webhook", "--name", "api", "--status-url", url}, map[string]any{"name": "api", "status_url": url}},
	} {
		var got linkRequest
		h := newHarness(t, linkServer(t, 200, setWebhook, &got), colette(), nil)

		if code := cli.Run(append([]string{"repo", "set", "shop"}, tc.args...), h.deps); code != 0 {
			t.Fatalf("%q: code = %d, stderr %q", tc.args, code, h.errb)
		}

		if settings, ok := got.body["settings"].(map[string]any); !ok || len(settings) != 0 || len(got.body) != len(tc.want)+1 {
			t.Errorf("%q: body = %v", tc.args, got.body)
		}
		for key, want := range tc.want {
			if value, sent := got.body[key]; !sent || value != want {
				t.Errorf("%q: %s = %v (sent %v), want %v", tc.args, key, value, sent, want)
			}
		}
	}
}

// Set with no --name, the app takes the repo's name: beside another one, that adds an app, which may be a slip.
func TestRepoSetWebhookWithoutANameSaysItIsAFurtherApp(t *testing.T) {
	set := strings.Replace(setWebhook, `"name":"api"`, `"name":"shop"`, 1)
	connected := strings.ReplaceAll(setWebhookText+tokenNextText, "api", "shop")
	const fly = `{"platform":"fly","name":"worker","settings":{"app":"worker"},"tracked":true}`
	const api, shop = `{"platform":"webhook","name":"api","settings":{}}`, `{"platform":"webhook","name":"shop","settings":{}}`
	further := "shop now has 3 apps: api, shop, worker. To set another one instead, pass --name <app>.\n"
	for _, tc := range []struct {
		name, targets string
		args          []string
		want          string
	}{
		{"beside another webhook app", api + "," + shop + "," + fly, nil, connected + further},
		{"its only webhook app", shop + "," + fly, nil, connected},
		{"named", api + "," + shop + "," + fly, []string{"--name", "shop"}, connected},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var requests []linkRequest
			srv := severalAppsServer(t, set, `{"name":"shop","github_full_name":"acme/shop","targets":[`+tc.targets+`]}`, &requests)
			h := newHarness(t, srv, colette(), nil)

			code := cli.Run(append([]string{"repo", "set", "shop", "--platform", "webhook"}, tc.args...), h.deps)

			h.assertOutput(t, code, 0, tc.want, "")
		})
	}
}

func TestRepoSetWebhookJSONIsTheAnswerAsReceived(t *testing.T) {
	var got linkRequest
	h := newHarness(t, linkServer(t, 200, setWebhook, &got), colette(), nil)

	code := cli.Run([]string{"repo", "set", "shop", "--platform", "webhook", "--json"}, h.deps)

	h.assertOutput(t, code, 0, setWebhook, "")
}

// Only a webhook app is named or given a status URL with --platform.
func TestRepoSetOtherPlatformsTakeNoNameNorStatusURL(t *testing.T) {
	for _, args := range [][]string{
		{"--platform", "releases", "--name", "x"},
		{"--platform", "render", "--status-url", "https://api.example.com/up"},
		{"--platform", "render", "--no-status-url"},
		{"--platform", "webhook", "--fly-config", "fly.toml"},
		{"--platform", "webhook", "--status-url", "https://api.example.com/up", "--no-status-url"},
	} {
		var got linkRequest
		h := newHarness(t, linkServer(t, 200, setWebhook, &got), colette(), nil)

		code := cli.Run(append([]string{"repo", "set", "shop"}, args...), h.deps)

		h.assertOutput(t, code, 2, "", usageRepoSet)
		if got.calls != 0 {
			t.Errorf("%q: %d calls, want none", args, got.calls)
		}
	}
}

func TestRepoShowWebhookApps(t *testing.T) {
	body := `{"name":"shop","github_full_name":"acme/shop","targets":[
		{"platform":"webhook","name":"api","settings":{},"tracked":true,"account":null,"last_deploy":{"commit":"3c9e1f2abc","deployed_at":"2026-12-27T14:02:00Z"}},
		{"platform":"webhook","name":"web\u001b[2J\nFake: line","settings":{},"tracked":false,"account":null,"last_deploy":null,"status_url":"https://example.com/up","live":"not_checked"},
		{"platform":"render","name":"render","settings":{},"tracked":false,"account":null,"last_deploy":null}]}`
	var got linkRequest
	h := newHarness(t, linkServer(t, 200, body, &got), colette(), nil)

	code := cli.Run([]string{"repo", "show", "shop"}, h.deps)

	h.assertOutput(t, code, 0, "shop (acme/shop)\n"+
		"  Webhook  api, last deploy Dec 27 (3c9e1f2)\n"+
		"  Webhook  web [2J Fake: line, no deploy reported yet\n"+
		"  Status URL https://example.com/up: not checked yet\n"+
		"  Render   not tracked\n", "")
}

// The app's token goes with it, so the call left in its deploy would fail every deploy from then on.
func TestRepoUnsetWebhookSaysToTakeTheCallOut(t *testing.T) {
	const webhook, fly = `{"repo":"shop","platform":"webhook","name":"api"}`, `{"repo":"shop","platform":"fly","name":"api"}`
	takeOut := "Its token went with it: take its call to Cadre out of its deploy, which fails from now on.\n"
	for _, tc := range []struct {
		name, body string
		args       []string
		want       string
	}{
		{"by its name", webhook, []string{"--name", "api"}, "Removed shop's Webhook app api.\n" + takeOut},
		{"by its platform", webhook, []string{"--platform", "webhook"}, "Removed shop's Webhook app.\n" + takeOut},
		{"a Fly app", fly, []string{"--name", "api"}, "Removed shop's Fly app api.\n"},
		{"as JSON", webhook, []string{"--name", "api", "--json"}, webhook},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got linkRequest
			h := newHarness(t, linkServer(t, 200, tc.body, &got), colette(), nil)

			code := cli.Run(append([]string{"repo", "unset", "shop"}, tc.args...), h.deps)

			h.assertOutput(t, code, 0, tc.want, "")
		})
	}
}

// A webhook app deploys itself: cadre deploy says so before it looks at git, and runs nothing.
func TestDeployWebhookAppDeploysItself(t *testing.T) {
	untracked := strings.Replace(webhookTarget, `"tracked":true`, `"tracked":false`, 1)
	for _, tc := range []struct {
		name, targets string
		flags         []string
	}{
		{"alone", webhookTarget, nil},
		{"before its first report", untracked, nil},
		{"with --all", webhookTarget, []string{"--all"}},
		{"named beside a Fly app", flyTarget + "," + webhookTarget, []string{"--app", "api"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newDeployRig(t)
			r.targets = tc.targets
			r.write(r.clone, "dirty.txt", "dirty")

			r.assertRefused(r.deploy(tc.flags...), refusedOwnDeploy)
		})
	}
}

func TestDeployARepoWithAFlyAppAndAWebhookApp(t *testing.T) {
	r := newDeployRig(t)
	r.targets = flyTarget + "," + webhookTarget
	sha := r.head()

	if code := r.deploy(); code != 0 {
		t.Fatalf("code = %d, stderr %q", code, r.h.errb)
	}
	if got, want := r.flyDeploys(), []string{"deploy --app colette-api-prod --config fly.toml --image-label " + sha}; !slices.Equal(got, want) {
		t.Errorf("fly ran %q, want %q", got, want)
	}
}

// The help and the README say the same about an app that reports its own deploys.
func TestWebhookIsDocumentedInStep(t *testing.T) {
	srv, _ := helpServer(t)
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	said := func(text string) string {
		return strings.Join(strings.Fields(strings.ReplaceAll(text, "`", "")), " ")
	}

	for command, want := range map[string]string{
		"set": "--platform webhook connects an app hosted anywhere, whose own deploy tells cadre which commit it now runs. " +
			"Give it a name with --name, the repo's if left out, and a status URL if it has one. Then run cadre repo token for the token and the call its deploy makes.",
		"show":  "A webhook app that never reported says no deploy reported yet",
		"unset": "A webhook app's token goes with it, so take its call out of its deploy",
	} {
		for name, text := range map[string]string{"help": helpFor(t, srv, "help", "repo", command), "README": string(readme)} {
			if !strings.Contains(said(text), want) {
				t.Errorf("%s doesn't say %q", name, want)
			}
		}
	}
	if help, want := said(helpFor(t, srv, "help", "repo", "set")), "A webhook app takes the repo's"; !strings.Contains(help, want) {
		t.Errorf("the help's --name doesn't say %q", want)
	}
	if all := said(string(readme)); strings.Index(all, "with any other name shows as not tracked") < strings.Index(all, "--platform webhook connects") {
		t.Error("the README says any other name isn't tracked before it says what webhook is")
	}
	for name, text := range map[string]string{"help": helpFor(t, srv, "help", "deploy"), "README": string(readme)} {
		if want := "a webhook app, as its own deploy releases it"; !strings.Contains(said(text), want) {
			t.Errorf("%s doesn't say %q", name, want)
		}
	}
}
