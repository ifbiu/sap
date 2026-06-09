package observability

import "testing"

func TestEmphasizeFailureLogs(t *testing.T) {
	lines := []LogLine{
		{Timestamp: "1", Line: "starting"},
		{Timestamp: "2", Line: "export shard 1"},
		{Timestamp: "3", Line: "ERROR: upload failed"},
		{Timestamp: "4", Line: "cleanup"},
	}
	out := EmphasizeFailureLogs(lines, 10)
	if len(out) < 2 {
		t.Fatalf("expected merged output, got %d lines", len(out))
	}
	if out[0].Line != "ERROR: upload failed" {
		t.Fatalf("expected error line first, got %q", out[0].Line)
	}
}
