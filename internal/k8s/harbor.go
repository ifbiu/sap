package k8s

import "fmt"

// HarborRegistry is the default container registry hostname (override in deployment).
const HarborRegistry = "harbor.candide.local"

// HarborImageRepo returns harbor.candide.local/sap-<project>/<app>
func HarborImageRepo(project, app string) string {
	return fmt.Sprintf("%s/sap-%s/%s", HarborRegistry, project, app)
}
