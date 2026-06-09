package validation

import (
	"testing"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

func TestValidateTrafficSum(t *testing.T) {
	err := ValidateTraffic([]sapv1alpha1.TrafficTarget{
		{Percent: 90, LatestRevision: true},
		{Percent: 5, RevisionName: "r1"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	err = ValidateTraffic([]sapv1alpha1.TrafficTarget{
		{Percent: 100, LatestRevision: true},
	})
	if err != nil {
		t.Fatal(err)
	}
}
