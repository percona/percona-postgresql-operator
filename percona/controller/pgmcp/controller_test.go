package pgmcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
	crunchyv1beta1 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

func TestIndexers(t *testing.T) {
	m := &v2.PerconaPGMCPDeployment{
		Spec: v2.PerconaPGMCPDeploymentSpec{
			Access: v2.MCPAccess{Tokens: []v2.MCPToken{
				{Name: "alice", SecretRef: v2.MCPSecretKeyRef{Name: "alice-token"}},
				{Name: "bob", SecretRef: v2.MCPSecretKeyRef{Name: "shared"}},
			}},
			PMM: &v2.MCPPMMSpec{
				SecretRef:   v2.MCPSecretKeyRef{Name: "shared"},
				CASecretRef: &v2.MCPSecretKeyRef{Name: "pmm-ca"},
			},
			TLS: &v2.MCPTLSSpec{SecretName: "my-tls"},
		},
		Status: v2.PerconaPGMCPDeploymentStatus{Clusters: []v2.MCPClusterStatus{
			{Name: "prod-eu/a", Ready: true},
			{Name: "dev/x", Reason: v2.MCPReasonNotFound},
		}},
	}

	assert.Equal(t, []string{"prod-eu/a", "dev/x"}, clusterKeysIndexer(m))
	assert.Equal(t, []string{"alice-token", "my-tls", "pmm-ca", "shared"}, secretRefsIndexer(m))
	assert.Empty(t, secretRefsIndexer(&v2.PerconaPGMCPDeployment{}))
}

func TestSecretRequests(t *testing.T) {
	mcp := func(name string, clusters []string, tokenSecret string) *v2.PerconaPGMCPDeployment {
		m := &v2.PerconaPGMCPDeployment{ObjectMeta: metav1.ObjectMeta{Namespace: "pg-ops", Name: name}}
		for _, c := range clusters {
			m.Status.Clusters = append(m.Status.Clusters, v2.MCPClusterStatus{Name: c})
		}
		if tokenSecret != "" {
			m.Spec.Access.Tokens = []v2.MCPToken{{Name: "t", SecretRef: v2.MCPSecretKeyRef{Name: tokenSecret}}}
		}
		return m
	}
	custom := &v2.PerconaPGCluster{ObjectMeta: metav1.ObjectMeta{Namespace: "prod-eu", Name: "custom"}}
	custom.Spec.Secrets.CustomTLSSecret = &corev1.SecretProjection{
		LocalObjectReference: corev1.LocalObjectReference{Name: "my-tls"},
	}

	s := runtime.NewScheme()
	require.NoError(t, clientgoscheme.AddToScheme(s))
	require.NoError(t, v2.AddToScheme(s))
	cl := fake.NewClientBuilder().WithScheme(s).
		WithObjects(
			mcp("one", []string{"prod-eu/a"}, ""),
			mcp("two", nil, "alice-token"),
			mcp("three", []string{"prod-eu/custom"}, ""),
			custom,
		).
		WithIndex(new(v2.PerconaPGMCPDeployment), indexClusterKeys, clusterKeysIndexer).
		WithIndex(new(v2.PerconaPGMCPDeployment), indexSecretRefs, secretRefsIndexer).
		Build()
	r := &Reconciler{Client: cl}

	request := func(name string) reconcile.Request {
		return reconcile.Request{NamespacedName: client.ObjectKey{Namespace: "pg-ops", Name: name}}
	}
	secret := func(ns, name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name}}
	}

	tests := map[string]struct {
		secret *corev1.Secret
		want   []reconcile.Request
	}{
		"role secret":                 {secret("prod-eu", "a-pguser-"+v2.UserMCP), []reconcile.Request{request("one")}},
		"cluster certificate":         {secret("prod-eu", "a-cluster-cert"), []reconcile.Request{request("one")}},
		"custom cluster certificate":  {secret("prod-eu", "my-tls"), []reconcile.Request{request("three")}},
		"token secret":                {secret("pg-ops", "alice-token"), []reconcile.Request{request("two")}},
		"same name in another ns":     {secret("prod-eu", "alice-token"), nil},
		"role secret of another ns":   {secret("prod-us", "a-pguser-"+v2.UserMCP), nil},
		"unrelated":                   {secret("pg-ops", "something"), nil},
		"role secret of another user": {secret("prod-eu", "a-pguser-app"), nil},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.ElementsMatch(t, tt.want, r.secretRequests(t.Context(), tt.secret))
		})
	}
}

func TestClusterChanged(t *testing.T) {
	base := func() *v2.PerconaPGCluster {
		return &v2.PerconaPGCluster{
			ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"tier": "gold"}},
			Spec:       v2.PerconaPGClusterSpec{CRVersion: "3.2.0"},
		}
	}

	assert.False(t, clusterChanged(base(), base()))

	irrelevant := base()
	irrelevant.Spec.Image = "other"
	irrelevant.Status.State = v2.AppStateReady
	assert.False(t, clusterChanged(base(), irrelevant))

	for name, mutate := range map[string]func(*v2.PerconaPGCluster){
		"labels":    func(c *v2.PerconaPGCluster) { c.Labels["tier"] = "silver" },
		"crVersion": func(c *v2.PerconaPGCluster) { c.Spec.CRVersion = "3.3.0" },
		"standby": func(c *v2.PerconaPGCluster) {
			c.Spec.Standby = &v2.StandbySpec{PostgresStandbySpec: &crunchyv1beta1.PostgresStandbySpec{Enabled: true}}
		},
		"custom TLS": func(c *v2.PerconaPGCluster) {
			c.Spec.Secrets.CustomTLSSecret = &corev1.SecretProjection{
				LocalObjectReference: corev1.LocalObjectReference{Name: "my-tls"},
			}
		},
	} {
		changed := base()
		mutate(changed)
		assert.True(t, clusterChanged(base(), changed), name)
	}
}
