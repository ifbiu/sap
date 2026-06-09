package k8s

import "fmt"

const ArgoCDNamespace = "argocd"

// ArgoApplicationName returns the Argo CD Application name for a SAP app (model A).
// Example: project=myteam, app=demo -> sap-myteam-demo
func ArgoApplicationName(project, app string) string {
	return fmt.Sprintf("sap-%s-%s", project, app)
}
