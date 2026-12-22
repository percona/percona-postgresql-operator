package pgmcp

import (
	"math/rand/v2"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
	crunchyv1beta1 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

func scopeTestCluster(ns, name, crVersion string, labels map[string]string, standby bool) v2.PerconaPGCluster {
	cr := v2.PerconaPGCluster{
		ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name, Labels: labels},
		Spec:       v2.PerconaPGClusterSpec{CRVersion: crVersion},
	}
	if standby {
		cr.Spec.Standby = &v2.StandbySpec{
			PostgresStandbySpec: &crunchyv1beta1.PostgresStandbySpec{Enabled: true, RepoName: "repo1"},
		}
	}
	return cr
}

func scopeTestClusters() []v2.PerconaPGCluster {
	return []v2.PerconaPGCluster{
		scopeTestCluster("prod-eu", "orders", "3.2.0", map[string]string{"tier": "gold"}, false),
		scopeTestCluster("prod-us", "orders", "3.2.0", nil, false),
		scopeTestCluster("dev", "x", "3.2.0", nil, false),
		scopeTestCluster("prod-eu", "old", "3.1.0", nil, false),
		scopeTestCluster("prod-eu", "dr", "3.2.0", nil, true),
	}
}

func scopeTestNamespaceLabels() map[string]map[string]string {
	return map[string]map[string]string{
		"prod-eu": {"env": "prod"},
		"prod-us": {"env": "prod"},
		"dev":     {"env": "dev"},
	}
}

// reasons maps each candidate key to its reason, in candidate order.
func reasons(cands []candidate) ([]string, map[string]string) {
	keys := make([]string, 0, len(cands))
	byKey := make(map[string]string, len(cands))
	for _, c := range cands {
		keys = append(keys, c.Key())
		byKey[c.Key()] = c.Reason
	}
	return keys, byKey
}

func TestResolveScope(t *testing.T) {
	prod := &metav1.LabelSelector{MatchLabels: map[string]string{"env": "prod"}}
	gold := &metav1.LabelSelector{MatchLabels: map[string]string{"tier": "gold"}}

	tests := map[string]struct {
		scope           v2.MCPScope
		noNamespaceRead bool
		watch           string

		wantKeys        []string
		wantReasons     map[string]string
		wantUnsupported bool
	}{
		"namespace selector": {
			scope:    v2.MCPScope{NamespaceSelector: prod},
			wantKeys: []string{"prod-eu/dr", "prod-eu/old", "prod-eu/orders", "prod-us/orders"},
			wantReasons: map[string]string{
				"prod-eu/dr":     v2.MCPReasonStandby,
				"prod-eu/old":    v2.MCPReasonUnsupportedVersion,
				"prod-eu/orders": "",
				"prod-us/orders": "",
			},
		},
		"both selectors": {
			scope:       v2.MCPScope{NamespaceSelector: prod, ClusterSelector: gold},
			wantKeys:    []string{"prod-eu/orders"},
			wantReasons: map[string]string{"prod-eu/orders": ""},
		},
		"explicit, not found": {
			scope: v2.MCPScope{Clusters: []v2.MCPClusterRef{
				{Namespace: "dev", Name: "x"}, {Namespace: "dev", Name: "missing"},
			}},
			wantKeys:    []string{"dev/missing", "dev/x"},
			wantReasons: map[string]string{"dev/missing": v2.MCPReasonNotFound, "dev/x": ""},
		},
		"explicit, not watched": {
			scope:       v2.MCPScope{Clusters: []v2.MCPClusterRef{{Namespace: "prod-us", Name: "orders"}}},
			watch:       "prod-eu",
			wantKeys:    []string{"prod-us/orders"},
			wantReasons: map[string]string{"prod-us/orders": v2.MCPReasonNotWatched},
		},
		"selector match outside the watched namespaces": {
			scope:       v2.MCPScope{ClusterSelector: &metav1.LabelSelector{}},
			watch:       "dev",
			wantKeys:    []string{"dev/x"},
			wantReasons: map[string]string{"dev/x": ""},
		},
		"no namespace capability": {
			scope:           v2.MCPScope{NamespaceSelector: prod},
			noNamespaceRead: true,
			wantKeys:        []string{},
			wantReasons:     map[string]string{},
			wantUnsupported: true,
		},
		"no namespace capability, explicit entries still resolve": {
			scope: v2.MCPScope{
				NamespaceSelector: prod,
				Clusters:          []v2.MCPClusterRef{{Namespace: "dev", Name: "x"}},
			},
			noNamespaceRead: true,
			wantKeys:        []string{"dev/x"},
			wantReasons:     map[string]string{"dev/x": ""},
			wantUnsupported: true,
		},
		"cluster selector alone": {
			scope:           v2.MCPScope{ClusterSelector: gold},
			noNamespaceRead: true,
			wantKeys:        []string{"prod-eu/orders"},
			wantReasons:     map[string]string{"prod-eu/orders": ""},
		},
		"union deduplicated": {
			scope: v2.MCPScope{
				ClusterSelector: gold,
				Clusters:        []v2.MCPClusterRef{{Namespace: "prod-eu", Name: "orders"}},
			},
			wantKeys:    []string{"prod-eu/orders"},
			wantReasons: map[string]string{"prod-eu/orders": ""},
		},
		"empty selector matches every watched cluster": {
			scope:    v2.MCPScope{NamespaceSelector: &metav1.LabelSelector{}},
			wantKeys: []string{"dev/x", "prod-eu/dr", "prod-eu/old", "prod-eu/orders", "prod-us/orders"},
			wantReasons: map[string]string{
				"dev/x":          "",
				"prod-eu/dr":     v2.MCPReasonStandby,
				"prod-eu/old":    v2.MCPReasonUnsupportedVersion,
				"prod-eu/orders": "",
				"prod-us/orders": "",
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			in := scopeInput{
				Scope:           tt.scope,
				Clusters:        scopeTestClusters(),
				NamespaceLabels: scopeTestNamespaceLabels(),
				Watch:           NewWatchScope(tt.watch),
			}
			if tt.noNamespaceRead {
				in.NamespaceLabels = nil
			}

			cands, unsupported, err := resolveScope(in)
			require.NoError(t, err)

			keys, byKey := reasons(cands)
			assert.Equal(t, tt.wantKeys, keys)
			assert.Equal(t, tt.wantReasons, byKey)
			assert.Equal(t, tt.wantUnsupported, unsupported)

			for _, c := range cands {
				switch c.Reason {
				case v2.MCPReasonNotFound, v2.MCPReasonNotWatched:
					assert.Nil(t, c.Cluster, c.Key())
				default:
					if assert.NotNil(t, c.Cluster, c.Key()) {
						assert.Equal(t, c.Name, c.Cluster.Name)
						assert.Equal(t, c.Namespace, c.Cluster.Namespace)
					}
				}
			}
		})
	}
}

func TestResolveScope_InvalidSelector(t *testing.T) {
	_, _, err := resolveScope(scopeInput{
		Scope: v2.MCPScope{ClusterSelector: &metav1.LabelSelector{
			MatchExpressions: []metav1.LabelSelectorRequirement{{Key: "tier", Operator: "Bogus"}},
		}},
		Clusters: scopeTestClusters(),
		Watch:    NewWatchScope(""),
	})
	require.Error(t, err)
}

func TestResolveScope_SortedRegardlessOfInputOrder(t *testing.T) {
	in := scopeInput{
		Scope:           v2.MCPScope{NamespaceSelector: &metav1.LabelSelector{}},
		Clusters:        scopeTestClusters(),
		NamespaceLabels: scopeTestNamespaceLabels(),
		Watch:           NewWatchScope(""),
	}
	want, _, err := resolveScope(in)
	require.NoError(t, err)

	for range 10 {
		shuffled := scopeTestClusters()
		rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		in.Clusters = shuffled

		got, _, err := resolveScope(in)
		require.NoError(t, err)

		wantKeys, wantReasons := reasons(want)
		gotKeys, gotReasons := reasons(got)
		assert.Equal(t, wantKeys, gotKeys)
		assert.Equal(t, wantReasons, gotReasons)
	}
}
