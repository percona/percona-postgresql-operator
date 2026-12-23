package pgmcp

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

// serverExample is a verbatim copy of the server's
// internal/config/testdata/spec-example.yaml, which sets every key the server
// knows. Copy it again when the server's config changes.
const serverExample = "testdata/server-example.yaml"

func TestServerConfigMirrorsServerKeys(t *testing.T) {
	data, err := os.ReadFile(serverExample)
	require.NoError(t, err)

	var cfg serverConfig
	require.NoError(t, yaml.UnmarshalStrict(data, &cfg))
}

// TestRenderConfig_KeysKnownToServer guards the other direction: the server
// decodes strictly, so a key it does not know makes it reject the config.
func TestRenderConfig_KeysKnownToServer(t *testing.T) {
	example, err := os.ReadFile(serverExample)
	require.NoError(t, err)
	known := keyPaths(t, example)

	rendered, err := renderConfig(fullMCPDeployment(), fullCredentials())
	require.NoError(t, err)

	for _, path := range keyPaths(t, rendered) {
		assert.Contains(t, known, path)
	}
}

func TestRenderConfig_Golden(t *testing.T) {
	got, err := renderConfig(fullMCPDeployment(), fullCredentials())
	require.NoError(t, err)

	golden := filepath.Join("testdata", "config-full.golden.yaml")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		require.NoError(t, os.WriteFile(golden, got, 0o600))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

func TestRenderConfig_Minimal(t *testing.T) {
	m := &v2.PerconaPGMCPDeployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: "pg-ops", Name: "dba"},
		Spec: v2.PerconaPGMCPDeploymentSpec{
			Access: v2.MCPAccess{Tokens: []v2.MCPToken{{Name: "alice"}}},
		},
	}
	creds := credentialsResult{
		Candidates: []candidate{readyCandidate("prod-eu", "orders", nil)},
		Tokens:     []string{"alice"},
	}

	out, err := renderConfig(m, creds)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, yaml.Unmarshal(out, &doc))
	assert.EqualValues(t, 1, doc["version"])
	assert.NotContains(t, doc, "tools")
	assert.NotContains(t, doc, "pmm")
}

func TestRenderConfig_PMMWithoutToken(t *testing.T) {
	m := fullMCPDeployment()
	creds := fullCredentials()
	creds.PMM, creds.PMMCA = false, false

	out, err := renderConfig(m, creds)
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, yaml.Unmarshal(out, &doc))
	assert.NotContains(t, doc, "pmm")
}

func TestRenderConfig_Deterministic(t *testing.T) {
	m := fullMCPDeployment()
	creds := fullCredentials()
	want, err := renderConfig(m, creds)
	require.NoError(t, err)

	slices.Reverse(creds.Candidates)
	got, err := renderConfig(m, creds)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
}

func TestRenderConfig_EmptyScope(t *testing.T) {
	m := fullMCPDeployment()
	creds := fullCredentials()
	creds.Candidates = nil

	out, err := renderConfig(m, creds)
	require.NoError(t, err)
	assert.Contains(t, string(out), "clusters: []\n")
}

func TestRenderConfig_SkipsCandidatesWithReason(t *testing.T) {
	creds := fullCredentials()
	creds.Candidates = append(creds.Candidates,
		candidate{Namespace: "dev", Name: "missing", Reason: v2.MCPReasonNotFound},
		candidate{Namespace: "dev", Name: "old", Reason: v2.MCPReasonUnsupportedVersion,
			Cluster: &v2.PerconaPGCluster{ObjectMeta: metav1.ObjectMeta{Namespace: "dev", Name: "old"}}},
	)

	out, err := renderConfig(fullMCPDeployment(), creds)
	require.NoError(t, err)

	var cfg serverConfig
	require.NoError(t, yaml.UnmarshalStrict(out, &cfg))
	require.Len(t, cfg.Clusters, 2)
	for _, c := range cfg.Clusters {
		assert.NotEqual(t, "dev", c.Namespace)
	}
}

func readyCandidate(ns, name string, pmm *v2.PMMSpec) candidate {
	return candidate{
		Namespace: ns,
		Name:      name,
		Cluster: &v2.PerconaPGCluster{
			ObjectMeta: metav1.ObjectMeta{Namespace: ns, Name: name},
			Spec:       v2.PerconaPGClusterSpec{CRVersion: "3.2.0", PMM: pmm},
		},
	}
}

// fullMCPDeployment sets every field that reaches the server config.
func fullMCPDeployment() *v2.PerconaPGMCPDeployment {
	q := resource.MustParse("128Mi")
	return &v2.PerconaPGMCPDeployment{
		ObjectMeta: metav1.ObjectMeta{Namespace: "pg-ops", Name: "dba"},
		Spec: v2.PerconaPGMCPDeploymentSpec{
			Access: v2.MCPAccess{
				Subjects: []v2.MCPSubject{
					{Kind: "Group", Name: "dba-team"},
					{Kind: "ServiceAccount", Namespace: "sre", Name: "incident-bot"},
				},
				Tokens: []v2.MCPToken{{Name: "alice", SecretRef: v2.MCPSecretKeyRef{Name: "alice-token"}}},
			},
			PMM: &v2.MCPPMMSpec{
				URL:         "https://pmm.monitoring.svc",
				SecretRef:   v2.MCPSecretKeyRef{Name: "pmm"},
				CASecretRef: &v2.MCPSecretKeyRef{Name: "pmm-ca"},
			},
			AllowedOrigins: []string{"https://claude.ai"},
			Tools: &v2.MCPToolsSpec{
				QueryText:           "Full",
				MaxDatabasesPerCall: new(int32(10)),
				MaxPoolsPerCluster:  new(int32(2)),
				RateLimit:           &v2.MCPRateLimit{CallsPerSecond: new(int32(5)), Burst: new(int32(15))},
				Thresholds: &v2.MCPThresholds{
					ReplicationLagBytes:   &q,
					ReplicationLagSeconds: new(int32(30)),
					BackupMaxAge:          &metav1.Duration{Duration: 36 * time.Hour},
					WraparoundPercent:     new(int32(40)),
					ConnectionsPercent:    new(int32(90)),
				},
			},
		},
	}
}

func fullCredentials() credentialsResult {
	return credentialsResult{
		Candidates: []candidate{
			readyCandidate("prod-eu", "orders", &v2.PMMSpec{CustomClusterName: "orders-eu"}),
			readyCandidate("prod-us", "orders", nil),
		},
		Tokens: []string{"alice"},
		PMM:    true,
		PMMCA:  true,
	}
}

// keyPaths lists the key paths of a YAML document, with list elements
// written as [].
func keyPaths(t *testing.T, data []byte) []string {
	t.Helper()

	var doc any
	require.NoError(t, yaml.Unmarshal(data, &doc))

	seen := map[string]bool{}
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, child := range v {
				path := prefix + "." + k
				seen[path] = true
				walk(path, child)
			}
		case []any:
			for _, child := range v {
				walk(prefix+"[]", child)
			}
		}
	}
	walk("", doc)

	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	return paths
}
