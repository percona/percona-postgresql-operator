package pgcluster

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/percona/percona-postgresql-operator/v3/internal/logging"
	perconapg "github.com/percona/percona-postgresql-operator/v3/percona/postgres"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

// mcpRoleSQL grants UserMCP what MCP servers need and pins its session
// settings. It is idempotent, and it fails while upstream has not created the
// role yet, so the step is retried on a later reconcile.
func mcpRoleSQL() string {
	return fmt.Sprintf(`DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = '%[1]s') THEN
    RAISE EXCEPTION 'role %[1]s does not exist yet';
  END IF;
END
$$;
GRANT pg_monitor TO "%[1]s";
ALTER ROLE "%[1]s" SET default_transaction_read_only = on;
ALTER ROLE "%[1]s" SET statement_timeout = '5s';
ALTER ROLE "%[1]s" SET lock_timeout = '1s';
ALTER ROLE "%[1]s" SET idle_in_transaction_session_timeout = '10s';
ALTER ROLE "%[1]s" SET application_name = '%[1]s';
`, v2.UserMCP)
}

// mcpRoleRevision identifies mcpRoleSQL as applied on one primary pod. A
// failover, a recreated pod or a restore gives a new primary UID, and so a new
// revision.
func mcpRoleRevision(primaryUID types.UID) string {
	sum := sha256.Sum256([]byte(mcpRoleSQL() + "/" + string(primaryUID)))
	return hex.EncodeToString(sum[:])[:16]
}

// reconcileMCPRole applies mcpRoleSQL on the primary when the recorded
// revision is stale. Failures are logged and retried on a later reconcile;
// they never fail the cluster reconcile.
func (r *PGClusterReconciler) reconcileMCPRole(ctx context.Context, cr *v2.PerconaPGCluster) {
	log := logging.FromContext(ctx).WithValues("role", v2.UserMCP)

	// A standby cannot write; its roles come from the source cluster.
	if !cr.MCPRoleEnabled() || (cr.Spec.Standby != nil && cr.Spec.Standby.Enabled) {
		return
	}

	primary, err := perconapg.GetPrimaryPod(ctx, r.Client, cr)
	if err != nil {
		log.V(1).Info("Waiting for the primary to apply role settings", "reason", err.Error())
		return
	}
	if !podReady(primary) {
		log.V(1).Info("Waiting for the primary to be ready to apply role settings", "pod", primary.Name)
		return
	}

	revision := mcpRoleRevision(primary.UID)
	if cr.Status.MCPRoleRevision == revision {
		return
	}

	if _, err := r.execOnPod(ctx, primary, "postgres", mcpRoleSQL()); err != nil {
		log.Error(err, "Failed to apply role settings", "pod", primary.Name)
		return
	}

	// updateStatus already wrote the status in this reconcile, so patch a
	// fresh copy instead of updating cr.
	latest := new(v2.PerconaPGCluster)
	if err := r.Client.Get(ctx, client.ObjectKeyFromObject(cr), latest); err != nil {
		log.Error(err, "Failed to get cluster to record role settings revision")
		return
	}
	orig := latest.DeepCopy()
	latest.Status.MCPRoleRevision = revision
	if err := r.Client.Status().Patch(ctx, latest, client.MergeFrom(orig)); err != nil {
		log.Error(err, "Failed to record role settings revision")
		return
	}
	cr.Status.MCPRoleRevision = revision
	log.Info("Applied role settings", "pod", primary.Name, "revision", revision)
}

func podReady(pod *corev1.Pod) bool {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady {
			return c.Status == corev1.ConditionTrue
		}
	}
	return false
}
