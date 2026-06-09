package validation

import (
	"fmt"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

// ValidateTraffic checks spec.traffic rules (Knative traffic split).
func ValidateTraffic(targets []sapv1alpha1.TrafficTarget) error {
	if len(targets) == 0 {
		return nil
	}
	var sum int32
	for i, t := range targets {
		if t.Percent < 0 || t.Percent > 100 {
			return fmt.Errorf("spec.traffic[%d].percent: must be 0-100", i)
		}
		sum += t.Percent
		if t.RevisionName == "" && !t.LatestRevision {
			return fmt.Errorf("spec.traffic[%d]: revisionName or latestRevision required", i)
		}
	}
	if sum != 100 {
		return fmt.Errorf("spec.traffic: percent sum must be 100, got %d", sum)
	}
	return nil
}
