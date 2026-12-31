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

// Find is the skill Claude Code calls name. It is false for a skill that others on the team can't have: a personal one,
// or one built into Claude Code. What isn't known for sure stays empty: a wrong version is worse than none.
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
	return f.fromPlugin(ctx, name, prefix, skill), true
}

func (f Finder) fromPlugin(ctx context.Context, name, prefix, skill string) outbox.Skill {
	found := outbox.Skill{Name: name}
	p, ok := f.plugin(ctx, prefix)
	if !ok {
		return found
	}
	found.Marketplace = p.marketplace
	from, local := f.source(p)
	if local {
		return found
	}
	found.Version, found.Commit, found.Repository = p.row.Version, p.row.Commit, from.repository
	folder := p.skillFolder(skill)
	if folder == "" {
		return found
	}
	found.Fingerprint = fingerprint(ctx, filepath.Join(p.row.InstallPath, folder))
	if from.repository != "" {
		found.Folder = path.Join(from.folder, filepath.ToSlash(folder))
	}
	return found
}

// committed is the skill of that name in dir's .claude/skills, dir being a folder of the checkout. It is false unless
// git tracks it there.
func (f Finder) committed(ctx context.Context, name, dir, skill string) (outbox.Skill, bool) {
	if !plainName(skill) {
		return outbox.Skill{}, false
	}
	// The skill can be a link to where the repo keeps it for every agent.
	real, err := filepath.EvalSymlinks(filepath.Join(f.Checkout.Dir, dir, ".claude", "skills", skill))
	if err != nil {
		return outbox.Skill{}, false
	}
	folder, err := filepath.Rel(resolved(f.Checkout.Dir), real)
	if err != nil || !filepath.IsLocal(folder) {
		return outbox.Skill{}, false
	}
	folder = filepath.ToSlash(folder)
	if tracked, err := f.Checkout.Tracked(ctx, folder+"/SKILL.md"); err != nil || !tracked {
		return outbox.Skill{}, false
	}
	// Without an origin or a commit, they aren't known.
	origin, _ := f.Checkout.OriginAddress(ctx)
	commit, _ := f.Checkout.LastCommit(ctx, folder)
	return outbox.Skill{
		Name: name, Repository: repositoryAddress(origin), Folder: folder, Commit: commit, Fingerprint: fingerprint(ctx, real),
	}, true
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

// fingerprint is a SHA-256 of folder's files, the same for the same names and texts wherever the folder is. Links in it
// are left out. It is empty when a file can't be read, the folder is too large or ctx ends.
func fingerprint(ctx context.Context, folder string) string {
	files := os.DirFS(folder)
	var names []string
	var size int64
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case slices.Contains(leftovers, entry.Name()) && entry.IsDir():
			return fs.SkipDir
		case slices.Contains(leftovers, entry.Name()), !entry.Type().IsRegular():
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if size += info.Size(); size > maxFingerprinted {
			return fs.ErrInvalid
		}
		names = append(names, name)
		return nil
	})
	if err != nil {
		return ""
	}

	slices.Sort(names)
	hash := sha256.New()
	for _, name := range names {
		text, err := fs.ReadFile(files, name)
		if err != nil || ctx.Err() != nil {
			return ""
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", name, len(text))
		hash.Write(text)
	}
	return hex.EncodeToString(hash.Sum(nil))
}
