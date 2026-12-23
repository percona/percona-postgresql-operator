package v2

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
)

func TestPerconaPGMCPDeployment_Default(t *testing.T) {
	t.Run("empty spec", func(t *testing.T) {
		m := new(PerconaPGMCPDeployment)
		m.Default()

		assert.Equal(t, int32(MCPDefaultReplicas), *m.Spec.Replicas)
		assert.Equal(t, "info", m.Spec.LogLevel)
		assert.Equal(t, corev1.PullIfNotPresent, m.Spec.ImagePullPolicy)
		if assert.NotNil(t, m.Spec.Expose) {
			assert.Equal(t, string(corev1.ServiceTypeClusterIP), m.Spec.Expose.Type)
		}
	})

	t.Run("set values are kept", func(t *testing.T) {
		m := new(PerconaPGMCPDeployment)
		m.Spec.Replicas = new(int32(3))
		m.Spec.LogLevel = "debug"
		m.Spec.ImagePullPolicy = corev1.PullAlways
		m.Spec.Expose = &ServiceExpose{Type: string(corev1.ServiceTypeLoadBalancer)}
		m.Default()

		assert.Equal(t, int32(3), *m.Spec.Replicas)
		assert.Equal(t, "debug", m.Spec.LogLevel)
		assert.Equal(t, corev1.PullAlways, m.Spec.ImagePullPolicy)
		assert.Equal(t, string(corev1.ServiceTypeLoadBalancer), m.Spec.Expose.Type)
	})
}

func TestMCPSecretKeyRef_KeyOr(t *testing.T) {
	ref := MCPSecretKeyRef{Name: "s"}
	assert.Equal(t, "token", ref.KeyOr("token"))

	ref.Key = "custom"
	assert.Equal(t, "custom", ref.KeyOr("token"))
}

func TestPerconaPGMCPDeployment_PoolsPerCluster(t *testing.T) {
	m := new(PerconaPGMCPDeployment)
	assert.Equal(t, int32(MCPDefaultMaxPoolsPerCluster), m.PoolsPerCluster())

	m.Spec.Tools = &MCPToolsSpec{}
	assert.Equal(t, int32(MCPDefaultMaxPoolsPerCluster), m.PoolsPerCluster())

	m.Spec.Tools.MaxPoolsPerCluster = new(int32(2))
	assert.Equal(t, int32(2), m.PoolsPerCluster())
}
