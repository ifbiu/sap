package webhook

import (
	"os"
	"strings"

	authenticationv1 "k8s.io/api/authentication/v1"
)

const (
	platformSANamespace = "sap-system"
	platformSAName      = "sap-controller-manager"
)

// DefaultPlatformServiceAccounts may create Knative resources via Renderer/GitOps.
var DefaultPlatformServiceAccounts = []string{
	"system:serviceaccount:sap-system:sap-controller-manager",
	"system:serviceaccount:argocd:argocd-application-controller",
}

// IsPlatformUser returns true if the admission user is an allowed platform identity.
func IsPlatformUser(u authenticationv1.UserInfo) bool {
	username := u.Username
	for _, allowed := range platformServiceAccounts() {
		if username == allowed {
			return true
		}
	}
	// Any SA in sap-system (controller, future gitops writers).
	if strings.HasPrefix(username, "system:serviceaccount:"+platformSANamespace+":") {
		return true
	}
	// Argo CD applies rendered manifests from deploy repo (model A GitOps).
	if strings.HasPrefix(username, "system:serviceaccount:argocd:") {
		return true
	}
	return false
}

func platformServiceAccounts() []string {
	if v := os.Getenv("WEBHOOK_PLATFORM_SERVICE_ACCOUNTS"); v != "" {
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return DefaultPlatformServiceAccounts
}
