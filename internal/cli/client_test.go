package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateBuild(t *testing.T) {
	var gotMethod, gotPath string
	var body map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"name":"hello-http-1","application":"hello-http","phase":"Pending"}`))
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, Token: "t"})
	b, err := c.CreateBuild("myteam", "hello-http", "main")
	if err != nil {
		t.Fatal(err)
	}
	if gotMethod != http.MethodPost {
		t.Fatalf("method=%s", gotMethod)
	}
	if gotPath != "/api/v1/projects/myteam/applications/hello-http/builds" {
		t.Fatalf("path=%s", gotPath)
	}
	if body["gitRevision"] != "main" {
		t.Fatalf("body=%v", body)
	}
	if b.Name != "hello-http-1" {
		t.Fatalf("build=%+v", b)
	}
}

func TestRunAppDeploy(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/api/v1/projects/myteam/applications/demo/builds":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"name":"demo-1","application":"demo"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("SAP_API_URL", srv.URL)
	t.Setenv("SAP_TOKEN", "dev")

	var out bytes.Buffer
	code := Run([]string{"sap", "app", "deploy", "-p", "myteam", "-n", "demo"}, &out, &out)
	if code != 0 {
		t.Fatalf("exit=%d out=%s", code, out.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("demo-1")) {
		t.Fatalf("output=%s", out.String())
	}
}
