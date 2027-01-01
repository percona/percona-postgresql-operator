package pgcluster

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/percona/percona-postgresql-operator/v3/internal/feature"
	v2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
	"github.com/percona/percona-postgresql-operator/v3/pkg/apis/upstream.pgv2.percona.com/v1beta1"
)

func TestReconcileScheduledBackupsDeletesRemovedRepo(t *testing.T) {
	ctx := t.Context()
	full := "0 1 * * *"
	diff := "0 2 * * *"
	incr := "0 3 * * *"

	cr1 := &v2.PerconaPGCluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-1",
			Namespace: "test-ns",
		},
		Spec: v2.PerconaPGClusterSpec{
			Backups: v2.Backups{
				PGBackRest: v2.PGBackRestArchive{
					Repos: []v1beta1.PGBackRestRepo{
						{
							Name: "repo1",
							BackupSchedules: &v1beta1.PGBackRestBackupSchedules{
								Full:         &full,
								Differential: &diff,
								Incremental:  &incr,
							},
						},
						{
							Name: "repo2",
							BackupSchedules: &v1beta1.PGBackRestBackupSchedules{
								Full:         &full,
								Differential: &diff,
								Incremental:  &incr,
							},
						},
					},
				},
			},
		},
	}

	cr2 := &v2.PerconaPGCluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-2",
			Namespace: "test-ns",
		},
		Spec: v2.PerconaPGClusterSpec{
			Backups: v2.Backups{
				PGBackRest: v2.PGBackRestArchive{
					Repos: []v1beta1.PGBackRestRepo{
						{
							Name: "repo2",
							BackupSchedules: &v1beta1.PGBackRestBackupSchedules{
								Full: &full,
							},
						},
					},
				},
			},
		},
	}

	r := &PGClusterReconciler{Cron: NewCronRegistry()}
	t.Cleanup(func() { r.Cron.crons.Stop() })

	require.NoError(t, r.reconcileScheduledBackups(ctx, cr1))
	require.NoError(t, r.reconcileScheduledBackups(ctx, cr2))
	assert.Len(t, r.Cron.crons.Entries(), 7)

	// Remove repo2 from cluster-1; cluster-2's repo2 schedule must remain.
	cr1.Spec.Backups.PGBackRest.Repos = cr1.Spec.Backups.PGBackRest.Repos[:1]
	require.NoError(t, r.reconcileScheduledBackups(ctx, cr1))
	assert.Len(t, r.Cron.crons.Entries(), 4)

	// Remove all repos from cluster-1; only cluster-2's schedule remains.
	cr1.Spec.Backups.PGBackRest.Repos = nil
	require.NoError(t, r.reconcileScheduledBackups(ctx, cr1))
	assert.Len(t, r.Cron.crons.Entries(), 1)
}

func TestReconcileScheduledBackupsDeletesRemovedVolumeSnapshots(t *testing.T) {
	gate := feature.NewGate()
	require.NoError(t, gate.SetFromMap(map[string]bool{feature.BackupSnapshots: true}))
	ctx := feature.NewContext(t.Context(), gate)

	schedule := "0 4 * * *"
	cr := &v2.PerconaPGCluster{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "cluster-1",
			Namespace: "test-ns",
		},
		Spec: v2.PerconaPGClusterSpec{
			Backups: v2.Backups{
				VolumeSnapshots: &v2.VolumeSnapshots{
					Mode:      v2.VolumeSnapshotModeOffline,
					ClassName: "csi-hostpath-snapclass",
					Schedule:  &schedule,
				},
			},
		},
	}

	r := &PGClusterReconciler{Cron: NewCronRegistry()}
	t.Cleanup(func() { r.Cron.crons.Stop() })

	require.NoError(t, r.reconcileScheduledBackups(ctx, cr))
	assert.Len(t, r.Cron.crons.Entries(), 1)

	cr.Spec.Backups.VolumeSnapshots = nil
	require.NoError(t, r.reconcileScheduledBackups(ctx, cr))
	assert.Empty(t, r.Cron.crons.Entries())
}
