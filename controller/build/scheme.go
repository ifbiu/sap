package build

import (
	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

// OwnerRefPatch returns labels used to find PipelineRuns for a Build.
func OwnerRefPatch(b *sapv1alpha1.Build) map[string]string {
	return map[string]string{
		LabelManagedBy: ManagedByValue,
		LabelBuildName: b.Name,
		LabelBuildNS:   b.Namespace,
	}
}

// TerminalPhase reports whether Build phase should stop reconciling.
func TerminalPhase(phase string) bool {
	return phase == "Succeeded" || phase == "Failed"
}
