package renderer

import (
	"testing"

	"github.com/candide/sap/controller/runtime"
)

func TestKnativeRendererRender(t *testing.T) {
	spec := runtime.RuntimeSpec{
		Name:      "myapp",
		Namespace: "sap-myteam",
		Runtime:   runtime.RuntimeHTTP,
		Image:     "harbor.candide.local/sap-myteam/myapp@sha256:abc",
		Network:   runtime.NetworkSpec{Port: 8080},
		Scaling:   runtime.ScalingSpec{MinScale: 0, MaxScale: 10, TargetConcurrency: 100},
		Labels:    map[string]string{"sap.io/application": "myapp"},
	}

	objs, err := (&KnativeRenderer{}).Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 1 {
		t.Fatalf("objects without hosts: %d", len(objs))
	}
	if objs[0].GetAPIVersion() != "serving.knative.dev/v1" {
		t.Fatalf("apiVersion: %s", objs[0].GetAPIVersion())
	}
	if objs[0].GetKind() != "Service" {
		t.Fatalf("kind: %s", objs[0].GetKind())
	}
	tpl, _ := objs[0].Object["spec"].(map[string]interface{})["template"].(map[string]interface{})["metadata"].(map[string]interface{})["annotations"].(map[string]interface{})
	if tpl["autoscaling.knative.dev/max-scale"] != "10" {
		t.Fatalf("max-scale ann: %v", tpl)
	}
}

func TestKnativeRendererDefaultImage(t *testing.T) {
	spec := runtime.RuntimeSpec{
		Name: "x", Namespace: "sap-myteam", Runtime: runtime.RuntimeHTTP,
		Network: runtime.NetworkSpec{Port: 8080},
	}
	objs, err := (&KnativeRenderer{}).Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	containers := objs[0].Object["spec"].(map[string]interface{})["template"].(map[string]interface{})["spec"].(map[string]interface{})["containers"].([]interface{})
	img := containers[0].(map[string]interface{})["image"]
	if img != DefaultHTTPImage {
		t.Fatalf("image: %v", img)
	}
}

func TestKnativeRendererDomainMapping(t *testing.T) {
	spec := runtime.RuntimeSpec{
		Name:      "hello-http",
		Namespace: "sap-myteam",
		Runtime:   runtime.RuntimeHTTP,
		Network: runtime.NetworkSpec{
			Port:  8080,
			Hosts: []string{"hello-http.myteam.candide.local"},
		},
		Labels: map[string]string{"sap.io/application": "hello-http"},
	}
	objs, err := (&KnativeRenderer{}).Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 2 {
		t.Fatalf("objects: %d", len(objs))
	}
	if objs[1].GetKind() != "DomainMapping" {
		t.Fatalf("kind: %s", objs[1].GetKind())
	}
	if objs[1].GetName() != "hello-http.myteam.candide.local" {
		t.Fatalf("name: %s", objs[1].GetName())
	}
}

func TestKnativeRendererConfigFileMount(t *testing.T) {
	spec := runtime.RuntimeSpec{
		Name:      "ckbackup",
		Namespace: "sap-bill",
		Runtime:   runtime.RuntimeHTTP,
		Network:   runtime.NetworkSpec{Port: 8080},
		Configs: []runtime.ConfigFileMount{{
			ConfigMap: "sap-app-ckbackup-config",
			Key:       "file-abc-conf.yaml",
			MountPath: "/app/conf.yaml",
		}},
		TemplateAnnotations: map[string]string{
			"sap.ifbiu.com/config-revision": "2026-05-26T09:00:00Z",
		},
	}
	objs, err := (&KnativeRenderer{}).Render(spec)
	if err != nil {
		t.Fatal(err)
	}
	template := objs[0].Object["spec"].(map[string]interface{})["template"].(map[string]interface{})
	meta := template["metadata"].(map[string]interface{})
	annotations := meta["annotations"].(map[string]interface{})
	if annotations["sap.ifbiu.com/config-revision"] != "2026-05-26T09:00:00Z" {
		t.Fatalf("template annotations: %v", annotations)
	}
	podSpec := template["spec"].(map[string]interface{})
	volumes := podSpec["volumes"].([]interface{})
	if len(volumes) != 1 {
		t.Fatalf("volumes=%v", volumes)
	}
	volume := volumes[0].(map[string]interface{})
	if volume["name"] != "config-sap-app-ckbackup-config" {
		t.Fatalf("volume name=%v", volume["name"])
	}
	containers := podSpec["containers"].([]interface{})
	mounts := containers[0].(map[string]interface{})["volumeMounts"].([]interface{})
	mount := mounts[0].(map[string]interface{})
	if mount["mountPath"] != "/app/conf.yaml" || mount["subPath"] != "file-abc-conf.yaml" {
		t.Fatalf("mount=%v", mount)
	}
}
