package webhook

import (
	"context"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8svalidation "k8s.io/apimachinery/pkg/util/validation"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/validation"
	"github.com/candide/sap/internal/k8s"
)

// +kubebuilder:webhook:path=/validate-sap-ifbiu-com-v1alpha1-function,mutating=false,failurePolicy=fail,sideEffects=None,groups=sap.ifbiu.com,resources=functions,verbs=create;update,versions=v1alpha1,name=vfunction.sap.ifbiu.com,admissionReviewVersions=v1

// FunctionValidator validates Function CRs.
type FunctionValidator struct {
	Client client.Client
}

var _ admission.CustomValidator = &FunctionValidator{}

func (v *FunctionValidator) ValidateCreate(ctx context.Context, obj runtime.Object) (admission.Warnings, error) {
	fn, ok := obj.(*sapv1alpha1.Function)
	if !ok {
		return nil, fmt.Errorf("expected Function, got %T", obj)
	}
	return nil, validateFunction(ctx, v.Client, fn)
}

func (v *FunctionValidator) ValidateUpdate(ctx context.Context, oldObj, newObj runtime.Object) (admission.Warnings, error) {
	fn, ok := newObj.(*sapv1alpha1.Function)
	if !ok {
		return nil, fmt.Errorf("expected Function, got %T", newObj)
	}
	return nil, validateFunction(ctx, v.Client, fn)
}

func (v *FunctionValidator) ValidateDelete(context.Context, runtime.Object) (admission.Warnings, error) {
	return nil, nil
}

func validateFunction(ctx context.Context, c client.Client, fn *sapv1alpha1.Function) error {
	project := strings.TrimSpace(fn.Spec.Project)
	if project == "" {
		return fmt.Errorf("spec.project is required")
	}
	if errs := k8svalidation.IsDNS1123Label(project); len(errs) > 0 {
		return fmt.Errorf("spec.project must be a DNS label: %s", strings.Join(errs, "; "))
	}
	if fn.Namespace != "" && fn.Namespace != k8s.ProjectNamespace(project) {
		return fmt.Errorf("metadata.namespace must be %q for spec.project %q", k8s.ProjectNamespace(project), project)
	}
	if fn.Labels != nil && fn.Labels["sap.io/project"] != "" && fn.Labels["sap.io/project"] != project {
		return fmt.Errorf("metadata.labels[sap.io/project] must match spec.project")
	}
	switch fn.Spec.Language {
	case sapv1alpha1.FunctionLanguagePython, sapv1alpha1.FunctionLanguageGolang, sapv1alpha1.FunctionLanguageRust:
	default:
		return fmt.Errorf("spec.language must be python, golang, or rust")
	}
	switch fn.Spec.Runtime {
	case sapv1alpha1.FunctionRuntimeHTTP, sapv1alpha1.FunctionRuntimeWorker:
	default:
		return fmt.Errorf("spec.runtime must be http or worker")
	}
	if mode := strings.TrimSpace(fn.Spec.Source.Mode); mode != "" && mode != "workspace" && mode != "git" {
		return fmt.Errorf("spec.source.mode must be workspace or git")
	}
	if fn.Spec.Build != nil {
		switch strategy := strings.TrimSpace(fn.Spec.Build.Strategy); strategy {
		case "", "buildpacks", "dockerfile":
		default:
			return fmt.Errorf("spec.build.strategy must be buildpacks or dockerfile")
		}
	}
	if fn.Spec.Runtime == sapv1alpha1.FunctionRuntimeHTTP && fn.Spec.Route != nil && len(fn.Spec.Route.Hosts) > 0 {
		if err := validation.ValidateRouteHosts(ctx, c, fn.Namespace, fn.Name, fn.Spec.Route.Hosts); err != nil {
			return err
		}
	}
	if err := validateFunctionEnvAndSecrets(ctx, c, fn); err != nil {
		return err
	}
	if fn.Status.Image != "" && !isProjectHarborImage(project, fn.Name, fn.Status.Image) {
		return fmt.Errorf("status.image must be under %s", k8s.HarborImageRepo(project, fn.Name))
	}
	return nil
}

func validateFunctionEnvAndSecrets(ctx context.Context, c client.Client, fn *sapv1alpha1.Function) error {
	for _, e := range fn.Spec.Env {
		if strings.TrimSpace(e.Name) == "" {
			return fmt.Errorf("spec.env.name is required")
		}
		if e.ValueFrom != nil && e.ValueFrom.SecretKeyRef != nil {
			if err := validateProjectSecretRef(ctx, c, fn.Namespace, fn.Spec.Project, e.ValueFrom.SecretKeyRef.Name); err != nil {
				return fmt.Errorf("spec.env[%s].valueFrom.secretKeyRef.name: %w", e.Name, err)
			}
		}
	}
	for _, sec := range fn.Spec.Secrets {
		if err := validateProjectSecretRef(ctx, c, fn.Namespace, fn.Spec.Project, sec.Name); err != nil {
			return fmt.Errorf("spec.secrets.name: %w", err)
		}
	}
	return nil
}

func validateProjectSecretRef(ctx context.Context, c client.Client, namespace, project, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("secret name is required")
	}
	if errs := k8svalidation.IsDNS1123Subdomain(name); len(errs) > 0 {
		return fmt.Errorf("secret name must be a DNS subdomain: %s", strings.Join(errs, "; "))
	}
	if namespace == "" {
		return nil
	}
	var secret corev1.Secret
	if err := c.Get(ctx, client.ObjectKey{Namespace: namespace, Name: name}, &secret); err != nil {
		return err
	}
	if secret.Labels != nil && secret.Labels["sap.io/project"] != "" && secret.Labels["sap.io/project"] != project {
		return fmt.Errorf("secret %q belongs to project %q", name, secret.Labels["sap.io/project"])
	}
	return nil
}

func isProjectHarborImage(project, name, image string) bool {
	repo := k8s.HarborImageRepo(project, name)
	return strings.HasPrefix(image, repo+":") || strings.HasPrefix(image, repo+"@")
}

// SetupFunctionValidator registers the validating webhook.
func SetupFunctionValidator(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr).
		For(&sapv1alpha1.Function{}).
		WithValidator(&FunctionValidator{Client: mgr.GetClient()}).
		Complete()
}
