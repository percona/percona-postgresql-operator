package pgmcp

import (
	"slices"
	"strings"

	"github.com/pkg/errors"
	"sigs.k8s.io/yaml"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

const (
	// credentialsDir is where the server mounts the credentials Secret.
	credentialsDir = "/etc/pg-mcp/credentials" //nolint:gosec // G101: a mount path, not a credential

	serverConfigVersion = 1
	postgresPort        = 5432
)

// serverConfig mirrors the config file of pg-mcp-server, whose types live in
// its internal/config package. Field names and JSON tags match it exactly.
// The server decodes strictly over its defaults, so every key here must
// exist there, and optional fields are omitted when unset to keep the
// server's defaults.
type serverConfig struct {
	Version  int             `json:"version"`
	Clusters []serverCluster `json:"clusters"`
	Access   serverAccess    `json:"access"`
	PMM      *serverPMM      `json:"pmm,omitempty"`
	HTTP     serverHTTP      `json:"http"`
	Tools    *serverTools    `json:"tools,omitempty"`
}

type serverCluster struct {
	Namespace      string `json:"namespace"`
	Name           string `json:"name"`
	Host           string `json:"host"`
	Port           int    `json:"port"`
	UserFile       string `json:"userFile"`
	PasswordFile   string `json:"passwordFile"`
	CAFile         string `json:"caFile"`
	PMMClusterName string `json:"pmmClusterName"`
}

type serverAccess struct {
	Subjects []serverSubject `json:"subjects,omitempty"`
	Tokens   []serverToken   `json:"tokens,omitempty"`
}

type serverSubject struct {
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
}

type serverToken struct {
	Name string `json:"name"`
	File string `json:"file"`
}

type serverPMM struct {
	URL       string `json:"url"`
	TokenFile string `json:"tokenFile"`
	CAFile    string `json:"caFile,omitempty"`
}

type serverHTTP struct {
	AllowedOrigins []string `json:"allowedOrigins,omitempty"`
}

type serverTools struct {
	QueryText           string            `json:"queryText,omitempty"`
	MaxDatabasesPerCall *int32            `json:"maxDatabasesPerCall,omitempty"`
	MaxPoolsPerCluster  *int32            `json:"maxPoolsPerCluster,omitempty"`
	RateLimit           *serverRateLimit  `json:"rateLimit,omitempty"`
	Thresholds          *serverThresholds `json:"thresholds,omitempty"`
}

type serverRateLimit struct {
	CallsPerSecond *int32 `json:"callsPerSecond,omitempty"`
	Burst          *int32 `json:"burst,omitempty"`
}

type serverThresholds struct {
	// ReplicationLagBytes is a Kubernetes quantity, such as 64Mi.
	ReplicationLagBytes   *string `json:"replicationLagBytes,omitempty"`
	ReplicationLagSeconds *int32  `json:"replicationLagSeconds,omitempty"`
	// BackupMaxAge is a Go duration, such as 26h.
	BackupMaxAge       *string `json:"backupMaxAge,omitempty"`
	WraparoundPercent  *int32  `json:"wraparoundPercent,omitempty"`
	ConnectionsPercent *int32  `json:"connectionsPercent,omitempty"`
}

// renderConfig renders the server config file. Only candidates without a
// reason become clusters, sorted so that the same scope renders the same
// bytes.
func renderConfig(m *v2.PerconaPGMCPDeployment, creds credentialsResult) ([]byte, error) {
	cfg := serverConfig{
		Version:  serverConfigVersion,
		Clusters: []serverCluster{},
		HTTP:     serverHTTP{AllowedOrigins: m.Spec.AllowedOrigins},
		Tools:    renderTools(m.Spec.Tools),
	}

	cands := slices.Clone(creds.Candidates)
	slices.SortFunc(cands, func(a, b candidate) int { return strings.Compare(a.Key(), b.Key()) })
	for _, c := range cands {
		if c.Reason != "" || c.Cluster == nil {
			continue
		}
		cfg.Clusters = append(cfg.Clusters, serverCluster{
			Namespace:      c.Namespace,
			Name:           c.Name,
			Host:           c.Name + "-primary." + c.Namespace + ".svc",
			Port:           postgresPort,
			UserFile:       credentialsFile(clusterFileKey(c.Namespace, c.Name, "user")),
			PasswordFile:   credentialsFile(clusterFileKey(c.Namespace, c.Name, "password")),
			CAFile:         credentialsFile(clusterFileKey(c.Namespace, c.Name, "ca.crt")),
			PMMClusterName: pmmClusterName(c.Cluster),
		})
	}

	for _, s := range m.Spec.Access.Subjects {
		cfg.Access.Subjects = append(cfg.Access.Subjects, serverSubject{Kind: s.Kind, Name: s.Name, Namespace: s.Namespace})
	}
	for _, name := range creds.Tokens {
		cfg.Access.Tokens = append(cfg.Access.Tokens, serverToken{Name: name, File: credentialsFile(tokenKey(name))})
	}

	if m.Spec.PMM != nil && creds.PMM {
		cfg.PMM = &serverPMM{URL: m.Spec.PMM.URL, TokenFile: credentialsFile(pmmTokenKey)}
		if creds.PMMCA {
			cfg.PMM.CAFile = credentialsFile(pmmCAKey)
		}
	}

	out, err := yaml.Marshal(cfg)
	return out, errors.Wrap(err, "marshal server config")
}

func credentialsFile(key string) string {
	return credentialsDir + "/" + key
}

// pmmClusterName is the name PMM knows the cluster by.
func pmmClusterName(cr *v2.PerconaPGCluster) string {
	if cr.Spec.PMM != nil && cr.Spec.PMM.CustomClusterName != "" {
		return cr.Spec.PMM.CustomClusterName
	}
	return cr.Name
}

// renderTools copies the set tool fields. It returns nil when spec.tools is
// unset, so the server keeps all its defaults.
func renderTools(t *v2.MCPToolsSpec) *serverTools {
	if t == nil {
		return nil
	}

	out := &serverTools{
		QueryText:           t.QueryText,
		MaxDatabasesPerCall: t.MaxDatabasesPerCall,
		MaxPoolsPerCluster:  t.MaxPoolsPerCluster,
	}
	if rl := t.RateLimit; rl != nil {
		out.RateLimit = &serverRateLimit{CallsPerSecond: rl.CallsPerSecond, Burst: rl.Burst}
	}
	if th := t.Thresholds; th != nil {
		out.Thresholds = &serverThresholds{
			ReplicationLagSeconds: th.ReplicationLagSeconds,
			WraparoundPercent:     th.WraparoundPercent,
			ConnectionsPercent:    th.ConnectionsPercent,
		}
		if th.ReplicationLagBytes != nil {
			out.Thresholds.ReplicationLagBytes = new(th.ReplicationLagBytes.String())
		}
		if th.BackupMaxAge != nil {
			out.Thresholds.BackupMaxAge = new(th.BackupMaxAge.Duration.String())
		}
	}
	return out
}
