//go:build envtest

package pgmcp

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/config"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

// These specs run the controller in a manager, so its watches and indexes
// drive it, as in the operator.
var _ = Describe("PerconaPGMCPDeployment controller in a manager", Ordered, func() {
	var opsNS, prodNS string
	var m *v2.PerconaPGMCPDeployment

	BeforeAll(func() {
		mgr, err := manager.New(cfg, manager.Options{
			Scheme:     scheme.Scheme,
			Metrics:    metricsserver.Options{BindAddress: "0"},
			Controller: config.Controller{SkipNameValidation: new(true)},
		})
		Expect(err).NotTo(HaveOccurred())

		r := &Reconciler{
			Client:       mgr.GetClient(),
			APIReader:    mgr.GetAPIReader(),
			Recorder:     mgr.GetEventRecorderFor(ControllerName), //nolint:staticcheck
			Capabilities: Capabilities{ReadNamespaces: true, BindTokenReview: true},
			Watch:        NewWatchScope(""),
		}
		Expect(r.SetupWithManager(mgr)).To(Succeed())

		mgrCtx, cancel := context.WithCancel(ctx)
		DeferCleanup(cancel)
		go func() {
			defer GinkgoRecover()
			Expect(mgr.Start(mgrCtx)).To(Succeed())
		}()

		opsNS = envNamespace("mgr-ops")
		prodNS = envNamespace("mgr-prod")
		envCluster(prodNS, "a")
	})

	It("reconciles a new resource", func() {
		m = envMCP(opsNS, "dba", v2.MCPClusterRef{Namespace: prodNS, Name: "a"})

		Eventually(func() []v2.MCPClusterStatus { return getMCP(m).Status.Clusters }).
			WithTimeout(30 * time.Second).
			Should(Equal([]v2.MCPClusterStatus{{Name: prodNS + "/a", Ready: true}}))
	})

	It("follows a rotated role password through the Secret watch", func() {
		s := new(corev1.Secret)
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: prodNS, Name: "a-pguser-" + v2.UserMCP}, s)).To(Succeed())
		s.Data["password"] = []byte("rotated-by-watch")
		Expect(k8sClient.Update(ctx, s)).To(Succeed())

		Eventually(func() []byte { return credentialsData(m)[prodNS+".a.password"] }).
			WithTimeout(30 * time.Second).
			Should(Equal([]byte("rotated-by-watch")))
	})

	It("picks up a cluster that appears later through the cluster watch", func() {
		updateMCP(m, func(m *v2.PerconaPGMCPDeployment) {
			m.Spec.Scope.Clusters = append(m.Spec.Scope.Clusters, v2.MCPClusterRef{Namespace: prodNS, Name: "late"})
		})
		Eventually(func() []v2.MCPClusterStatus { return getMCP(m).Status.Clusters }).
			WithTimeout(30 * time.Second).
			Should(ContainElement(v2.MCPClusterStatus{Name: prodNS + "/late", Reason: v2.MCPReasonNotFound}))

		envCluster(prodNS, "late")
		Eventually(func() []v2.MCPClusterStatus { return getMCP(m).Status.Clusters }).
			WithTimeout(30 * time.Second).
			Should(ContainElement(v2.MCPClusterStatus{Name: prodNS + "/late", Ready: true}))
	})
})
