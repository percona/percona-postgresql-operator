package pgmcp

import (
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Reconciler reconciles PerconaPGMCPDeployment.
type Reconciler struct {
	Client   client.Client
	Recorder record.EventRecorder

	// Capabilities are detected once, at startup.
	Capabilities Capabilities

	// Watch is the set of namespaces the operator watches.
	Watch WatchScope
}
