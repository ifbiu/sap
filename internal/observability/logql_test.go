package observability

import (
	"strings"
	"testing"
)

func TestOperationLogQL(t *testing.T) {
	q := OperationLogQL("bill", "ckbackup-backup-abc")
	if !strings.Contains(q, `sap_io_operation="ckbackup-backup-abc"`) {
		t.Fatalf("query=%q", q)
	}
}

func TestApplicationLogQL(t *testing.T) {
	q := ApplicationLogQL("myteam", "hello-http")
	want := `{namespace="sap-myteam", sap_io_application="hello-http"}`
	if q != want {
		t.Fatalf("query=%q want %q", q, want)
	}
	if strings.Contains(q, " or ") {
		t.Fatalf("invalid LogQL must not use or between stream selectors: %q", q)
	}
}
