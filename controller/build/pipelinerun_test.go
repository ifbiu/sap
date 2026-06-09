package build

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

func TestRenderPipelineRun(t *testing.T) {
	b := &sapv1alpha1.Build{
		ObjectMeta: metav1.ObjectMeta{Name: "b1", Namespace: "sap-myteam"},
		Spec:       sapv1alpha1.BuildSpec{Application: "myapp", GitRevision: "main"},
	}
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "myapp", Namespace: "sap-myteam"},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "myteam",
			Source: sapv1alpha1.ApplicationSource{
				GitURL:     "http://gitlab.candide.local/myteam/myapp.git",
				Branch:     "main",
				Dockerfile: "Dockerfile",
				SubPath:    "./",
			},
		},
	}
	pr, err := RenderPipelineRun(Config{}, b, app, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if pr.GetName() != "b1" || pr.GetNamespace() != "sap-myteam" {
		t.Fatalf("metadata: %s/%s", pr.GetNamespace(), pr.GetName())
	}
	if FindParam(pr, "image-repo") != "harbor.candide.local/sap-myteam/myapp" {
		t.Fatalf("image-repo: %s", FindParam(pr, "image-repo"))
	}
}

func TestRenderPipelineRunNormalizesHTTPSGitLab(t *testing.T) {
	b := &sapv1alpha1.Build{
		ObjectMeta: metav1.ObjectMeta{Name: "b2", Namespace: "sap-myteam"},
		Spec:       sapv1alpha1.BuildSpec{Application: "myapp"},
	}
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "myapp", Namespace: "sap-myteam"},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "myteam",
			Source: sapv1alpha1.ApplicationSource{
				GitURL: "https://gitlab.candide.local/myteam/myapp.git",
			},
		},
	}
	pr, err := RenderPipelineRun(Config{}, b, app, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := FindParam(pr, "git-url"); got != "http://gitlab.candide.local/myteam/myapp.git" {
		t.Fatalf("git-url: %q", got)
	}
}

func TestRenderPipelineRunBuildArgs(t *testing.T) {
	b := &sapv1alpha1.Build{
		ObjectMeta: metav1.ObjectMeta{Name: "b3", Namespace: "sap-myteam"},
		Spec:       sapv1alpha1.BuildSpec{Application: "myapp", GitRevision: "main"},
	}
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "myapp", Namespace: "sap-myteam"},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "myteam",
			Source: sapv1alpha1.ApplicationSource{
				GitURL: "http://gitlab.candide.local/myteam/myapp.git",
			},
		},
	}
	pr, err := RenderPipelineRun(Config{}, b, app, map[string]string{
		"https_proxy": "http://proxy.candide.local:7890",
		"http_proxy":  "http://proxy.candide.local:7890",
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	got := FindParam(pr, "build-args")
	want := "--build-arg=http_proxy=http://proxy.candide.local:7890\n--build-arg=https_proxy=http://proxy.candide.local:7890"
	if got != want {
		t.Fatalf("build-args:\n%s", got)
	}
}

func TestParsePipelineRunSucceeded(t *testing.T) {
	pr := &unstructured.Unstructured{Object: map[string]interface{}{
		"status": map[string]interface{}{
			"conditions": []interface{}{
				map[string]interface{}{
					"type":   "Succeeded",
					"status": "True",
				},
			},
			"pipelineResults": []interface{}{
				map[string]interface{}{
					"name":  "image",
					"value": "harbor.candide.local/sap-myteam/myapp@sha256:abc",
				},
			},
		},
	}}
	st := ParsePipelineRunStatus(pr)
	if st.Phase != "Succeeded" || st.Image == "" {
		t.Fatalf("state: %+v", st)
	}
}

func TestTerminalPhase(t *testing.T) {
	if !TerminalPhase("Succeeded") || !TerminalPhase("Failed") {
		t.Fatal("terminal")
	}
	if TerminalPhase("Running") {
		t.Fatal("running not terminal")
	}
}
