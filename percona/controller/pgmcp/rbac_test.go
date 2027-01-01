package pgmcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

func rbacTestDeployment() *v2.PerconaPGMCPDeployment {
	return &v2.PerconaPGMCPDeployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: "pg-ops", Name: "dba", UID: "mcp-uid"},
	}
}

func TestServerRules(t *testing.T) {
	assert.Equal(t, []rbacv1.PolicyRule{
		{
			APIGroups: []string{v2.GroupVersion.Group},
			Resources: []string{"perconapgclusters", "perconapgbackups", "perconapgrestores"},
			Verbs:     []string{"get", "list", "watch"},
		},
		{
			APIGroups: []string{""},
			Resources: []string{"pods", "persistentvolumeclaims", "events"},
			Verbs:     []string{"get", "list"},
		},
	}, serverRules())
}

func TestReconcileRBAC(t *testing.T) {
	ctx := t.Context()
	m := rbacTestDeployment()
	key := func(ns string) client.ObjectKey { return client.ObjectKey{Namespace: ns, Name: crossNamespaceName(m)} }

	t.Run("namespaced objects", func(t *testing.T) {
		cl := newFakeClient(t, m)
		r := &Reconciler{Client: cl}

		require.NoError(t, r.reconcileRBAC(ctx, m, []string{"pg-ops", "prod-eu"}))

		sa := new(corev1.ServiceAccount)
		require.NoError(t, cl.Get(ctx, client.ObjectKey{Namespace: "pg-ops", Name: "dba-mcp"}, sa))
		require.Len(t, sa.OwnerReferences, 1)
		assert.Equal(t, m.UID, sa.OwnerReferences[0].UID)

		for _, ns := range []string{"pg-ops", "prod-eu"} {
			role := new(rbacv1.Role)
			require.NoError(t, cl.Get(ctx, key(ns), role), ns)
			assert.Equal(t, serverRules(), role.Rules, ns)
			assert.Equal(t, ownerLabels(m), role.Labels, ns)

			binding := new(rbacv1.RoleBinding)
			require.NoError(t, cl.Get(ctx, key(ns), binding), ns)
			assert.Equal(t, rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: crossNamespaceName(m)}, binding.RoleRef)
			assert.Equal(t, []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: "pg-ops", Name: "dba-mcp"}}, binding.Subjects)
			assert.Equal(t, ownerLabels(m), binding.Labels, ns)

			if ns == m.Namespace {
				require.Len(t, role.OwnerReferences, 1, ns)
				require.Len(t, binding.OwnerReferences, 1, ns)
			} else {
				assert.Empty(t, role.OwnerReferences, ns)
				assert.Empty(t, binding.OwnerReferences, ns)
			}
		}

		// A namespace that leaves the scope loses its Role and RoleBinding.
		require.NoError(t, r.reconcileRBAC(ctx, m, []string{"pg-ops"}))
		assert.True(t, k8serrors.IsNotFound(cl.Get(ctx, key("prod-eu"), new(rbacv1.Role))))
		assert.True(t, k8serrors.IsNotFound(cl.Get(ctx, key("prod-eu"), new(rbacv1.RoleBinding))))
		require.NoError(t, cl.Get(ctx, key("pg-ops"), new(rbacv1.Role)))

		// Objects of another MCP resource are left alone.
		other := rbacTestDeployment()
		other.Name = "other"
		require.NoError(t, r.reconcileRBAC(ctx, other, []string{"prod-eu"}))
		require.NoError(t, r.reconcileRBAC(ctx, m, []string{"pg-ops"}))
		require.NoError(t, cl.Get(ctx, client.ObjectKey{Namespace: "prod-eu", Name: crossNamespaceName(other)}, new(rbacv1.Role)))
	})

	t.Run("token review", func(t *testing.T) {
		cl := newFakeClient(t, m)
		r := &Reconciler{Client: cl, Capabilities: Capabilities{BindTokenReview: true}}

		require.NoError(t, r.reconcileRBAC(ctx, m, nil))

		role := new(rbacv1.ClusterRole)
		require.NoError(t, cl.Get(ctx, client.ObjectKey{Name: tokenReviewClusterRoleName}, role))
		assert.Equal(t, []rbacv1.PolicyRule{{
			APIGroups: []string{"authentication.k8s.io"},
			Resources: []string{"tokenreviews"},
			Verbs:     []string{"create"},
		}}, role.Rules)

		binding := new(rbacv1.ClusterRoleBinding)
		require.NoError(t, cl.Get(ctx, client.ObjectKey{Name: crossNamespaceName(m)}, binding))
		assert.Equal(t, rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: tokenReviewClusterRoleName}, binding.RoleRef)
		assert.Equal(t, []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: "pg-ops", Name: "dba-mcp"}}, binding.Subjects)
		assert.Equal(t, ownerLabels(m), binding.Labels)

		// A second run changes nothing.
		require.NoError(t, r.reconcileRBAC(ctx, m, nil))
	})

	t.Run("without token review", func(t *testing.T) {
		cl := newFakeClient(t, m)
		r := &Reconciler{Client: cl}

		require.NoError(t, r.reconcileRBAC(ctx, m, nil))

		roles := new(rbacv1.ClusterRoleList)
		require.NoError(t, cl.List(ctx, roles))
		assert.Empty(t, roles.Items)
		bindings := new(rbacv1.ClusterRoleBindingList)
		require.NoError(t, cl.List(ctx, bindings))
		assert.Empty(t, bindings.Items)
	})
}

func TestCleanupRBAC(t *testing.T) {
	ctx := t.Context()
	m := rbacTestDeployment()
	other := rbacTestDeployment()
	other.Name = "other"

	cl := newFakeClient(t, m)
	r := &Reconciler{Client: cl, Capabilities: Capabilities{BindTokenReview: true}}
	require.NoError(t, r.reconcileRBAC(ctx, m, []string{"pg-ops", "prod-eu", "prod-us"}))
	require.NoError(t, r.reconcileRBAC(ctx, other, []string{"prod-eu"}))

	require.NoError(t, r.cleanupRBAC(ctx, m))

	roles := new(rbacv1.RoleList)
	require.NoError(t, cl.List(ctx, roles, client.MatchingLabels(ownerLabels(m))))
	assert.Empty(t, roles.Items)
	bindings := new(rbacv1.RoleBindingList)
	require.NoError(t, cl.List(ctx, bindings, client.MatchingLabels(ownerLabels(m))))
	assert.Empty(t, bindings.Items)
	assert.True(t, k8serrors.IsNotFound(cl.Get(ctx, client.ObjectKey{Name: crossNamespaceName(m)}, new(rbacv1.ClusterRoleBinding))))

	// The shared ClusterRole and the other resource's objects stay.
	require.NoError(t, cl.Get(ctx, client.ObjectKey{Name: tokenReviewClusterRoleName}, new(rbacv1.ClusterRole)))
	require.NoError(t, cl.Get(ctx, client.ObjectKey{Name: crossNamespaceName(other)}, new(rbacv1.ClusterRoleBinding)))
	require.NoError(t, cl.Get(ctx, client.ObjectKey{Namespace: "prod-eu", Name: crossNamespaceName(other)}, new(rbacv1.Role)))

	// Cleaning up twice is fine.
	require.NoError(t, r.cleanupRBAC(ctx, m))
}
