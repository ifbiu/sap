// sap-controller-manager reconciles SAP CRDs (Application, Build, Schedule).
package main

import (
	"flag"
	"os"

	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/candide/sap/controller"
)

func main() {
	var (
		metricsAddr      string
		healthAddr       string
		webhookPort      int
		webhookCertDir   string
		leaderElect      bool
		leaderElectionID string
	)
	flag.StringVar(&metricsAddr, "metrics-bind-address", ":8080", "The address the metric endpoint binds to.")
	flag.StringVar(&healthAddr, "health-probe-bind-address", ":8081", "The address the probe endpoint binds to.")
	flag.IntVar(&webhookPort, "webhook-port", 9443, "Admission webhook listen port.")
	flag.StringVar(&webhookCertDir, "webhook-cert-dir", "/tmp/k8s-webhook-server/serving-certs", "TLS cert directory for webhooks.")
	flag.BoolVar(&leaderElect, "leader-elect", true, "Enable leader election for controller manager.")
	flag.StringVar(&leaderElectionID, "leader-election-id", "sap-controller-manager.ifbiu.com", "Leader election lease name.")
	flag.Parse()

	ctx := ctrl.SetupSignalHandler()
	if err := controller.Run(ctx, controller.Options{
		MetricsAddr:      metricsAddr,
		HealthProbeAddr:  healthAddr,
		WebhookPort:      webhookPort,
		WebhookCertDir:   webhookCertDir,
		LeaderElection:   leaderElect,
		LeaderElectionID: leaderElectionID,
	}); err != nil {
		ctrl.Log.Error(err, "controller manager stopped")
		os.Exit(1)
	}
}
