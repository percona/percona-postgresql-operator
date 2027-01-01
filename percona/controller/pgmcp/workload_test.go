package pgmcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
	crunchyv1beta1 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

func workloadTestDeployment() *v2.PerconaPGMCPDeployment {
	m := &v2.PerconaPGMCPDeployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: "pg-ops", Name: "dba"},
		Spec: v2.PerconaPGMCPDeploymentSpec{
			Image:            "percona/percona-pg-mcp:1.0.0",
			ImagePullSecrets: []corev1.LocalObjectReference{{Name: "registry"}},
			Scope: v2.MCPScope{Clusters: []v2.MCPClusterRef{
				{Namespace: "prod-eu", Name: "orders"},
			}},
			LogLevel: "debug",
		},
	}
	m.Default()
	return m
}

func TestDeployment(t *testing.T) {
	m := workloadTestDeployment()
	d := deployment(m, false)

	assert.Equal(t, "dba-mcp", d.Name)
	assert.Equal(t, "pg-ops", d.Namespace)
	assert.Equal(t, int32(2), *d.Spec.Replicas)
	assert.Equal(t, podSelectorLabels(m), d.Spec.Selector.MatchLabels)

	pod := d.Spec.Template.Spec
	assert.Equal(t, "dba-mcp", pod.ServiceAccountName)
	assert.Equal(t, []corev1.LocalObjectReference{{Name: "registry"}}, pod.ImagePullSecrets)
	require.NotNil(t, pod.SecurityContext)
	assert.True(t, *pod.SecurityContext.RunAsNonRoot)
	assert.Equal(t, int64(1001), *pod.SecurityContext.FSGroup)
	assert.Equal(t, corev1.SeccompProfileTypeRuntimeDefault, pod.SecurityContext.SeccompProfile.Type)

	require.Len(t, pod.Containers, 1)
	c := pod.Containers[0]
	assert.Equal(t, "server", c.Name)
	assert.Equal(t, "percona/percona-pg-mcp:1.0.0", c.Image)
	assert.Equal(t, corev1.PullIfNotPresent, c.ImagePullPolicy)
	assert.Equal(t, []string{
		"--config=/etc/pg-mcp/config/config.yaml",
		"--tls-cert-file=/etc/pg-mcp/tls/tls.crt",
		"--tls-key-file=/etc/pg-mcp/tls/tls.key",
		"--log-level=debug",
	}, c.Args)
	assert.Equal(t, []corev1.ContainerPort{
		{Name: "https", ContainerPort: 8443, Protocol: corev1.ProtocolTCP},
		{Name: "metrics", ContainerPort: 9090, Protocol: corev1.ProtocolTCP},
	}, c.Ports)

	require.NotNil(t, c.ReadinessProbe)
	assert.Equal(t, "/readyz", c.ReadinessProbe.HTTPGet.Path)
	assert.Equal(t, intstr.FromString("metrics"), c.ReadinessProbe.HTTPGet.Port)
	assert.Equal(t, int32(5), c.ReadinessProbe.PeriodSeconds)
	require.NotNil(t, c.LivenessProbe)
	assert.Equal(t, "/healthz", c.LivenessProbe.HTTPGet.Path)
	assert.Equal(t, intstr.FromString("metrics"), c.LivenessProbe.HTTPGet.Port)
	assert.Equal(t, int32(10), c.LivenessProbe.PeriodSeconds)
	assert.Equal(t, int32(3), c.LivenessProbe.FailureThreshold)

	require.NotNil(t, c.SecurityContext)
	assert.False(t, *c.SecurityContext.AllowPrivilegeEscalation)
	assert.True(t, *c.SecurityContext.ReadOnlyRootFilesystem)
	assert.Equal(t, []corev1.Capability{"ALL"}, c.SecurityContext.Capabilities.Drop)

	assert.Equal(t, []corev1.VolumeMount{
		{Name: "config", MountPath: "/etc/pg-mcp/config", ReadOnly: true},
		{Name: "credentials", MountPath: "/etc/pg-mcp/credentials", ReadOnly: true},
		{Name: "tls", MountPath: "/etc/pg-mcp/tls", ReadOnly: true},
	}, c.VolumeMounts)

	require.Len(t, pod.Volumes, 3)
	assert.Equal(t, "config", pod.Volumes[0].Name)
	assert.Equal(t, "dba-mcp-config", pod.Volumes[0].ConfigMap.Name)
	assert.Equal(t, "credentials", pod.Volumes[1].Name)
	assert.Equal(t, "dba-mcp-credentials", pod.Volumes[1].Secret.SecretName)
	assert.True(t, *pod.Volumes[1].Secret.Optional)
	assert.Equal(t, int32(0o440), *pod.Volumes[1].Secret.DefaultMode)
	assert.Equal(t, "tls", pod.Volumes[2].Name)
	assert.Equal(t, "dba-mcp-tls", pod.Volumes[2].Secret.SecretName)
	assert.Equal(t, int32(0o440), *pod.Volumes[2].Secret.DefaultMode)

	t.Run("default resources", func(t *testing.T) {
		assert.Equal(t, corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("128Mi"),
			},
			Limits: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("1"),
				corev1.ResourceMemory: resource.MustParse("512Mi"),
			},
		}, c.Resources)
	})

	t.Run("default anti-affinity", func(t *testing.T) {
		require.NotNil(t, pod.Affinity)
		terms := pod.Affinity.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution
		require.Len(t, terms, 1)
		assert.Equal(t, int32(100), terms[0].Weight)
		assert.Equal(t, "kubernetes.io/hostname", terms[0].PodAffinityTerm.TopologyKey)
		assert.Equal(t, podSelectorLabels(m), terms[0].PodAffinityTerm.LabelSelector.MatchLabels)
	})

	t.Run("spec overrides", func(t *testing.T) {
		m := workloadTestDeployment()
		m.Spec.Resources = corev1.ResourceRequirements{
			Limits: corev1.ResourceList{corev1.ResourceMemory: resource.MustParse("1Gi")},
		}
		m.Spec.Affinity = &corev1.Affinity{}
		m.Spec.Tolerations = []corev1.Toleration{{Key: "dedicated", Operator: corev1.TolerationOpExists}}
		m.Spec.NodeSelector = map[string]string{"pool": "ops"}
		m.Spec.PriorityClassName = "high"
		m.Spec.TopologySpreadConstraints = []corev1.TopologySpreadConstraint{{MaxSkew: 1, TopologyKey: "zone"}}
		m.Spec.Annotations = map[string]string{"a": "b"}
		m.Spec.Labels = map[string]string{
			"team":                       "dba",
			"app.kubernetes.io/instance": "hijack",
		}

		d := deployment(m, false)
		pod := d.Spec.Template
		assert.Equal(t, m.Spec.Resources, pod.Spec.Containers[0].Resources)
		assert.Equal(t, m.Spec.Affinity, pod.Spec.Affinity)
		assert.Equal(t, m.Spec.Tolerations, pod.Spec.Tolerations)
		assert.Equal(t, m.Spec.NodeSelector, pod.Spec.NodeSelector)
		assert.Equal(t, "high", pod.Spec.PriorityClassName)
		assert.Equal(t, m.Spec.TopologySpreadConstraints, pod.Spec.TopologySpreadConstraints)
		assert.Equal(t, map[string]string{"a": "b"}, pod.Annotations)

		// spec.labels are added, but never replace the selector labels.
		assert.Equal(t, "dba", pod.Labels["team"])
		for k, v := range podSelectorLabels(m) {
			assert.Equal(t, v, pod.Labels[k], k)
		}
		assert.Equal(t, podSelectorLabels(m), d.Spec.Selector.MatchLabels)
	})

	t.Run("OpenShift leaves fsGroup to the platform", func(t *testing.T) {
		d := deployment(workloadTestDeployment(), true)
		assert.Nil(t, d.Spec.Template.Spec.SecurityContext.FSGroup)
	})

	t.Run("the pod template does not depend on the scope", func(t *testing.T) {
		m := workloadTestDeployment()
		want := deployment(m, false).Spec.Template

		m.Spec.Scope = v2.MCPScope{
			ClusterSelector: &metav1.LabelSelector{},
			Clusters:        []v2.MCPClusterRef{{Namespace: "a", Name: "b"}, {Namespace: "c", Name: "d"}},
		}
		m.Spec.Access.Tokens = []v2.MCPToken{{Name: "alice", SecretRef: v2.MCPSecretKeyRef{Name: "alice-token"}}}
		assert.Equal(t, want, deployment(m, false).Spec.Template)

		// The only objects it references are the three per-resource ones.
		var refs []string
		for _, v := range want.Spec.Volumes {
			switch {
			case v.ConfigMap != nil:
				refs = append(refs, v.ConfigMap.Name)
			case v.Secret != nil:
				refs = append(refs, v.Secret.SecretName)
			}
		}
		assert.Equal(t, []string{configMapName(m), credentialsSecretName(m), tlsSecretName(m)}, refs)
	})
}

func TestService(t *testing.T) {
	m := workloadTestDeployment()
	svc := service(m)

	assert.Equal(t, "dba-mcp", svc.Name)
	assert.Equal(t, corev1.ServiceTypeClusterIP, svc.Spec.Type)
	assert.Equal(t, podSelectorLabels(m), svc.Spec.Selector)
	assert.Equal(t, []corev1.ServicePort{{
		Name:       "https",
		Port:       443,
		TargetPort: intstr.FromString("https"),
		Protocol:   corev1.ProtocolTCP,
	}}, svc.Spec.Ports)

	m.Spec.Expose = &v2.ServiceExpose{
		Metadata: crunchyv1beta1.Metadata{
			Annotations: map[string]string{"lb": "internal"},
			Labels:      map[string]string{"team": "dba"},
		},
		Type:                     string(corev1.ServiceTypeLoadBalancer),
		NodePort:                 new(int32(30443)),
		LoadBalancerClass:        new("example.com/lb"),
		LoadBalancerSourceRanges: []string{"10.0.0.0/8"},
	}
	svc = service(m)
	assert.Equal(t, corev1.ServiceTypeLoadBalancer, svc.Spec.Type)
	assert.Equal(t, []string{"10.0.0.0/8"}, svc.Spec.LoadBalancerSourceRanges)
	assert.Equal(t, "example.com/lb", *svc.Spec.LoadBalancerClass)
	assert.Equal(t, int32(30443), svc.Spec.Ports[0].NodePort)
	assert.Equal(t, "internal", svc.Annotations["lb"])
	assert.Equal(t, "dba", svc.Labels["team"])
	assert.Equal(t, "dba", svc.Labels[labelOwnerName])
}

func TestPodDisruptionBudget(t *testing.T) {
	m := workloadTestDeployment()
	pdb := podDisruptionBudget(m)

	assert.Equal(t, "dba-mcp", pdb.Name)
	assert.Equal(t, new(intstr.FromInt32(1)), pdb.Spec.MaxUnavailable)
	assert.Nil(t, pdb.Spec.MinAvailable)
	assert.Equal(t, podSelectorLabels(m), pdb.Spec.Selector.MatchLabels)
}
