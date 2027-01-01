package pgmcp

import (
	"context"
	"slices"

	"github.com/pkg/errors"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

// tokenReviewClusterRoleName is the ClusterRole, shared by every MCP
// resource, that lets a server verify Kubernetes bearer tokens.
const tokenReviewClusterRoleName = "percona-pg-mcp-tokenreview" //nolint:gosec // G101: a role name, not a credential

// serverRules are what a server may do in each namespace it covers. The
// operator can only grant what it holds itself, so it holds these too.
func serverRules() []rbacv1.PolicyRule {
	return []rbacv1.PolicyRule{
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
	}
}

// The server's Role grants events get and list, which the operator must hold.
// +kubebuilder:rbac:groups="",resources="events",verbs={get,list}
// +kubebuilder:rbac:groups="",resources="serviceaccounts",verbs={get,create,patch}
// +kubebuilder:rbac:groups=rbac.authorization.k8s.io,resources=roles;rolebindings,verbs=get;list;create;patch;delete
//
// The cluster-scoped rules (tokenreviews, clusterroles, clusterrolebindings)
// are in config/rbac/cluster/mcp-cluster-rules.yaml: a namespace-scoped
// install must not ask for them.

// reconcileRBAC gives the server's ServiceAccount the serverRules in each
// namespace in namespaces, removes them from namespaces no longer listed, and
// binds the TokenReview ClusterRole when the operator may.
func (r *Reconciler) reconcileRBAC(ctx context.Context, m *v2.PerconaPGMCPDeployment, namespaces []string) error {
	sa := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Namespace: m.Namespace, Name: objectName(m)}}
	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, sa, func() error {
		sa.Labels = ownerLabels(m)
		return controllerutil.SetControllerReference(m, sa, r.Client.Scheme())
	}); err != nil {
		return errors.Wrap(err, "service account")
	}

	for _, ns := range namespaces {
		if err := r.reconcileNamespaceRBAC(ctx, m, ns); err != nil {
			return errors.Wrapf(err, "namespace %s", ns)
		}
	}
	if err := r.deleteNamespaceRBAC(ctx, m, namespaces); err != nil {
		return err
	}

	if r.Capabilities.BindTokenReview {
		if err := r.reconcileTokenReviewRBAC(ctx, m); err != nil {
			return errors.Wrap(err, "token review")
		}
	}
	return nil
}

func (r *Reconciler) reconcileNamespaceRBAC(ctx context.Context, m *v2.PerconaPGMCPDeployment, ns string) error {
	meta := metav1.ObjectMeta{Namespace: ns, Name: crossNamespaceName(m)}

	// Objects in another namespace cannot be owned by m; the finalizer
	// deletes them by their labels.
	own := func(obj client.Object) error {
		obj.SetLabels(ownerLabels(m))
		if ns != m.Namespace {
			return nil
		}
		return controllerutil.SetControllerReference(m, obj, r.Client.Scheme())
	}

	role := &rbacv1.Role{ObjectMeta: meta}
	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, role, func() error {
		role.Rules = serverRules()
		return own(role)
	}); err != nil {
		return errors.Wrap(err, "role")
	}

	binding := &rbacv1.RoleBinding{ObjectMeta: *meta.DeepCopy()}
	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, binding, func() error {
		binding.RoleRef = rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "Role", Name: role.Name}
		binding.Subjects = serverSubjects(m)
		return own(binding)
	}); err != nil {
		return errors.Wrap(err, "role binding")
	}
	return nil
}

// deleteNamespaceRBAC deletes m's Roles and RoleBindings in namespaces other
// than keep. The list covers every namespace the operator watches.
func (r *Reconciler) deleteNamespaceRBAC(ctx context.Context, m *v2.PerconaPGMCPDeployment, keep []string) error {
	roles := new(rbacv1.RoleList)
	if err := r.Client.List(ctx, roles, client.MatchingLabels(ownerLabels(m))); err != nil {
		return errors.Wrap(err, "list roles")
	}
	for i := range roles.Items {
		if err := r.deleteUnlessKept(ctx, &roles.Items[i], keep); err != nil {
			return err
		}
	}

	bindings := new(rbacv1.RoleBindingList)
	if err := r.Client.List(ctx, bindings, client.MatchingLabels(ownerLabels(m))); err != nil {
		return errors.Wrap(err, "list role bindings")
	}
	for i := range bindings.Items {
		if err := r.deleteUnlessKept(ctx, &bindings.Items[i], keep); err != nil {
			return err
		}
	}
	return nil
}

func (r *Reconciler) deleteUnlessKept(ctx context.Context, obj client.Object, keep []string) error {
	if slices.Contains(keep, obj.GetNamespace()) {
		return nil
	}
	err := client.IgnoreNotFound(r.Client.Delete(ctx, obj))
	return errors.Wrapf(err, "delete %s/%s", obj.GetNamespace(), obj.GetName())
}

func (r *Reconciler) reconcileTokenReviewRBAC(ctx context.Context, m *v2.PerconaPGMCPDeployment) error {
	role := &rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: tokenReviewClusterRoleName}}
	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, role, func() error {
		role.Rules = []rbacv1.PolicyRule{{
			APIGroups: []string{"authentication.k8s.io"},
			Resources: []string{"tokenreviews"},
			Verbs:     []string{"create"},
		}}
		return nil
	}); err != nil {
		return errors.Wrap(err, "cluster role")
	}

	binding := &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: crossNamespaceName(m)}}
	if _, err := controllerutil.CreateOrPatch(ctx, r.Client, binding, func() error {
		binding.Labels = ownerLabels(m)
		binding.RoleRef = rbacv1.RoleRef{APIGroup: rbacv1.GroupName, Kind: "ClusterRole", Name: role.Name}
		binding.Subjects = serverSubjects(m)
		return nil
	}); err != nil {
		return errors.Wrap(err, "cluster role binding")
	}
	return nil
}

// cleanupRBAC deletes what m cannot own: its Roles and RoleBindings in every
// namespace, and its ClusterRoleBinding. The shared ClusterRole stays.
func (r *Reconciler) cleanupRBAC(ctx context.Context, m *v2.PerconaPGMCPDeployment) error {
	if err := r.deleteNamespaceRBAC(ctx, m, nil); err != nil {
		return err
	}
	if !r.Capabilities.BindTokenReview {
		return nil
	}
	binding := &rbacv1.ClusterRoleBinding{ObjectMeta: metav1.ObjectMeta{Name: crossNamespaceName(m)}}
	return errors.Wrap(client.IgnoreNotFound(r.Client.Delete(ctx, binding)), "delete cluster role binding")
}

func serverSubjects(m *v2.PerconaPGMCPDeployment) []rbacv1.Subject {
	return []rbacv1.Subject{{Kind: rbacv1.ServiceAccountKind, Namespace: m.Namespace, Name: objectName(m)}}
}
