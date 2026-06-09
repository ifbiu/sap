package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

// SchemeGroupVersion is the group version for scheme registration.
var SchemeGroupVersion = GroupVersion

// AddToScheme registers SAP types into the scheme.
func AddToScheme(s *runtime.Scheme) error {
	s.AddKnownTypes(SchemeGroupVersion,
		&Project{}, &ProjectList{},
		&Application{}, &ApplicationList{},
		&Function{}, &FunctionList{},
		&Schedule{}, &ScheduleList{},
		&AsyncOperation{}, &AsyncOperationList{},
		&Build{}, &BuildList{},
	)
	metav1.AddToGroupVersion(s, SchemeGroupVersion)
	return nil
}
