package pgcluster

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
	crunchyv1beta1 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

func TestMCPRoleSQL(t *testing.T) {
	sql := mcpRoleSQL()

	want := []string{
		"pg_roles",
		"RAISE EXCEPTION",
		`GRANT pg_monitor TO "percona-mcp"`,
		`ALTER ROLE "percona-mcp" SET default_transaction_read_only = on`,
		`ALTER ROLE "percona-mcp" SET statement_timeout = '5s'`,
		`ALTER ROLE "percona-mcp" SET lock_timeout = '1s'`,
		`ALTER ROLE "percona-mcp" SET idle_in_transaction_session_timeout = '10s'`,
		`ALTER ROLE "percona-mcp" SET application_name = 'percona-mcp'`,
	}

	last := -1
	for _, s := range want {
		i := strings.Index(sql, s)
		require.GreaterOrEqual(t, i, 0, "missing %q in:\n%s", s, sql)
		assert.Greater(t, i, last, "%q is out of order", s)
		last = i
	}
}

func TestMCPRoleRevision(t *testing.T) {
	assert.Len(t, mcpRoleRevision("u1"), 16)
	assert.NotEqual(t, mcpRoleRevision("u1"), mcpRoleRevision("u0"))
}

func TestReconcileMCPRole(t *testing.T) {
	type execCall struct {
		command []string
		stdin   string
	}

	primary := func(cr *v2.PerconaPGCluster, uid types.UID, ready bool) *corev1.Pod {
		pod := primaryPodForCluster(cr)
		pod.UID = uid
		status := corev1.ConditionFalse
		if ready {
			status = corev1.ConditionTrue
		}
		pod.Status.Conditions = []corev1.PodCondition{{Type: corev1.PodReady, Status: status}}
		return pod
	}

	tests := map[string]struct {
		crVersion string
		standby   bool
		revision  string
		pod       func(cr *v2.PerconaPGCluster) *corev1.Pod
		execErr   error

		wantExec     bool
		wantRevision string
	}{
		"new revision": {
			crVersion:    "3.2.0",
			pod:          func(cr *v2.PerconaPGCluster) *corev1.Pod { return primary(cr, "u1", true) },
			wantExec:     true,
			wantRevision: mcpRoleRevision("u1"),
		},
		"revision current": {
			crVersion:    "3.2.0",
			revision:     mcpRoleRevision("u1"),
			pod:          func(cr *v2.PerconaPGCluster) *corev1.Pod { return primary(cr, "u1", true) },
			wantRevision: mcpRoleRevision("u1"),
		},
		"failover": {
			crVersion:    "3.2.0",
			revision:     mcpRoleRevision("u0"),
			pod:          func(cr *v2.PerconaPGCluster) *corev1.Pod { return primary(cr, "u1", true) },
			wantExec:     true,
			wantRevision: mcpRoleRevision("u1"),
		},
		"old crVersion": {
			crVersion: "3.1.0",
			pod:       func(cr *v2.PerconaPGCluster) *corev1.Pod { return primary(cr, "u1", true) },
		},
		"standby": {
			crVersion: "3.2.0",
			standby:   true,
			pod:       func(cr *v2.PerconaPGCluster) *corev1.Pod { return primary(cr, "u1", true) },
		},
		"exec fails": {
			crVersion: "3.2.0",
			revision:  mcpRoleRevision("u0"),
			pod:       func(cr *v2.PerconaPGCluster) *corev1.Pod { return primary(cr, "u1", true) },
			execErr:   errors.New("role does not exist"),
			wantExec:  true,

			wantRevision: mcpRoleRevision("u0"),
		},
		"no primary": {
			crVersion: "3.2.0",
		},
		"primary not ready": {
			crVersion: "3.2.0",
			pod:       func(cr *v2.PerconaPGCluster) *corev1.Pod { return primary(cr, "u1", false) },
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()

			cr, err := readDefaultCR("cluster1", "pg")
			require.NoError(t, err)
			cr.Spec.CRVersion = tt.crVersion
			if tt.standby {
				cr.Spec.Standby = &v2.StandbySpec{
					PostgresStandbySpec: &crunchyv1beta1.PostgresStandbySpec{Enabled: true, RepoName: "repo1"},
				}
			}
			cr.Status.MCPRoleRevision = tt.revision

			var objs []client.Object
			if tt.pod != nil {
				objs = append(objs, tt.pod(cr))
			}
			cl, err := buildFakeClient(ctx, cr, objs...)
			require.NoError(t, err)

			var calls []execCall
			r := &PGClusterReconciler{
				Client: cl,
				PodExec: func(_ context.Context, _, _, _ string,
					stdin io.Reader, _, _ io.Writer, command ...string,
				) error {
					b, err := io.ReadAll(stdin)
					require.NoError(t, err)
					calls = append(calls, execCall{command: command, stdin: string(b)})
					return tt.execErr
				},
			}

			r.reconcileMCPRole(ctx, cr)

			if tt.wantExec {
				require.Len(t, calls, 1)
				assert.Contains(t, calls[0].command, "--dbname=postgres")
				assert.Equal(t, mcpRoleSQL(), calls[0].stdin)
			} else {
				assert.Empty(t, calls)
			}

			got := new(v2.PerconaPGCluster)
			require.NoError(t, cl.Get(ctx, client.ObjectKeyFromObject(cr), got))
			assert.Equal(t, tt.wantRevision, got.Status.MCPRoleRevision)
			assert.Equal(t, tt.wantRevision, cr.Status.MCPRoleRevision)
		})
	}
}
