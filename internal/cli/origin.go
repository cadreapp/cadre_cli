package cli

import "strings"

// repositoryNames is the names a repo can have in path, the longest first: the whole path, then without its first
// part, down to two parts. A path's first parts can be the server's, as in https://code.acme.com/git/acme/shop-api.
func repositoryNames(path string) []string {
	parts := strings.Split(path, "/")
	var names []string
	for i := range len(parts) - 1 {
		names = append(names, strings.Join(parts[i:], "/"))
	}
	return names
}
