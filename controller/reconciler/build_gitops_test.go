package reconciler

import (
	"testing"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	sapbuild "github.com/candide/sap/controller/build"
)

func TestValidateBuildArtifactImageRequiresProjectHarborRepo(t *testing.T) {
	app := &sapv1alpha1.Application{
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "myteam",
		},
	}
	app.Name = "hello"

	if err := validateBuildArtifactImage(app, sapbuild.Artifact{Image: "harbor.candide.local/sap-myteam/hello@sha256:abc"}); err != nil {
		t.Fatal(err)
	}
	if err := validateBuildArtifactImage(app, sapbuild.Artifact{Image: "harbor.candide.local/sap-other/hello@sha256:abc"}); err == nil {
		t.Fatal("expected foreign Harbor namespace to be rejected")
	}
}
