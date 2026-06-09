package gitlab

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func httptestGitlab(t *testing.T, routes map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	for p, h := range routes {
		mux.HandleFunc(p, h)
	}
	return httptest.NewServer(mux)
}

func TestNormalizeGitURL(t *testing.T) {
	cfg := Config{BaseURL: "http://gitlab.candide.local"}
	cases := []struct {
		in, want string
	}{
		{"https://gitlab.candide.local/devops/cctest1.git", "http://gitlab.candide.local/devops/cctest1.git"},
		{"http://gitlab.candide.local/myteam/app.git", "http://gitlab.candide.local/myteam/app.git"},
		{"https://github.com/org/repo.git", "https://github.com/org/repo.git"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizeGitURL(tc.in, cfg); got != tc.want {
			t.Errorf("NormalizeGitURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseGitURL(t *testing.T) {
	g, r, ok := ParseGitURL("http://gitlab.candide.local/myteam/hello-http.git")
	if !ok || g != "myteam" || r != "hello-http" {
		t.Fatalf("got %s %s %v", g, r, ok)
	}
}

func TestCheckSourceNotFound(t *testing.T) {
	srv := httptestGitlab(t, map[string]http.HandlerFunc{
		"/api/v4/projects/myteam%2Fmissing": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		},
	})
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "t", Enabled: true})
	ch := c.CheckSource(srv.URL+"/myteam/missing.git", "main", "myteam", "missing")
	if ch.Ready || ch.Phase != "not_found" {
		t.Fatalf("%+v", ch)
	}
	if ch.Hint == "" {
		t.Fatal("expected hint")
	}
}

func TestCheckSourceEmpty(t *testing.T) {
	srv := httptestGitlab(t, map[string]http.HandlerFunc{
		"/api/v4/projects/myteam%2Fempty": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"path_with_namespace":"myteam/empty","empty_repo":true,"web_url":"http://x/myteam/empty","default_branch":"main"}`))
		},
	})
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "t", Enabled: true})
	ch := c.CheckSource(srv.URL+"/myteam/empty.git", "main", "myteam", "empty")
	if ch.Ready || ch.Phase != "empty" {
		t.Fatalf("%+v", ch)
	}
}

func TestCommitFilesCreatesCommitActions(t *testing.T) {
	srv := httptestGitlab(t, map[string]http.HandlerFunc{
		"/api/v4/projects/myteam%2Fhello": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"path_with_namespace":"myteam/hello","default_branch":"main"}`))
		},
		"/api/v4/projects/myteam%2Fhello/repository/files/handler.py": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		},
		"/api/v4/projects/myteam%2Fhello/repository/commits": func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Fatalf("method %s", r.Method)
			}
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"action":"create"`) || !strings.Contains(string(body), `"file_path":"handler.py"`) {
				t.Fatalf("body %s", body)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"abc123"}`))
		},
	})
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "t", Enabled: true})
	commit, err := c.CommitFiles(context.Background(), "myteam", "hello", "main", "save", []FileAction{{Path: "handler.py", Content: "print('hi')"}})
	if err != nil {
		t.Fatal(err)
	}
	if commit != "abc123" {
		t.Fatalf("commit %q", commit)
	}
}

func TestCommitFilesCreatesMissingProject(t *testing.T) {
	srv := httptestGitlab(t, map[string]http.HandlerFunc{
		"/api/v4/projects/myteam%2Fnewfn": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		},
		"/api/v4/groups/myteam": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":42,"path":"myteam","full_path":"myteam"}`))
		},
		"/api/v4/projects": func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Fatalf("method %s", r.Method)
			}
			body, _ := io.ReadAll(r.Body)
			for _, want := range []string{`"namespace_id":42`, `"path":"newfn"`, `"initialize_with_readme":true`} {
				if !strings.Contains(string(body), want) {
					t.Fatalf("body missing %s: %s", want, body)
				}
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"path_with_namespace":"myteam/newfn","default_branch":"main"}`))
		},
		"/api/v4/projects/myteam%2Fnewfn/repository/files/handler.py": func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		},
		"/api/v4/projects/myteam%2Fnewfn/repository/commits": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"def456"}`))
		},
	})
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "t", Enabled: true})
	commit, err := c.CommitFiles(context.Background(), "myteam", "newfn", "main", "save", []FileAction{{Path: "handler.py", Content: "print('hi')"}})
	if err != nil {
		t.Fatal(err)
	}
	if commit != "def456" {
		t.Fatalf("commit %q", commit)
	}
}
