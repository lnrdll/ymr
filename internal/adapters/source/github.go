package source

import "path"

type githubLocation struct {
	Path   string
	Ref    string
	Repo   string
	Subdir string
	User   string
}

// specPath is the repo path of the spec a GitHub location names: a blob's
// file, an @ref path ending in .yaml or .yml, or else spec.yaml inside the
// named directory.
func (g githubLocation) specPath() string {
	if g.Path != "" {
		return g.Path
	}
	if ext := path.Ext(g.Subdir); ext == ".yaml" || ext == ".yml" {
		return g.Subdir
	}
	return path.Join(g.Subdir, "spec.yaml")
}

// rawURL is the raw content URL of repoPath at the location's ref. The ref's
// root directory ("" or ".") keeps a trailing slash.
func (g githubLocation) rawURL(repoPath string) string {
	rawURL := "https://raw.githubusercontent.com/" + path.Join(g.User, g.Repo, g.Ref, repoPath)
	if path.Clean(repoPath) == "." {
		return rawURL + "/"
	}
	return rawURL
}
