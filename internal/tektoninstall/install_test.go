package tektoninstall

import (
	"strings"
	"testing"
)

func TestSubstituteNamespace(t *testing.T) {
	out := string(substituteNamespace(rbacYAML, "sap-webtest-1779425830"))
	if strings.Contains(out, "namespace: sap-myteam") {
		t.Fatal("expected placeholder replaced")
	}
	if !strings.Contains(out, "namespace: sap-webtest-1779425830") {
		t.Fatal("expected target namespace in rbac manifest")
	}
}
