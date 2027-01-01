package hook

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cadreapp/cadre_cli/internal/git"
	"github.com/cadreapp/cadre_cli/internal/outbox"
)

// Finder finds the version of a skill that a Claude Code session loaded.
type Finder struct {
	ClaudeDir  string // Claude Code's own folder
	ProjectDir string // the folder the session started in
	Process    string // the session's process id, empty when it isn't known
	Checkout   git.Checkout
}

// Find is the skill Claude Code calls name. It is false for a skill that others on the team may not have: a personal
// one, one built into Claude Code, or one that no installed plugin brings. What isn't known for sure stays empty: a
// wrong version is worse than none.
func (f Finder) Find(ctx context.Context, name string) (outbox.Skill, bool) {
	prefix, skill, hasPrefix := strings.Cut(name, ":")
	switch {
	case !hasPrefix:
		// A personal skill hides a committed one of the same name.
		if plainName(name) && isSkill(filepath.Join(f.ClaudeDir, "skills", name)) {
			return outbox.Skill{}, false
		}
		return f.committed(ctx, name, ".", name)
	case strings.Contains(prefix, "/"):
		return f.committed(ctx, name, prefix, skill)
	}
	folders := f.folders(ctx)
	switch {
	case f.isCommand(name, folders):
		return outbox.Skill{}, false
	case slices.ContainsFunc(folders, func(folder string) bool { return isSkill(skillIn(folder, prefix, skill)) }):
		return f.committed(ctx, name, prefix, skill)
	}
	return f.fromPlugin(ctx, name, prefix, skill)
}

// folders are where the session can have found the project's own skills and commands: the checkout the agent is in, and
// every folder from the one the session started in up to the top level of its checkout.
func (f Finder) folders(ctx context.Context) []string {
	folders := []string{f.Checkout.Dir, f.ProjectDir}
	if project, err := f.project(ctx); err == nil {
		top := resolved(project.Dir)
		for dir := resolved(f.ProjectDir); dir != top && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			folders = append(folders, dir)
		}
		folders = append(folders, top)
	}
	return folders
}

// project is the checkout that holds the folder the session started in.
func (f Finder) project(ctx context.Context) (git.Checkout, error) {
	if resolved(f.ProjectDir) == resolved(f.Checkout.Dir) {
		return f.Checkout, nil
	}
	return git.OpenAt(ctx, f.ProjectDir)
}

// skillIn is where the skill is among those of dir, a folder of root.
func skillIn(root, dir, skill string) string {
	return filepath.Join(root, dir, ".claude", "skills", skill)
}

// isCommand is whether name is a command that the person or the project, in one of folders, keeps in a folder of
// commands, as parallel:cleanup is commands/parallel/cleanup.md. Claude Code loads it as it loads a skill, and nothing
// says that others have it.
func (f Finder) isCommand(name string, folders []string) bool {
	file := filepath.FromSlash(strings.ReplaceAll(name, ":", "/")) + ".md"
	places := []string{f.ClaudeDir}
	for _, folder := range folders {
		places = append(places, filepath.Join(folder, ".claude"))
	}
	return slices.ContainsFunc(places, func(place string) bool {
		_, err := os.Stat(filepath.Join(place, "commands", file))
		return err == nil
	})
}

// fromPlugin is the skill of an installed plugin. It is false when none has that prefix.
func (f Finder) fromPlugin(ctx context.Context, name, prefix, skill string) (outbox.Skill, bool) {
	p, installed := f.plugin(ctx, prefix)
	if !installed {
		return outbox.Skill{}, false
	}
	found := outbox.Skill{Name: name}
	if p.name == "" {
		return found, true
	}
	found.Marketplace = p.marketplace
	from, local := f.source(p)
	if local {
		return found, true
	}
	found.Version, found.Commit, found.Repository = p.row.Version, p.row.commit(), from.repository
	folder := p.skillFolder(skill)
	if folder == "" {
		return found, true
	}
	found.Fingerprint = fingerprint(ctx, filepath.Join(p.row.InstallPath, folder), nil)
	if from.repository != "" {
		found.Folder = path.Join(from.folder, filepath.ToSlash(folder))
	}
	return found, true
}

// committed is the skill of that name in dir's .claude/skills, dir being a folder of the checkout. Claude Code keeps the
// skills of the project the session started in wherever the agent goes, so one that is there has to be committed there,
// in the same repository. It is false for a skill that git doesn't track.
func (f Finder) committed(ctx context.Context, name, dir, skill string) (outbox.Skill, bool) {
	if !plainName(skill) {
		return outbox.Skill{}, false
	}
	here, isHere := committedIn(ctx, f.Checkout, name, dir, skill)
	project, err := f.project(ctx)
	if err != nil {
		// The session started outside any checkout: a skill it has there is no one else's.
		return here, isHere && !isSkill(skillIn(f.ProjectDir, dir, skill))
	}
	// A session that started in a folder of the checkout has the skills of every folder from there up to the top.
	folder, _ := filepath.Rel(resolved(project.Dir), resolved(f.ProjectDir)) // one absolute path always has a way to another
	for folder != "." && !isSkill(skillIn(project.Dir, filepath.Join(folder, dir), skill)) {
		folder = filepath.Dir(folder)
	}
	folder = filepath.Join(folder, dir)
	if !isSkill(skillIn(project.Dir, folder, skill)) {
		return here, isHere
	}
	there, isThere := committedIn(ctx, project, name, folder, skill)
	if !isThere || !sameOrigin(ctx, project, f.Checkout) {
		return outbox.Skill{}, false
	}
	if isHere && here.Fingerprint != there.Fingerprint {
		// Which of the two texts was loaded isn't known.
		there.Fingerprint, there.Commit = "", ""
	}
	return there, true
}

func sameOrigin(ctx context.Context, a, b git.Checkout) bool {
	origin, err := a.OriginAddress(ctx)
	other, otherErr := b.OriginAddress(ctx)
	return err == nil && otherErr == nil && origin == other
}

// committedIn is the skill of that name in the .claude/skills of dir, a folder of checkout. It is false unless git
// tracks it.
func committedIn(ctx context.Context, checkout git.Checkout, name, dir, skill string) (outbox.Skill, bool) {
	// The skill can be a link to where the repo keeps it for every agent.
	real, err := filepath.EvalSymlinks(skillIn(checkout.Dir, dir, skill))
	if err != nil {
		return outbox.Skill{}, false
	}
	folder, err := filepath.Rel(resolved(checkout.Dir), real)
	if err != nil || !filepath.IsLocal(folder) {
		return outbox.Skill{}, false
	}
	folder = filepath.ToSlash(folder)
	if tracked, err := checkout.Tracked(ctx, folder+"/SKILL.md"); err != nil || !tracked {
		return outbox.Skill{}, false
	}
	found := outbox.Skill{Name: name, Folder: folder}
	// What git ignores is on this computer alone, and no commit tells of it.
	if ignored, err := checkout.Ignored(ctx, folder); err == nil {
		found.Fingerprint = fingerprint(ctx, real, ignored)
	}
	// Without an origin or a commit, they aren't known. Nor is the commit that holds a text without a fingerprint.
	origin, _ := checkout.OriginAddress(ctx)
	found.Repository = repositoryAddress(origin)
	if found.Fingerprint != "" {
		found.Commit, _ = checkout.LastCommit(ctx, folder)
	}
	return found, true
}

// plainName is whether name is a folder's name, and no path to another one.
func plainName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`)
}

// isSkill is whether folder holds a skill.
func isSkill(folder string) bool {
	_, err := os.Stat(filepath.Join(folder, "SKILL.md"))
	return err == nil
}

// maxFingerprinted is how many bytes of a skill are hashed. A larger skill has no fingerprint.
const maxFingerprinted = 20 << 20

// leftovers are what running a skill's scripts or looking at its folder leaves there, which is no part of the skill.
var leftovers = []string{"__pycache__", ".DS_Store"}

// fingerprint is a SHA-256 of folder's files but the ignored ones, as Ignored names them. It is the same for the same
// names and texts wherever the folder is. A link in it counts by where it goes. It is empty when the skill's text is
// itself a link, which can change with no change here, a file can't be read, the folder is too large or ctx ends.
func fingerprint(ctx context.Context, folder string, ignored []string) string {
	files := os.DirFS(folder)
	names, links, err := skillFiles(ctx, files, ignored)
	if err != nil {
		return ""
	}
	hash := sha256.New()
	for _, name := range names {
		if target, isLink := links[name]; isLink {
			fmt.Fprintf(hash, "%s\x00link\x00%s\x00", name, target)
			continue
		}
		text, err := fs.ReadFile(files, name)
		if err != nil {
			return ""
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", name, len(text))
		hash.Write(text)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// skillFiles are the names of a skill's files and links but the ignored ones, sorted, and where each link goes. Its
// error means that they can't tell one text of the skill from another.
func skillFiles(ctx context.Context, files fs.FS, ignored []string) (names []string, links map[string]string, err error) {
	links = map[string]string{}
	var size int64
	err = fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		isLink := entry != nil && entry.Type() == fs.ModeSymlink
		switch {
		case err != nil:
			return err
		case ctx.Err() != nil:
			return ctx.Err()
		case isLink && name == "SKILL.md":
			return fs.ErrInvalid
		case entry.IsDir() && (slices.Contains(leftovers, entry.Name()) || slices.Contains(ignored, name+"/")):
			return fs.SkipDir
		case slices.Contains(leftovers, entry.Name()), slices.Contains(ignored, name), !isLink && !entry.Type().IsRegular():
			return nil
		}
		names = append(names, name)
		if isLink {
			links[name], err = fs.ReadLink(files, name)
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if size += info.Size(); size > maxFingerprinted {
			return fs.ErrInvalid
		}
		return nil
	})
	slices.Sort(names)
	return names, links, err
}
