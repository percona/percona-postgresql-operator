package pgmcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

func TestStatusURL(t *testing.T) {
	m := workloadTestDeployment()
	svc := service(m)

	assert.Equal(t, "https://dba-mcp.pg-ops.svc/mcp", statusURL(m, svc))
	assert.Equal(t, "https://dba-mcp.pg-ops.svc/mcp", statusURL(m, nil))

	svc.Spec.Type = corev1.ServiceTypeLoadBalancer
	svc.Status.LoadBalancer.Ingress = []corev1.LoadBalancerIngress{{IP: "203.0.113.7"}}
	assert.Equal(t, "https://203.0.113.7/mcp", statusURL(m, svc))

	svc.Status.LoadBalancer.Ingress = []corev1.LoadBalancerIngress{{Hostname: "lb.example.com", IP: "203.0.113.7"}}
	assert.Equal(t, "https://lb.example.com/mcp", statusURL(m, svc))

	m.Spec.TLS = &v2.MCPTLSSpec{ExtraSANs: []string{"mcp.example.com", "other.example.com"}}
	assert.Equal(t, "https://mcp.example.com/mcp", statusURL(m, svc))
}

func TestClusterStatuses(t *testing.T) {
	assert.Equal(t, []v2.MCPClusterStatus{
		{Name: "b/two", Ready: false, Reason: v2.MCPReasonNotFound},
		{Name: "a/one", Ready: true},
	}, clusterStatuses([]candidate{
		{Namespace: "b", Name: "two", Reason: v2.MCPReasonNotFound},
		{Namespace: "a", Name: "one"},
	}))

	assert.Empty(t, clusterStatuses(nil))
}

func TestOverBudget(t *testing.T) {
	mcp := func(uid types.UID, replicas int32, clusters ...v2.MCPClusterStatus) v2.PerconaPGMCPDeployment {
		m := v2.PerconaPGMCPDeployment{ObjectMeta: metav1.ObjectMeta{Namespace: "pg-ops", Name: string(uid), UID: uid}}
		m.Spec.Replicas = new(replicas)
		m.Status.Clusters = clusters
		return m
	}
	ready := v2.MCPClusterStatus{Name: "prod-eu/orders", Ready: true}
	notReady := v2.MCPClusterStatus{Name: "prod-eu/orders", Ready: false, Reason: v2.MCPReasonCredentialsNotReady}

	self := mcp("self", 2)
	keys := []string{"prod-eu/orders"}

	tests := map[string]struct {
		others []v2.PerconaPGMCPDeployment
		want   []string
	}{
		"alone": {want: nil},
		"16 of 20": {
			others: []v2.PerconaPGMCPDeployment{mcp("other", 2, ready)},
			want:   nil,
		},
		"20 of 20": {
			others: []v2.PerconaPGMCPDeployment{mcp("other", 3, ready)},
			want:   nil,
		},
		"24 of 20": {
			others: []v2.PerconaPGMCPDeployment{mcp("other", 4, ready)},
			want:   []string{"prod-eu/orders"},
		},
		"a cluster not ready for the other resource does not count": {
			others: []v2.PerconaPGMCPDeployment{mcp("other", 4, notReady)},
			want:   nil,
		},
		"self in the list is counted once": {
			others: []v2.PerconaPGMCPDeployment{mcp("self", 2, ready), mcp("other", 3, ready)},
			want:   nil,
		},
		"a cluster only the other resource covers does not count": {
			others: []v2.PerconaPGMCPDeployment{
				mcp("other", 10, v2.MCPClusterStatus{Name: "prod-us/orders", Ready: true}),
			},
			want: nil,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tt.want, overBudget(&self, keys, tt.others))
		})
	}

	t.Run("pools per cluster", func(t *testing.T) {
		big := mcp("self", 2)
		big.Spec.Tools = &v2.MCPToolsSpec{MaxPoolsPerCluster: new(int32(11))}
		assert.Equal(t, []string{"prod-eu/orders"}, overBudget(&big, keys, nil))
	})
}
