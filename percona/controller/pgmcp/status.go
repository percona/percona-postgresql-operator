package pgmcp

import (
	"slices"

	corev1 "k8s.io/api/core/v1"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

// statusURL is the URL MCP clients connect to: the first extra name of the
// certificate, else the load balancer's address, else the Service's name
// inside the cluster.
func statusURL(m *v2.PerconaPGMCPDeployment, svc *corev1.Service) string {
	host := objectName(m) + "." + m.Namespace + ".svc"

	switch {
	case m.Spec.TLS != nil && len(m.Spec.TLS.ExtraSANs) > 0:
		host = m.Spec.TLS.ExtraSANs[0]
	case svc != nil && svc.Spec.Type == corev1.ServiceTypeLoadBalancer && len(svc.Status.LoadBalancer.Ingress) > 0:
		ingress := svc.Status.LoadBalancer.Ingress[0]
		if ingress.Hostname != "" {
			host = ingress.Hostname
		} else if ingress.IP != "" {
			host = ingress.IP
		}
	}
	return "https://" + host + "/mcp"
}

// clusterStatuses reports each candidate, in order: ready when nothing stops
// the server from covering it.
func clusterStatuses(cands []candidate) []v2.MCPClusterStatus {
	out := make([]v2.MCPClusterStatus, 0, len(cands))
	for _, c := range cands {
		out = append(out, v2.MCPClusterStatus{Name: c.Key(), Ready: c.Reason == "", Reason: c.Reason})
	}
	return out
}

// overBudget returns, sorted, the clusters in readyKeys where the servers
// covering them could open more connections than the role allows. Each
// resource may open replicas × pools per cluster connections. self's
// clusters are readyKeys; the others' are the ready entries of their
// status.clusters. self is skipped in all.
func overBudget(self *v2.PerconaPGMCPDeployment, readyKeys []string, all []v2.PerconaPGMCPDeployment) []string {
	total := make(map[string]int32, len(readyKeys))
	for _, key := range readyKeys {
		total[key] = connections(self)
	}

	for i := range all {
		other := &all[i]
		if other.UID == self.UID {
			continue
		}
		for _, c := range other.Status.Clusters {
			if _, ok := total[c.Name]; ok && c.Ready {
				total[c.Name] += connections(other)
			}
		}
	}

	var over []string
	for key, n := range total {
		if n > v2.MCPRoleConnectionLimit {
			over = append(over, key)
		}
	}
	slices.Sort(over)
	return over
}

// connections is how many connections m's servers may open to one cluster.
func connections(m *v2.PerconaPGMCPDeployment) int32 {
	replicas := int32(v2.MCPDefaultReplicas)
	if m.Spec.Replicas != nil {
		replicas = *m.Spec.Replicas
	}
	return replicas * m.PoolsPerCluster()
}
