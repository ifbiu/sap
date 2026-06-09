package build

import (
	"encoding/json"
	"fmt"
)

// Artifact is the internal contract passed to GitOps after a successful build.
type Artifact struct {
	Application  string `json:"application"`
	Project      string `json:"project"`
	Image        string `json:"image"`
	GitRevision  string `json:"gitRevision"`
	BuildName    string `json:"buildName"`
	BuildNS      string `json:"buildNamespace"`
}

// String returns a compact log/event representation.
func (a Artifact) String() string {
	return fmt.Sprintf("project=%s app=%s image=%s revision=%s build=%s/%s",
		a.Project, a.Application, a.Image, a.GitRevision, a.BuildNS, a.BuildName)
}

// JSON serializes the artifact for annotations.
func (a Artifact) JSON() (string, error) {
	b, err := json.Marshal(a)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

const (
	ArtifactAnnotation         = "sap.io/artifact"
	ArtifactGitOpsCommitAnnotation = "sap.io/artifact-gitops-commit"
)

// ParseArtifact reads artifact JSON from a Build annotation.
func ParseArtifact(raw string) (Artifact, error) {
	var a Artifact
	if raw == "" {
		return a, fmt.Errorf("empty artifact")
	}
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		return a, err
	}
	return a, nil
}
