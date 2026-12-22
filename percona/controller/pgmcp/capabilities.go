package pgmcp

import (
	"context"
	"strings"

	"github.com/pkg/errors"
	authorizationv1 "k8s.io/api/authorization/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Capabilities are the cluster-scoped features the operator's RBAC allows.
// The cluster-wide install has them; the namespace-scoped one does not.
type Capabilities struct {
	// ReadNamespaces makes spec.scope.namespaceSelector work.
	ReadNamespaces bool

	// BindTokenReview lets the operator create the TokenReview ClusterRole
	// and bind it to each server, which makes spec.access.subjects work.
	BindTokenReview bool
}

type resourceCheck struct {
	group, resource string
	verbs           []string
}

var (
	readNamespacesChecks = []resourceCheck{
		{group: "", resource: "namespaces", verbs: []string{"list", "watch"}},
	}

	// The operator writes with create and patch, and reads ClusterRoles and
	// ClusterRoleBindings through its cache, which needs get, list and watch.
	// These match config/rbac/cluster/mcp-cluster-rules.yaml.
	bindTokenReviewChecks = []resourceCheck{
		{group: "authentication.k8s.io", resource: "tokenreviews", verbs: []string{"create"}},
		{group: "rbac.authorization.k8s.io", resource: "clusterroles", verbs: []string{"create", "patch", "delete", "get", "list", "watch"}},
		{group: "rbac.authorization.k8s.io", resource: "clusterrolebindings", verbs: []string{"create", "patch", "delete", "get", "list", "watch"}},
	}
)

// DetectCapabilities asks the API server, with SelfSubjectAccessReviews,
// which cluster-scoped features the operator's RBAC allows.
func DetectCapabilities(ctx context.Context, c client.Client) (Capabilities, error) {
	var caps Capabilities
	var err error

	if caps.ReadNamespaces, err = allowed(ctx, c, readNamespacesChecks); err != nil {
		return Capabilities{}, errors.Wrap(err, "check namespaces access")
	}
	if caps.BindTokenReview, err = allowed(ctx, c, bindTokenReviewChecks); err != nil {
		return Capabilities{}, errors.Wrap(err, "check tokenreview access")
	}

	return caps, nil
}

// allowed reports whether every verb of every check is allowed cluster-wide.
func allowed(ctx context.Context, c client.Client, checks []resourceCheck) (bool, error) {
	all := true
	for _, check := range checks {
		for _, verb := range check.verbs {
			review := &authorizationv1.SelfSubjectAccessReview{
				Spec: authorizationv1.SelfSubjectAccessReviewSpec{
					ResourceAttributes: &authorizationv1.ResourceAttributes{
						Group:    check.group,
						Resource: check.resource,
						Verb:     verb,
					},
				},
			}
			if err := c.Create(ctx, review); err != nil {
				return false, errors.Wrapf(err, "review %s %s", verb, check.resource)
			}
			all = all && review.Status.Allowed
		}
	}
	return all, nil
}

// WatchScope is the set of namespaces the operator watches. An MCP resource
// never covers a cluster outside it.
type WatchScope struct {
	all        bool
	namespaces map[string]bool
}

// NewWatchScope parses the WATCH_NAMESPACE value: empty means every
// namespace, otherwise a comma-separated list.
func NewWatchScope(watchNamespace string) WatchScope {
	if strings.TrimSpace(watchNamespace) == "" {
		return WatchScope{all: true}
	}

	w := WatchScope{namespaces: make(map[string]bool)}
	for ns := range strings.SplitSeq(watchNamespace, ",") {
		if ns = strings.TrimSpace(ns); ns != "" {
			w.namespaces[ns] = true
		}
	}
	return w
}

// Watches reports whether the operator watches namespace ns.
func (w WatchScope) Watches(ns string) bool {
	return w.all || w.namespaces[ns]
}
