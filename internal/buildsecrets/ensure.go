package buildsecrets

import (
	"context"
	"fmt"
	"os"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	defaultTemplateNS = "sap-myteam"
	systemNS          = "sap-system"
	argocdNS          = "argocd"
	gitlabCredsSecret = "gitlab-repo-creds"
)

// Ensure copies or creates Harbor/Git credentials needed for Tekton builds.
func Ensure(ctx context.Context, c client.Client, projectNS string) error {
	templateNS := os.Getenv("SAP_BUILD_TEMPLATE_NAMESPACE")
	if templateNS == "" {
		templateNS = defaultTemplateNS
	}

	if err := copySecret(ctx, c, systemNS, projectNS, "harbor-registry"); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err := copySecret(ctx, c, templateNS, projectNS, "harbor-push"); err != nil && !apierrors.IsNotFound(err) {
		return err
	}
	if err := copySecret(ctx, c, templateNS, projectNS, "gitlab-clone"); err == nil {
		return nil
	}
	return ensureGitLabCloneFromArgo(ctx, c, projectNS)
}

func copySecret(ctx context.Context, c client.Client, fromNS, toNS, name string) error {
	var src corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: fromNS, Name: name}, &src); err != nil {
		return err
	}
	dst := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: toNS,
			Labels: map[string]string{
				"sap.io/managed-by": "sap-controller-manager",
			},
		},
		Type: src.Type,
		Data: src.Data,
	}
	if src.Type == corev1.SecretTypeDockerConfigJson {
		dst.Type = corev1.SecretTypeDockerConfigJson
	}
	var existing corev1.Secret
	err := c.Get(ctx, client.ObjectKey{Namespace: toNS, Name: name}, &existing)
	if apierrors.IsNotFound(err) {
		return c.Create(ctx, dst)
	}
	if err != nil {
		return err
	}
	dst.ResourceVersion = existing.ResourceVersion
	return c.Update(ctx, dst)
}

func ensureGitLabCloneFromArgo(ctx context.Context, c client.Client, projectNS string) error {
	var src corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: argocdNS, Name: gitlabCredsSecret}, &src); err != nil {
		return nil // optional; private clone may fail
	}
	pass, ok := src.Data["password"]
	if !ok || len(pass) == 0 {
		return nil
	}
	dst := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "gitlab-clone",
			Namespace: projectNS,
			Labels:    map[string]string{"sap.io/managed-by": "sap-controller-manager"},
		},
		Type: corev1.SecretTypeOpaque,
		Data: map[string][]byte{
			"username": []byte("oauth2"),
			"password": pass,
		},
	}
	var existing corev1.Secret
	err := c.Get(ctx, client.ObjectKey{Namespace: projectNS, Name: "gitlab-clone"}, &existing)
	if apierrors.IsNotFound(err) {
		return c.Create(ctx, dst)
	}
	if err != nil {
		return err
	}
	dst.ResourceVersion = existing.ResourceVersion
	return c.Update(ctx, dst)
}

// Ready returns true when harbor-push exists (minimum for kaniko push).
func Ready(ctx context.Context, c client.Client, projectNS string) (bool, error) {
	var s corev1.Secret
	err := c.Get(ctx, client.ObjectKey{Namespace: projectNS, Name: "harbor-push"}, &s)
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("harbor-push: %w", err)
	}
	return true, nil
}
