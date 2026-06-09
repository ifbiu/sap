.PHONY: build build-api build-api-bin build-controller run-api run-controller run-controller-local test tidy generate \
	web-install web-dev web-build openapi install-crds uninstall-crds apply-samples verify-crd \
	image-controller push-controller deploy-controller generate-webhook-certs install-webhook verify-webhook verify-project \
	init-deploy-repo install-dns install-argocd-apps configure-argocd-gitlab configure-argocd-gitlab-dns sync-gitops-credentials enable-argocd-exec \
	install-tekton-pipeline setup-build-secrets seed-myapp-gitlab seed-hello-http apply-hello-http apply-deploy-demo verify-deploy verify-gitops verify-application verify-application-status verify-build verify-build-gitops verify-first-app verify-api verify-web-shell verify-web-projects verify-web-apps verify-web-builds verify-console-e2e verify-cli verify-observability verify-git-source verify-schedule-api verify-schedule-controller verify-schedule-console verify-schedule-e2e verify-function-api verify-function-console verify-function-e2e verify-ckbackup-backup-e2e verify-ckbackup-restore-e2e verify-ckbackup-failure-e2e verify-ckbackup-e2e verify-schedule-regression-e2e build-cli

KUBECTL ?= kubectl
NS ?= sap-myteam
CRD_KUSTOMIZE := config/crd
SAMPLES := config/samples
SAP_MANIFESTS := $(abspath ../../manifests/sap)
CONTROLLER_IMAGE ?= harbor.candide.local/sap/controller-manager:latest
API_SERVER_IMAGE ?= harbor.candide.local/sap/api-server:latest
DEPLOY_REPO_URL ?= http://gitlab.candide.local/sap/deploy.git
DEPLOY_REPO_REVISION ?= main

GO ?= go
# 推荐: export PATH=/opt/go/go1.26.3/bin:$$PATH GOROOT=/opt/go/go1.26.3
BIN_DIR := bin

build: build-api build-controller build-cli

web-build-embed:
	cd web && npm run build
	rm -rf internal/server/console-dist && mkdir -p internal/server/console-dist
	cp -a web/dist/. internal/server/console-dist/

build-api-bin:
	$(GO) build -o $(BIN_DIR)/sap-api-server ./cmd/sap-api-server

build-api: web-build-embed build-api-bin

build-controller:
	$(GO) build -o $(BIN_DIR)/sap-controller-manager ./cmd/sap-controller-manager

build-cli:
	$(GO) build -o $(BIN_DIR)/sap ./cmd/sap

run-api: build-api
	./$(BIN_DIR)/sap-api-server

run-controller: build-controller
	./$(BIN_DIR)/sap-controller-manager --leader-elect=false

run-controller-local: build-controller
	./$(BIN_DIR)/sap-controller-manager --leader-elect=false

image-controller:
	docker build -t $(CONTROLLER_IMAGE) -f deploy/Dockerfile.controller .

push-controller: image-controller
	docker push $(CONTROLLER_IMAGE)

deploy-controller: push-controller
	$(KUBECTL) apply -k $(SAP_MANIFESTS)

image-api-server:
	docker build -t $(API_SERVER_IMAGE) -f deploy/Dockerfile.api-server .

push-api-server: image-api-server
	docker push $(API_SERVER_IMAGE)

# k3s + kubectl 1.33+ may fail OpenAPI download ("proto: cannot parse invalid wire-format data").
KUBECTL_APPLY_FLAGS ?= --validate=false

install-console:
	chmod +x hack/check-kubeconfig.sh
	@eval "$$(./hack/check-kubeconfig.sh)" && \
	$(KUBECTL) apply $(KUBECTL_APPLY_FLAGS) -k $(SAP_MANIFESTS) && \
	$(KUBECTL) apply $(KUBECTL_APPLY_FLAGS) -f $(abspath ../../manifests/istio/gateway.yaml) && \
	$(KUBECTL) -n sap-system rollout restart deploy/sap-api-server 2>/dev/null || true

deploy-console: push-api-server install-console
	@echo "Console: http://console.candide.local (run 'make install-dns CONFIGURE_HOST_RESOLVER=1' once if DNS is not configured)"

generate-webhook-certs:
	chmod +x hack/generate-webhook-certs.sh
	./hack/generate-webhook-certs.sh

install-webhook: generate-webhook-certs
	$(KUBECTL) -n sap-system create secret tls sap-webhook-server-cert \
		--cert=config/webhook/certs/tls.crt --key=config/webhook/certs/tls.key \
		--dry-run=client -o yaml | $(KUBECTL) apply -f -
	$(KUBECTL) apply -k config/webhook/

verify-webhook: install-webhook
	chmod +x hack/verify-webhook.sh
	./hack/verify-webhook.sh

verify-project:
	chmod +x hack/verify-project.sh
	./hack/verify-project.sh

init-deploy-repo:
	chmod +x hack/init-deploy-repo.sh
	./hack/init-deploy-repo.sh

install-dns:
	chmod +x hack/install-candide-dns.sh
	./hack/install-candide-dns.sh

install-argocd-apps:
	chmod +x hack/install-argocd-apps.sh
	DEPLOY_REPO_URL=$(DEPLOY_REPO_URL) DEPLOY_REPO_REVISION=$(DEPLOY_REPO_REVISION) ./hack/install-argocd-apps.sh

configure-argocd-gitlab:
	chmod +x hack/configure-argocd-gitlab.sh hack/configure-argocd-gitlab-dns.sh
	./hack/configure-argocd-gitlab.sh

configure-argocd-gitlab-dns:
	chmod +x hack/configure-argocd-gitlab-dns.sh
	./hack/configure-argocd-gitlab-dns.sh

sync-gitops-credentials:
	chmod +x hack/sync-gitops-credentials.sh
	./hack/sync-gitops-credentials.sh

enable-argocd-exec:
	chmod +x hack/enable-argocd-exec.sh
	./hack/enable-argocd-exec.sh

install-tekton-pipeline:
	chmod +x hack/install-tekton-pipeline.sh
	NS=$(NS) ./hack/install-tekton-pipeline.sh

mirror-tekton-build-images:
	chmod +x hack/mirror-tekton-build-images.sh
	./hack/mirror-tekton-build-images.sh

setup-build-secrets:
	chmod +x hack/setup-build-secrets.sh
	NS=$(NS) ./hack/setup-build-secrets.sh

seed-myapp-gitlab:
	chmod +x hack/seed-myapp-gitlab.sh
	./hack/seed-myapp-gitlab.sh

seed-hello-http:
	chmod +x hack/seed-hello-http.sh
	./hack/seed-hello-http.sh

apply-hello-http:
	chmod +x hack/apply-hello-http.sh
	./hack/apply-hello-http.sh

apply-deploy-demo:
	chmod +x hack/apply-deploy-demo.sh
	./hack/apply-deploy-demo.sh

verify-deploy:
	chmod +x hack/verify-deploy.sh
	./hack/verify-deploy.sh

verify-gitops:
	chmod +x hack/verify-gitops.sh
	./hack/verify-gitops.sh

verify-application:
	chmod +x hack/verify-application.sh
	./hack/verify-application.sh

verify-application-status:
	chmod +x hack/verify-application-status.sh
	./hack/verify-application-status.sh

verify-build:
	chmod +x hack/verify-build.sh hack/install-tekton-pipeline.sh hack/setup-build-secrets.sh
	./hack/verify-build.sh

verify-build-gitops:
	chmod +x hack/verify-build-gitops.sh
	./hack/verify-build-gitops.sh

verify-first-app:
	chmod +x hack/verify-first-app.sh hack/install-tekton-pipeline.sh hack/setup-build-secrets.sh \
		hack/install-argocd-app.sh hack/promote-build-to-deploy.sh hack/ensure-knative-domain-claims.sh
	./hack/verify-first-app.sh

ensure-knative-domain-claims:
	chmod +x hack/ensure-knative-domain-claims.sh
	./hack/ensure-knative-domain-claims.sh

verify-api:
	chmod +x hack/verify-api.sh
	START_SERVER="$(START_SERVER)" API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" APP="$(APP)" ./hack/verify-api.sh

verify-web-shell:
	chmod +x hack/verify-web-shell.sh
	API_BASE="$(API_BASE)" ./hack/verify-web-shell.sh

verify-web-projects:
	chmod +x hack/verify-web-projects.sh
	API_BASE="$(API_BASE)" CHECK_CR="$(CHECK_CR)" KUBECTL="$(KUBECTL)" ./hack/verify-web-projects.sh

verify-web-apps:
	chmod +x hack/verify-web-apps.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" CHECK_CR="$(CHECK_CR)" KUBECTL="$(KUBECTL)" ./hack/verify-web-apps.sh

verify-web-builds:
	chmod +x hack/verify-web-builds.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" APP="$(APP)" CHECK_CR="$(CHECK_CR)" WAIT_PHASE="$(WAIT_PHASE)" KUBECTL="$(KUBECTL)" ./hack/verify-web-builds.sh

verify-console-e2e:
	chmod +x hack/verify-console-e2e.sh
	CONSOLE_BASE="$(CONSOLE_BASE)" PROJECT="$(PROJECT)" APP="$(APP)" TOKEN="$(TOKEN)" CHECK_APP_URL="$(CHECK_APP_URL)" ./hack/verify-console-e2e.sh

verify-cli:
	chmod +x hack/verify-cli.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" APP="$(APP)" START_SERVER="$(START_SERVER)" SAP_TOKEN="$(SAP_TOKEN)" ./hack/verify-cli.sh

verify-observability:
	chmod +x hack/verify-observability.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" APP="$(APP)" ./hack/verify-observability.sh

verify-git-source:
	chmod +x hack/verify-git-source.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" APP="$(APP)" START_SERVER="$(START_SERVER)" ./hack/verify-git-source.sh

verify-schedule-api:
	chmod +x hack/verify-schedule-api.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" SAP_TOKEN="$(SAP_TOKEN)" ./hack/verify-schedule-api.sh

verify-schedule-controller:
	chmod +x hack/verify-schedule-controller.sh
	PROJECT="$(PROJECT)" SCHEDULE="$(SCHEDULE)" KUBECTL="$(KUBECTL)" ./hack/verify-schedule-controller.sh

verify-schedule-console:
	chmod +x hack/verify-schedule-console.sh
	./hack/verify-schedule-console.sh

verify-schedule-e2e:
	chmod +x hack/verify-schedule-e2e.sh hack/verify-schedule-api.sh hack/verify-schedule-console.sh hack/verify-schedule-controller.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" SAP_TOKEN="$(SAP_TOKEN)" CHECK_CONTROLLER="$(CHECK_CONTROLLER)" ./hack/verify-schedule-e2e.sh

verify-function-api:
	chmod +x hack/verify-function-api.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" SAP_TOKEN="$(SAP_TOKEN)" TOKEN="$(TOKEN)" KUBECTL="$(KUBECTL)" ./hack/verify-function-api.sh

verify-function-console:
	chmod +x hack/verify-function-console.sh
	CONSOLE_BASE="$(CONSOLE_BASE)" PROJECT="$(PROJECT)" ./hack/verify-function-console.sh

verify-function-e2e:
	chmod +x hack/verify-function-e2e.sh
	API_BASE="$(API_BASE)" PROJECT="$(PROJECT)" SAP_TOKEN="$(SAP_TOKEN)" TOKEN="$(TOKEN)" KUBECTL="$(KUBECTL)" WAIT_TIMEOUT="$(WAIT_TIMEOUT)" CHECK_HTTP_URL="$(CHECK_HTTP_URL)" CHECK_CLUSTER="$(CHECK_CLUSTER)" ./hack/verify-function-e2e.sh

verify-ckbackup-backup-e2e:
	chmod +x hack/verify-ckbackup-backup-e2e.sh hack/verify-ckbackup-e2e.sh
	PROJECT="$(PROJECT)" APP="$(APP)" CKBACKUP_URL="$(CKBACKUP_URL)" SAP_API_URL="$(SAP_API_URL)" SAP_TOKEN="$(SAP_TOKEN)" TABLE_NAME="$(TABLE_NAME)" WHERE_CONDITION="$(WHERE_CONDITION)" WAIT_TIMEOUT="$(WAIT_TIMEOUT)" CHECK_CLUSTER="$(CHECK_CLUSTER)" SKIP_BACKUP_SUBMIT="$(SKIP_BACKUP_SUBMIT)" ./hack/verify-ckbackup-backup-e2e.sh

verify-ckbackup-restore-e2e:
	chmod +x hack/verify-ckbackup-restore-e2e.sh hack/verify-ckbackup-e2e.sh
	PROJECT="$(PROJECT)" APP="$(APP)" CKBACKUP_URL="$(CKBACKUP_URL)" SAP_API_URL="$(SAP_API_URL)" SAP_TOKEN="$(SAP_TOKEN)" TABLE_NAME="$(TABLE_NAME)" BACKUP_VERSION="$(BACKUP_VERSION)" SHARDING_KEY="$(SHARDING_KEY)" WAIT_TIMEOUT="$(WAIT_TIMEOUT)" CHECK_CLUSTER="$(CHECK_CLUSTER)" SKIP_RESTORE_SUBMIT="$(SKIP_RESTORE_SUBMIT)" ./hack/verify-ckbackup-restore-e2e.sh

verify-ckbackup-failure-e2e:
	chmod +x hack/verify-ckbackup-failure-e2e.sh hack/verify-ckbackup-e2e.sh
	PROJECT="$(PROJECT)" APP="$(APP)" CKBACKUP_URL="$(CKBACKUP_URL)" SAP_API_URL="$(SAP_API_URL)" SAP_TOKEN="$(SAP_TOKEN)" TABLE_NAME="$(TABLE_NAME)" INVALID_TABLE_NAME="$(INVALID_TABLE_NAME)" WHERE_CONDITION="$(WHERE_CONDITION)" BACKUP_VERSION="$(BACKUP_VERSION)" RESTORE_TABLE_NAME="$(RESTORE_TABLE_NAME)" WAIT_TIMEOUT="$(WAIT_TIMEOUT)" CHECK_CLUSTER="$(CHECK_CLUSTER)" SCENARIO="$(SCENARIO)" FAIL_EXPECTATION="$(FAIL_EXPECTATION)" OPERATION_NAME="$(OPERATION_NAME)" TASK_ID="$(TASK_ID)" TASK_KIND="$(TASK_KIND)" ./hack/verify-ckbackup-failure-e2e.sh

verify-ckbackup-e2e: verify-ckbackup-backup-e2e

verify-schedule-regression-e2e:
	chmod +x hack/verify-schedule-regression-e2e.sh
	PROJECT="$(PROJECT)" CRON_PROJECT="$(CRON_PROJECT)" SAP_API_URL="$(SAP_API_URL)" SAP_TOKEN="$(SAP_TOKEN)" JOB_IMAGE="$(JOB_IMAGE)" CRON_FUNCTION="$(CRON_FUNCTION)" WAIT_TIMEOUT="$(WAIT_TIMEOUT)" CHECK_CLUSTER="$(CHECK_CLUSTER)" CHECK_CRON="$(CHECK_CRON)" APP="$(APP)" ./hack/verify-schedule-regression-e2e.sh

test:
	$(GO) test ./...

tidy:
	$(GO) mod tidy

# Override with CONTROLLER_GEN=controller-gen if a compatible binary is already installed.
CONTROLLER_GEN ?= go run sigs.k8s.io/controller-tools/cmd/controller-gen@latest

generate:
	$(CONTROLLER_GEN) object:headerFile=hack/boilerplate.go.txt paths=./api/... \
		crd:crdVersions=v1,allowDangerousTypes=true \
		output:crd:artifacts:config=config/crd/bases

web-install:
	cd web && npm install

web-dev:
	cd web && npm run dev

web-build:
	cd web && npm run build

# Requires: npx @openapitools/openapi-generator-cli (optional Step 0.8)
openapi:
	@echo "OpenAPI spec: api/openapi.yaml"
	@echo "To generate TS client: cd web && npm run generate-api"

install-crds:
	$(KUBECTL) apply -k $(CRD_KUSTOMIZE)

uninstall-crds:
	$(KUBECTL) delete -k $(CRD_KUSTOMIZE) --ignore-not-found

apply-samples:
	$(KUBECTL) apply -f $(SAMPLES)/namespace.yaml
	$(KUBECTL) apply -f $(SAMPLES)/project_v1alpha1_myteam.yaml
	$(KUBECTL) apply -f $(SAMPLES)/application_v1alpha1_myapp.yaml
	$(KUBECTL) apply -f $(SAMPLES)/schedule_v1alpha1_applicationref_only.yaml
	$(KUBECTL) apply -f $(SAMPLES)/build_v1alpha1_myapp.yaml

verify-crd: install-crds
	chmod +x hack/verify-crd.sh
	./hack/verify-crd.sh
