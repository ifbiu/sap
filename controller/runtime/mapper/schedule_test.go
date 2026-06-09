package mapper

import (
	"testing"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

func TestScheduleToRuntimeSpecTemplateImage(t *testing.T) {
	sch := &sapv1alpha1.Schedule{}
	sch.Name = "worker"
	sch.Namespace = "sap-myteam"
	sch.Spec.Cron = "0 2 * * *"
	sch.Spec.Template = &sapv1alpha1.JobPodTemplate{
		Image:   "harbor.candide.local/sap-myteam/worker@sha256:def",
		Command: []string{"./worker"},
	}

	spec, err := ScheduleToRuntimeSpec(sch, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Image != "harbor.candide.local/sap-myteam/worker@sha256:def" {
		t.Fatalf("image: %s", spec.Image)
	}
	if len(spec.Command) != 1 || spec.Command[0] != "./worker" {
		t.Fatalf("command: %v", spec.Command)
	}
}

func TestScheduleToRuntimeSpecInheritFromApplication(t *testing.T) {
	sch := &sapv1alpha1.Schedule{}
	sch.Name = "nightly"
	sch.Namespace = "sap-myteam"
	sch.Spec.Cron = "0 3 * * *"
	sch.Spec.ApplicationRef = "myapp"

	app := &sapv1alpha1.Application{}
	app.Name = "myapp"
	app.Spec.Project = "myteam"
	app.Status.Image = "harbor.candide.local/sap-myteam/myapp@sha256:abc"

	spec, err := ScheduleToRuntimeSpec(sch, app, nil)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Image != "harbor.candide.local/sap-myteam/myapp@sha256:abc" {
		t.Fatalf("image: %s", spec.Image)
	}
	if len(spec.Command) != 0 {
		t.Fatalf("command should be empty, got %v", spec.Command)
	}
}

func TestScheduleToRuntimeSpecTemplateWinsOverRef(t *testing.T) {
	sch := &sapv1alpha1.Schedule{}
	sch.Spec.Cron = "* * * * *"
	sch.Spec.ApplicationRef = "myapp"
	sch.Spec.Template = &sapv1alpha1.JobPodTemplate{Image: "worker:latest"}

	app := &sapv1alpha1.Application{}
	app.Status.Image = "api:latest"

	spec, err := ScheduleToRuntimeSpec(sch, app, nil)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Image != "worker:latest" {
		t.Fatalf("image: %s", spec.Image)
	}
}
