package reconciler

import (
	"context"
	"fmt"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/k8s"
)

var (
	argoAppGVK = schema.GroupVersionKind{Group: "argoproj.io", Version: "v1alpha1", Kind: "Application"}
	ksvcGVK    = schema.GroupVersionKind{Group: "serving.knative.dev", Version: "v1", Kind: "Service"}
)

type runtimeObserve struct {
	Ready bool
	URL   string
	Image string
	Found bool
}

type argoObserve struct {
	Synced       bool
	SyncStatus   string
	HealthStatus string
	Found        bool
}

func (r *ApplicationReconciler) observeKnativeService(ctx context.Context, app *sapv1alpha1.Application) (runtimeObserve, error) {
	out := runtimeObserve{}
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(ksvcGVK)
	key := client.ObjectKey{Name: app.Name, Namespace: app.Namespace}
	if err := r.Get(ctx, key, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return out, nil
		}
		return out, err
	}
	out.Found = true
	out.URL = resolveApplicationURL(app, obj.Object)
	out.Image = knativeImageFromStatus(obj.Object)
	out.Ready = knativeReady(obj.Object)
	return out, nil
}

func (r *ApplicationReconciler) observeArgoApplication(ctx context.Context, app *sapv1alpha1.Application) (argoObserve, error) {
	out := argoObserve{}
	name := k8s.ArgoApplicationName(app.Spec.Project, app.Name)
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(argoAppGVK)
	key := client.ObjectKey{Name: name, Namespace: k8s.ArgoCDNamespace}
	if err := r.Get(ctx, key, obj); err != nil {
		if apierrors.IsNotFound(err) {
			return out, nil
		}
		return out, err
	}
	out.Found = true
	out.SyncStatus = getNestedString(obj.Object, "status", "sync", "status")
	out.HealthStatus = getNestedString(obj.Object, "status", "health", "status")
	out.Synced = out.SyncStatus == "Synced"
	return out, nil
}

func deriveApplicationPhase(ready, synced bool, buildPhase string) string {
	switch buildPhase {
	case "Pending", "Running":
		return "Building"
	}
	if ready && synced {
		return "Active"
	}
	if buildPhase == "Failed" {
		return "Failed"
	}
	return "Deploying"
}

func urlFromRouteHosts(app *sapv1alpha1.Application) string {
	if app.Spec.Route == nil || len(app.Spec.Route.Hosts) == 0 {
		return ""
	}
	h := app.Spec.Route.Hosts[0]
	if h == "" {
		return ""
	}
	return fmt.Sprintf("http://%s", h)
}

// resolveApplicationURL prefers user-defined route hosts over Knative status.url
// (Knative default is <app>.<namespace>.candide.local; DomainMapping may use custom host).
func resolveApplicationURL(app *sapv1alpha1.Application, ksvc map[string]interface{}) string {
	if u := urlFromRouteHosts(app); u != "" {
		return u
	}
	return getNestedString(ksvc, "status", "url")
}

func knativeReady(obj map[string]interface{}) bool {
	conds, ok := getNestedSlice(obj, "status", "conditions")
	if !ok {
		return getNestedBool(obj, "status", "ready")
	}
	for _, c := range conds {
		m, _ := c.(map[string]interface{})
		if m == nil {
			continue
		}
		if fmt.Sprint(m["type"]) == "Ready" && fmt.Sprint(m["status"]) == "True" {
			return true
		}
	}
	return false
}

func knativeImageFromStatus(obj map[string]interface{}) string {
	if containers, ok := getNestedSlice(obj, "spec", "template", "spec", "containers"); ok && len(containers) > 0 {
		if m, ok := containers[0].(map[string]interface{}); ok {
			if img := fmt.Sprint(m["image"]); img != "" && img != "<nil>" {
				return img
			}
		}
	}
	return ""
}

func getNestedString(obj map[string]interface{}, fields ...string) string {
	v, ok := getNested(obj, fields...)
	if !ok {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	default:
		return fmt.Sprint(t)
	}
}

func getNestedBool(obj map[string]interface{}, fields ...string) bool {
	v, ok := getNested(obj, fields...)
	if !ok {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	default:
		return fmt.Sprint(t) == "true"
	}
}

func getNestedSlice(obj map[string]interface{}, fields ...string) ([]interface{}, bool) {
	v, ok := getNested(obj, fields...)
	if !ok {
		return nil, false
	}
	s, ok := v.([]interface{})
	return s, ok
}

func getNested(obj map[string]interface{}, fields ...string) (interface{}, bool) {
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
	return cur, true
}
