package v2

import (
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func init() {
	SchemeBuilder.Register(&PerconaPGMCPDeployment{}, &PerconaPGMCPDeploymentList{})
}

const (
	// MCPConditionReady is true when the server Deployment is available.
	MCPConditionReady = "Ready"
	// MCPConditionScopeResolved is false when the scope names clusters the
	// server cannot cover; status.clusters says which and why.
	MCPConditionScopeResolved = "ScopeResolved"
	// MCPConditionConnectionBudget is false when the server could open more
	// connections to a cluster than the role's connection limit allows.
	MCPConditionConnectionBudget = "ConnectionBudget"
	// MCPConditionKubernetesAuth is false when spec.access.subjects cannot be
	// verified because the operator cannot create TokenReviews.
	MCPConditionKubernetesAuth = "KubernetesAuth"

	MCPReasonNotFound                     = "NotFound"
	MCPReasonNotWatched                   = "NotWatched"
	MCPReasonUnsupportedVersion           = "UnsupportedVersion"
	MCPReasonStandby                      = "Standby"
	MCPReasonCredentialsNotReady          = "CredentialsNotReady"
	MCPReasonNamespaceSelectorUnsupported = "NamespaceSelectorUnsupported"

	MCPDefaultReplicas           = 2
	MCPDefaultMaxPoolsPerCluster = 4
	MCPDefaultLogLevel           = "info"
)

// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:shortName=pg-mcp
// +kubebuilder:printcolumn:name="State",type=string,JSONPath=".status.state"
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=".status.url"
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=".metadata.creationTimestamp"
// +kubebuilder:validation:XValidation:rule="self.metadata.name.size() <= 59 && self.metadata.name.matches('^[a-z]([-a-z0-9]*[a-z0-9])?$')",message="name must be a DNS-1035 label of at most 59 characters"
//
// PerconaPGMCPDeployment runs an MCP server that gives AI assistants
// read-only access to the PostgreSQL clusters in its scope.
type PerconaPGMCPDeployment struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   PerconaPGMCPDeploymentSpec   `json:"spec"`
	Status PerconaPGMCPDeploymentStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
// PerconaPGMCPDeploymentList contains a list of PerconaPGMCPDeployment
type PerconaPGMCPDeploymentList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []PerconaPGMCPDeployment `json:"items"`
}

type PerconaPGMCPDeploymentSpec struct {
	// The MCP server image.
	// +required
	// +kubebuilder:validation:MinLength=1
	Image string `json:"image"`

	// ImagePullPolicy is used to determine when Kubernetes will attempt to
	// pull (download) container images.
	// More info: https://kubernetes.io/docs/concepts/containers/images/#image-pull-policy
	// +kubebuilder:validation:Enum={Always,Never,IfNotPresent}
	// +optional
	ImagePullPolicy corev1.PullPolicy `json:"imagePullPolicy,omitempty"`

	// The image pull secrets used to pull from a private registry.
	// +optional
	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`

	// The clusters the server covers. A cluster is covered when any of the
	// three matches it, and only if the operator watches its namespace.
	// +required
	Scope MCPScope `json:"scope"`

	// Who may call the server.
	// +required
	Access MCPAccess `json:"access"`

	// Percona Monitoring and Management, for tools that read metrics.
	// +optional
	PMM *MCPPMMSpec `json:"pmm,omitempty"`

	// The server certificate. Without it the operator issues one.
	// +optional
	TLS *MCPTLSSpec `json:"tls,omitempty"`

	// The Service in front of the server. It listens on port 443.
	// +optional
	Expose *ServiceExpose `json:"expose,omitempty"`

	// Browser origins allowed to call the server.
	// +optional
	AllowedOrigins []string `json:"allowedOrigins,omitempty"`

	// Tool settings. Omitted fields keep the server defaults.
	// +optional
	Tools *MCPToolsSpec `json:"tools,omitempty"`

	// +kubebuilder:validation:Enum={debug,info,warn,error}
	// +kubebuilder:default=info
	// +optional
	LogLevel string `json:"logLevel,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=2
	// +optional
	Replicas *int32 `json:"replicas,omitempty"`

	// +optional
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`

	// +optional
	Affinity *corev1.Affinity `json:"affinity,omitempty"`

	// +optional
	Tolerations []corev1.Toleration `json:"tolerations,omitempty"`

	// +optional
	NodeSelector map[string]string `json:"nodeSelector,omitempty"`

	// +optional
	TopologySpreadConstraints []corev1.TopologySpreadConstraint `json:"topologySpreadConstraints,omitempty"`

	// +optional
	PriorityClassName string `json:"priorityClassName,omitempty"`

	// Annotations added to the server pods.
	// +optional
	Annotations map[string]string `json:"annotations,omitempty"`

	// Labels added to the server pods.
	// +optional
	Labels map[string]string `json:"labels,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="has(self.namespaceSelector) || has(self.clusterSelector) || (has(self.clusters) && size(self.clusters) > 0)",message="scope must set namespaceSelector, clusterSelector or clusters"
type MCPScope struct {
	// Covers the clusters in matching namespaces. Needs an operator that
	// can read Namespaces (a cluster-wide install).
	// +optional
	NamespaceSelector *metav1.LabelSelector `json:"namespaceSelector,omitempty"`

	// Covers the PerconaPGClusters with matching labels.
	// +optional
	ClusterSelector *metav1.LabelSelector `json:"clusterSelector,omitempty"`

	// Covers the named clusters.
	// +optional
	Clusters []MCPClusterRef `json:"clusters,omitempty"`
}

type MCPClusterRef struct {
	// +required
	// +kubebuilder:validation:MinLength=1
	Namespace string `json:"namespace"`

	// +required
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}

// +kubebuilder:validation:XValidation:rule="(has(self.subjects) && size(self.subjects) > 0) || (has(self.tokens) && size(self.tokens) > 0)",message="access must set subjects or tokens"
type MCPAccess struct {
	// Kubernetes users, groups and service accounts, verified with
	// TokenReview.
	// +optional
	Subjects []MCPSubject `json:"subjects,omitempty"`

	// Static bearer tokens. A token whose Secret does not exist is generated.
	// +listType=map
	// +listMapKey=name
	// +optional
	Tokens []MCPToken `json:"tokens,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="self.kind != 'ServiceAccount' || has(self.namespace)",message="a ServiceAccount subject needs a namespace"
type MCPSubject struct {
	// +required
	// +kubebuilder:validation:Enum={User,Group,ServiceAccount}
	Kind string `json:"kind"`

	// +required
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// The namespace of a ServiceAccount.
	// +optional
	Namespace string `json:"namespace,omitempty"`
}

type MCPToken struct {
	// The caller's name in the server's audit log.
	// +required
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	Name string `json:"name"`

	// The Secret that holds the token. The key defaults to "token".
	// +required
	SecretRef MCPSecretKeyRef `json:"secretRef"`
}

// MCPSecretKeyRef selects a key of a Secret in the resource's namespace.
type MCPSecretKeyRef struct {
	// +required
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`

	// +optional
	Key string `json:"key,omitempty"`
}

// KeyOr returns the key, or def when the key is empty.
func (r *MCPSecretKeyRef) KeyOr(def string) string {
	if r.Key == "" {
		return def
	}
	return r.Key
}

type MCPPMMSpec struct {
	// +required
	// +kubebuilder:validation:Pattern=`^https://`
	URL string `json:"url"`

	// The Secret that holds a PMM API token. The key defaults to "token".
	// +required
	SecretRef MCPSecretKeyRef `json:"secretRef"`

	// The Secret that holds the CA of PMM's certificate. The key defaults
	// to "ca.crt".
	// +optional
	CASecretRef *MCPSecretKeyRef `json:"caSecretRef,omitempty"`
}

type MCPTLSSpec struct {
	// A kubernetes.io/tls Secret to serve instead of an operator-issued
	// certificate.
	// +optional
	SecretName string `json:"secretName,omitempty"`

	// Extra names for the operator-issued certificate.
	// +optional
	ExtraSANs []string `json:"extraSANs,omitempty"`
}

type MCPToolsSpec struct {
	// +kubebuilder:validation:Enum={Redacted,Full,None}
	// +optional
	QueryText string `json:"queryText,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +optional
	MaxDatabasesPerCall *int32 `json:"maxDatabasesPerCall,omitempty"`

	// Connections each server replica may open to each cluster.
	// +kubebuilder:validation:Minimum=1
	// +optional
	MaxPoolsPerCluster *int32 `json:"maxPoolsPerCluster,omitempty"`

	// +optional
	RateLimit *MCPRateLimit `json:"rateLimit,omitempty"`

	// +optional
	Thresholds *MCPThresholds `json:"thresholds,omitempty"`
}

// MCPRateLimit is a token-bucket limit per caller.
type MCPRateLimit struct {
	// +kubebuilder:validation:Minimum=1
	// +optional
	CallsPerSecond *int32 `json:"callsPerSecond,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +optional
	Burst *int32 `json:"burst,omitempty"`
}

// MCPThresholds are the limits that tools flag as findings.
type MCPThresholds struct {
	// +optional
	ReplicationLagBytes *resource.Quantity `json:"replicationLagBytes,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +optional
	ReplicationLagSeconds *int32 `json:"replicationLagSeconds,omitempty"`

	// +optional
	BackupMaxAge *metav1.Duration `json:"backupMaxAge,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	// +optional
	WraparoundPercent *int32 `json:"wraparoundPercent,omitempty"`

	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	// +optional
	ConnectionsPercent *int32 `json:"connectionsPercent,omitempty"`
}

type MCPState string

const (
	MCPStateInitializing MCPState = "initializing"
	MCPStateReady        MCPState = "ready"
	MCPStateError        MCPState = "error"
)

type PerconaPGMCPDeploymentStatus struct {
	// +optional
	State MCPState `json:"state,omitempty"`

	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// The URL MCP clients connect to.
	// +optional
	URL string `json:"url,omitempty"`

	// The clusters in scope, and whether the server can reach each.
	// +listType=map
	// +listMapKey=name
	// +optional
	Clusters []MCPClusterStatus `json:"clusters,omitempty"`

	// +listType=map
	// +listMapKey=type
	// +optional
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

type MCPClusterStatus struct {
	// The cluster as namespace/name.
	Name string `json:"name"`

	Ready bool `json:"ready"`

	// Why the cluster is not ready.
	// +optional
	Reason string `json:"reason,omitempty"`
}

// Default fills in the fields the API server does not default.
func (m *PerconaPGMCPDeployment) Default() {
	if m.Spec.Replicas == nil {
		m.Spec.Replicas = new(int32(MCPDefaultReplicas))
	}
	if m.Spec.LogLevel == "" {
		m.Spec.LogLevel = MCPDefaultLogLevel
	}
	if m.Spec.ImagePullPolicy == "" {
		m.Spec.ImagePullPolicy = corev1.PullIfNotPresent
	}
	if m.Spec.Expose == nil {
		m.Spec.Expose = new(ServiceExpose)
	}
	if m.Spec.Expose.Type == "" {
		m.Spec.Expose.Type = string(corev1.ServiceTypeClusterIP)
	}
}

// PoolsPerCluster returns how many connections each server replica may open
// to each cluster.
func (m *PerconaPGMCPDeployment) PoolsPerCluster() int32 {
	if m.Spec.Tools != nil && m.Spec.Tools.MaxPoolsPerCluster != nil {
		return *m.Spec.Tools.MaxPoolsPerCluster
	}
	return MCPDefaultMaxPoolsPerCluster
}
