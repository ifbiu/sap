package gitops

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	sapbuild "github.com/candide/sap/controller/build"
)

func TestArtifactCommitMessage(t *testing.T) {
	msg := ArtifactCommitMessage("myteam", "myapp", "b1", "harbor.candide.local/sap-myteam/myapp@sha256:abc123")
	if !strings.Contains(msg, "artifact") || !strings.Contains(msg, "myapp") {
		t.Fatalf("message: %s", msg)
	}
}

func TestSyncArtifactValidation(t *testing.T) {
	c := &Client{}
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "myapp", Namespace: "sap-myteam"},
		Spec:       sapv1alpha1.ApplicationSpec{Project: "myteam", Runtime: "http"},
	}
	_, err := c.SyncArtifact(nil, app, sapbuild.Artifact{
		Application: "other",
		Project:     "myteam",
		Image:       "harbor.candide.local/sap-myteam/myapp@sha256:abc",
	})
	if err == nil {
		t.Fatal("expected mismatch error")
	}
}
