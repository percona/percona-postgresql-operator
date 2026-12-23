//go:build envtest

package pgmcp

import (
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/yaml"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

// envCluster creates a PerconaPGCluster from deploy/cr.yaml, with the role and
// certificate Secrets the upstream controller would create.
func envCluster(ns, name string) *v2.PerconaPGCluster {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "deploy", "cr.yaml"))
	Expect(err).NotTo(HaveOccurred())

	cr := new(v2.PerconaPGCluster)
	Expect(yaml.Unmarshal(data, cr)).To(Succeed())
	cr.ObjectMeta = metav1.ObjectMeta{Namespace: ns, Name: name}
	cr.Spec.CRVersion = "3.2.0"
	Expect(k8sClient.Create(ctx, cr)).To(Succeed())

	Expect(k8sClient.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name + "-pguser-" + v2.UserMCP},
		Data:       map[string][]byte{"user": []byte(v2.UserMCP), "password": []byte(name + "-password")},
	})).To(Succeed())
	Expect(k8sClient.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name + "-cluster-cert"},
		Data:       map[string][]byte{"ca.crt": []byte(name + "-ca")},
	})).To(Succeed())
	return cr
}

func envNamespace(prefix string) string {
	ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: prefix + "-" + rand.String(5)}}
	Expect(k8sClient.Create(ctx, ns)).To(Succeed())
	return ns.Name
}

func envMCP(ns, name string, refs ...v2.MCPClusterRef) *v2.PerconaPGMCPDeployment {
	return envMCPWith(ns, name, func(m *v2.PerconaPGMCPDeployment) { m.Spec.Scope.Clusters = refs })
}

// envMCPWith creates an MCP resource after mutate changes it.
func envMCPWith(ns, name string, mutate func(*v2.PerconaPGMCPDeployment)) *v2.PerconaPGMCPDeployment {
	m := &v2.PerconaPGMCPDeployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
		Spec: v2.PerconaPGMCPDeploymentSpec{
			Image: "percona/percona-pg-mcp:1.0.0",
			Access: v2.MCPAccess{
				Tokens: []v2.MCPToken{{Name: "alice", SecretRef: v2.MCPSecretKeyRef{Name: name + "-alice"}}},
			},
		},
	}
	mutate(m)
	Expect(k8sClient.Create(ctx, m)).To(Succeed())
	return m
}

func reconcileMCP(r *Reconciler, m *v2.PerconaPGMCPDeployment) {
	GinkgoHelper()
	_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(m)})
	Expect(err).NotTo(HaveOccurred())
}

func getMCP(m *v2.PerconaPGMCPDeployment) *v2.PerconaPGMCPDeployment {
	GinkgoHelper()
	got := new(v2.PerconaPGMCPDeployment)
	Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(m), got)).To(Succeed())
	return got
}

func updateMCP(m *v2.PerconaPGMCPDeployment, mutate func(*v2.PerconaPGMCPDeployment)) {
	GinkgoHelper()
	latest := getMCP(m)
	mutate(latest)
	Expect(k8sClient.Update(ctx, latest)).To(Succeed())
}

func credentialsData(m *v2.PerconaPGMCPDeployment) map[string][]byte {
	GinkgoHelper()
	s := new(corev1.Secret)
	Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: m.Namespace, Name: credentialsSecretName(m)}, s)).To(Succeed())
	return s.Data
}

func configText(m *v2.PerconaPGMCPDeployment) string {
	GinkgoHelper()
	cm := new(corev1.ConfigMap)
	Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: m.Namespace, Name: configMapName(m)}, cm)).To(Succeed())
	return cm.Data[configKey]
}

func labeledRBAC(m *v2.PerconaPGMCPDeployment) (roles []rbacv1.Role, bindings []rbacv1.RoleBinding) {
	GinkgoHelper()
	rl := new(rbacv1.RoleList)
	Expect(k8sClient.List(ctx, rl, client.MatchingLabels(ownerLabels(m)))).To(Succeed())
	bl := new(rbacv1.RoleBindingList)
	Expect(k8sClient.List(ctx, bl, client.MatchingLabels(ownerLabels(m)))).To(Succeed())
	return rl.Items, bl.Items
}

var _ = Describe("PerconaPGMCPDeployment controller", Ordered, func() {
	var (
		opsNS, prodNS string
		a             *v2.PerconaPGCluster
		m             *v2.PerconaPGMCPDeployment
		r             *Reconciler
	)

	BeforeAll(func() {
		opsNS = envNamespace("pg-ops")
		prodNS = envNamespace("prod-eu")
		a = envCluster(prodNS, "a")
		envCluster(prodNS, "b")
		r = &Reconciler{
			Client:       k8sClient,
			APIReader:    k8sClient,
			Recorder:     record.NewFakeRecorder(100),
			Capabilities: Capabilities{ReadNamespaces: true, BindTokenReview: true},
			Watch:        NewWatchScope(""),
		}
		m = envMCP(opsNS, "dba", v2.MCPClusterRef{Namespace: prodNS, Name: "a"})
	})

	It("creates owned objects", func() {
		reconcileMCP(r, m)
		m = getMCP(m)

		Expect(m.Finalizers).To(ContainElement(finalizerCleanup))
		for _, obj := range []client.Object{
			&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: configMapName(m)}},
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: credentialsSecretName(m)}},
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: tlsSecretName(m)}},
			&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: caSecretName(m)}},
			&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: objectName(m)}},
			&corev1.Service{ObjectMeta: metav1.ObjectMeta{Name: objectName(m)}},
			&policyv1.PodDisruptionBudget{ObjectMeta: metav1.ObjectMeta{Name: objectName(m)}},
			&corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: objectName(m)}},
		} {
			Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: opsNS, Name: obj.GetName()}, obj)).
				To(Succeed(), "%T %s", obj, obj.GetName())
			Expect(metav1.IsControlledBy(obj, m)).To(BeTrue(), "%T %s", obj, obj.GetName())
		}

		role := new(rbacv1.Role)
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: prodNS, Name: crossNamespaceName(m)}, role)).To(Succeed())
		Expect(role.Labels).To(Equal(ownerLabels(m)))
		Expect(role.OwnerReferences).To(BeEmpty())
		Expect(k8sClient.Get(ctx, client.ObjectKey{Name: crossNamespaceName(m)}, new(rbacv1.ClusterRoleBinding))).To(Succeed())

		Expect(m.Status.Clusters).To(Equal([]v2.MCPClusterStatus{{Name: prodNS + "/a", Ready: true}}))
		Expect(m.Status.URL).To(Equal("https://dba-mcp." + opsNS + ".svc/mcp"))
		Expect(m.Status.ObservedGeneration).To(Equal(m.Generation))
		// envtest runs no Deployment controller, so the server never becomes available.
		Expect(m.Status.State).To(Equal(v2.MCPStateInitializing))
		Expect(meta.IsStatusConditionTrue(m.Status.Conditions, v2.MCPConditionScopeResolved)).To(BeTrue())
		Expect(meta.IsStatusConditionTrue(m.Status.Conditions, v2.MCPConditionConnectionBudget)).To(BeTrue())
		Expect(meta.IsStatusConditionFalse(m.Status.Conditions, v2.MCPConditionReady)).To(BeTrue())

		data := credentialsData(m)
		Expect(data).To(HaveKeyWithValue(prodNS+".a.password", []byte("a-password")))
		Expect(data).To(HaveKey("token.alice"))
		Expect(configText(m)).To(ContainSubstring("namespace: " + prodNS))
	})

	It("reconciles again without changing anything", func() {
		before := getMCP(m)
		cm := new(corev1.ConfigMap)
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: opsNS, Name: configMapName(m)}, cm)).To(Succeed())
		d := new(appsv1.Deployment)
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: opsNS, Name: objectName(m)}, d)).To(Succeed())

		reconcileMCP(r, m)

		after := getMCP(m)
		Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))
		cmAfter := new(corev1.ConfigMap)
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(cm), cmAfter)).To(Succeed())
		Expect(cmAfter.ResourceVersion).To(Equal(cm.ResourceVersion))
		dAfter := new(appsv1.Deployment)
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(d), dAfter)).To(Succeed())
		Expect(dAfter.ResourceVersion).To(Equal(d.ResourceVersion))
	})

	It("adding a cluster changes only data", func() {
		d := new(appsv1.Deployment)
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: opsNS, Name: objectName(m)}, d)).To(Succeed())
		template := d.Spec.Template.DeepCopy()

		updateMCP(m, func(m *v2.PerconaPGMCPDeployment) {
			m.Spec.Scope.Clusters = append(m.Spec.Scope.Clusters, v2.MCPClusterRef{Namespace: prodNS, Name: "b"})
		})
		reconcileMCP(r, m)

		Expect(getMCP(m).Status.Clusters).To(ContainElement(v2.MCPClusterStatus{Name: prodNS + "/b", Ready: true}))
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(d), d)).To(Succeed())
		Expect(d.Spec.Template).To(Equal(*template))
		Expect(configText(m)).To(ContainSubstring("name: b\n"))
	})

	It("propagates a rotated password", func() {
		s := new(corev1.Secret)
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: prodNS, Name: "a-pguser-" + v2.UserMCP}, s)).To(Succeed())
		s.Data["password"] = []byte("rotated")
		Expect(k8sClient.Update(ctx, s)).To(Succeed())

		reconcileMCP(r, m)
		Expect(credentialsData(m)).To(HaveKeyWithValue(prodNS+".a.password", []byte("rotated")))
	})

	It("drops a deleted cluster, and its namespace's RBAC with the last one", func() {
		Expect(k8sClient.Delete(ctx, a)).To(Succeed())
		reconcileMCP(r, m)

		data := credentialsData(m)
		Expect(data).NotTo(HaveKey(prodNS + ".a.password"))
		Expect(data).To(HaveKey(prodNS + ".b.password"))
		Expect(getMCP(m).Status.Clusters).To(ContainElement(
			v2.MCPClusterStatus{Name: prodNS + "/a", Ready: false, Reason: v2.MCPReasonNotFound}))

		_, bindings := labeledRBAC(m)
		Expect(bindings).To(HaveLen(1))

		updateMCP(m, func(m *v2.PerconaPGMCPDeployment) {
			m.Spec.Scope.Clusters = []v2.MCPClusterRef{{Namespace: prodNS, Name: "a"}}
		})
		reconcileMCP(r, m)

		roles, bindings := labeledRBAC(m)
		Expect(roles).To(BeEmpty())
		Expect(bindings).To(BeEmpty())
		Expect(meta.IsStatusConditionFalse(getMCP(m).Status.Conditions, v2.MCPConditionScopeResolved)).To(BeTrue())
	})

	It("cleans up cross-namespace RBAC when deleted", func() {
		updateMCP(m, func(m *v2.PerconaPGMCPDeployment) {
			m.Spec.Scope.Clusters = []v2.MCPClusterRef{{Namespace: prodNS, Name: "b"}}
		})
		reconcileMCP(r, m)
		_, bindings := labeledRBAC(m)
		Expect(bindings).To(HaveLen(1))

		Expect(k8sClient.Delete(ctx, getMCP(m))).To(Succeed())
		reconcileMCP(r, m)

		roles, bindings := labeledRBAC(m)
		Expect(roles).To(BeEmpty())
		Expect(bindings).To(BeEmpty())
		err := k8sClient.Get(ctx, client.ObjectKey{Name: crossNamespaceName(m)}, new(rbacv1.ClusterRoleBinding))
		Expect(k8serrors.IsNotFound(err)).To(BeTrue())
		err = k8sClient.Get(ctx, client.ObjectKeyFromObject(m), new(v2.PerconaPGMCPDeployment))
		Expect(k8serrors.IsNotFound(err)).To(BeTrue())

		// The generated token survives, so a recreated resource keeps it.
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: opsNS, Name: "dba-alice"}, new(corev1.Secret))).To(Succeed())
	})

	It("reports a namespace selector and subjects it cannot serve", func() {
		limited := &Reconciler{
			Client:    k8sClient,
			APIReader: k8sClient,
			Recorder:  record.NewFakeRecorder(100),
			Watch:     NewWatchScope(""),
		}
		lm := envMCPWith(opsNS, "limited", func(lm *v2.PerconaPGMCPDeployment) {
			lm.Spec.Scope.NamespaceSelector = &metav1.LabelSelector{}
			lm.Spec.Access.Subjects = []v2.MCPSubject{{Kind: "Group", Name: "dba-team"}}
		})
		reconcileMCP(limited, lm)

		lm = getMCP(lm)
		scope := meta.FindStatusCondition(lm.Status.Conditions, v2.MCPConditionScopeResolved)
		Expect(scope).NotTo(BeNil())
		Expect(scope.Status).To(Equal(metav1.ConditionFalse))
		Expect(scope.Reason).To(Equal(v2.MCPReasonNamespaceSelectorUnsupported))

		auth := meta.FindStatusCondition(lm.Status.Conditions, v2.MCPConditionKubernetesAuth)
		Expect(auth).NotTo(BeNil())
		Expect(auth.Status).To(Equal(metav1.ConditionFalse))
		Expect(auth.Message).To(ContainSubstring(tokenReviewClusterRoleName))
		Expect(auth.Message).To(ContainSubstring(opsNS + "/limited-mcp"))

		err := k8sClient.Get(ctx, client.ObjectKey{Name: crossNamespaceName(lm)}, new(rbacv1.ClusterRoleBinding))
		Expect(k8serrors.IsNotFound(err)).To(BeTrue())
	})

	It("does not cover a cluster in a namespace the operator does not watch", func() {
		narrow := &Reconciler{
			Client:    k8sClient,
			APIReader: k8sClient,
			Recorder:  record.NewFakeRecorder(100),
			Watch:     NewWatchScope(opsNS),
		}
		nm := envMCP(opsNS, "narrow", v2.MCPClusterRef{Namespace: prodNS, Name: "b"})
		reconcileMCP(narrow, nm)

		Expect(getMCP(nm).Status.Clusters).To(Equal([]v2.MCPClusterStatus{
			{Name: prodNS + "/b", Ready: false, Reason: v2.MCPReasonNotWatched},
		}))
		roles, _ := labeledRBAC(nm)
		Expect(roles).To(BeEmpty())
		Expect(credentialsData(nm)).NotTo(HaveKey(prodNS + ".b.password"))
		Expect(configText(nm)).To(ContainSubstring("clusters: []"))
	})

	It("reports a user TLS Secret that is missing as an error", func() {
		tm := envMCPWith(opsNS, "custom-tls", func(tm *v2.PerconaPGMCPDeployment) {
			tm.Spec.Scope.Clusters = []v2.MCPClusterRef{{Namespace: prodNS, Name: "b"}}
			tm.Spec.TLS = &v2.MCPTLSSpec{SecretName: "absent"}
		})
		_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(tm)})
		Expect(err).To(HaveOccurred())

		tm = getMCP(tm)
		Expect(tm.Status.State).To(Equal(v2.MCPStateError))
		ready := meta.FindStatusCondition(tm.Status.Conditions, v2.MCPConditionReady)
		Expect(ready).NotTo(BeNil())
		Expect(ready.Status).To(Equal(metav1.ConditionFalse))
		Expect(strings.Contains(ready.Message, "absent")).To(BeTrue(), ready.Message)
	})
})
