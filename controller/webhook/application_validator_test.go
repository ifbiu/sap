package webhook

import (
	"context"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

func TestValidateApplicationRuntime(t *testing.T) {
	scheme := runtime.NewScheme()
	_ = sapv1alpha1.AddToScheme(scheme)
	c := fake.NewClientBuilder().WithScheme(scheme).Build()

	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: "sap-myteam"},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "myteam",
			Runtime: "async",
			Source:  sapv1alpha1.ApplicationSource{GitURL: "https://x.git"},
		},
	}
	err := validateApplication(context.Background(), c, app)
	if err == nil {
		t.Fatal("expected error for async runtime")
	}
	if got := err.Error(); !strings.Contains(got, "spec.runtime") {
		t.Fatalf("message: %v", err)
	}
}
