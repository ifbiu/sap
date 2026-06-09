package cleanup

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/build"
	"github.com/candide/sap/controller/gitops"
	"github.com/candide/sap/internal/gitlab"
	"github.com/candide/sap/internal/k8s"
	"github.com/candide/sap/internal/server/dto"
)

var (
	argoAppGVK = schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "Application"}
	ksvcGVK    = schema.GroupVersionKind{Group: "serving.knative.dev", Version: "v1", Kind: "Service"}
	dmGVK      = schema.GroupVersionKind{Group: "serving.knative.dev", Version: "v1beta1", Kind: "DomainMapping"}
	prGVK      = schema.GroupVersionKind{Group: "tekton.dev", Version: "v1", Kind: "PipelineRun"}
)

// DeleteApplication removes optional related resources then the Application CR.
func DeleteApplication(
	ctx context.Context,
	cl client.Client,
	project, name string,
	app *sapv1alpha1.Application,
	opts dto.DeleteApplicationCleanupOptions,
) ([]dto.DeleteApplicationResult, error) {
	var results []dto.DeleteApplicationResult

	if opts.DeployGit {
		results = append(results, deleteDeployGit(ctx, project, name, app.Generation))
	}
	if opts.ArgoCD {
		results = append(results, deleteArgoCD(ctx, cl, project, name, opts.Runtime))
	}
	if opts.Runtime {
		results = append(results, deleteRuntime(ctx, cl, app)...)
	}
	if opts.Tekton {
		results = append(results, deleteTekton(ctx, cl, project, name)...)
	}
	if opts.GitLab {
		results = append(results, deleteGitLabRepo(app.Spec.Source.GitURL))
	}
	if opts.Harbor {
		results = append(results, dto.DeleteApplicationResult{
			Item:    "harbor",
			Skipped: true,
			Error:   "Harbor 镜像清理暂未实现，请在 Harbor UI 手动删除",
		})
	}

	if opts.Application {
		r := deleteApplicationCR(ctx, cl, app)
		results = append(results, r)
		if r.Error != "" {
			return results, fmt.Errorf("%s", r.Error)
		}
	}

	return results, nil
}

// DeleteFunction removes optional function-related resources then the Function CR.
func DeleteFunction(
	ctx context.Context,
	cl client.Client,
	project, name string,
	fn *sapv1alpha1.Function,
	opts dto.DeleteFunctionCleanupOptions,
) ([]dto.DeleteFunctionResult, error) {
	var results []dto.DeleteFunctionResult
	ns := k8s.ProjectNamespace(project)

	if opts.Workspace {
		results = append(results, deleteFunctionWorkspace(ctx, cl, ns, name)...)
	}
	if opts.Schedules {
		results = append(results, deleteFunctionSchedules(ctx, cl, ns, name))
	}

	var app sapv1alpha1.Application
	appFound := false
	if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &app); err == nil {
		appFound = true
	} else if !apierrors.IsNotFound(err) {
		results = append(results, dto.DeleteFunctionResult{Item: "application", Error: err.Error()})
	}
	if appFound {
		appOpts := dto.DeleteApplicationCleanupOptions{
			Application: opts.Application,
			DeployGit:   opts.DeployGit,
			Tekton:      opts.Tekton,
			ArgoCD:      opts.ArgoCD,
			Runtime:     opts.Runtime,
			GitLab:      opts.GitLab,
			Harbor:      opts.Harbor,
		}
		appResults, err := DeleteApplication(ctx, cl, project, name, &app, appOpts)
		results = append(results, appResults...)
		if err != nil {
			return results, err
		}
	} else if opts.Application || opts.DeployGit || opts.Tekton || opts.ArgoCD || opts.Runtime || opts.GitLab || opts.Harbor {
		results = append(results, dto.DeleteFunctionResult{Item: "application", Skipped: true})
		if opts.GitLab {
			results = append(results, deleteGitLabRepo(fn.Spec.Source.RepoURL))
		}
	}

	if opts.Function {
		r := deleteFunctionCR(ctx, cl, fn)
		results = append(results, r)
		if r.Error != "" {
			return results, fmt.Errorf("%s", r.Error)
		}
	}
	return results, nil
}

func deleteRuntime(ctx context.Context, cl client.Client, app *sapv1alpha1.Application) []dto.DeleteApplicationResult {
	var out []dto.DeleteApplicationResult
	ns := app.Namespace

	ksvc := &unstructured.Unstructured{}
	ksvc.SetGroupVersionKind(ksvcGVK)
	if err := cl.Get(ctx, types.NamespacedName{Name: app.Name, Namespace: ns}, ksvc); err != nil {
		if apierrors.IsNotFound(err) {
			out = append(out, dto.DeleteApplicationResult{Item: "knative-service", Skipped: true})
		} else {
			out = append(out, dto.DeleteApplicationResult{Item: "knative-service", Error: err.Error()})
		}
	} else if err := cl.Delete(ctx, ksvc, client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil {
		out = append(out, dto.DeleteApplicationResult{Item: "knative-service", Error: err.Error()})
	} else {
		out = append(out, dto.DeleteApplicationResult{Item: "knative-service", Deleted: true})
	}

	dmList := &unstructured.UnstructuredList{}
	dmList.SetGroupVersionKind(dmGVK)
	if err := cl.List(ctx, dmList, client.InNamespace(ns)); err != nil {
		out = append(out, dto.DeleteApplicationResult{Item: "domain-mapping", Error: err.Error()})
		return out
	}
	deleted := 0
	for i := range dmList.Items {
		dm := &dmList.Items[i]
		if !domainMappingRefsService(dm.Object, app.Name) {
			continue
		}
		if err := cl.Delete(ctx, dm, client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil && !apierrors.IsNotFound(err) {
			out = append(out, dto.DeleteApplicationResult{Item: "domain-mapping:" + dm.GetName(), Error: err.Error()})
			continue
		}
		deleted++
	}
	if deleted == 0 {
		out = append(out, dto.DeleteApplicationResult{Item: "domain-mapping", Skipped: true})
	} else {
		out = append(out, dto.DeleteApplicationResult{Item: "domain-mapping", Deleted: true})
	}
	return out
}

func domainMappingRefsService(obj map[string]interface{}, serviceName string) bool {
	ref, _ := nestedMap(obj, "spec", "ref")
	if ref == nil {
		return false
	}
	return fmt.Sprint(ref["name"]) == serviceName && fmt.Sprint(ref["kind"]) == "Service"
}

func deleteTekton(ctx context.Context, cl client.Client, project, appName string) []dto.DeleteApplicationResult {
	var out []dto.DeleteApplicationResult
	ns := k8s.ProjectNamespace(project)

	var builds sapv1alpha1.BuildList
	if err := cl.List(ctx, &builds, client.InNamespace(ns)); err != nil {
		out = append(out, dto.DeleteApplicationResult{Item: "builds", Error: err.Error()})
	} else {
		n := 0
		for i := range builds.Items {
			if builds.Items[i].Spec.Application != appName {
				continue
			}
			if err := cl.Delete(ctx, &builds.Items[i]); err != nil && !apierrors.IsNotFound(err) {
				out = append(out, dto.DeleteApplicationResult{Item: "build:" + builds.Items[i].Name, Error: err.Error()})
				continue
			}
			n++
		}
		if n == 0 {
			out = append(out, dto.DeleteApplicationResult{Item: "builds", Skipped: true})
		} else {
			out = append(out, dto.DeleteApplicationResult{Item: "builds", Deleted: true})
		}
	}

	prList := &unstructured.UnstructuredList{}
	prList.SetGroupVersionKind(prGVK)
	if err := cl.List(ctx, prList, client.InNamespace(ns), client.MatchingLabels{
		build.LabelApplication: appName,
	}); err != nil {
		out = append(out, dto.DeleteApplicationResult{Item: "pipelineruns", Error: err.Error()})
	} else {
		n := 0
		for i := range prList.Items {
			if err := cl.Delete(ctx, &prList.Items[i], client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil && !apierrors.IsNotFound(err) {
				out = append(out, dto.DeleteApplicationResult{Item: "pipelinerun:" + prList.Items[i].GetName(), Error: err.Error()})
				continue
			}
			n++
		}
		if n == 0 {
			out = append(out, dto.DeleteApplicationResult{Item: "pipelineruns", Skipped: true})
		} else {
			out = append(out, dto.DeleteApplicationResult{Item: "pipelineruns", Deleted: true})
		}
	}
	return out
}

func deleteArgoCD(ctx context.Context, cl client.Client, project, appName string, runtimeCleanup bool) dto.DeleteApplicationResult {
	name := k8s.ArgoApplicationName(project, appName)
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(argoAppGVK)
	key := types.NamespacedName{Name: name, Namespace: k8s.ArgoCDNamespace}
	if err := cl.Get(ctx, key, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return dto.DeleteApplicationResult{Item: "argocd", Skipped: true}
		}
		return dto.DeleteApplicationResult{Item: "argocd", Error: err.Error()}
	}
	if runtimeCleanup && len(obj.GetFinalizers()) > 0 {
		obj.SetFinalizers(nil)
		if err := cl.Update(ctx, obj); err != nil && !apierrors.IsNotFound(err) {
			return dto.DeleteApplicationResult{Item: "argocd", Error: err.Error()}
		}
	}
	if err := cl.Delete(ctx, obj, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil {
		return dto.DeleteApplicationResult{Item: "argocd", Error: err.Error()}
	}
	return dto.DeleteApplicationResult{Item: "argocd", Deleted: true}
}

func deleteDeployGit(ctx context.Context, project, appName string, generation int64) dto.DeleteApplicationResult {
	gitClient, err := gitops.NewClient()
	if err != nil {
		return dto.DeleteApplicationResult{Item: "deploy-git", Error: err.Error()}
	}
	if !gitClient.Enabled() {
		return dto.DeleteApplicationResult{Item: "deploy-git", Skipped: true}
	}
	if _, err := gitClient.RemoveApplication(ctx, project, appName, generation); err != nil {
		return dto.DeleteApplicationResult{Item: "deploy-git", Error: err.Error()}
	}
	return dto.DeleteApplicationResult{Item: "deploy-git", Deleted: true}
}

func deleteGitLabRepo(gitURL string) dto.DeleteApplicationResult {
	gl := gitlab.NewClient(gitlab.LoadConfig())
	if !gl.Enabled() {
		return dto.DeleteApplicationResult{Item: "gitlab", Skipped: true, Error: "GitLab 未配置"}
	}
	path, ok := gitlab.ProjectPathFromGitURL(gitURL)
	if !ok {
		return dto.DeleteApplicationResult{Item: "gitlab", Error: "无法解析 Git 仓库地址"}
	}
	if err := gl.DeleteProject(path); err != nil {
		return dto.DeleteApplicationResult{Item: "gitlab", Error: err.Error()}
	}
	return dto.DeleteApplicationResult{Item: "gitlab", Deleted: true}
}

func deleteApplicationCR(ctx context.Context, cl client.Client, app *sapv1alpha1.Application) dto.DeleteApplicationResult {
	if err := cl.Delete(ctx, app); err != nil {
		if apierrors.IsNotFound(err) {
			return dto.DeleteApplicationResult{Item: "application", Skipped: true}
		}
		return dto.DeleteApplicationResult{Item: "application", Error: err.Error()}
	}
	return dto.DeleteApplicationResult{Item: "application", Deleted: true}
}

func deleteFunctionCR(ctx context.Context, cl client.Client, fn *sapv1alpha1.Function) dto.DeleteFunctionResult {
	if err := cl.Delete(ctx, fn); err != nil {
		if apierrors.IsNotFound(err) {
			return dto.DeleteFunctionResult{Item: "function", Skipped: true}
		}
		return dto.DeleteFunctionResult{Item: "function", Error: err.Error()}
	}
	return dto.DeleteFunctionResult{Item: "function", Deleted: true}
}

func deleteFunctionWorkspace(ctx context.Context, cl client.Client, ns, functionName string) []dto.DeleteFunctionResult {
	name := functionWorkspaceName(functionName)
	out := []dto.DeleteFunctionResult{
		deleteDeployment(ctx, cl, ns, name, "workspace-deployment"),
		deleteService(ctx, cl, ns, name, "workspace-service"),
		deleteConfigMap(ctx, cl, ns, functionWorkspaceConfigMapName(functionName), "workspace-snapshot"),
	}
	return out
}

func deleteDeployment(ctx context.Context, cl client.Client, ns, name, item string) dto.DeleteFunctionResult {
	var dep appsv1.Deployment
	if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &dep); err != nil {
		if apierrors.IsNotFound(err) {
			return dto.DeleteFunctionResult{Item: item, Skipped: true}
		}
		return dto.DeleteFunctionResult{Item: item, Error: err.Error()}
	}
	if err := cl.Delete(ctx, &dep, client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil && !apierrors.IsNotFound(err) {
		return dto.DeleteFunctionResult{Item: item, Error: err.Error()}
	}
	return dto.DeleteFunctionResult{Item: item, Deleted: true}
}

func deleteService(ctx context.Context, cl client.Client, ns, name, item string) dto.DeleteFunctionResult {
	var svc corev1.Service
	if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &svc); err != nil {
		if apierrors.IsNotFound(err) {
			return dto.DeleteFunctionResult{Item: item, Skipped: true}
		}
		return dto.DeleteFunctionResult{Item: item, Error: err.Error()}
	}
	if err := cl.Delete(ctx, &svc); err != nil && !apierrors.IsNotFound(err) {
		return dto.DeleteFunctionResult{Item: item, Error: err.Error()}
	}
	return dto.DeleteFunctionResult{Item: item, Deleted: true}
}

func deleteConfigMap(ctx context.Context, cl client.Client, ns, name, item string) dto.DeleteFunctionResult {
	var cm corev1.ConfigMap
	if err := cl.Get(ctx, types.NamespacedName{Name: name, Namespace: ns}, &cm); err != nil {
		if apierrors.IsNotFound(err) {
			return dto.DeleteFunctionResult{Item: item, Skipped: true}
		}
		return dto.DeleteFunctionResult{Item: item, Error: err.Error()}
	}
	if err := cl.Delete(ctx, &cm); err != nil && !apierrors.IsNotFound(err) {
		return dto.DeleteFunctionResult{Item: item, Error: err.Error()}
	}
	return dto.DeleteFunctionResult{Item: item, Deleted: true}
}

func deleteFunctionSchedules(ctx context.Context, cl client.Client, ns, functionName string) dto.DeleteFunctionResult {
	var schedules sapv1alpha1.ScheduleList
	if err := cl.List(ctx, &schedules, client.InNamespace(ns)); err != nil {
		return dto.DeleteFunctionResult{Item: "schedules", Error: err.Error()}
	}
	n := 0
	for i := range schedules.Items {
		s := &schedules.Items[i]
		if s.Spec.FunctionRef != functionName && s.Labels["sap.io/function"] != functionName {
			continue
		}
		if err := cl.Delete(ctx, s); err != nil && !apierrors.IsNotFound(err) {
			return dto.DeleteFunctionResult{Item: "schedule:" + s.Name, Error: err.Error()}
		}
		n++
	}
	if n == 0 {
		return dto.DeleteFunctionResult{Item: "schedules", Skipped: true}
	}
	return dto.DeleteFunctionResult{Item: "schedules", Deleted: true}
}

func functionWorkspaceName(functionName string) string {
	base := "sap-fn-" + functionName + "-editor"
	return truncateDNSLabel(base)
}

func functionWorkspaceConfigMapName(functionName string) string {
	base := "sap-fn-" + functionName + "-workspace"
	return truncateDNSLabel(base)
}

func truncateDNSLabel(base string) string {
	if len(base) <= 63 {
		return base
	}
	sum := sha1.Sum([]byte(base))
	suffix := "-" + hex.EncodeToString(sum[:])[:10]
	keep := 63 - len(suffix)
	return strings.TrimRight(base[:keep], "-") + suffix
}

func nestedMap(obj map[string]interface{}, fields ...string) (map[string]interface{}, bool) {
	cur := interface{}(obj)
	for _, f := range fields {
		m, ok := cur.(map[string]interface{})
		if !ok {
			return nil, false
		}
		cur, ok = m[f]
		if !ok {
			return nil, false
		}
	}
	out, ok := cur.(map[string]interface{})
	return out, ok
}
