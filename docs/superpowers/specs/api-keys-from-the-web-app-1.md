# API keys from the web app 1: Make a key on the Keys page and use it from CI or a Claude cloud session

> Tracked in Cadre as `api-keys-from-the-web-app/1`. Implement it with the `cadre:cadre` skill ("start milestone api-keys-from-the-web-app/1"), which plans it and links its pull request to the milestone.

Today the only way to get an API key is `cadre login`, which opens a browser on the same computer and stores the key in that computer's config. That fits a laptop, not CI and not a Claude cloud session: each cloud session starts on a fresh machine, so a key stored there is gone at the next session, and every session would need a new login. This feature lets a person make a key on the Keys page, copy it once, and give it to CI or to a Claude cloud environment. The cadre CLI and plain HTTP requests both use it.

The screens are on the "Cadre" canvas (https://claude.ai/artifact/CNhthAfLjM5ZcuJypBzdhG), page Keys (https://claude.ai/artifact/CNhthAfLjM5ZcuJypBzdhG#page-7cb6285ad459):

- A, chosen by David on 2026-12-13: `proposal-keys-a-form-*` (the form) and `proposal-keys-a-made-*` (the key, shown once) at 1440, 1024 and 390 (https://claude.ai/artifact/CNhthAfLjM5ZcuJypBzdhG#artboard-e0c3e923fed1). B and C were not picked.
- The Review page's Keys row holds the final states: `review-keys-list-*`, `review-keys-new-key-*`, `review-keys-made-*`.

In the copy below, `{host}` is the organization's own host, taken from its URL (`colette.usecadre.app`), never a literal domain.

## The Keys page

- The meta line under the heading reads: "Keys sign the cadre CLI in to {organization} as you. cadre login makes one on each computer; make one here for CI, a script or a Claude cloud session. Keys expire a year after they're made."
- A **New key** button (secondary) sits at the right of the heading block. While the card is open it stays in the DOM, hidden (the `hidden` attribute, which Tailwind's base styles enforce over the button's own display; not `:if`), so focus can go back to it.
- **The form card**, between the heading and the list: heading "New key", the line "For CI, a script or a Claude cloud session. On a computer you use, run `cadre login --org {slug}` instead: it stores the key for you.", a **Name** field (monospace, no autocomplete or spellcheck) with the hint "Where the key will be used. The list shows it, so you know which key to revoke.", then **Cancel** (quiet) and **Make key** (primary). The field takes the focus when the card opens; Cancel closes the card and focuses New key. Enter in the field makes the key.
- **The name** is trimmed, required ("Give the key a name."), at most 80 characters ("A name has at most 80 characters.") and holds no control or format characters ("A name can't hold control characters."). Two keys may share a name. A refused name keeps the card open, shows the message under the field and focuses it.
- **The key card**: once made, the same card turns into "Your key for {name}", and its heading takes the focus. Then "Copy it now. Cadre keeps no copy, so this is the only time it's shown.", the key in a code block with a Copy button (the shared `codeblock`), then a facts list (`facts_list`, wide) labelled "Where to put it":
  - **In CI**: "The secret `CADRE_API_KEY`, set to the key, and the variable `CADRE_ORG={slug}`."
  - **In a Claude cloud environment**: "A network secret for `{host}`, header `Authorization`, with the value below. Then the variables `CADRE_API_KEY=proxy-injected` and `CADRE_ORG={slug}`, and `{host}` in its allowed domains. Anyone who can use that environment acts as you."

  then a second code block holding `Bearer <key>`, its Copy button labelled "Copy the network secret's value", and the line "Anyone holding it acts as you in {organization} until it's revoked or expires on {date}." **Done** (secondary) closes the card and focuses New key. The new key is already in the list, newest first, with its name, Made, Expires, Valid and Revoke, as every key.
- **The key never reaches a log.** A crashing LiveView logs its assigns, so the plaintext is held in assigns only inside a zero-arity function (rendered by calling it), never as a bare string; the created record is not kept: the list is read again with `load_keys`. A make event while a key is showing is ignored. The key never goes in a flash, a URL, a log or the database; only its hash is stored, as for `cadre login`.
- **Losing the card.** Done, leaving the page, reloading, a reconnect or a deploy drops the key for good: the page comes back with the list, and the key is already in it, so the person revokes it and makes another. This is said nowhere on the page (my call): the card's "the only time it's shown" covers it.
- A failed copy stays silent, as on Setup today (my call: the key is selectable text).
- The empty state's line becomes: "No keys yet. Run `cadre login --org {slug}` in a terminal, or make one with New key." (my call; not drawn).

## Copy that assumed every key came from cadre login

- **Revoke** works on web-made keys as on any other. Its dialog text becomes "Whatever uses the key for {name} stops working until it gets a new one. This can't be undone." (and for an unnamed key, "Whatever uses it stops working until it gets a new one. This can't be undone."), since the page can't tell a computer's key from a CI key.
- **Setup** ("Your Claude Code"): "Each cadre login makes an API key: you have N, from {computers}." becomes "You have N API keys: {names}." with the names part kept only when every key has one, as today. Its Done chip still turns on with any valid key, web-made ones included (accepted: a valid key means the CLI can sign in).
- **Privacy page**: "the name of the computer each was issued to" becomes "the name each was given: the computer it was issued to, or the name you typed". David is the only user, so no notice is due (2026-12-11).

## Data and rules

- `Cadre.Accounts.ApiKey` gains an action `:make`: `accept [:name]`, `change relate_actor(:user)`, `expires_at` set in a change to now plus `ApiKey.lifetime_in_days/0` (365, so `made_at` stays derivable), the name rules above as validations, and the same `GenerateApiKey` change `cadre login` uses. Its policy: `policy action(:make)` authorizes with `Cadre.Organizations.Checks.ActorIsMember`, so a person makes keys only for themself, only in an organization they belong to. The primary `:create` keeps no policy and stays reachable only through `authorize?: false`, as today. Exposed as `Accounts.make_api_key(name, actor:, tenant:)`, returning the record with its plaintext in `__metadata__.plaintext_api_key`. No new column, no migration.
- Tests cover: a non-member tenant is refused, a forged `user_id` is not accepted, a name over 80 characters or with a control character is refused, and the plaintext matches the stored hash.
- No cap on how many keys a person makes: rows are tiny and lookup is by the unique hash. Revisit with open sign-ups.

## The CLI

- **`CADRE_API_KEY`.** Trimmed; empty means unset. When it is set, `runCommand` skips `loadConfig` and `resolve`: the stored logins and `cfg.Server` are never read or written for that run. The organization comes from `--org`, else `CADRE_ORG`, checked with `shapedSlug`; with neither, the command refuses: "CADRE_API_KEY needs CADRE_ORG or --org to say which organization." The address is `https://{slug}.{base}`, where `{base}` is the built-in default server's base domain (`usecadre.app`); nothing else can change it.
- **Where the key goes.** It is attached only to requests to that address, through that session's client. `login`, `logout`, `orgs`, `migrate` and `followers` never see it. The client follows no redirects, as today.
- **`CADRE_API_KEY=proxy-injected`.** The client gets an empty key, and the API client already sends no `Authorization` header for an empty key: a Claude cloud environment's network secret adds it on the way out, so the key never enters the session. This matches the `proxy-injected` placeholder Claude cloud sessions use for `GH_TOKEN`.
- **A refused key.** A 401 under `CADRE_API_KEY` prints "CADRE_API_KEY is not a valid key for {slug}. Make a new one on https://{host}/keys." Under `proxy-injected` it adds: "Check the network secret for {host}." The CLI shows nothing of the server's 401 body: its shape is being changed so it no longer names the key's organization (separate fix, 2026-12-13).
- **`whoami`** reports the account as today; its text adds "(CADRE_API_KEY)" when the key came from the environment. Its JSON is unchanged.
- **`login`** run while `CADRE_API_KEY` is set signs in as today, then adds: "CADRE_API_KEY is set, so other commands use it, not this login." `logout` and `orgs` keep working on stored logins. `cadre help` documents `CADRE_API_KEY` beside `CADRE_ORG`. The key is never printed.

## The cadre skill

- **Install or update the CLI**: the minimum version becomes the release that reads `CADRE_API_KEY`. When `gh release download` or `cadre upgrade` fails, fall back to `curl -fsSL https://github.com/cadreapp/cadre_cli/releases/latest/download/cadre_$(uname -s)_$(uname -m).tar.gz | tar -xz -C ~/.local/bin cadre`, since a Claude cloud session's GitHub proxy serves only the repos attached to the session. cadre_cli is public, so the plain download works.
- **Sign in**: `cadre whoami` succeeds under `CADRE_API_KEY`. When it prints the `CADRE_API_KEY is not a valid key…` line, tell the person and stop: never run `cadre login` in its place. "the person never types or copies one" becomes "`cadre login` stores the key itself; a key made on the Keys page goes in CI or a Claude cloud environment, never in the chat."

## Before the CLI pull request merges

A key sent with its header to its own organization's address answers 200 (David, 2026-12-13). David still checks, in a Claude cloud session, the two things the cloud design relies on. The environment has Limited network access with `colette.usecadre.app` in its allowed domains, and a network secret for `colette.usecadre.app`, header `Authorization`, value `Bearer` and an existing key (one from `cadre login`, in the CLI's config). In that session:

1. `curl -s -o /dev/null -w '%{http_code}\n' https://colette.usecadre.app/api/me` prints 200: the proxy adds the header to a request that has none.
2. `curl -fsSL https://github.com/cadreapp/cadre_cli/releases/latest/download/cadre_Linux_x86_64.tar.gz | tar -tz` lists `cadre`: the release download passes Limited access.

A 401 on the first means the cloud design changes before the CLI part merges.

## The increment

- **Delivers:** a person clicks New key, names it, copies the key once, and puts it in CI secrets or a Claude cloud environment's network secret; the cadre CLI and HTTP requests then act as them in the organization.
- **Deployable alone:** the CLI and the skill only add a way in (`CADRE_API_KEY`, a curl fallback): with it unset they behave exactly as today. The server adds an action, a button and copy; the API, its keys and `cadre login` keys are unchanged, so older CLIs keep working. No migration.
- **Consumers:** cadre_cli first (a release), so neither the skill nor the Keys page points at a variable no released CLI reads; cadre_marketplace next (the cadre plugin, whose minimum version is that release); cadre last.
- **Code files:** 11 — cadre_cli: `internal/cli/session.go`, `internal/cli/pick.go`, `internal/cli/whoami.go`, `internal/cli/login.go`, `internal/cli/help_commands.go`; cadre_marketplace: `plugins/cadre/skills/cadre/SKILL.md`; cadre: `lib/cadre/accounts/api_key.ex`, `lib/cadre/accounts.ex`, `lib/cadre_web/live/api_keys_live.ex`, `lib/cadre_web/live/setup_live.ex`, plus the privacy page's copy line.
