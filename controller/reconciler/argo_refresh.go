package reconciler

import (
	"context"
	"strconv"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/candide/sap/internal/k8s"
)

var argoApplicationGVK = schema.GroupVersionKind{
	Group:   "argoproj.io",
	Version: "v1alpha1",
	Kind:    "Application",
}

func requestArgoHardRefresh(ctx context.Context, c client.Client, project, app string) error {
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(argoApplicationGVK)
	if err := c.Get(ctx, client.ObjectKey{Namespace: k8s.ArgoCDNamespace, Name: k8s.ArgoApplicationName(project, app)}, obj); err != nil {
		return client.IgnoreNotFound(err)
	}
	ann := obj.GetAnnotations()
	if ann == nil {
		ann = map[string]string{}
	}
	ann["argocd.argoproj.io/refresh"] = "hard"
	ann["sap.io/refresh-requested-at"] = strconv.FormatInt(time.Now().Unix(), 10)
	obj.SetAnnotations(ann)
	return c.Update(ctx, obj)
}
