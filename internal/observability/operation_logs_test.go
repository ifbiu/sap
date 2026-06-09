package observability

import "testing"

func TestBuildOperationLogQL(t *testing.T) {
	q := OperationLogQuery{
		Project:       "bill",
		Namespace:     "sap-bill",
		Operation:     "op-1",
		Application:   "ckbackup",
		OperationType: "clickhouse-backup",
	}
	got := BuildOperationLogQL(q)
	for _, want := range []string{
		`namespace="sap-bill"`,
		`sap_io_project="bill"`,
		`sap_io_operation="op-1"`,
		`sap_io_application="ckbackup"`,
	} {
		if !containsSubstring(got, want) {
			t.Fatalf("query=%q missing %q", got, want)
		}
	}
}

func TestOperationLogQLFallbacks(t *testing.T) {
	fallbacks := OperationLogQLFallbacks(OperationLogQuery{
		Project:     "bill",
		Operation:   "op-1",
		Application: "ckbackup",
	})
	if len(fallbacks) < 2 {
		t.Fatalf("expected multiple fallbacks, got %d", len(fallbacks))
	}
}

func containsSubstring(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOfSubstring(s, sub) >= 0)
}

func indexOfSubstring(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
