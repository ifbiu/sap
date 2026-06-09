package reconciler

import (
	"testing"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

func TestDeriveApplicationPhase(t *testing.T) {
	if deriveApplicationPhase(true, true, "Succeeded") != "Active" {
		t.Fatal("expected Active")
	}
	if deriveApplicationPhase(true, false, "Succeeded") != "Deploying" {
		t.Fatal("expected Deploying when not synced")
	}
	if deriveApplicationPhase(false, true, "") != "Deploying" {
		t.Fatal("expected Deploying when not ready")
	}
	if deriveApplicationPhase(false, false, "Running") != "Building" {
		t.Fatal("expected Building")
	}
	if deriveApplicationPhase(false, false, "Failed") != "Failed" {
		t.Fatal("expected Failed")
	}
	if deriveApplicationPhase(true, true, "Failed") != "Active" {
		t.Fatal("expected Active when runtime is already healthy")
	}
}

func TestResolveApplicationURLPrefersRouteHosts(t *testing.T) {
	app := &sapv1alpha1.Application{
		Spec: sapv1alpha1.ApplicationSpec{
			Route: &sapv1alpha1.ApplicationRoute{
				Hosts: []string{"cctest123.candide.local"},
			},
		},
	}
	ksvc := map[string]interface{}{
		"status": map[string]interface{}{
			"url": "http://cctest123.sap-webtest-1779425830.candide.local",
		},
	}
	got := resolveApplicationURL(app, ksvc)
	want := "http://cctest123.candide.local"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolveApplicationURLFallsBackToKnativeStatus(t *testing.T) {
	app := &sapv1alpha1.Application{}
	ksvc := map[string]interface{}{
		"status": map[string]interface{}{
			"url": "http://myapp.sap-myteam.candide.local",
		},
	}
	if got := resolveApplicationURL(app, ksvc); got != "http://myapp.sap-myteam.candide.local" {
		t.Fatalf("got %q", got)
	}
}

func TestKnativeReady(t *testing.T) {
	obj := map[string]interface{}{
		"status": map[string]interface{}{
			"conditions": []interface{}{
				map[string]interface{}{"type": "Ready", "status": "True"},
			},
		},
	}
	if !knativeReady(obj) {
		t.Fatal("expected ready")
	}
}
