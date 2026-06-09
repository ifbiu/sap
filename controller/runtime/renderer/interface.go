package renderer

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/candide/sap/controller/runtime"
)

// Renderer produces Kubernetes manifests from a RuntimeSpec.
type Renderer interface {
	Render(spec runtime.RuntimeSpec) ([]unstructured.Unstructured, error)
}
