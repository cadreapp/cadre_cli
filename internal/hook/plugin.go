package hook

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/cadreapp/cadre_cli/internal/git"
)

// plugin is an installed plugin in the version a session loaded.
type plugin struct {
	name, marketplace string // as it is installed, <name>@<marketplace>
	prefix            string // what its skills' names start with
	row               row
	inUse             bool // Claude Code marked the version as loaded by the session
}

// row is one installation of a plugin in installed_plugins.json: for one project, or for the person. The zero row is a
// plugin whose version isn't known for sure.
type row struct {
	ProjectPath  string `json:"projectPath"` // empty for the person's own
	InstallPath  string `json:"installPath"`
	Version      string `json:"version"`
	Commit       string `json:"gitCommitSha"`
	Declarations struct {
		Skills oneOrMore `json:"skills"`
	} `json:"entryDeclarations"`
	DirectoryKey string `json:"directoryRepositoryKey"` // <host>/<owner>/<repo>#<folder>, from Anthropic's directory
}

// manifest is what a plugin says of itself.
type manifest struct {
	Name   string    `json:"name"` // what its skills' names start with
	Skills oneOrMore `json:"skills"`
}

// oneOrMore is a list that can be written as its only item. Anything else reads as an empty list.
type oneOrMore []string

func (l *oneOrMore) UnmarshalJSON(text []byte) error {
	var one string
	if json.Unmarshal(text, &one) == nil {
		*l = oneOrMore{one}
		return nil
	}
	var more []string
	if json.Unmarshal(text, &more) == nil {
		*l = more
	}
	return nil
}

// plugin is the one plugin whose skills' names start with prefix, in the version the session loaded, or the zero plugin
// when which one isn't known. It is false when none is installed, for any project.
func (f Finder) plugin(ctx context.Context, prefix string) (loaded plugin, installed bool) {
	var file struct {
		Plugins map[string][]row `json:"plugins"`
	}
	readJSON(filepath.Join(f.ClaudeDir, "plugins", "installed_plugins.json"), &file)
	var found []plugin
	marked := false
	lookedIn := map[string]bool{} // a plugin has a row for each project, and most are of one folder
	for _, key := range slices.Sorted(maps.Keys(file.Plugins)) {
		rows := file.Plugins[key]
		at := strings.LastIndex(key, "@")
		if at < 0 || len(rows) == 0 {
			continue
		}
		p := plugin{name: key[:at], marketplace: key[at+1:]}
		installed = installed || p.name == prefix || slices.ContainsFunc(rows, func(r row) bool {
			looked := lookedIn[r.InstallPath]
			lookedIn[r.InstallPath] = true
			return !looked && readManifest(r.InstallPath).Name == prefix
		})
		if !f.version(ctx, &p, rows) {
			continue
		}
		marked = marked || p.inUse
		if p.prefix == prefix {
			found = append(found, p)
		}
	}
	if marked {
		// Claude Code marks every installed plugin a session loads, so one without a mark ran from somewhere else, such
		// as the desktop app's own copy.
		found = slices.DeleteFunc(found, func(p plugin) bool { return !p.inUse })
	}
	if len(found) != 1 {
		return plugin{}, installed
	}
	return found[0], true
}

// version finds which of the plugin's rows the session loaded: the version Claude Code marked as in use by it, else
// the first row that applies. It is false when none does. A session keeps the version it started with while its plugins
// update, so the mark wins, even with no row left for its version.
func (f Finder) version(ctx context.Context, p *plugin, rows []row) bool {
	folders := f.foldersInUse(rows)
	if len(folders) == 0 {
		i := f.firstThatApplies(ctx, rows)
		if i < 0 {
			return false
		}
		p.row = rows[i]
		p.prefix = cmp.Or(readManifest(p.row.InstallPath).Name, p.name)
		return true
	}
	p.inUse = true
	p.prefix = cmp.Or(readManifest(folders[0]).Name, p.name)
	if len(folders) > 1 {
		return true // its version isn't known
	}
	p.row = row{InstallPath: folders[0], Version: filepath.Base(folders[0])}
	// Every project that has the version has it in this folder, and each row can name another commit.
	rows = slices.DeleteFunc(slices.Clone(rows), func(r row) bool { return r.InstallPath != folders[0] })
	if i := f.firstThatApplies(ctx, rows); i >= 0 {
		p.row = rows[i]
	} else if len(rows) > 0 {
		p.row = rows[0]
		if slices.ContainsFunc(rows, func(r row) bool { return r.Commit != rows[0].Commit }) {
			p.row.Commit = ""
		}
	}
	return true
}

// startOnly is a commit of which Claude Code keeps the first 12 characters, then zeros and digits of its own.
var startOnly = regexp.MustCompile(`^[0-9a-f]{12}0{7}`)

// commit is what the row says of the commit, without what Claude Code made up.
func (r row) commit() string {
	if startOnly.MatchString(r.Commit) {
		return r.Commit[:12]
	}
	return r.Commit
}

// foldersInUse are the versions of a plugin that Claude Code marked as loaded by the session's process, with a file
// named after it in <version>/.in_use. Every version of a plugin is in one folder.
func (f Finder) foldersInUse(rows []row) []string {
	if f.Process == "" {
		return nil
	}
	versions := filepath.Dir(rows[0].InstallPath)
	entries, _ := os.ReadDir(versions)
	var folders []string
	for _, entry := range entries {
		folder := filepath.Join(versions, entry.Name())
		if _, err := os.Stat(filepath.Join(folder, ".in_use", f.Process)); err == nil {
			folders = append(folders, folder)
		}
	}
	return folders
}

// firstThatApplies is the first row for the person or for the session's project, as Claude Code picks it, else the
// first for the main checkout of the project's worktree, or -1.
func (f Finder) firstThatApplies(ctx context.Context, rows []row) int {
	project := resolved(f.ProjectDir)
	i := slices.IndexFunc(rows, func(r row) bool { return r.ProjectPath == "" || resolved(r.ProjectPath) == project })
	if i >= 0 {
		return i
	}
	main, err := f.Checkout.Main(ctx)
	if err != nil {
		return -1
	}
	main = resolved(main)
	return slices.IndexFunc(rows, func(r row) bool { return resolved(r.ProjectPath) == main })
}

// resolved is a folder's path without links, or as it is when it can't be read.
func resolved(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return filepath.Clean(dir)
}

// readManifest is the manifest of the plugin in folder, empty when it has none.
func readManifest(folder string) manifest {
	var m manifest
	if folder == "" {
		return m
	}
	readJSON(filepath.Join(folder, ".claude-plugin", "plugin.json"), &m)
	return m
}

// skillFolder is where the skill is in the plugin, or "" when it has none by that name, as for a plugin's command: in
// a folder the plugin or its marketplace lists, which is the skill's own or one of skills, else in skills.
func (p plugin) skillFolder(skill string) string {
	if p.row.InstallPath == "" || !plainName(skill) {
		return ""
	}
	for _, listed := range slices.Concat(readManifest(p.row.InstallPath).Skills, p.row.Declarations.Skills, []string{"skills"}) {
		folder := filepath.Clean(listed)
		if !filepath.IsLocal(folder) {
			continue
		}
		if filepath.Base(folder) == skill && isSkill(filepath.Join(p.row.InstallPath, folder)) {
			return folder
		}
		if folder = filepath.Join(folder, skill); isSkill(filepath.Join(p.row.InstallPath, folder)) {
			return folder
		}
	}
	return ""
}

// source is where a plugin comes from: a repository's address, empty when it isn't known, and the plugin's folder there.
type source struct{ repository, folder string }

// marketplaceSource is where a marketplace comes from, and the shape of a plugin's source in its catalog.
type marketplaceSource struct {
	Kind string `json:"source"`
	Repo string `json:"repo"` // <owner>/<repo> on GitHub
	URL  string `json:"url"`
	Path string `json:"path"` // a folder of the repository
}

// source is where the plugin comes from, by its marketplace's catalog, else by the key of Anthropic's directory. local
// is true for one that runs from a folder of this computer, where its copy, version and commit say nothing.
func (f Finder) source(p plugin) (from source, local bool) {
	var known map[string]struct {
		Source   marketplaceSource `json:"source"`
		Location string            `json:"installLocation"`
	}
	readJSON(filepath.Join(f.ClaudeDir, "plugins", "known_marketplaces.json"), &known)
	marketplace, ok := known[p.marketplace]
	if !ok {
		repository, folder, _ := strings.Cut(p.row.DirectoryKey, "#")
		return at("https://"+repository, folder), false
	}

	var catalog struct {
		Plugins []struct {
			Name   string          `json:"name"`
			Source json.RawMessage `json:"source"`
		} `json:"plugins"`
	}
	readJSON(filepath.Join(marketplace.Location, ".claude-plugin", "marketplace.json"), &catalog)
	local = marketplace.Source.Kind == "directory" || marketplace.Source.Kind == "file"
	for _, entry := range catalog.Plugins {
		if entry.Name != p.name {
			continue
		}
		var folder string
		if json.Unmarshal(entry.Source, &folder) == nil {
			if !strings.HasPrefix(folder, "./") {
				return source{}, local
			}
			return marketplace.Source.at(folder), local
		}
		var elsewhere marketplaceSource
		_ = json.Unmarshal(entry.Source, &elsewhere) // what isn't a source names no kind
		return elsewhere.at(elsewhere.Path), false
	}
	return source{}, local
}

// at is folder in the repository m names, or none for a kind that names none.
func (m marketplaceSource) at(folder string) source {
	switch m.Kind {
	case "github":
		return at("https://github.com/"+m.Repo, folder)
	case "git", "url", "git-subdir":
		return at(m.URL, folder)
	}
	return source{}
}

// at is folder in the repository at address, whose address is empty when it can't be read for sure. It is none for a
// folder outside the repository.
func at(address, folder string) source {
	folder = path.Clean(folder)
	if !filepath.IsLocal(folder) {
		return source{}
	}
	return source{repositoryAddress(address), folder}
}

// domain is a server's name on the web. An ssh alias, such as work or github.com-work, stands for another server. One
// written like a server's name, such as github.work, can't be told from it: ssh could say, but it can run commands.
var domain = regexp.MustCompile(`\.[a-z0-9]+$`)

// repositoryAddress is the web address of the repository that a git address names, such as https://github.com/a/b,
// without a user name, a password or .git. It is empty for a local folder and for an address that can't be read for
// sure, has an ssh alias that isn't written like a domain, or could hold a password typed in the wrong place.
func repositoryAddress(address string) string {
	remote, ok := git.ParseRemote(address)
	if !ok || !strings.Contains(remote.Path, "/") || strings.ContainsAny(remote.Path, "@?#") {
		return ""
	}
	scheme, host := "https", remote.Host
	if web, err := url.Parse(address); err == nil && (web.Scheme == "https" || web.Scheme == "http") {
		scheme = web.Scheme
		if port := web.Port(); port != "" {
			host += ":" + port
		}
	} else if !domain.MatchString(host) {
		return ""
	}
	return scheme + "://" + host + "/" + remote.Path
}

// readJSON reads the file at path into value, which stays as it is when the file is missing or damaged: what it would
// have said is then not known.
func readJSON(path string, value any) {
	if text, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(text, value)
	}
}
