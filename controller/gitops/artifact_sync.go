package gitops

import (
	"context"
	"fmt"
	"strings"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	sapbuild "github.com/candide/sap/controller/build"
	"github.com/candide/sap/controller/runtime/mapper"
)

// SyncArtifact renders knative.yaml with the built image digest and commits to deploy repo.
// Only call for successful builds. Does not invoke Argo CD.
func (c *Client) SyncArtifact(ctx context.Context, app *sapv1alpha1.Application, artifact sapbuild.Artifact) (commit string, err error) {
	if app == nil {
		return "", fmt.Errorf("application is nil")
	}
	if artifact.Image == "" || !strings.Contains(artifact.Image, "@sha256:") {
		return "", fmt.Errorf("artifact image must include digest (@sha256:)")
	}
	if artifact.Application != app.Name || artifact.Project != app.Spec.Project {
		return "", fmt.Errorf("artifact app/project mismatch: got %s/%s want %s/%s",
			artifact.Project, artifact.Application, app.Spec.Project, app.Name)
	}
	if !c.Enabled() {
		return "", nil
	}

	spec, err := mapper.ApplicationToRuntimeSpec(app)
	if err != nil {
		return "", err
	}
	spec.Image = artifact.Image

	manifest, err := RenderKnativeManifest(spec, app.Name, app.Spec.Project, string(app.UID), app.Generation)
	if err != nil {
		return "", err
	}

	changed, err := c.WriteApplicationManifest(ctx, app.Spec.Project, app.Name, app.Namespace, manifest)
	if err != nil {
		return "", err
	}
	if !changed {
		return "", nil
	}
	manifestPath, _, _ := ApplicationPaths(app.Spec.Project, app.Name)
	msg := ArtifactCommitMessage(app.Spec.Project, app.Name, artifact.BuildName, artifact.Image)
	return c.CommitAndPush(ctx, msg, manifestPath)
}

// ArtifactCommitMessage builds a git commit message for image promotion.
func ArtifactCommitMessage(project, app, buildName, image string) string {
	short := image
	if i := strings.Index(image, "@sha256:"); i > 0 {
		short = image[i+1:]
		if len(short) > 19 {
			short = short[:19]
		}
	}
	return fmt.Sprintf("sap: artifact application/%s/%s build=%s image=%s", project, app, buildName, short)
}
