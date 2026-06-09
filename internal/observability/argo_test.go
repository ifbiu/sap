package observability

import "testing"

func TestArgoWorkflowURL(t *testing.T) {
	got := ArgoWorkflowURL("http://workflows.candide.local", "sap-bill", "op-1")
	want := "http://workflows.candide.local/workflows/sap-bill/op-1"
	if got != want {
		t.Fatalf("url=%q want %q", got, want)
	}
	if ArgoWorkflowURL("", "sap-bill", "op-1") != "" {
		t.Fatal("expected empty url when base missing")
	}
}
