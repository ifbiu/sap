package harbor

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEnsureProjectCreates(t *testing.T) {
	var created bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2.0/projects/sap-demo":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2.0/projects":
			created = true
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cfg := Config{BaseURL: srv.URL, Username: "admin", Password: "x", Enabled: true}
	if err := EnsureProject(context.Background(), cfg, "demo"); err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected POST create")
	}
}

func TestEnsureProjectSkipsWhenExists(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	cfg := Config{BaseURL: srv.URL, Username: "a", Password: "b", Enabled: true}
	if err := EnsureProject(context.Background(), cfg, "myteam"); err != nil {
		t.Fatal(err)
	}
}
