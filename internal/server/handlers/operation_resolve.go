package handlers

import (
	"context"
	"fmt"
	"strings"

	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/runtime/mapper"
	"github.com/candide/sap/internal/server/dto"
)

// resolveOperationCreateFields fills image and configFiles when omitted (SAP infers from owner).
func (a *API) resolveOperationCreateFields(
	ctx context.Context,
	ns, project string,
	req dto.CreateOperationRequest,
) (image string, configFiles []sapv1alpha1.AsyncOperationConfigFile, err error) {
	image = strings.TrimSpace(req.Image)
	if len(req.ConfigFiles) > 0 {
		configFiles = operationConfigFilesFromDTO(req.ConfigFiles)
	}

	ownerKind := strings.TrimSpace(req.Owner.Kind)
	ownerName := strings.TrimSpace(req.Owner.Name)

	if image == "" || len(configFiles) == 0 {
		switch ownerKind {
		case sapv1alpha1.KindApplication:
			var app sapv1alpha1.Application
			if err := a.Client.Get(ctx, client.ObjectKey{Namespace: ns, Name: ownerName}, &app); err != nil {
				return "", nil, fmt.Errorf("load owner application: %w", err)
			}
			if image == "" {
				image = mapper.ApplicationWorkerImage(&app)
			}
			if len(configFiles) == 0 {
				configFiles = mapper.ApplicationOperationConfigFiles(&app)
			}
		case sapv1alpha1.KindFunction:
			var fn sapv1alpha1.Function
			if err := a.Client.Get(ctx, client.ObjectKey{Namespace: ns, Name: ownerName}, &fn); err != nil {
				return "", nil, fmt.Errorf("load owner function: %w", err)
			}
			if image == "" {
				image = mapper.FunctionWorkerImage(&fn)
			}
		default:
			return "", nil, fmt.Errorf("owner.kind must be Application or Function")
		}
	}

	if image == "" {
		return "", nil, fmt.Errorf(
			"image is required: set image in the request or build the owner so status.image is available",
		)
	}
	return image, configFiles, nil
}
