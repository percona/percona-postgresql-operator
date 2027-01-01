package pgmcp

import (
	"github.com/percona/percona-postgresql-operator/v3/internal/naming"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

const (
	// labelOwnerNamespace and labelOwnerName mark the objects an MCP resource
	// created, including those it cannot own.
	labelOwnerNamespace = "pgv2.percona.com/mcp-namespace"
	labelOwnerName      = "pgv2.percona.com/mcp-name"

	appName       = "percona-pg-mcp"
	componentName = "server"
)

// objectName names the Deployment, Service, PodDisruptionBudget and
// ServiceAccount.
func objectName(m *v2.PerconaPGMCPDeployment) string {
	return m.Name + "-mcp"
}

func configMapName(m *v2.PerconaPGMCPDeployment) string {
	return m.Name + "-mcp-config"
}

func credentialsSecretName(m *v2.PerconaPGMCPDeployment) string {
	return m.Name + "-mcp-credentials"
}

// tlsSecretName is the user's Secret when spec.tls.secretName is set, or the
// one the operator issues.
func tlsSecretName(m *v2.PerconaPGMCPDeployment) string {
	if m.Spec.TLS != nil && m.Spec.TLS.SecretName != "" {
		return m.Spec.TLS.SecretName
	}
	return m.Name + "-mcp-tls"
}

func caSecretName(m *v2.PerconaPGMCPDeployment) string {
	return m.Name + "-mcp-ca"
}

// crossNamespaceName names the Roles and RoleBindings in other namespaces and
// the ClusterRoleBinding. Namespaces and resource names cannot contain a
// colon, so two MCP resources never get the same name.
func crossNamespaceName(m *v2.PerconaPGMCPDeployment) string {
	return "pg-mcp:" + m.Namespace + ":" + m.Name
}

func ownerLabels(m *v2.PerconaPGMCPDeployment) map[string]string {
	return map[string]string{
		labelOwnerNamespace: m.Namespace,
		labelOwnerName:      m.Name,
	}
}

// podSelectorLabels select the server pods. They are part of the
// Deployment's immutable selector: never change them.
func podSelectorLabels(m *v2.PerconaPGMCPDeployment) map[string]string {
	return map[string]string{
		naming.LabelPerconaName:      appName,
		naming.LabelPerconaInstance:  m.Name,
		naming.LabelPerconaComponent: componentName,
	}
}
