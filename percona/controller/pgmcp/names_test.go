package pgmcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

func TestNames(t *testing.T) {
	m := &v2.PerconaPGMCPDeployment{ObjectMeta: metav1.ObjectMeta{Name: "dba", Namespace: "pg-ops"}}

	assert.Equal(t, "dba-mcp", objectName(m))
	assert.Equal(t, "dba-mcp-config", configMapName(m))
	assert.Equal(t, "dba-mcp-credentials", credentialsSecretName(m))
	assert.Equal(t, "dba-mcp-tls", tlsSecretName(m))
	assert.Equal(t, "dba-mcp-ca", caSecretName(m))
	assert.Equal(t, "pg-mcp:pg-ops:dba", crossNamespaceName(m))

	assert.Equal(t, map[string]string{
		labelOwnerNamespace: "pg-ops",
		labelOwnerName:      "dba",
	}, ownerLabels(m))
	assert.Equal(t, map[string]string{
		"app.kubernetes.io/name":      "percona-pg-mcp",
		"app.kubernetes.io/instance":  "dba",
		"app.kubernetes.io/component": "server",
	}, podSelectorLabels(m))

	m.Spec.TLS = &v2.MCPTLSSpec{SecretName: "custom"}
	assert.Equal(t, "custom", tlsSecretName(m))

	m.Spec.TLS = &v2.MCPTLSSpec{ExtraSANs: []string{"dba.example.com"}}
	assert.Equal(t, "dba-mcp-tls", tlsSecretName(m))
}
