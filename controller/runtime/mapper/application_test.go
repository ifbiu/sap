package mapper

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

func TestApplicationToRuntimeSpecDefaultTraffic(t *testing.T) {
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "a", Namespace: "sap-p"},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "p",
			Runtime: "http",
			Source:  sapv1alpha1.ApplicationSource{GitURL: "https://x.git"},
		},
	}
	spec, err := ApplicationToRuntimeSpec(app)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Traffic) != 1 || !spec.Traffic[0].LatestRevision || spec.Traffic[0].Percent != 100 {
		t.Fatalf("traffic: %+v", spec.Traffic)
	}
}

func TestApplicationToRuntimeSpecConfigFiles(t *testing.T) {
	app := &sapv1alpha1.Application{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "ckbackup",
			Namespace: "sap-bill",
			Annotations: map[string]string{
				applicationConfigFilesAnnotation:    `[{"configMap":"sap-app-ckbackup-config","key":"file-abc-conf.yaml","mountPath":"/app/conf.yaml"}]`,
				applicationConfigRevisionAnnotation: "2026-05-26T09:00:00Z",
			},
		},
		Spec: sapv1alpha1.ApplicationSpec{
			Project: "bill",
			Runtime: "http",
			Source:  sapv1alpha1.ApplicationSource{GitURL: "https://x.git"},
		},
	}
	spec, err := ApplicationToRuntimeSpec(app)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.Configs) != 1 {
		t.Fatalf("configs=%+v", spec.Configs)
	}
	if spec.Configs[0].MountPath != "/app/conf.yaml" || spec.Configs[0].ConfigMap != "sap-app-ckbackup-config" {
		t.Fatalf("config=%+v", spec.Configs[0])
	}
	if spec.TemplateAnnotations[runtimeConfigRevisionAnnotation] != "2026-05-26T09:00:00Z" {
		t.Fatalf("template annotations=%+v", spec.TemplateAnnotations)
	}
}
