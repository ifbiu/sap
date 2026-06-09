// Package v1alpha1 contains SAP platform API types.
//
// +kubebuilder:object:generate=true
// +groupName=sap.ifbiu.com
package v1alpha1

import "k8s.io/apimachinery/pkg/runtime/schema"

const (
	Group   = "sap.ifbiu.com"
	Version = "v1alpha1"
)

// GroupVersion is the API group version.
var GroupVersion = schema.GroupVersion{Group: Group, Version: Version}

// Kind constants.
const (
	KindProject        = "Project"
	KindApplication    = "Application"
	KindFunction       = "Function"
	KindSchedule       = "Schedule"
	KindAsyncOperation = "AsyncOperation"
	KindBuild          = "Build"
)
