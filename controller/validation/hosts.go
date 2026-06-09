package validation

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

// Hostname pattern: DNS subdomain labels (no wildcard).
var hostPattern = regexp.MustCompile(`^(?i:[a-z0-9](?:[-a-z0-9]{0,61}[a-z0-9])?)(?:\.(?i:[a-z0-9](?:[-a-z0-9]{0,61}[a-z0-9])?))*$`)

// ValidateRouteHosts checks format and namespace-level uniqueness.
func ValidateRouteHosts(ctx context.Context, c client.Client, ns, appName string, hosts []string) error {
	if len(hosts) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	for i, h := range hosts {
		h = strings.TrimSpace(h)
		if h == "" {
			return fmt.Errorf("spec.route.hosts[%d]: host must not be empty", i)
		}
		if !hostPattern.MatchString(h) {
			return fmt.Errorf("spec.route.hosts[%q]: invalid hostname format", h)
		}
		if _, dup := seen[h]; dup {
			return fmt.Errorf("spec.route.hosts[%q]: duplicate host in the same application", h)
		}
		seen[h] = struct{}{}
	}
	return checkHostConflict(ctx, c, ns, appName, hosts)
}

func checkHostConflict(ctx context.Context, c client.Client, ns, appName string, hosts []string) error {
	var list sapv1alpha1.ApplicationList
	if err := c.List(ctx, &list, client.InNamespace(ns)); err != nil {
		return fmt.Errorf("list applications: %w", err)
	}
	claimed := map[string]string{}
	for i := range list.Items {
		other := &list.Items[i]
		if other.Name == appName || other.Spec.Route == nil {
			continue
		}
		for _, h := range other.Spec.Route.Hosts {
			claimed[strings.TrimSpace(h)] = other.Name
		}
	}
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if owner, ok := claimed[h]; ok {
			return fmt.Errorf("spec.route.hosts[%q]: already bound to application %q", h, owner)
		}
	}
	return nil
}
