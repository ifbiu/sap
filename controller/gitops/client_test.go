package gitops

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/candide/sap/controller/runtime"
)

func TestClientWriteAndCommitLocal(t *testing.T) {
	dir := t.TempDir()
	r, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	w, err := r.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("init"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Add("README.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Commit("init", &git.CommitOptions{
		Author: &object.Signature{Name: "test", Email: "t@t.com"},
	}); err != nil {
		t.Fatal(err)
	}

	c := &Client{
		cfg: Config{
			Enabled:      true,
			LocalPath:    dir,
			AuthorName:   "test",
			AuthorEmail:  "t@t.com",
			PushDisabled: true,
		},
		repo: r,
	}

	spec := runtime.RuntimeSpec{
		Name: "demo", Namespace: "sap-myteam", Project: "myteam", Runtime: runtime.RuntimeHTTP,
		Network: runtime.NetworkSpec{Port: 8080},
		Scaling: runtime.ScalingSpec{MaxScale: 5},
	}
	body, err := RenderKnativeManifest(spec, "demo", "myteam", "u1", 1)
	if err != nil {
		t.Fatal(err)
	}
	changed, err := c.WriteApplicationManifest(context.Background(), "myteam", "demo", "sap-myteam", body)
	if err != nil || !changed {
		t.Fatalf("write: changed=%v err=%v", changed, err)
	}
	hash, err := c.CommitAndPush(context.Background(), CommitMessage("myteam", "demo", 1), "projects/myteam/apps/demo/knative.yaml")
	if err != nil || hash == "" {
		t.Fatalf("commit: %v %s", err, hash)
	}
	if _, err := os.Stat(filepath.Join(dir, "projects/myteam/apps/demo/knative.yaml")); err != nil {
		t.Fatal(err)
	}
}
