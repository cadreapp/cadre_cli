package cli

var jsonFlag = helpRow{"--json", "Print the server's answer as JSON"}

var globalFlags = []helpRow{
	{"--json", "Print the answer as JSON, for scripts and Claude Code"},
	{"--org <slug>", "Use this organization, over CADRE_ORG and the folder"},
	{"-h, --help", "Show help for any command"},
}

// environmentVars are the variables cadre reads, in the overview's Environment part.
var environmentVars = []helpRow{
	{"CADRE_ORG", "The organization to use when --org names none"},
	{"CADRE_API_KEY", "A key from the Keys page, used with --org or CADRE_ORG"},
	{"CADRE_CONFIG_DIR", "Where the config folder is, as GH_CONFIG_DIR for gh"},
}

var helpGroups = []groupHelp{
	{"project", "Register, change and archive projects, and claim milestones"},
	{"spec", "Read and write milestone specs"},
	{"pr", "Link pull requests to milestones"},
	{"skills", "Record the skills a milestone's agents use"},
	{"repo", "Say where repos deploy, and make the tokens apps report with"},
	{"fly", "Connect Fly orgs, so cadre can read their apps' deploys"},
	{"fly org", "Connect Fly orgs, so cadre can read their apps' deploys"},
	{"vercel", "Connect Vercel teams, so cadre can read their apps' deploys"},
	{"vercel team", "Connect Vercel teams, so cadre can read their apps' deploys"},
	{"app-store", "Connect App Store Connect keys, so cadre can read an app's public build"},
	{"app-store key", "Connect App Store Connect keys, so cadre can read an app's public build"},
	{"google-play", "Connect Google Play service accounts, so cadre can read an app's public build"},
	{"google-play account", "Connect Google Play service accounts, so cadre can read an app's public build"},
}

// helpSections is every command, in the overview's order.
var helpSections = []helpSection{
	{
		title: "Start here",
		commands: []commandHelp{
			{
				name:    "login",
				summary: "Sign in to an organization from your browser",
				forms:   []string{"[--org <slug>]"},
				about: `Opens the approval page on https://www.usecadre.app, or on the server your
config file stores. Once you approve, cadre adds that organization's login
and a personal API key to ~/.config/cadre/config.json. --org names the
organization to sign in to; without it, the browser asks. Run it again to sign
in to another organization. The key is named after this computer, as Cadre's
Keys page lists it.`,
				flags: []helpRow{
					{"--org <slug>", "The organization to sign in to; without it, the browser asks"},
					{"--json", "Print the email, URL and organization as JSON"},
				},
				examples: []string{"cadre login", "cadre login --org colette"},
			},
			{
				name:    "whoami",
				summary: "Show the organization and account you're using",
				about: `With CADRE_API_KEY set, every command but login, logout and orgs uses that
key, one made on Cadre's Keys page for CI or a Claude cloud session, at
https://<org>.usecadre.app, the organization named by --org or CADRE_ORG, and
reads no stored login; whoami's text then ends with (CADRE_API_KEY).
CADRE_API_KEY=proxy-injected sends no key, for a Claude cloud environment whose
network secret adds it.`,
				flags: []helpRow{{"--json", "Print the email, URL and organization as JSON"}},
			},
			{
				name:    "orgs",
				summary: "List the organizations you're signed in to",
				about: `Prints one line per login, in organization order: the organization, its server
and the email you signed in as. (this folder) marks the login a command run
here would use. It needs no sign-in.`,
				flags: []helpRow{{"--json", "Print the logins as JSON"}},
			},
			{
				name:    "logout",
				summary: "Remove one login from this computer",
				forms:   []string{"[--org <slug>]"},
				about: `Removes one organization's login from ~/.config/cadre/config.json: the one
--org or CADRE_ORG names, else the one a command run here would use. To find
that one, it may ask each login's server whether its organization follows this
folder's repo. Without --org, a login an older cadre saved that can't be updated
is removed instead. It doesn't revoke the key: the key stays on the
organization's Keys page until it is revoked or expires.`,
			},
			{
				name:    "status",
				summary: "Show what can deploy now and what is next",
				forms:   []string{"[<project>]"},
				about: `Prints what can deploy now and each active project's current milestone and
next step. With a project, prints its owner and its milestones, each with its
state, its owner when it isn't the project's, its PRs in deploy order and its
next step. Both say when a project's design isn't validated.`,
				flags:    []helpRow{{"--json", "Print the server's answer as JSON"}},
				examples: []string{"cadre status", "cadre status wish-reminders"},
			},
		},
	},
	{
		title: "Projects",
		commands: []commandHelp{
			{
				name:    "project create",
				summary: "Register a project and its milestones from JSON",
				forms:   []string{"<file>"},
				about: `Each milestone's repos are its deploy order, and its spec is markdown. Only
name, slug, end_goal and each milestone's title and repos are required.
home_repo is the project's home, one of its milestones' repos. Left out, it
is the first milestone's first repo.

  {
    "name": "Wish reminders",
    "slug": "wish-reminders",
    "end_goal": "Members never miss a wish that is about to expire.",
    "home_repo": "shop-api",
    "milestones": [
      {
        "title": "Members get a reminder before a wish expires",
        "repos": ["shop-api", "shop-mobile"],
        "spec": "# Members get a reminder\n\n...",
        "design_url": "https://claude.ai/artifact/...#page-..."
      }
    ],
    "canvas_url": "https://claude.ai/artifact/..."
  }`,
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre project create project.json"},
			},
			{
				name:    "project pull",
				summary: "Print a project as the JSON project update takes",
				forms:   []string{"<slug> [-o <file>]"},
				about: `The file has the version and milestone numbers that update needs. On a
terminal, characters that could drive it are left out.`,
				flags: []helpRow{
					{"-o <file>", "Write the file to <file> instead of printing it"},
					jsonFlag,
				},
				examples: []string{"cadre project pull wish-reminders -o project.json"},
			},
			{
				name:    "project update",
				summary: "Apply a pulled and edited project file",
				forms:   []string{"<file>"},
				about: `Sends the file, unchanged, to the project named by its slug, and prints the new
version and the project's page. A milestone left out of the file is archived.
Refused when someone updated the project since you pulled it, or when it is
archived.`,
				flags: []helpRow{jsonFlag},
				examples: []string{
					"cadre project pull wish-reminders -o project.json",
					"cadre project update project.json",
				},
			},
			{
				name:     "project archive",
				summary:  "Hide a project from the Overview",
				forms:    []string{"<slug>"},
				about:    "Its page still opens. cadre project unarchive brings it back.",
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre project archive wish-reminders"},
			},
			{
				name:     "project unarchive",
				summary:  "Bring an archived project back",
				forms:    []string{"<slug>"},
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre project unarchive wish-reminders"},
			},
			{
				name:    "project claim",
				summary: "Make a milestone yours as you start it",
				forms:   []string{"<slug> --milestone <n> [--anyway]"},
				about: `The milestone becomes yours, and so does the project when nobody owns it. When
someone else owns the milestone, nothing is taken from them: cadre says who it
is and since when (UTC). --anyway takes it over, unless it is under way or done:
it then stays theirs, and one under way you can build together. Claiming a done
milestone changes nothing.`,
				flags: []helpRow{
					{"--milestone <n>", "The milestone's number"},
					{"--anyway", "Take it over from someone who hasn't started it"},
					jsonFlag,
				},
				examples: []string{
					"cadre project claim wish-reminders --milestone 2",
					"cadre project claim wish-reminders --milestone 2 --anyway",
				},
			},
		},
	},
	{
		title: "Milestone specs",
		commands: []commandHelp{
			{
				name:    "spec pull",
				summary: "Print the newest version of a milestone's spec",
				forms:   []string{"<project>/<n> [-o <file>]"},
				about: `<project>/<n> is a project's slug and a milestone number, such as
wish-reminders/2. The spec comes exactly as stored; on a terminal, characters
that could drive it are left out.`,
				flags: []helpRow{
					{"-o <file>", "Write the spec to <file> instead of printing it"},
					{"--json", "Print the answer as JSON, with the version --base takes"},
				},
				examples: []string{
					"cadre spec pull wish-reminders/2",
					"cadre spec pull wish-reminders/2 -o spec.md --json",
				},
			},
			{
				name:    "spec push",
				summary: "Upload markdown as a milestone's newest spec",
				forms:   []string{"<project>/<n> <file> [--base <version>]"},
				about: `<project>/<n> is a project's slug and a milestone number, such as
wish-reminders/2. The file is stored unchanged, and cadre prints the project's
page.`,
				flags: []helpRow{
					{"--base <version>", "Refuse the push if someone pushed since this version"},
					jsonFlag,
				},
				examples: []string{
					`cadre spec pull wish-reminders/2 -o spec.md --json   # note the "version"`,
					"cadre spec push wish-reminders/2 spec.md --base <version>",
				},
			},
		},
	},
	{
		title: "Pull requests",
		commands: []commandHelp{
			{
				name:    "pr link",
				summary: "Link a pull request to a milestone, or unlink it",
				forms:   []string{"<pr-url> <project>/<n> [--app <name>]", "<pr-url> --none"},
				about: `<pr-url> is the pull request's address on GitHub, GitLab or Forgejo.
<project>/<n> is a project's slug and a milestone number, such as
wish-reminders/2. The Cadre: <project>/<n> <app> line in a pull request's
description does the same as --app. That line wins at the pull request's next
sync, so an app set by hand changes with it. On a pull request from a fork,
Cadre ignores that line: only this command links it, and the link stays.`,
				flags: []helpRow{
					{"--app <name>", "Link it to that app's step, by its app name in Cadre"},
					{"--none", "Unlink the pull request from its milestone"},
					jsonFlag,
				},
				examples: []string{
					"cadre pr link https://github.com/acme/shop-api/pull/418 wish-reminders/2",
					"cadre pr link https://github.com/acme/shop-api/pull/37 live-scores/2 --app api",
					"cadre pr link https://gitlab.com/acme/shop/-/merge_requests/37 live-scores/2",
					"cadre pr link https://github.com/acme/shop-api/pull/418 --none",
				},
			},
			{
				name:    "skills track",
				summary: "Say which milestone this branch is for",
				forms:   []string{"<project>/<n>"},
				about: `Writes the milestone in the repo's git config, for the current branch, so the
skills loaded there are recorded under it. The milestone has to exist, with this
checkout's repo as one of its repos. Every worktree sees it, and it goes with
the branch. Run again with another milestone, it replaces the first. cadre
refuses on the default branch, or when no branch is checked out.`,
				flags:    []helpRow{{"--json", "Print the milestone and the branch as JSON"}},
				examples: []string{"cadre skills track wish-reminders/2"},
			},
			{
				name:    "skills seen",
				summary: "Show the skills recorded on a milestone",
				forms:   []string{"[<project>/<n>]", "--check"},
				about: `Prints the skills recorded on the current branch's milestone, or on the one you
name, in this checkout's repo: when each first loaded, in which version and from
which commit, and what the reviews said. It reads this computer alone, so it
shows neither a teammate's skills nor a cloud session's.

A skill came in time when it loaded before the branch had any change outside
docs, and late after that. That isn't known on top of another branch that isn't
merged, or with changes older than the branch. What loaded once a review had
started in the same conversation says so instead. A skill that an agent starts
with isn't shown, as nothing says that it loaded.`,
				flags: []helpRow{
					{"--check", "Also list the skills the hooks missed on this branch"},
					{"--json", "Print what was recorded as JSON"},
				},
				examples: []string{"cadre skills seen", "cadre skills seen wish-reminders/2"},
			},
			{
				name:    "skills review",
				summary: "Record what a review says of each skill",
				forms:   []string{"[<project>/<n>] --file <path>"},
				about: `Keeps a review's verdict on each skill, on this computer: it is never sent. The
review-companion skill runs it when its review ends. Without <project>/<n>, the
review is of the current branch, tracked with cadre skills track. For a pull
request, name the milestone of its Cadre: <project>/<n> line.

<path> is a JSON file with an entry per skill:

  {"skills": [{"skill": "acme:api-rules", "verdict": "broken", "files": 6,
    "rules": [{"rule": "#21", "about": "Return what a call answers"}]}]}

"verdict" is followed, broken, or nothing to apply it to. "files" is how many
files the skill was checked against. "rules" is for a broken skill alone: each
rule's number, or its heading, and a few words. A skill that is neither an
installed plugin's nor committed in the repo is left out.`,
				flags: []helpRow{
					{"--file <path>", "The file that holds the review"},
					{"--json", "Print the skills recorded and left out as JSON"},
				},
				examples: []string{"cadre skills review --file review.json", "cadre skills review wish-reminders/2 --file review.json"},
			},
			{
				name:    "skills record",
				summary: "Record a loaded skill, for Claude Code's hooks",
				forms:   []string{"--agent claude"},
				about: `The cadre plugin runs it as a hook when a skill loads, with what Claude Code
gives a hook on stdin. On a branch tracked with cadre skills track, it writes
down the skill, its version and the time, on this computer: it is never sent. It
never records a personal skill, one that no installed plugin brings, what you
write to the agent or what a skill is given. What is over 90 days old goes when
something is next recorded. So that it can't get in the way, it prints nothing
and exits 0 whatever happens.`,
				flags:    []helpRow{{"--agent <name>", "The agent whose hook runs it: claude"}},
				examples: []string{"cadre skills record --agent claude < hook.json"},
			},
		},
	},
	{
		title: "Deploy targets",
		commands: []commandHelp{
			{
				name:    "repo set",
				summary: "Say where a repo deploys",
				forms: []string{
					"<repo> --fly-app <app> [--name <app>] [--fly-config <file>]",
					"<repo> --vercel-project <id> --name <app> --vercel-dir <folder>",
					"<repo> --vercel-project <id> --vercel-dir <folder>",
					"<repo> --platform <name>",
					"<repo> --platform webhook [--name <app>]",
					"<repo> [--app-store-app <id>] [--play-package <name>]",
				},
				about: `The last form is a mobile app: it needs at least one of the two store flags.
<repo> is the repo's name in Cadre, such as shop-api. Setting an app again (the
same name) replaces its settings, so pass --fly-app, --fly-config and
--status-url each time, and --name when the app's name isn't its Fly app's. Fly
apps are found through the orgs connected with cadre fly org add.

A repo can have several Fly apps, each with a name that is unique in the repo.
--fly-app names the Fly app, and the app takes its name unless --name gives
another. Set a name again to change that app; --fly-app with another name adds
an app, and says so.

A repo can have several Vercel apps, one per --name. Give each its project id
and the folder it builds from, and set it again to change it. A new app needs
--name; left out, the app that already has that project keeps its name.
Vercel projects are found through the teams connected with cadre vercel
team add.

With neither --status-url nor --no-status-url, an app takes its platform's
default: a Vercel project's production domain when it answers, and none on Fly,
whose health checks count. repo set prints the URL it kept, or why it kept none.
Setting a Vercel app with no status URL can take a few seconds while cadre calls
its domain.

A mobile app is sold on the App Store, Google Play or both. Give its App Store
id, its Google Play package, or both: cadre then asks each store, every 15
minutes, which build is public, through the keys connected with cadre app-store
key add and cadre google-play account add. repo show lists each store's build.
--name names the app, as for Fly. A mobile app takes no status URL.

--platform releases connects a repo that ships as releases on GitHub, GitLab or
Forgejo, published by its own CI: cadre reads its newest published release that
isn't a pre-release, and a pull request reads Deployed once a release holds it.
cadre deploy deploys nothing for it.

--platform webhook connects an app hosted anywhere, whose own deploy tells cadre
which commit it now runs. Give it a name with --name, the repo's if left out,
and a status URL if it has one. Then run cadre repo token for the token and the
call its deploy makes.

--platform with any other name shows as not tracked.`,
				flags: []helpRow{
					{"--fly-app <app>", "Connect the repo to a Fly app, which cadre then tracks"},
					{"--fly-config <file>", "The Fly config file it deploys with, for the whole team"},
					{"--status-url <url>", "An https URL cadre checks to tell if the app is live"},
					{"--no-status-url", "Set no status URL, not the platform's default"},
					{"--vercel-project <id>", "Connect the repo to a Vercel project cadre tracks"},
					{"--name <app>", "The app's name; on Fly, the Fly app's if left out"},
					{"", "A new Vercel app needs one"},
					{"", "A webhook app takes the repo's if left out"},
					{"--vercel-dir <folder>", "The folder the app deploys from. Vercel only"},
					{"--app-store-app <id>", "Connect a mobile app to its App Store app"},
					{"--play-package <name>", "Connect a mobile app to its Google Play package"},
					{"--platform <name>", "releases: a repo that ships as releases, tracked"},
					{"", "webhook: an app whose own deploy reports to cadre"},
					{"", "Any other name shows as not tracked"},
					jsonFlag,
				},
				examples: []string{
					"cadre repo set shop-api --fly-app shop-api-prod",
					"cadre repo set shop-api --fly-app shop-api-prod --fly-config fly.staging.toml",
					"cadre repo set shop-api --fly-app shop-api-worker --name worker",
					"cadre repo set shop-api --fly-app shop-api --status-url https://app.test/up",
					"cadre repo set shop-api --fly-app shop-api --no-status-url",
					"cadre repo set shop-api --vercel-project prj_1 --name site --vercel-dir web",
					"cadre repo set admin-app --vercel-project admin-app --vercel-dir .",
					"cadre repo set club-app --app-store-app 6443635924",
					"cadre repo set club-app --play-package club.colette.club --name club",
					"cadre repo set shop-cli --platform releases",
					"cadre repo set shop --platform webhook --name api",
					"cadre repo set shop-site --platform render",
				},
			},
			{
				name:    "repo token",
				summary: "Make the token an app reports its deploys with",
				forms:   []string{"<repo> [--name <app>]"},
				about: `For an app set with cadre repo set <repo> --platform webhook, whose own deploy
tells cadre which commit it now runs. It prints the token once, with the call to
add to the deploy. Run it in your own terminal, and save the token as a secret
where the deploy runs. The token reports that one app's deploys, and does
nothing else.

Run again, it says when the app last reported and asks before replacing the
token: the old one stops working at once. Only a yes typed at a terminal
replaces it. The token stops working when whoever made it leaves the
organization, or the app is removed. It is sent over https only, or from a
loopback address.

Run a repo's deploys one at a time: the last report wins. An older commit reads
as a rollback.`,
				flags: []helpRow{
					{"--name <app>", "The app's name; the repo's if left out"},
					jsonFlag,
				},
				examples: []string{
					"cadre repo token shop",
					"cadre repo token shop --name api",
				},
			},
			{
				name:    "repo unset",
				summary: "Remove a repo's deploy target",
				forms: []string{
					"<repo> --name <app>",
					"<repo> --platform <name> [--name <app>]",
				},
				about: `--name alone removes that app, whatever its platform. --platform alone removes
the repo's target there, when the repo has one app on it. A webhook app's token
goes with it, so take its call out of its deploy.`,
				flags: []helpRow{
					{"--name <app>", "The app to remove. Required unless --platform is given"},
					{"--platform <name>", "The platform to remove the target from"},
					jsonFlag,
				},
				examples: []string{
					"cadre repo unset shop-site --platform render",
					"cadre repo unset shop-api --platform vercel --name site",
					"cadre repo unset shop-api --name worker",
				},
			},
			{
				name:    "repo rename",
				summary: "Rename a repo's app in Cadre",
				forms:   []string{"<repo> <app> <new-name>"},
				about: `The app keeps its deploys, PRs and steps. Its old name becomes a former name
that Cadre: lines and --app still find. <app> may be the app's name, a former
name or its Fly app or Vercel project. Nothing is renamed on Fly or Vercel.`,
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre repo rename admin-app mosh admin"},
			},
			{
				name:    "repo show",
				summary: "List a repo's deploy targets and last deploys",
				forms:   []string{"<repo>"},
				about: `Prints each target's platform, the Fly org or Vercel team it is read through,
whether cadre can track it, and its last deploy: the date in UTC and the commit.
A Vercel target starts with its name, and so does a Fly app whose name isn't its
Fly app's. A line under the target gives its status URL, if it has one, and
whether the app is live: live, not live since when, or not checked yet. Under a
mobile app, a line per store gives the build that is public there and since
when, in UTC, the commit it was built from when cadre knows it, and the key or
service account that reads it. A webhook app that never reported says no deploy
reported yet.`,
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre repo show shop-api"},
			},
			{
				name:    "fly org add",
				summary: "Connect a Fly org with a read-only token",
				forms:   []string{"<org>"},
				about: `Pipe the token in, or type it when asked, with echo off. It is never an
argument, so it stays out of your shell history. Adding an org again replaces
its token. The token is sent over https only, or to a loopback address.`,
				flags:    []helpRow{jsonFlag},
				examples: []string{"fly tokens create readonly -o acme -n cadre | cadre fly org add acme"},
			},
			{
				name:     "fly org remove",
				summary:  "Disconnect a Fly org",
				forms:    []string{"<org>"},
				about:    "Refused while a repo's target still reads the org.",
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre fly org remove acme"},
			},
			{
				name:    "vercel team add",
				summary: "Connect a Vercel team with a token that reads it",
				forms:   []string{"<team>"},
				about: `A Vercel token is made in Vercel's dashboard, under Account Settings, Tokens,
scoped to the team: the Vercel CLI can't make one. Pipe it in, or type it when
asked, with echo off. It is never an argument, so it stays out of your shell
history. Adding a team again replaces its token. The token is sent over https
only, or to a loopback address.`,
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre vercel team add colette-club"},
			},
			{
				name:     "vercel team remove",
				summary:  "Disconnect a Vercel team",
				forms:    []string{"<team>"},
				about:    "Refused while a repo's target still reads the team.",
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre vercel team remove colette-club"},
			},
			{
				name:    "app-store key add",
				summary: "Connect an App Store Connect API key",
				forms:   []string{"<key-id> --issuer <issuer-id>"},
				about: `The key is made in App Store Connect, under Users and Access, Integrations. Its
key ID and the issuer ID are shown there, and its .p8 file downloads once. Cadre
asks for the file's path, or reads the file's text from stdin. The key is never
an argument, so it stays out of your shell history. Adding a key again replaces
it. A new key has a new ID, so set each app again with cadre repo set after
adding it, then remove the old key. The key is sent over https only, or to a
loopback address.`,
				flags:    []helpRow{{"--issuer <issuer-id>", "The issuer ID shown in App Store Connect. Required"}, jsonFlag},
				examples: []string{"cadre app-store key add 2X9R4HXF34 --issuer 69a6de70-0000-47e3"},
			},
			{
				name:    "app-store key remove",
				summary: "Disconnect an App Store Connect API key",
				forms:   []string{"<key-id>"},
				about: `Refused while a repo's target still reads the key. A new key has a new ID, so
add it, set each app again with cadre repo set, then remove the old key.`,
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre app-store key remove 2X9R4HXF34"},
			},
			{
				name:    "google-play account add",
				summary: "Connect a Google Play service account",
				about: `Pass the service account's JSON key file: cadre asks for its path, or reads its
text from stdin. The account is named by the file's client_email. The key is
never an argument, so it stays out of your shell history. Adding an account
again with a new JSON key replaces the old key. The key is sent over https
only, or to a loopback address.`,
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre google-play account add < cadre-reader-key.json"},
			},
			{
				name:     "google-play account remove",
				summary:  "Disconnect a Google Play service account",
				forms:    []string{"<email>"},
				about:    "Refused while a repo's target still reads the account.",
				flags:    []helpRow{jsonFlag},
				examples: []string{"cadre google-play account remove cadre-reader@colette.iam.gserviceaccount.com"},
			},
			{
				name:    "link",
				summary: "Remember this checkout for cadre's Deploy button",
				about: `Remembers this checkout's folder, so the repo's Deploy button in cadre opens
Claude Desktop there. Run it anywhere in a checkout of a repo cadre knows: its
origin names the repo. It stores the main checkout's folder, even when run from
a linked worktree or a subfolder. In a worktree of a bare repository, it stores
that worktree itself. Running it again replaces the folder. A repo cadre doesn't
know is refused. When that folder's AGENTS.md has no Skills table, it says so
and points to the Skills part of cadre's Setup page.`,
				flags:    []helpRow{jsonFlag},
				examples: []string{"cd ~/Code/shop-api && cadre link"},
			},
			{
				name:    "deploy",
				summary: "Deploy a repo's Fly or Vercel apps from a checkout",
				forms:   []string{"<repo> [--app <name>|--all] [--yes]"},
				about: `<repo> is the repo's name in Cadre, such as shop-api. Run it anywhere in a
checkout of that repo. A repo with one app needs no flag. A repo with several
needs --app <name> for one of them, or --all for every one. --app takes the
app's name, a name it had before it was renamed, or its Fly app or Vercel
project. --all refuses a repo with apps on more than one platform.

The checkout has to come from the repo: its git remote, origin, is compared
with the address Cadre has. When origin is on another server, or is a folder on
this computer, cadre says so and asks, at a terminal only: --yes doesn't answer
it, and an agent or a script is refused. An ssh alias counts as the server it
stands for. If your code host answers ssh under another name, such as
ssh.gitlab.acme.com, add its web name to ~/.ssh/config: Host gitlab.acme.com,
then HostName ssh.gitlab.acme.com. Then clone with the web name.

For a Fly app, cadre runs fly deploy at the checkout's top level, with the
commit as the image label, so Cadre can tie the deploy to it. It refuses unless
the checkout is on main, has no uncommitted changes or untracked files, and main
equals origin/main after a git fetch. The repo needs a Fly app, set with cadre
repo set, and fly must be installed and signed in. With --all, the Fly apps
deploy one at a time, in the order Cadre's release queue lists them, and the
first that fails stops the ones after it. A signal such as Ctrl-C also stops
them, before the next app. A run that stops part-way names each app after the
one it stopped at.

The config file is the one set with --fly-config, else fly.production.toml if
it's committed, else fly.toml. That file must be committed and on disk, or it
refuses. Every app's file is checked before the first app deploys.

For Vercel apps, cadre deploys the commit the checkout is on, from any branch,
once origin has it after a git fetch. The tree must be clean, and each app's
folder must be in the checkout and hold a .vercelignore, as vercel uploads the
folder and doesn't read .gitignore. Every app builds at once, each in its
folder, with vercel deploy --prod --skip-domain. Once every build is ready,
cadre runs vercel promote for each, so they go live together. It says which
commit it builds for which apps, then that it promotes them. A failed build
promotes nothing and shows what vercel printed, and a failed promotion stops
the ones after it and says which apps went live. --app builds and promotes that
app alone. vercel must be installed and signed in.

Open Before deploying items are listed, and so are the pull requests it would
ship that Cadre's release queue shows Blocked, each with what should deploy
first. With --app, only that app's are listed. cadre asks once, before the
first app deploys. It asks the same, in one question, when the commit lacks
what a Vercel app runs now. With nothing to read, the answer is no. If Cadre
can't say what is open or Blocked, nothing deploys. Right before fly or vercel
runs, cadre checks the commit and the working tree again, and for Fly the
branch, so a change made in the meantime stops the deploy.

A mobile app deploys nothing: its releases go through the stores. A releases
app (cadre repo set --platform releases) deploys nothing either: the repo's
own CI publishes its releases. Nor does a webhook app, as its own deploy
releases it. For a repo whose apps are all of these, or with --app naming one,
cadre says so and exits 1 before it looks at git. A repo with other apps
deploys those.`,
				flags: []helpRow{
					{"--app <name>", "Deploy that app alone, by its name, a former name,"},
					{"", "or its Fly app or Vercel project"},
					{"--all", "Deploy every app of the repo"},
					{"--yes", "Go on without asking about what is listed before the deploy"},
					{"--json", "Print one JSON object per app deployed, and all else on stderr"},
				},
				examples: []string{
					"cadre deploy shop-api",
					"cadre deploy shop-api --yes",
					"cadre deploy shop-api --app shop-worker",
					"cadre deploy shop-web --all",
				},
			},
		},
	},
	{
		title: "This CLI",
		commands: []commandHelp{
			{
				name:    "upgrade",
				summary: "Replace this cadre with the latest release",
				about: `Installs the latest GitHub release once the download matches its checksums, and
prints both versions. Changes nothing when this is already the latest, and
refuses a development build. Needs no sign-in.`,
				flags: []helpRow{{"--json", "Print the versions and the binary's path as JSON"}},
			},
			{
				name:    "version",
				summary: "Print the version",
			},
			{
				name:    "help",
				summary: "Show help for a command",
				forms:   []string{"[<command>]"},
				about:   "With no command, lists them all. cadre <command> --help does the same.",
				examples: []string{
					"cadre help",
					"cadre help project",
					"cadre help spec push",
				},
			},
		},
	},
}
