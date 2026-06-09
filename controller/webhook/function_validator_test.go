package webhook

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/internal/k8s"
)

func TestValidateFunctionRejectsInvalidRuntime(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(k8s.Scheme()).Build()
	fn := validFunction()
	fn.Spec.Runtime = "vm"

	if err := validateFunction(context.Background(), cl, fn); err == nil {
		t.Fatal("expected invalid runtime error")
	}
}

func TestValidateFunctionAcceptsRust(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(k8s.Scheme()).Build()
	fn := validFunction()
	fn.Spec.Language = sapv1alpha1.FunctionLanguageRust

	if err := validateFunction(context.Background(), cl, fn); err != nil {
		t.Fatal(err)
	}
}

func TestValidateFunctionRequiresProjectNamespace(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(k8s.Scheme()).Build()
	fn := validFunction()
	fn.Namespace = "sap-other"

	if err := validateFunction(context.Background(), cl, fn); err == nil {
		t.Fatal("expected namespace mismatch error")
	}
}

func TestValidateFunctionSecretRefsSameProject(t *testing.T) {
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "app-secret",
			Namespace: "sap-myteam",
			Labels:    map[string]string{"sap.io/project": "myteam"},
		},
	}
	cl := fake.NewClientBuilder().WithScheme(k8s.Scheme()).WithObjects(secret).Build()
	fn := validFunction()
	fn.Spec.Env = []sapv1alpha1.EnvVar{{
		Name: "TOKEN",
		ValueFrom: &sapv1alpha1.EnvVarSource{
			SecretKeyRef: &sapv1alpha1.SecretKeySelector{Name: "app-secret", Key: "token"},
		},
	}}

	if err := validateFunction(context.Background(), cl, fn); err != nil {
		t.Fatal(err)
	}
	fn.Spec.Secrets = []sapv1alpha1.SecretRef{{Name: "missing"}}
	if err := validateFunction(context.Background(), cl, fn); err == nil {
		t.Fatal("expected missing secret error")
	}
}

func TestValidateFunctionRejectsForeignHarborImage(t *testing.T) {
	cl := fake.NewClientBuilder().WithScheme(k8s.Scheme()).Build()
	fn := validFunction()
	fn.Status.Image = "harbor.candide.local/sap-other/hello@sha256:abc"

	if err := validateFunction(context.Background(), cl, fn); err == nil {
		t.Fatal("expected foreign image error")
	}
}

func validFunction() *sapv1alpha1.Function {
	return &sapv1alpha1.Function{
		ObjectMeta: metav1.ObjectMeta{Name: "hello", Namespace: "sap-myteam"},
		Spec: sapv1alpha1.FunctionSpec{
			Project:  "myteam",
			Language: sapv1alpha1.FunctionLanguagePython,
			Runtime:  sapv1alpha1.FunctionRuntimeHTTP,
			Source:   sapv1alpha1.FunctionSource{Mode: "workspace"},
		},
	}
}
