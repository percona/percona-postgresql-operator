package pgmcp

import (
	"maps"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

const (
	// configKey is the ConfigMap key of the server config file.
	configKey = "config.yaml"

	configDir = "/etc/pg-mcp/config"
	tlsDir    = "/etc/pg-mcp/tls"

	containerName = "server"
	httpsPortName = "https"
	httpsPort     = 8443
	metricsName   = "metrics"
	metricsPort   = 9090
	servicePort   = 443

	defaultFSGroup = 1001
)

// deployment builds the server Deployment. Its pod template depends only on
// the spec and object names, never on the clusters in scope: scope changes
// rewrite the ConfigMap and Secret, which the server reloads without a
// restart. On OpenShift the platform assigns fsGroup.
func deployment(m *v2.PerconaPGMCPDeployment, openShift bool) *appsv1.Deployment {
	selector := podSelectorLabels(m)

	podLabels := make(map[string]string, len(m.Spec.Labels)+len(selector))
	maps.Copy(podLabels, m.Spec.Labels)
	maps.Copy(podLabels, selector)

	securityContext := &corev1.PodSecurityContext{
		RunAsNonRoot:   new(true),
		SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
	}
	if !openShift {
		securityContext.FSGroup = new(int64(defaultFSGroup))
	}

	affinity := m.Spec.Affinity
	if affinity == nil {
		affinity = &corev1.Affinity{PodAntiAffinity: &corev1.PodAntiAffinity{
			PreferredDuringSchedulingIgnoredDuringExecution: []corev1.WeightedPodAffinityTerm{{
				Weight: 100,
				PodAffinityTerm: corev1.PodAffinityTerm{
					TopologyKey:   corev1.LabelHostname,
					LabelSelector: &metav1.LabelSelector{MatchLabels: selector},
				},
			}},
		}}
	}

	return &appsv1.Deployment{
		ObjectMeta: objectMeta(m, objectName(m)),
		Spec: appsv1.DeploymentSpec{
			Replicas: m.Spec.Replicas,
			Selector: &metav1.LabelSelector{MatchLabels: selector},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: podLabels, Annotations: m.Spec.Annotations},
				Spec: corev1.PodSpec{
					ServiceAccountName:        objectName(m),
					ImagePullSecrets:          m.Spec.ImagePullSecrets,
					SecurityContext:           securityContext,
					Affinity:                  affinity,
					Tolerations:               m.Spec.Tolerations,
					NodeSelector:              m.Spec.NodeSelector,
					TopologySpreadConstraints: m.Spec.TopologySpreadConstraints,
					PriorityClassName:         m.Spec.PriorityClassName,
					Containers:                []corev1.Container{container(m)},
					Volumes:                   volumes(m),
				},
			},
		},
	}
}

func container(m *v2.PerconaPGMCPDeployment) corev1.Container {
	resources := m.Spec.Resources
	if len(resources.Requests) == 0 && len(resources.Limits) == 0 {
		resources = corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("100m"),
				corev1.ResourceMemory: resource.MustParse("128Mi"),
			},
			Limits: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("1"),
				corev1.ResourceMemory: resource.MustParse("512Mi"),
			},
		}
	}

	probe := func(path string, period, failures int32) *corev1.Probe {
		return &corev1.Probe{
			ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
				Path: path, Port: intstr.FromString(metricsName),
			}},
			PeriodSeconds:    period,
			FailureThreshold: failures,
		}
	}

	return corev1.Container{
		Name:            containerName,
		Image:           m.Spec.Image,
		ImagePullPolicy: m.Spec.ImagePullPolicy,
		Args: []string{
			"--config=" + configDir + "/" + configKey,
			"--tls-cert-file=" + tlsDir + "/" + corev1.TLSCertKey,
			"--tls-key-file=" + tlsDir + "/" + corev1.TLSPrivateKeyKey,
			"--log-level=" + m.Spec.LogLevel,
		},
		Ports: []corev1.ContainerPort{
			{Name: httpsPortName, ContainerPort: httpsPort, Protocol: corev1.ProtocolTCP},
			{Name: metricsName, ContainerPort: metricsPort, Protocol: corev1.ProtocolTCP},
		},
		ReadinessProbe: probe("/readyz", 5, 3),
		LivenessProbe:  probe("/healthz", 10, 3),
		Resources:      resources,
		SecurityContext: &corev1.SecurityContext{
			AllowPrivilegeEscalation: new(false),
			ReadOnlyRootFilesystem:   new(true),
			Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		},
		// Whole directories, not subPath: Kubernetes then refreshes the
		// files in place and the server picks up changes.
		VolumeMounts: []corev1.VolumeMount{
			{Name: "config", MountPath: configDir, ReadOnly: true},
			{Name: "credentials", MountPath: credentialsDir, ReadOnly: true},
			{Name: "tls", MountPath: tlsDir, ReadOnly: true},
		},
	}
}

func volumes(m *v2.PerconaPGMCPDeployment) []corev1.Volume {
	return []corev1.Volume{
		{Name: "config", VolumeSource: corev1.VolumeSource{
			ConfigMap: &corev1.ConfigMapVolumeSource{
				LocalObjectReference: corev1.LocalObjectReference{Name: configMapName(m)},
			},
		}},
		// Optional: until it exists, the server reports that the clusters'
		// credentials are not ready.
		{Name: "credentials", VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{
				SecretName:  credentialsSecretName(m),
				DefaultMode: new(int32(0o440)),
				Optional:    new(true),
			},
		}},
		{Name: "tls", VolumeSource: corev1.VolumeSource{
			Secret: &corev1.SecretVolumeSource{
				SecretName:  tlsSecretName(m),
				DefaultMode: new(int32(0o440)),
			},
		}},
	}
}

// service builds the Service in front of the server from spec.expose. It
// exposes only the MCP port: the metrics port stays inside the pod network.
func service(m *v2.PerconaPGMCPDeployment) *corev1.Service {
	expose := m.Spec.Expose
	if expose == nil {
		expose = &v2.ServiceExpose{}
	}

	meta := objectMeta(m, objectName(m))
	labels := make(map[string]string, len(expose.Labels)+len(meta.Labels))
	maps.Copy(labels, expose.Labels)
	maps.Copy(labels, meta.Labels)
	meta.Labels = labels
	meta.Annotations = expose.Annotations

	svcType := corev1.ServiceType(expose.Type)
	if svcType == "" {
		svcType = corev1.ServiceTypeClusterIP
	}

	port := corev1.ServicePort{
		Name:       httpsPortName,
		Port:       servicePort,
		TargetPort: intstr.FromString(httpsPortName),
		Protocol:   corev1.ProtocolTCP,
	}
	if expose.NodePort != nil {
		port.NodePort = *expose.NodePort
	}

	return &corev1.Service{
		ObjectMeta: meta,
		Spec: corev1.ServiceSpec{
			Type:                     svcType,
			Selector:                 podSelectorLabels(m),
			Ports:                    []corev1.ServicePort{port},
			LoadBalancerClass:        expose.LoadBalancerClass,
			LoadBalancerSourceRanges: expose.LoadBalancerSourceRanges,
		},
	}
}

// podDisruptionBudget lets one server pod go at a time, which also lets a
// single replica be evicted during a node drain.
func podDisruptionBudget(m *v2.PerconaPGMCPDeployment) *policyv1.PodDisruptionBudget {
	return &policyv1.PodDisruptionBudget{
		ObjectMeta: objectMeta(m, objectName(m)),
		Spec: policyv1.PodDisruptionBudgetSpec{
			MaxUnavailable: new(intstr.FromInt32(1)),
			Selector:       &metav1.LabelSelector{MatchLabels: podSelectorLabels(m)},
		},
	}
}

// objectMeta names an object in m's namespace, with m's owner and selector
// labels.
func objectMeta(m *v2.PerconaPGMCPDeployment, name string) metav1.ObjectMeta {
	labels := ownerLabels(m)
	maps.Copy(labels, podSelectorLabels(m))
	return metav1.ObjectMeta{Namespace: m.Namespace, Name: name, Labels: labels}
}
