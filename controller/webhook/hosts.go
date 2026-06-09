package webhook

import (
	"context"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/candide/sap/controller/validation"
)

// ValidateRouteHosts delegates to shared validation (admission + reconciler).
func ValidateRouteHosts(ctx context.Context, c client.Client, ns, appName string, hosts []string) error {
	return validation.ValidateRouteHosts(ctx, c, ns, appName, hosts)
}
