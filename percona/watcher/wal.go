package watcher

import (
	"bytes"
	"context"
	"strings"
	"time"

	"github.com/pkg/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/event"

	"github.com/percona/percona-postgresql-operator/v3/internal/logging"
	"github.com/percona/percona-postgresql-operator/v3/percona/clientcmd"
	"github.com/percona/percona-postgresql-operator/v3/percona/k8s"
	"github.com/percona/percona-postgresql-operator/v3/percona/pgbackrest"
	perconaPG "github.com/percona/percona-postgresql-operator/v3/percona/postgres"
	pgv2 "github.com/percona/percona-postgresql-operator/v3/pkg/apis/pgv2.percona.com/v2"
)

const (
	LatestCommitTimestampFile = "/pgdata/latest_commit_timestamp.txt"
)

var (
	LatestTimestampFileNotFound        = errors.Errorf("%s not found in container", LatestCommitTimestampFile)
	PrimaryPodNotFound                 = errors.New("primary pod not found")
	LatestTimestampIsBeforeBackupStart = errors.New("latest commit timestamp is before backup start timestamp")
)

// LatestCommitGetter returns the latest restorable timestamp for a backup
type LatestCommitGetter func(context.Context, client.Client, *pgv2.PerconaPGCluster, *pgv2.PerconaPGBackup) (*metav1.Time, error)

func GetLatestCommitGetter() LatestCommitGetter {
	return func(ctx context.Context, cli client.Client, cr *pgv2.PerconaPGCluster, backup *pgv2.PerconaPGBackup) (*metav1.Time, error) {
		execCli, err := clientcmd.NewClient()
		if err != nil {
			return nil, errors.Wrap(err, "failed to create exec client")
		}

		return getLatestCommitTimestamp(ctx, cli, execCli, cr, backup)
	}
}

type WALWatcher func(context.Context, client.Client, chan event.GenericEvent, chan event.DeleteEvent, *pgv2.PerconaPGCluster)

func GetWALWatcher(cr *pgv2.PerconaPGCluster) (string, WALWatcher) {
	return cr.Namespace + "-" + cr.Name + "-wal-watcher", watchCommitTimestamps
}

func watchCommitTimestamps(ctx context.Context, cli client.Client, eventChan chan event.GenericEvent, stopChan chan event.DeleteEvent, cr *pgv2.PerconaPGCluster) {
	log := logging.FromContext(ctx).WithName("WALWatcher")

	if !cr.Spec.Backups.IsEnabled() {
		return
	}

	interval := cr.Spec.Backups.GetTrackLatestRestorableTimeInterval()

	log.Info("Watching commit timestamps", "interval", interval.String())

	execCli, err := clientcmd.NewClient()
	if err != nil {
		log.Error(err, "create exec client")
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			localCr := cr.DeepCopy()
			err := cli.Get(ctx, client.ObjectKeyFromObject(cr), localCr)
			if err != nil {
				log.Error(err, "get cluster")
				return
			}

			if newInterval := localCr.Spec.Backups.GetTrackLatestRestorableTimeInterval(); newInterval != interval {
				log.Info("Changing WAL watcher interval", "from", interval.String(), "to", newInterval.String())
				interval = newInterval
				ticker.Reset(interval)
			}

			if !localCr.Spec.Backups.IsEnabled() {
				continue
			}
			log.V(1).Info("Running WAL watcher")

			latestBackup, err := k8s.GetLatestBackup(ctx, cli, localCr)
			if err != nil {
				if !errors.Is(err, k8s.ErrRunningBackup) && !errors.Is(err, k8s.ErrNoBackups) {
					log.Error(err, "get latest backup")
				}

				continue
			}
			ts, err := getLatestCommitTimestamp(ctx, cli, execCli, localCr, latestBackup)
			if err != nil {
				switch {
				case errors.Is(err, PrimaryPodNotFound) && localCr.Status.State != pgv2.AppStateReady:
					log.V(1).Info("Primary pod not found, skipping WAL watcher")
				case errors.Is(err, LatestTimestampFileNotFound):
					log.V(1).Info("Latest commit timestamp file not found", "file", LatestCommitTimestampFile)
				case errors.Is(err, LatestTimestampIsBeforeBackupStart):
					log.V(1).Info("Latest commit timestamp is before backup start timestamp")
				default:
					log.Error(err, "get latest commit timestamp")
				}
				continue
			}

			latestRestorableTime := latestBackup.Status.LatestRestorableTime
			log.V(1).Info("Latest commit timestamp", "timestamp", ts, "latestRestorableTime", latestRestorableTime.Time)
			if latestRestorableTime.Time == nil || latestRestorableTime.UTC().Before(ts.Time) {
				log.Info(
					"Triggering PGBackup reconcile",
					"latestBackup", latestBackup.Name,
					"latestRestorableTime", latestRestorableTime.Time,
					"latestCommitTimestamp", ts,
				)
				eventChan <- event.GenericEvent{
					Object: latestBackup,
				}
			}
		case event := <-stopChan:
			if event.Object.GetName() == cr.Name && event.Object.GetNamespace() == cr.Namespace {
				log.Info("Stopping WAL watcher", "cluster", event.Object.GetName(), "namespace", event.Object.GetNamespace())
				return
			}
		}
	}
}

// getLatestCommitTimestamp gets the timestamp of the latest commit.
func getLatestCommitTimestamp(ctx context.Context, cli client.Client, execCli *clientcmd.Client, cr *pgv2.PerconaPGCluster, backup *pgv2.PerconaPGBackup) (*metav1.Time, error) {
	log := logging.FromContext(ctx)

	primary, err := perconaPG.GetPrimaryPod(ctx, cli, cr)
	if err != nil {
		return nil, errors.Wrap(PrimaryPodNotFound, err.Error())
	}

	log.V(1).Info("Getting latest commit timestamp from primary pod", "pod", primary.Name)

	stdout := bytes.Buffer{}
	stderr := bytes.Buffer{}
	if err := execCli.Exec(ctx, primary, "database", nil, &stdout, &stderr, "cat", LatestCommitTimestampFile); err != nil {
		if strings.Contains(stderr.String(), "No such file or directory") {
			return nil, LatestTimestampFileNotFound
		}
		return nil, errors.Wrapf(err, "get latest commit timestamp from container, stderr: %s", stderr.String())
	}

	commitTs, err := time.Parse("2006-01-02T15:04:05.000000Z07", strings.TrimSpace(stdout.String()))
	if err != nil {
		return nil, errors.Wrap(err, "parse commit timestamp")
	}

	commitTsMeta := metav1.NewTime(commitTs.UTC())

	backupStartTs, err := getBackupStartTimestamp(ctx, cli, cr, backup)
	if err != nil {
		return nil, errors.Wrap(err, "get backup start timestamp")
	}

	if commitTsMeta.Time.Before(backupStartTs) {
		return nil, LatestTimestampIsBeforeBackupStart
	}

	return &commitTsMeta, nil
}

func getBackupStartTimestamp(ctx context.Context, cli client.Client, cr *pgv2.PerconaPGCluster, backup *pgv2.PerconaPGBackup) (time.Time, error) {
	primary, err := perconaPG.GetPrimaryPod(ctx, cli, cr)
	if err != nil {
		return time.Time{}, errors.Wrap(PrimaryPodNotFound, err.Error())
	}

	pgbackrestInfo, err := pgbackrest.GetInfo(ctx, primary, ptr.Deref(backup.Spec.RepoName, ""))
	if err != nil {
		return time.Time{}, errors.Wrap(err, "get pgbackrest info")
	}

	for _, info := range pgbackrestInfo {
		for _, b := range info.Backup {
			if b.Annotation[pgv2.PGBackrestAnnotationJobName] == backup.Status.JobName {
				return time.Unix(b.Timestamp.Start, 0), nil
			}
		}
	}

	return time.Time{}, errors.New("backup not found in pgbackrest info")
}
