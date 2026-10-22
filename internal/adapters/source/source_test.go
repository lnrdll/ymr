package source

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/lnrdll/ymr/internal/domain/config"
)

// recordedRequest is a request as the resolver sent it, before the test
// transport rewrote its host.
type recordedRequest struct {
	URL    string
	Header http.Header
}

// fakeRemote serves files keyed by "host/path" from an httptest server. Its
// transport routes every host, github.com and raw.githubusercontent.com
// included, to that server and records each request.
type fakeRemote struct {
	server *httptest.Server
	files  map[string]string

	mu       sync.Mutex
	requests []recordedRequest
}

func newFakeRemote(t *testing.T, files map[string]string) *fakeRemote {
	t.Helper()

	f := &fakeRemote{files: files}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := f.files[r.Host+r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body)) // Best-effort test server response write.
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *fakeRemote) RoundTrip(req *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.requests = append(f.requests, recordedRequest{URL: req.URL.String(), Header: req.Header.Clone()})
	f.mu.Unlock()

	target, err := url.Parse(f.server.URL)
	if err != nil {
		return nil, err
	}

	out := req.Clone(req.Context())
	out.Host = req.URL.Host
	out.URL.Scheme = target.Scheme
	out.URL.Host = target.Host

	return http.DefaultTransport.RoundTrip(out)
}

func (f *fakeRemote) resolver() resolver {
	return newResolver(&http.Client{Transport: f})
}

func (f *fakeRemote) requestedURLs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	urls := make([]string, 0, len(f.requests))
	for _, r := range f.requests {
		urls = append(urls, r.URL)
	}
	return urls
}

func (f *fakeRemote) onlyRequest(t *testing.T) recordedRequest {
	t.Helper()

	f.mu.Lock()
	defer f.mu.Unlock()

	if len(f.requests) != 1 {
		t.Fatalf("expected exactly one request, got %d: %v", len(f.requests), f.requests)
	}
	return f.requests[0]
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func assertURLs(t *testing.T, got []string, want ...string) {
	t.Helper()

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requested URLs:\n got: %v\nwant: %v", got, want)
	}
}

func assertErrorContains(t *testing.T, err error, want string) {
	t.Helper()

	if err == nil {
		t.Fatalf("expected error containing %q, got nil", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("expected error containing %q, got %q", want, err.Error())
	}
}

const specYAML = "templates:\n  - t.yaml\ntargetIds:\n  - dev\n"

func assertSpecLoaded(t *testing.T, cfg *config.SpecConfig, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("LoadSpec err = %v", err)
	}
	if len(cfg.Templates) != 1 || cfg.Templates[0] != "t.yaml" {
		t.Fatalf("Templates = %v, want [t.yaml]", cfg.Templates)
	}
	if len(cfg.TargetIDs) != 1 || cfg.TargetIDs[0] != "dev" {
		t.Fatalf("TargetIDs = %v, want [dev]", cfg.TargetIDs)
	}
}

func TestLoadSpec_LocalDirectory_ReadsSpecYAMLInside(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "spec.yaml"), specYAML)

	cfg, err := LoadSpec(dir, "")
	assertSpecLoaded(t, cfg, err)
}

func TestLoadSpec_LocalFile_ReadsThatFile(t *testing.T) {
	t.Parallel()

	specFile := filepath.Join(t.TempDir(), "custom.yaml")
	writeFile(t, specFile, specYAML)

	cfg, err := LoadSpec(specFile, "")
	assertSpecLoaded(t, cfg, err)
}

func TestLoadSpec_LocalDirectoryWithoutSpec_FailsNamingPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	_, err := LoadSpec(dir, "")
	assertErrorContains(t, err, "opening local spec "+filepath.Join(dir, "spec.yaml"))
}

func TestLoadSpec_UnknownLocation_Fails(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing")

	_, err := LoadSpec(missing, "")
	assertErrorContains(t, err, "could not determine source type for path: "+missing)
}

func TestLoadSpec_InvalidYAML_Fails(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "spec.yaml"), "templates: [unclosed\n")

	_, err := LoadSpec(dir, "")
	assertErrorContains(t, err, "parse spec YAML")
}

func TestLoadSpec_HTTP_FetchesURL(t *testing.T) {
	t.Parallel()

	remote := newFakeRemote(t, map[string]string{"example.com/specs/spec.yaml": specYAML})

	cfg, err := remote.resolver().LoadSpec("https://example.com/specs/spec.yaml", "")
	assertSpecLoaded(t, cfg, err)
	assertURLs(t, remote.requestedURLs(), "https://example.com/specs/spec.yaml")
}

func TestLoadSpec_HTTPNon200_FailsNamingURL(t *testing.T) {
	t.Parallel()

	remote := newFakeRemote(t, nil)

	_, err := remote.resolver().LoadSpec("https://example.com/spec.yaml", "")
	assertErrorContains(t, err, "fetching spec from https://example.com/spec.yaml: bad response from server for https://example.com/spec.yaml: 404 Not Found")
}

func TestLoadSpec_HTTPNon200_NamesNormalizedURL(t *testing.T) {
	t.Parallel()

	remote := newFakeRemote(t, nil)

	_, err := remote.resolver().LoadSpec("https://example.com/my specs/spec.yaml", "")
	assertErrorContains(t, err, "fetching spec from https://example.com/my%20specs/spec.yaml: bad response from server for https://example.com/my%20specs/spec.yaml")
}

// An HTTP spec URL that only becomes a GitHub repo URL once normalized is
// fetched as a spec, so it loads the repo-root spec.yaml.
func TestLoadSpec_HTTPNormalizedToGitHubRepo_FetchesRawSpecURL(t *testing.T) {
	t.Parallel()

	remote := newFakeRemote(t, map[string]string{"raw.githubusercontent.com/u/r/main/spec.yaml": specYAML})

	cfg, err := remote.resolver().LoadSpec("https://github.com/u/r/#", "")
	assertSpecLoaded(t, cfg, err)
	assertURLs(t, remote.requestedURLs(), "https://raw.githubusercontent.com/u/r/main/spec.yaml")
}

func TestLoadSpec_ExistingLocalPathLookingLikeURL_ReadFromDisk(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "http:", "host", "spec.yaml"), specYAML)
	t.Chdir(dir)
	remote := newFakeRemote(t, nil)

	cfg, err := remote.resolver().LoadSpec("http://host/spec.yaml", "")
	assertSpecLoaded(t, cfg, err)
	assertURLs(t, remote.requestedURLs())
}

func TestLoadSpec_GitHubForms_FetchRawSpecURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		location string
		wantURL  string
	}{
		{
			name:     "repo_root_defaults_to_main",
			location: "https://github.com/u/r",
			wantURL:  "https://raw.githubusercontent.com/u/r/main/spec.yaml",
		},
		{
			name:     "repo_root_with_trailing_slash",
			location: "https://github.com/u/r/",
			wantURL:  "https://raw.githubusercontent.com/u/r/main/spec.yaml",
		},
		{
			name:     "tree_ref",
			location: "https://github.com/u/r/tree/v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/spec.yaml",
		},
		{
			name:     "https_dir_at_ref",
			location: "https://github.com/u/r/dir@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/spec.yaml",
		},
		{
			name:     "schemeless_dir_at_ref",
			location: "github.com/u/r/dir@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/spec.yaml",
		},
		{
			name:     "schemeless_repo_at_ref",
			location: "github.com/u/r@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/spec.yaml",
		},
		{
			name:     "tree_ref_with_dir",
			location: "https://github.com/u/r/tree/v1/a/dir",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/a/dir/spec.yaml",
		},
		{
			name:     "tree_ref_with_dir_and_trailing_slash",
			location: "https://github.com/u/r/tree/v1/dir/",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/spec.yaml",
		},
		{
			name:     "blob_loads_file",
			location: "https://github.com/u/r/blob/v1/dir/custom.yaml",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/custom.yaml",
		},
		{
			name:     "blob_at_repo_root",
			location: "https://github.com/u/r/blob/v1/custom.yaml",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/custom.yaml",
		},
		{
			name:     "schemeless_yaml_file_at_ref",
			location: "github.com/u/r/dir/custom.yaml@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/custom.yaml",
		},
		{
			name:     "https_yml_file_at_ref",
			location: "https://github.com/u/r/dir/custom.yml@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/custom.yml",
		},
		{
			name:     "non_yaml_path_at_ref_is_dir",
			location: "github.com/u/r/dir.d/spec.json@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir.d/spec.json/spec.yaml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			host, path, _ := strings.Cut(strings.TrimPrefix(tt.wantURL, "https://"), "/")
			remote := newFakeRemote(t, map[string]string{host + "/" + path: specYAML})

			cfg, err := remote.resolver().LoadSpec(tt.location, "")
			assertSpecLoaded(t, cfg, err)
			assertURLs(t, remote.requestedURLs(), tt.wantURL)
		})
	}
}

func TestLoadSpec_GitHubNon200_FailsNamingRawURL(t *testing.T) {
	t.Parallel()

	remote := newFakeRemote(t, nil)

	_, err := remote.resolver().LoadSpec("github.com/u/r@v1", "")
	assertErrorContains(t, err, "fetching spec from GitHub https://raw.githubusercontent.com/u/r/v1/spec.yaml: bad response from server")
}

func assertContent(t *testing.T, got []byte, err error, want string) {
	t.Helper()

	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if string(got) != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestLoadSpecTemplate_LocalSpec_ResolvesRelativeToSpec(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		location func(dir string) string
	}{
		{name: "spec_directory", location: func(dir string) string { return dir }},
		{name: "spec_file", location: func(dir string) string { return filepath.Join(dir, "spec.yaml") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "spec.yaml"), specYAML)
			writeFile(t, filepath.Join(dir, "tpl", "t.yaml"), "a: 1\n")

			got, err := LoadSpecTemplate(tt.location(dir), "tpl/t.yaml", "")
			assertContent(t, got, err, "a: 1\n")
		})
	}
}

func TestLoadSpecTemplate_LocalSpec_AbsoluteTemplateReadAsIs(t *testing.T) {
	t.Parallel()

	specDir := t.TempDir()
	writeFile(t, filepath.Join(specDir, "spec.yaml"), specYAML)
	absTemplate := filepath.Join(t.TempDir(), "elsewhere.yaml")
	writeFile(t, absTemplate, "b: 2\n")

	got, err := LoadSpecTemplate(specDir, absTemplate, "")
	assertContent(t, got, err, "b: 2\n")
}

func TestLoadSpecTemplate_LocalSpec_MissingTemplateFailsNamingPath(t *testing.T) {
	t.Parallel()

	specDir := t.TempDir()
	writeFile(t, filepath.Join(specDir, "spec.yaml"), specYAML)

	_, err := LoadSpecTemplate(specDir, "missing.yaml", "")
	assertErrorContains(t, err, filepath.Join(specDir, "missing.yaml"))
}

func TestLoadSpecTemplate_UnknownSpecLocation_Fails(t *testing.T) {
	t.Parallel()

	missing := filepath.Join(t.TempDir(), "missing")

	_, err := LoadSpecTemplate(missing, "t.yaml", "")
	assertErrorContains(t, err, "could not determine source type for path: "+missing)
}

func TestLoadSpecTemplate_RemoteSpecs_ResolveRelativeToSpec(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		location string
		wantURL  string
	}{
		{
			name:     "http_spec_drops_file_query_fragment",
			location: "https://example.com/specs/spec.yaml?v=1#top",
			wantURL:  "https://example.com/specs/tpl/t.yaml",
		},
		{
			name:     "github_dir_at_ref",
			location: "github.com/u/r/dir@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/tpl/t.yaml",
		},
		{
			name:     "github_repo_root",
			location: "https://github.com/u/r",
			wantURL:  "https://raw.githubusercontent.com/u/r/main/tpl/t.yaml",
		},
		{
			name:     "github_https_dir_at_ref",
			location: "https://github.com/u/r/dir@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/tpl/t.yaml",
		},
		{
			name:     "github_tree_ref",
			location: "https://github.com/u/r/tree/v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/tpl/t.yaml",
		},
		{
			name:     "github_tree_ref_with_dir",
			location: "https://github.com/u/r/tree/v1/a/dir",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/a/dir/tpl/t.yaml",
		},
		{
			name:     "github_blob_resolves_against_dir",
			location: "https://github.com/u/r/blob/v1/dir/spec.yaml",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/tpl/t.yaml",
		},
		{
			name:     "github_blob_at_repo_root",
			location: "https://github.com/u/r/blob/v1/spec.yaml",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/tpl/t.yaml",
		},
		{
			name:     "github_schemeless_yaml_at_ref",
			location: "github.com/u/r/dir/custom.yaml@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/tpl/t.yaml",
		},
		{
			name:     "github_https_yml_at_ref",
			location: "https://github.com/u/r/dir/custom.yml@v1",
			wantURL:  "https://raw.githubusercontent.com/u/r/v1/dir/tpl/t.yaml",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			host, path, _ := strings.Cut(strings.TrimPrefix(tt.wantURL, "https://"), "/")
			remote := newFakeRemote(t, map[string]string{host + "/" + path: "a: 1\n"})

			got, err := remote.resolver().LoadSpecTemplate(tt.location, "tpl/t.yaml", "")
			assertContent(t, got, err, "a: 1\n")
			assertURLs(t, remote.requestedURLs(), tt.wantURL)
		})
	}
}

func TestLoadSpecTemplate_RemoteTemplateURLInSpec_FetchedDirectly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		template string
		wantURL  string
	}{
		{name: "http_url", template: "https://other.example/t.yaml", wantURL: "https://other.example/t.yaml"},
		{name: "github_blob_url", template: "https://github.com/u/r/blob/v1/t.yaml", wantURL: "https://raw.githubusercontent.com/u/r/v1/t.yaml"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			specDir := t.TempDir()
			writeFile(t, filepath.Join(specDir, "spec.yaml"), specYAML)
			host, path, _ := strings.Cut(strings.TrimPrefix(tt.wantURL, "https://"), "/")
			remote := newFakeRemote(t, map[string]string{host + "/" + path: "a: 1\n"})

			got, err := remote.resolver().LoadSpecTemplate(specDir, tt.template, "")
			assertContent(t, got, err, "a: 1\n")
			assertURLs(t, remote.requestedURLs(), tt.wantURL)
		})
	}
}

// A scheme-less GitHub template is an absolute location: it never resolves
// against the spec, whatever the spec's kind.
func TestLoadSpecTemplate_SchemelessGitHubRef_FetchesRawURL(t *testing.T) {
	t.Parallel()

	localSpec := t.TempDir()
	writeFile(t, filepath.Join(localSpec, "spec.yaml"), specYAML)

	tests := []struct {
		name string
		spec string
	}{
		{name: "local_spec", spec: localSpec},
		{name: "http_spec", spec: "https://example.com/specs/spec.yaml"},
		{name: "github_spec", spec: "github.com/o/s/dir@v1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			remote := newFakeRemote(t, map[string]string{"raw.githubusercontent.com/u/r/main/x.yaml": "a: 1\n"})

			got, err := remote.resolver().LoadSpecTemplate(tt.spec, "github.com/u/r/x.yaml@main", "")
			assertContent(t, got, err, "a: 1\n")
			assertURLs(t, remote.requestedURLs(), "https://raw.githubusercontent.com/u/r/main/x.yaml")
		})
	}
}

// A remote spec must not make ymr read files from the local filesystem.
func TestLoadSpecTemplate_RemoteSpecAbsoluteTemplate_Fails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		spec string
	}{
		{name: "http_spec", spec: "https://example.com/spec.yaml"},
		{name: "github_spec", spec: "github.com/u/r/dir@v1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			absTemplate := filepath.Join(t.TempDir(), "local.yaml")
			writeFile(t, absTemplate, "secret: 1\n")
			remote := newFakeRemote(t, nil)

			got, err := remote.resolver().LoadSpecTemplate(tt.spec, absTemplate, "")
			assertErrorContains(t, err, absTemplate)
			assertErrorContains(t, err, "remote specs cannot reference local files")
			if got != nil {
				t.Fatalf("content = %q, want nil", got)
			}
			assertURLs(t, remote.requestedURLs())
		})
	}
}

func TestLoadSpecTemplate_RemoteSpecParentTraversal_Fails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		spec     string
		template string
	}{
		{name: "leading_parent", spec: "https://example.com/specs/spec.yaml", template: "../other.yaml"},
		{name: "nested_parent", spec: "github.com/u/r/dir@v1", template: "sub/../other.yaml"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			remote := newFakeRemote(t, nil)

			got, err := remote.resolver().LoadSpecTemplate(tt.spec, tt.template, "")
			assertErrorContains(t, err, "remote template path cannot contain '..'")
			if got != nil {
				t.Fatalf("content = %q, want nil", got)
			}
			assertURLs(t, remote.requestedURLs())
		})
	}
}

func TestLoadTemplate_AbsolutePath_ReadAsIs(t *testing.T) {
	t.Parallel()

	absTemplate := filepath.Join(t.TempDir(), "t.yaml")
	writeFile(t, absTemplate, "a: 1\n")

	got, err := LoadTemplate(absTemplate, "")
	assertContent(t, got, err, "a: 1\n")
}

func TestLoadTemplate_RelativeToWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "tpl", "t.yaml"), "a: 1\n")
	t.Chdir(dir)

	got, err := LoadTemplate("tpl/t.yaml", "")
	assertContent(t, got, err, "a: 1\n")
}

func TestLoadTemplate_MissingFile_FailsNamingPath(t *testing.T) {
	t.Chdir(t.TempDir())

	_, err := LoadTemplate("missing.yaml", "")
	assertErrorContains(t, err, "missing.yaml")
}

// The scheme-less GitHub form is fetched from GitHub with auth headers, even
// when a local file has the same path.
func TestLoadTemplate_SchemelessGitHubRef_FetchesRawURL(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "github.com", "u", "r", "x.yaml@main"), "local: 1\n")
	t.Chdir(dir)
	remote := newFakeRemote(t, map[string]string{"raw.githubusercontent.com/u/r/main/x.yaml": "a: 1\n"})

	got, err := remote.resolver().LoadTemplate("github.com/u/r/x.yaml@main", "secret")
	assertContent(t, got, err, "a: 1\n")
	req := remote.onlyRequest(t)
	if req.URL != "https://raw.githubusercontent.com/u/r/main/x.yaml" {
		t.Fatalf("URL = %q, want https://raw.githubusercontent.com/u/r/main/x.yaml", req.URL)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer secret" {
		t.Fatalf("Authorization = %q, want Bearer secret", got)
	}
	if got := req.Header.Get("Accept"); got != "application/vnd.github.v3.raw" {
		t.Fatalf("Accept = %q, want application/vnd.github.v3.raw", got)
	}
}

func TestLoadTemplate_LocalPathNotMatchingGitHubForm_ReadFromDisk(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "tpl", "x.yaml@main"), "a: 1\n")
	t.Chdir(dir)
	remote := newFakeRemote(t, nil)

	got, err := remote.resolver().LoadTemplate("tpl/x.yaml@main", "")
	assertContent(t, got, err, "a: 1\n")
	assertURLs(t, remote.requestedURLs())
}

// A failed GitHub fetch never falls back to a local file with the same path.
func TestLoadTemplate_SchemelessGitHubRefNotFound_FailsNamingRawURL(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "github.com", "u", "r", "x.yaml@v2"), "local: 1\n")
	t.Chdir(dir)
	remote := newFakeRemote(t, nil)

	_, err := remote.resolver().LoadTemplate("github.com/u/r/x.yaml@v2", "")
	assertErrorContains(t, err, "bad response from server for https://raw.githubusercontent.com/u/r/v2/x.yaml: 404 Not Found")
}

// Without @ref a github.com-prefixed path is not a GitHub form, so it stays
// relative to the spec.
func TestLoadSpecTemplate_LocalSpec_GitHubPrefixWithoutRef_ResolvesRelativeToSpec(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "spec.yaml"), specYAML)
	writeFile(t, filepath.Join(dir, "github.com", "u", "r", "x.yaml"), "a: 1\n")
	remote := newFakeRemote(t, nil)

	got, err := remote.resolver().LoadSpecTemplate(dir, "github.com/u/r/x.yaml", "")
	assertContent(t, got, err, "a: 1\n")
	assertURLs(t, remote.requestedURLs())
}

func TestLoadTemplate_RemoteURLs_FetchRawURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		template string
		wantURL  string
	}{
		{name: "http_url", template: "https://example.com/t.yaml", wantURL: "https://example.com/t.yaml"},
		{name: "github_blob_url", template: "https://github.com/u/r/blob/v1/dir/t.yaml", wantURL: "https://raw.githubusercontent.com/u/r/v1/dir/t.yaml"},
		{name: "github_https_file_at_ref", template: "https://github.com/u/r/dir/t.yaml@v1", wantURL: "https://raw.githubusercontent.com/u/r/v1/dir/t.yaml"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			host, path, _ := strings.Cut(strings.TrimPrefix(tt.wantURL, "https://"), "/")
			remote := newFakeRemote(t, map[string]string{host + "/" + path: "a: 1\n"})

			got, err := remote.resolver().LoadTemplate(tt.template, "")
			assertContent(t, got, err, "a: 1\n")
			assertURLs(t, remote.requestedURLs(), tt.wantURL)
		})
	}
}

func TestLoadParams_LocalFile(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		want    map[string]any
	}{
		{name: "values", content: "name: web\nreplicas: 2\n", want: map[string]any{"name": "web", "replicas": 2}},
		{name: "empty_file_gives_empty_map", content: "", want: map[string]any{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			file := filepath.Join(t.TempDir(), "params.yaml")
			writeFile(t, file, tt.content)

			got, err := LoadParams(file, "")
			if err != nil {
				t.Fatalf("LoadParams err = %v", err)
			}
			if got == nil || !maps.Equal(got, tt.want) {
				t.Errorf("LoadParams(%q) = %#v, want %#v", file, got, tt.want)
			}
		})
	}
}

func TestLoadParams_Errors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid.yaml")
	writeFile(t, invalid, "name: [unclosed\n")
	missing := filepath.Join(dir, "missing.yaml")

	_, err := LoadParams(invalid, "")
	assertErrorContains(t, err, `unmarshaling params file "`+invalid+`"`)

	_, err = LoadParams(missing, "")
	assertErrorContains(t, err, `reading params file "`+missing+`"`)
}

func TestLoadValidations_LocalFile(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "validations.yaml")
	writeFile(t, file, "- rule: params.replicas > 0\n  message: need replicas\n  targetId: [dev]\n")

	got, err := LoadValidations(file, "")
	if err != nil {
		t.Fatalf("LoadValidations err = %v", err)
	}
	want := []config.Validation{{Rule: "params.replicas > 0", Message: "need replicas", TargetID: []string{"dev"}}}
	if !slices.EqualFunc(got, want, validationsEqual) {
		t.Errorf("LoadValidations(%q) = %#v, want %#v", file, got, want)
	}
}

func validationsEqual(a, b config.Validation) bool {
	return a.Rule == b.Rule && a.Message == b.Message && slices.Equal(a.TargetID, b.TargetID)
}

func TestLoadValidations_Errors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	invalid := filepath.Join(dir, "invalid.yaml")
	writeFile(t, invalid, "rule: not-a-list\n")
	missing := filepath.Join(dir, "missing.yaml")

	_, err := LoadValidations(invalid, "")
	assertErrorContains(t, err, `unmarshaling validation file "`+invalid+`"`)

	_, err = LoadValidations(missing, "")
	assertErrorContains(t, err, `reading validation file "`+missing+`"`)
}

func TestLoadParamsAndValidations_RemoteForms_FetchRawURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		location string
		wantURL  string
	}{
		{name: "http_url", location: "https://example.com/p.yaml", wantURL: "https://example.com/p.yaml"},
		{name: "github_blob", location: "https://github.com/u/r/blob/v1/dir/p.yaml", wantURL: "https://raw.githubusercontent.com/u/r/v1/dir/p.yaml"},
		{name: "github_repo_root", location: "https://github.com/u/r", wantURL: "https://raw.githubusercontent.com/u/r/main/"},
		{name: "github_tree_ref", location: "https://github.com/u/r/tree/v1", wantURL: "https://raw.githubusercontent.com/u/r/v1/"},
		{name: "github_tree_ref_with_path", location: "https://github.com/u/r/tree/v1/dir/p.yaml", wantURL: "https://raw.githubusercontent.com/u/r/v1/dir/p.yaml"},
		{name: "github_https_file_at_ref", location: "https://github.com/u/r/dir/p.yaml@v1", wantURL: "https://raw.githubusercontent.com/u/r/v1/dir/p.yaml"},
		{name: "github_schemeless_file_at_ref", location: "github.com/u/r/dir/p.yaml@v1", wantURL: "https://raw.githubusercontent.com/u/r/v1/dir/p.yaml"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			host, path, _ := strings.Cut(strings.TrimPrefix(tt.wantURL, "https://"), "/")

			paramsRemote := newFakeRemote(t, map[string]string{host + "/" + path: "name: web\n"})
			params, err := paramsRemote.resolver().LoadParams(tt.location, "")
			if err != nil {
				t.Fatalf("LoadParams err = %v", err)
			}
			if want := map[string]any{"name": "web"}; !maps.Equal(params, want) {
				t.Errorf("LoadParams(%q) = %#v, want %#v", tt.location, params, want)
			}
			assertURLs(t, paramsRemote.requestedURLs(), tt.wantURL)

			validationsRemote := newFakeRemote(t, map[string]string{host + "/" + path: "- rule: params.ok\n"})
			validations, err := validationsRemote.resolver().LoadValidations(tt.location, "")
			if err != nil {
				t.Fatalf("LoadValidations err = %v", err)
			}
			if want := []config.Validation{{Rule: "params.ok"}}; !slices.EqualFunc(validations, want, validationsEqual) {
				t.Errorf("LoadValidations(%q) = %#v, want %#v", tt.location, validations, want)
			}
			assertURLs(t, validationsRemote.requestedURLs(), tt.wantURL)
		})
	}
}

func TestFetch_Headers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		location   string
		token      string
		wantAuth   string
		wantAccept string
	}{
		{
			name:       "token_sent_to_raw_githubusercontent",
			location:   "github.com/u/r/p.yaml@v1",
			token:      "secret",
			wantAuth:   "Bearer secret",
			wantAccept: "application/vnd.github.v3.raw",
		},
		{
			name:       "token_sent_to_github",
			location:   "https://github.com/u/r/raw/v1/p.yaml",
			token:      "secret",
			wantAuth:   "Bearer secret",
			wantAccept: "application/vnd.github.v3.raw",
		},
		{
			name:     "token_not_sent_to_other_hosts",
			location: "https://example.com/p.yaml",
			token:    "secret",
		},
		{
			name:       "no_authorization_with_empty_token",
			location:   "github.com/u/r/p.yaml@v1",
			wantAccept: "application/vnd.github.v3.raw",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			remote := newFakeRemote(t, nil)

			_, _ = remote.resolver().LoadParams(tt.location, tt.token) // Test inspects outgoing headers; 404 is expected.
			req := remote.onlyRequest(t)

			if got := req.Header.Values("Authorization"); strings.Join(got, ",") != tt.wantAuth {
				t.Errorf("Authorization = %q, want %q", got, tt.wantAuth)
			}
			if got := req.Header.Values("Accept"); strings.Join(got, ",") != tt.wantAccept {
				t.Errorf("Accept = %q, want %q", got, tt.wantAccept)
			}
			if got := req.Header.Get("Cache-Control"); got != "no-cache" {
				t.Errorf("Cache-Control = %q, want no-cache", got)
			}
		})
	}
}

func TestFetch_Errors(t *testing.T) {
	t.Parallel()

	t.Run("non_200_names_url_and_status", func(t *testing.T) {
		t.Parallel()

		remote := newFakeRemote(t, nil)

		_, err := remote.resolver().LoadTemplate("https://example.com/t.yaml", "")
		assertErrorContains(t, err, "bad response from server for https://example.com/t.yaml: 404 Not Found")
	})

	t.Run("connection_failure_names_url", func(t *testing.T) {
		t.Parallel()

		remote := newFakeRemote(t, nil)
		remote.server.Close()

		_, err := remote.resolver().LoadParams("https://example.com/p.yaml", "")
		assertErrorContains(t, err, `reading params file "https://example.com/p.yaml": fetch remote content from https://example.com/p.yaml`)
	})
}

// An HTTP spec URL that only becomes a GitHub repo URL once normalized is a
// GitHub spec: its templates resolve against raw content.
func TestLoadSpecTemplate_HTTPNormalizedToGitHubRepo_ResolvesAgainstRawContent(t *testing.T) {
	t.Parallel()

	remote := newFakeRemote(t, map[string]string{"raw.githubusercontent.com/u/r/main/t.yaml": "a: 1\n"})

	got, err := remote.resolver().LoadSpecTemplate("https://github.com/u/r/#", "t.yaml", "")
	assertContent(t, got, err, "a: 1\n")
	assertURLs(t, remote.requestedURLs(), "https://raw.githubusercontent.com/u/r/main/t.yaml")
}

func TestLoadSpec_HTTPNormalizedToGitHubRepoNon200_FailsWithGitHubWording(t *testing.T) {
	t.Parallel()

	remote := newFakeRemote(t, nil)

	_, err := remote.resolver().LoadSpec("https://github.com/u/r/#", "")
	assertErrorContains(t, err, "fetching spec from GitHub https://raw.githubusercontent.com/u/r/main/spec.yaml: bad response from server")
}

// A template joined onto a remote spec's base is requested as built, even
// when the joined URL reads as a GitHub repo root.
func TestLoadSpecTemplate_JoinedURL_RequestedAsBuilt(t *testing.T) {
	t.Parallel()

	remote := newFakeRemote(t, map[string]string{"github.com/u/r": "a: 1\n"})

	got, err := remote.resolver().LoadSpecTemplate("https://github.com/u/", "r", "")
	assertContent(t, got, err, "a: 1\n")
	assertURLs(t, remote.requestedURLs(), "https://github.com/u/r")
}
