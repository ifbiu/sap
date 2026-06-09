package k8s

import (
	"fmt"
	"os"
	"sync"

	"k8s.io/apimachinery/pkg/runtime"
	utilruntime "k8s.io/apimachinery/pkg/util/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"

	sapv1alpha1 "github.com/candide/sap/api/v1alpha1"
)

var (
	scheme     = runtime.NewScheme()
	setupOnce  sync.Once
	setupErr   error
	clientOnce sync.Once
	cached     client.Client
	clientErr  error
)

func init() {
	setupOnce.Do(func() {
		utilruntime.Must(clientgoscheme.AddToScheme(scheme))
		utilruntime.Must(sapv1alpha1.AddToScheme(scheme))
	})
}

// Scheme returns the aggregated runtime scheme.
func Scheme() *runtime.Scheme {
	return scheme
}

// NewClient builds a controller-runtime client (kubeconfig or in-cluster).
func NewClient() (client.Client, error) {
	clientOnce.Do(func() {
		cfg, err := restConfig()
		if err != nil {
			clientErr = err
			return
		}
		cached, clientErr = client.New(cfg, client.Options{Scheme: scheme})
	})
	return cached, clientErr
}

func restConfig() (*rest.Config, error) {
	if kubeconfig := os.Getenv("KUBECONFIG"); kubeconfig != "" {
		return clientcmd.BuildConfigFromFlags("", kubeconfig)
	}
	if home, err := os.UserHomeDir(); err == nil {
		path := home + "/.kube/config"
		if _, err := os.Stat(path); err == nil {
			return clientcmd.BuildConfigFromFlags("", path)
		}
	}
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("kubernetes config: %w (set KUBECONFIG)", err)
	}
	return cfg, nil
}

// ProjectNamespace returns the workload namespace for a project.
func ProjectNamespace(project string) string {
	return "sap-" + project
}
