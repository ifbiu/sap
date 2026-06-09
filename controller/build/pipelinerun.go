package build

import (
	"fmt"
	"sort"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/gitlab"
	"github.com/candide/sap/internal/k8s"
)

const (
	PipelineName       = "sap-build-standard"
	LabelManagedBy     = "sap.io/managed-by"
	LabelBuildName     = "sap.io/build"
	LabelBuildNS       = "sap.io/build-namespace"
	LabelApplication   = "sap.io/application"
	LabelProject       = "sap.io/project"
	ManagedByValue     = "sap-controller"
	DefaultPipelineNS  = "sap-myteam"
	DefaultHostAliasIP = "10.10.151.21"
)

// Config for Tekton integration.
type Config struct {
	PipelineNamespace string
	PipelineName      string
	ServiceAccount    string
	HostAliasIP       string
	Disabled          bool
}

// ConfigFromEnv reads build/Tekton settings.
func ConfigFromEnv() Config {
	ns := envOr("SAP_BUILD_PIPELINE_NAMESPACE", DefaultPipelineNS)
	return Config{
		PipelineNamespace: ns,
		PipelineName:      envOr("SAP_BUILD_PIPELINE_NAME", PipelineName),
		ServiceAccount:    envOr("SAP_BUILD_SERVICE_ACCOUNT", "sap-tekton-builder"),
		HostAliasIP:       envOr("SAP_BUILD_HOST_ALIAS_IP", DefaultHostAliasIP),
		Disabled:          envOr("SAP_BUILD_DISABLED", "") == "true" || envOr("SAP_BUILD_DISABLED", "") == "1",
	}
}

func envOr(key, def string) string {
	// small helper without importing os in many files — use build package local
	if v := getenv(key); v != "" {
		return v
	}
	return def
}

// RenderPipelineRun builds an unstructured Tekton PipelineRun for a Build + Application.
// includeGitAuth binds optional git-auth workspace when gitlab-clone secret exists.
func RenderPipelineRun(cfg Config, b *sapv1alpha1.Build, app *sapv1alpha1.Application, buildArgs map[string]string, includeGitAuth bool) (*unstructured.Unstructured, error) {
	if b == nil || app == nil {
		return nil, fmt.Errorf("build and application are required")
	}
	revision := strings.TrimSpace(b.Spec.GitRevision)
	if revision == "" {
		revision = strings.TrimSpace(app.Spec.Source.Branch)
	}
	if revision == "" {
		revision = "main"
	}
	dockerfile := "Dockerfile"
	if app.Spec.Source.Dockerfile != "" {
		dockerfile = app.Spec.Source.Dockerfile
	}
	context := "./"
	if app.Spec.Source.SubPath != "" {
		context = strings.TrimPrefix(app.Spec.Source.SubPath, "/")
	}
	gitURL := gitlab.NormalizeGitURL(app.Spec.Source.GitURL, gitlab.LoadConfig())
	imageRepo := k8s.HarborImageRepo(app.Spec.Project, app.Name)
	imageTag := sanitizeTag(revision)
	params := []interface{}{
		param("git-url", gitURL),
		param("git-revision", revision),
		param("image-repo", imageRepo),
		param("image-tag", imageTag),
		param("dockerfile", dockerfile),
		param("context", context),
		param("build-name", b.Name),
		param("build-namespace", b.Namespace),
	}
	if len(buildArgs) > 0 {
		params = append(params, param("build-args", strings.Join(kanikoBuildArgs(buildArgs), "\n")))
	}

	pr := &unstructured.Unstructured{}
	pr.SetAPIVersion("tekton.dev/v1")
	pr.SetKind("PipelineRun")
	pr.SetName(b.Name)
	pr.SetNamespace(b.Namespace)
	pr.SetLabels(map[string]string{
		LabelManagedBy:   ManagedByValue,
		LabelBuildName:   b.Name,
		LabelBuildNS:     b.Namespace,
		LabelApplication: app.Name,
		LabelProject:     app.Spec.Project,
	})
	workspaces := []interface{}{
		map[string]interface{}{
			"name": "shared-source",
			"volumeClaimTemplate": map[string]interface{}{
				"spec": map[string]interface{}{
					"accessModes": []interface{}{"ReadWriteOnce"},
					"resources": map[string]interface{}{
						"requests": map[string]interface{}{
							"storage": "1Gi",
						},
					},
				},
			},
		},
		map[string]interface{}{
			"name": "docker-credentials",
			"secret": map[string]interface{}{
				"secretName": "harbor-push",
				"items": []interface{}{
					map[string]interface{}{
						"key":  ".dockerconfigjson",
						"path": "config.json",
					},
				},
			},
		},
	}
	if includeGitAuth {
		workspaces = append(workspaces, map[string]interface{}{
			"name": "git-auth",
			"secret": map[string]interface{}{
				"secretName": "gitlab-clone",
				"items": []interface{}{
					map[string]interface{}{"key": "username", "path": "username"},
					map[string]interface{}{"key": "password", "path": "password"},
				},
			},
		})
	}
	pr.Object["spec"] = map[string]interface{}{
		"pipelineRef": map[string]interface{}{
			"name": cfg.PipelineName,
		},
		"params":     params,
		"workspaces": workspaces,
		"taskRunTemplate": map[string]interface{}{
			"serviceAccountName": cfg.ServiceAccount,
			"podTemplate": map[string]interface{}{
				"hostAliases": []interface{}{
					map[string]interface{}{
						"ip": cfg.HostAliasIP,
						"hostnames": []interface{}{
							"gitlab.candide.local",
							"harbor.candide.local",
						},
					},
				},
			},
		},
	}
	return pr, nil
}

func param(name, value string) map[string]interface{} {
	return map[string]interface{}{"name": name, "value": value}
}

func kanikoBuildArgs(args map[string]string) []string {
	keys := make([]string, 0, len(args))
	for key := range args {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		out = append(out, "--build-arg="+key+"="+args[key])
	}
	return out
}

func sanitizeTag(tag string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "latest"
	}
	// Harbor tag: allow [a-zA-Z0-9_][a-zA-Z0-9._-]{0,127}
	tag = strings.ReplaceAll(tag, "/", "-")
	if len(tag) > 128 {
		tag = tag[:128]
	}
	return tag
}
