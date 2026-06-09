package controller

import (
	"context"
	"fmt"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
	"github.com/candide/sap/controller/reconciler"
	sapwebhook "github.com/candide/sap/controller/webhook"
)

// Options configures the controller manager.
type Options struct {
	MetricsAddr      string
	HealthProbeAddr  string
	WebhookPort      int
	WebhookCertDir   string
	LeaderElection   bool
	LeaderElectionID string
}

// Run starts sap-controller-manager (Project, Application, Build, Schedule + webhooks).
func Run(ctx context.Context, opts Options) error {
	if opts.MetricsAddr == "" {
		opts.MetricsAddr = ":8080"
	}
	if opts.HealthProbeAddr == "" {
		opts.HealthProbeAddr = ":8081"
	}
	if opts.LeaderElectionID == "" {
		opts.LeaderElectionID = "sap-controller-manager.ifbiu.com"
	}
	if opts.WebhookPort == 0 {
		opts.WebhookPort = 9443
	}
	if opts.WebhookCertDir == "" {
		opts.WebhookCertDir = "/tmp/k8s-webhook-server/serving-certs"
	}

	ctrl.SetLogger(zap.New(zap.UseDevMode(true)))

	scheme := runtime.NewScheme()
	utilruntime.Must(clientgoscheme.AddToScheme(scheme))
	utilruntime.Must(sapv1alpha1.AddToScheme(scheme))

	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), ctrl.Options{
		Scheme:                 scheme,
		Metrics:                metricsserver.Options{BindAddress: opts.MetricsAddr},
		HealthProbeBindAddress: opts.HealthProbeAddr,
		WebhookServer: webhook.NewServer(webhook.Options{
			Port:    opts.WebhookPort,
			CertDir: opts.WebhookCertDir,
		}),
		LeaderElection:          opts.LeaderElection,
		LeaderElectionID:        opts.LeaderElectionID,
		LeaderElectionNamespace: "sap-system",
	})
	if err != nil {
		return fmt.Errorf("create manager: %w", err)
	}

	if err := reconciler.SetupProjectReconciler(mgr); err != nil {
		return fmt.Errorf("project reconciler: %w", err)
	}
	if err := reconciler.SetupApplicationReconciler(mgr); err != nil {
		return fmt.Errorf("application reconciler: %w", err)
	}
	if err := reconciler.SetupBuildReconciler(mgr); err != nil {
		return fmt.Errorf("build reconciler: %w", err)
	}
	if err := reconciler.SetupScheduleReconciler(mgr); err != nil {
		return fmt.Errorf("schedule reconciler: %w", err)
	}
	if err := reconciler.SetupOperationReconciler(mgr); err != nil {
		return fmt.Errorf("operation reconciler: %w", err)
	}
	if err := sapwebhook.SetupAll(mgr); err != nil {
		return fmt.Errorf("webhooks: %w", err)
	}

	if err := mgr.AddHealthzCheck("healthz", healthz.Ping); err != nil {
		return fmt.Errorf("healthz: %w", err)
	}
	if err := mgr.AddReadyzCheck("readyz", healthz.Ping); err != nil {
		return fmt.Errorf("readyz: %w", err)
	}

	ctrl.Log.Info("starting sap-controller-manager",
		"leaderElection", opts.LeaderElection,
		"metrics", opts.MetricsAddr,
		"health", opts.HealthProbeAddr,
		"webhookPort", opts.WebhookPort,
		"webhookCertDir", opts.WebhookCertDir,
	)
	return mgr.Start(ctx)
}
