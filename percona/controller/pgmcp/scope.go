package pgmcp

import (
	"slices"
	"strings"

	"github.com/pkg/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

// candidate is a cluster in an MCP resource's scope.
type candidate struct {
	Namespace, Name string

	// Cluster is nil when the reason is NotFound or NotWatched.
	Cluster *v2.PerconaPGCluster

	// Reason says why the server cannot cover the cluster. Empty means
	// eligible so far.
	Reason string
}

// Key is the cluster as namespace/name, as status.clusters shows it.
func (c candidate) Key() string {
	return c.Namespace + "/" + c.Name
}

type scopeInput struct {
	Scope v2.MCPScope

	// Clusters is every cluster the cache holds.
	Clusters []v2.PerconaPGCluster

	// NamespaceLabels holds the labels of each namespace. It is nil when the
	// operator cannot read Namespaces.
	NamespaceLabels map[string]map[string]string

	Watch WatchScope
}

// resolveScope returns the clusters in scope, sorted by Key, and whether
// namespaceSelector had to be ignored because the operator cannot read
// Namespaces.
func resolveScope(in scopeInput) ([]candidate, bool, error) {
	byKey := make(map[string]*candidate)
	clusters := make(map[string]*v2.PerconaPGCluster, len(in.Clusters))
	for i := range in.Clusters {
		c := &in.Clusters[i]
		clusters[c.Namespace+"/"+c.Name] = c
	}

	for _, ref := range in.Scope.Clusters {
		cand := &candidate{Namespace: ref.Namespace, Name: ref.Name}
		switch {
		case !in.Watch.Watches(ref.Namespace):
			cand.Reason = v2.MCPReasonNotWatched
		case clusters[cand.Key()] == nil:
			cand.Reason = v2.MCPReasonNotFound
		default:
			cand.Cluster = clusters[cand.Key()]
		}
		byKey[cand.Key()] = cand
	}

	nsSelectorUnsupported := false
	if in.Scope.NamespaceSelector != nil || in.Scope.ClusterSelector != nil {
		if in.Scope.NamespaceSelector != nil && in.NamespaceLabels == nil {
			nsSelectorUnsupported = true
		} else {
			nsSel, err := selector(in.Scope.NamespaceSelector)
			if err != nil {
				return nil, false, errors.Wrap(err, "namespaceSelector")
			}
			clusterSel, err := selector(in.Scope.ClusterSelector)
			if err != nil {
				return nil, false, errors.Wrap(err, "clusterSelector")
			}

			for key, c := range clusters {
				if byKey[key] != nil || !in.Watch.Watches(c.Namespace) {
					continue
				}
				if !nsSel.Matches(labels.Set(in.NamespaceLabels[c.Namespace])) ||
					!clusterSel.Matches(labels.Set(c.Labels)) {
					continue
				}
				byKey[key] = &candidate{Namespace: c.Namespace, Name: c.Name, Cluster: c}
			}
		}
	}

	cands := make([]candidate, 0, len(byKey))
	for _, cand := range byKey {
		if cand.Reason == "" {
			cand.Reason = clusterReason(cand.Cluster)
		}
		cands = append(cands, *cand)
	}
	slices.SortFunc(cands, func(a, b candidate) int { return strings.Compare(a.Key(), b.Key()) })

	return cands, nsSelectorUnsupported, nil
}

// selector converts s, and treats a nil selector as matching everything.
func selector(s *metav1.LabelSelector) (labels.Selector, error) {
	if s == nil {
		return labels.Everything(), nil
	}
	return metav1.LabelSelectorAsSelector(s)
}

// clusterReason says why the server cannot cover an existing cluster, or ""
// when it can.
func clusterReason(cr *v2.PerconaPGCluster) string {
	switch {
	case !cr.MCPRoleEnabled():
		return v2.MCPReasonUnsupportedVersion
	case cr.Spec.Standby != nil && cr.Spec.Standby.Enabled:
		return v2.MCPReasonStandby
	}
	return ""
}
