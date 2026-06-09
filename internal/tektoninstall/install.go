package tektoninstall

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"strings"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

//go:embed manifests/sap-build-standard.yaml
var pipelineYAML []byte

//go:embed manifests/rbac.yaml
var rbacYAML []byte

const placeholderNS = "sap-myteam"

// Install applies sap-build-standard Tasks/Pipeline and builder RBAC into a project namespace.
func Install(ctx context.Context, c client.Client, namespace string) error {
	if namespace == "" {
		return fmt.Errorf("namespace is required")
	}
	if err := applyManifests(ctx, c, namespace, rbacYAML); err != nil {
		return fmt.Errorf("tekton rbac: %w", err)
	}
	if err := applyManifests(ctx, c, namespace, pipelineYAML); err != nil {
		return fmt.Errorf("tekton pipeline: %w", err)
	}
	return nil
}

func applyManifests(ctx context.Context, c client.Client, namespace string, raw []byte) error {
	docs := substituteNamespace(raw, namespace)
	dec := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(docs), 4096)
	for {
		var obj unstructured.Unstructured
		if err := dec.Decode(&obj); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
		if obj.GetKind() == "" {
			continue
		}
		if obj.GetNamespace() == "" {
			obj.SetNamespace(namespace)
		}
		if err := upsert(ctx, c, &obj); err != nil {
			return fmt.Errorf("%s/%s: %w", obj.GetKind(), obj.GetName(), err)
		}
	}
	return nil
}

func substituteNamespace(raw []byte, namespace string) []byte {
	s := string(raw)
	s = strings.ReplaceAll(s, "namespace: "+placeholderNS, "namespace: "+namespace)
	return []byte(s)
}

func upsert(ctx context.Context, c client.Client, obj *unstructured.Unstructured) error {
	key := client.ObjectKeyFromObject(obj)
	existing := &unstructured.Unstructured{}
	existing.SetGroupVersionKind(obj.GroupVersionKind())
	if err := c.Get(ctx, key, existing); apierrors.IsNotFound(err) {
		return c.Create(ctx, obj)
	} else if err != nil {
		return err
	}
	obj.SetResourceVersion(existing.GetResourceVersion())
	obj.SetUID(existing.GetUID())
	return c.Update(ctx, obj)
}

// PipelineReady reports whether sap-build-standard exists in namespace.
func PipelineReady(ctx context.Context, c client.Client, namespace string) (bool, error) {
	p := &unstructured.Unstructured{}
	p.SetAPIVersion("tekton.dev/v1")
	p.SetKind("Pipeline")
	if err := c.Get(ctx, client.ObjectKey{Namespace: namespace, Name: "sap-build-standard"}, p); err != nil {
		if apierrors.IsNotFound(err) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
