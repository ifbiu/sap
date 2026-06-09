package renderer

import (
	"testing"

	"github.com/candide/sap/controller/runtime"
)

func TestCronJobRendererRender(t *testing.T) {
	spec := runtime.RuntimeSpec{
		Name:      "nightly",
		Namespace: "sap-myteam",
		Runtime:   runtime.RuntimeCron,
		Image:     "worker:latest",
		Command:   []string{"./worker"},
		Args:      []string{"--report"},
		Env:       []runtime.EnvVar{{Name: "REPORT_MODE", Value: "daily"}},
		Resources: runtime.ResourceRequirements{CPU: "500m", Memory: "512Mi"},
		Job:       runtime.JobSpec{TimeoutSeconds: 1800, Parallelism: 1, BackoffLimit: 1},
		Schedule:  runtime.ScheduleSpec{Cron: "0 2 * * *", Timezone: "Asia/Shanghai"},
		Labels: map[string]string{
			"sap.io/project":  "myteam",
			"sap.io/schedule": "nightly",
			"sap.io/runtime":  "cron",
		},
	}
	objs, err := (&CronJobRenderer{}).Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 1 {
		t.Fatalf("objects: %d", len(objs))
	}
	obj := objs[0].Object
	if obj["apiVersion"] != "batch/v1" || obj["kind"] != "CronJob" {
		t.Fatalf("unexpected object: %+v", obj)
	}
	specMap := obj["spec"].(map[string]interface{})
	if specMap["schedule"] != "0 2 * * *" {
		t.Fatalf("schedule: %v", specMap["schedule"])
	}
	if specMap["timeZone"] != "Asia/Shanghai" {
		t.Fatalf("timeZone: %v", specMap["timeZone"])
	}
	jobTemplate := specMap["jobTemplate"].(map[string]interface{})
	jobSpec := jobTemplate["spec"].(map[string]interface{})
	if jobSpec["activeDeadlineSeconds"] != int32(1800) {
		t.Fatalf("deadline: %v", jobSpec["activeDeadlineSeconds"])
	}
	podTemplate := jobSpec["template"].(map[string]interface{})
	podSpec := podTemplate["spec"].(map[string]interface{})
	container := podSpec["containers"].([]interface{})[0].(map[string]interface{})
	if container["image"] != "worker:latest" {
		t.Fatalf("image: %v", container["image"])
	}
	if container["resources"] == nil {
		t.Fatal("missing resources")
	}
}
