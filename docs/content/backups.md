# Backup and restore

The Operator backs up PostgreSQL with [pgBackRest :octicons-link-external-16:](https://pgbackrest.org/). It also supports [PVC snapshots](backups-pvc-snapshots.md), storage-level copies of your data volumes. PVC snapshots are in tech preview.

Use this page to choose where backups go, how they run, how you restore them and whether you need point-in-time recovery. When you know what you need, go to [Configure storage for backups](backups-storage.md).

??? "How backup and restore work"

    pgBackRest writes two things to each [backup repository](#backup-repositories):

    * **Backups**, which the Operator runs as Kubernetes Jobs. Each backup is full, differential or incremental.
    * **[Write-ahead logs (WAL)](glossary.md#wal)**, which the primary archives all the time. With the WAL archive, a restore can bring the data forward past the backup, up to the last archived change or to a moment you choose.

    ```mermaid
    flowchart LR
    primary["Primary Pod<br/>PostgreSQL"] -- "WAL archiving, continuous" --> repos
    job["Backup Job<br/>on demand or scheduled"] -- "full, differential<br/>or incremental backup" --> repos
    repos[("Backup repositories<br/>repo1 to repo4:<br/>volume or cloud storage")]
    repos -- "restore Job:<br/>backup plus WAL replay" --> target["Same cluster or<br/>a new cluster"]
    ```

    What the Operator does for you:

    * **Initial backup.** When it creates a cluster, the Operator makes a full backup in the first repository in `backups.pgbackrest.repos`. It shows in `kubectl get pg-backup` with the `pgv2.percona.com/pgbackrest-backup-job-type: replica-create` annotation. This backup is also the first starting point for [point-in-time recovery](backups-pitr.md).
    * **On-demand backups.** When you create a `PerconaPGBackup` object, the Operator starts a backup Job.
    * **Scheduled backups.** The Operator keeps the schedules from the Custom Resource and starts each run itself. It doesn't create a Kubernetes CronJob. Each run creates a `pg-backup` object named `<cluster-name>-<repo-name>-<backup-type>-<suffix>`.
    * **One backup at a time.** A cluster runs one backup at a time. A new backup waits until the running one finishes.
    * **In-place restore.** When you create a `PerconaPGRestore` object, the Operator stops all PostgreSQL Pods, runs a restore Job, replays the archived WAL, starts the primary and then recreates the replicas. pgBouncer Pods keep running, but clients get errors until the primary is back.

### Backup repositories

When the Operator creates a new PostgreSQL cluster, it also creates a special *pgBackRest repository* to facilitate the usage of the pgBackRest
features. You can notice an additional `repo-host` Pod after the cluster
creation.

A pgBackRest repository consists of the following Kubernetes objects:

* A StatefulSet,
* A Secret with the TLS certificates that pgBackRest uses for traffic between the PostgreSQL Pods and the repository host,
* A ConfigMap with the pgBackRest configuration,
* A Pod with a number of supporting scripts,
* A PersistentVolumeClaim, if the repository stores backups on a Persistent Volume.

The repository host doesn't have its own Service. The PostgreSQL Pods connect to it through the headless Service `<cluster-name>-pods`, which all Pods of the cluster share.

In the `deploy/cr.yaml` file, pgBackRest repositories are listed in the `backups.pgbackrest.repos` subsection. You can have up to 4 repositories as `repo1`, `repo2`, `repo3`,
and `repo4`.

## Choose a path

| Goal | Use | Go to |
| --- | --- | --- |
| Regular protection | Scheduled backups | [Configure storage](backups-storage.md), then [schedule backups](backups-schedule.md) |
| A copy before a risky change, such as an upgrade | An on-demand backup | [Make an on-demand backup](backups-ondemand.md) |
| Undo a bad change, such as an accidental `DROP TABLE`, up to a specific moment | Point-in-time recovery | [About point-in-time recovery](backups-pitr.md) |
| Bring the same cluster back from a backup | In-place restore | [Restore options](backups-restore.md) |
| A copy of the data in a new cluster, or recovery when the source cluster is gone | Cluster clone | [Restore to a new cluster](backups-clone.md) |
| Fast backups and restores of a large dataset | PVC snapshots, tech preview | [About PVC snapshots](backups-pvc-snapshots.md) |
| A copy of the cluster at another site that can take over | Standby cluster | [Disaster recovery](standby.md) |

## Backup types

You can make the following types of backups:

* `full`: A full backup of all the contents of the PostgreSQL cluster,
* `differential`: A backup of only the files that have changed since
the last full backup,
* `incremental`: Default. A backup of only the files that have changed since the
last backup of any type: full, differential, or incremental.

If a repository has no full backup yet, pgBackRest makes a full backup instead.

## Backup storage

A repository stores backups either in cloud storage or on a Persistent Volume:

* Cloud storage:

    * [Amazon S3](backups-storage-s3.md) or any S3-compatible storage
    * [Google Cloud Storage](backups-storage-gcs.md)
    * [Azure Blob Storage](backups-storage-azure.md), tech preview

* A [Persistent Volume](backups-storage-pv.md) attached to the pgBackRest Pod.

A volume is in the same Kubernetes cluster as your database. To protect your data if you lose the cluster, add a repository in cloud storage. You can use several repositories at once. To compare the options, see [Choose your storage](backups-storage.md#choose-your-storage).

## Restore options

You can restore in place, which overwrites the data of the same cluster, or into a new cluster, which leaves the source as it is. To choose, see [Restore options](backups-restore.md).

## Point-in-time recovery

Point-in-time recovery restores the latest backup that finished before your target time, then replays archived WAL up to that time. It needs a continuous WAL archive from that backup to the target time. You can make it in place or to a new cluster. See [About point-in-time recovery](backups-pitr.md).

## Limits you should know

* A cluster runs one backup at a time.
* Deleting a `pg-backup` object doesn't delete the backup from the repository. See [Delete a backup](backups-delete.md).
* If you change the path of a repository that already has backups, backups and WAL archiving fail until you create the [stanza](glossary.md#stanza) at the new path. See [Backups fail after you change the repository path](debug-backups.md#repository-path-changed).
* Two clusters must not use the same repository path in one bucket. The first cluster loses backups and WAL archiving, and its status doesn't show it. See [Backups fail after another cluster uses the same repository path](debug-backups.md#repository-path-shared).
* With [WAL encryption](encryption.md#wal-encryption), the Operator turns off [asynchronous WAL archiving](async-archiving.md).
* PVC snapshots, Azure Blob Storage and the `percona.com/delete-backups` finalizer are in tech preview.

For the full list, see [Known limitations](limitations.md#backups-and-restores).

## Backup lifecycle

* **Retention.** After each successful backup, pgBackRest expires the backups that exceed the [retention policy](backup-retention.md) of that repository. The Operator then deletes the `pg-backup` objects of the expired backups.
* **Manual deletion.** To delete a backup yourself, delete its files with pgBackRest and then its `pg-backup` object. See [Delete a backup](backups-delete.md).
* **Cluster deletion.** By default, backups outlive the cluster. Backups in cloud storage stay, and the Persistent Volume Claim of a volume repository stays too. Two finalizers change this:

    * [`percona.com/delete-backups`](operator.md#finalizers-delete-backups), tech preview, deletes all backups from all repositories.
    * [`percona.com/delete-pvc`](operator.md#finalizers-delete-pvc) deletes the cluster's Persistent Volume Claims, including the claim of a volume repository, and with it the backups on that volume.

* **PVC snapshots.** The `VolumeSnapshot` of a snapshot backup belongs to its `pg-backup` object, so deleting the object deletes the `VolumeSnapshot`. Whether the storage copy goes too depends on the `deletionPolicy` of your `VolumeSnapshotClass`. Retention doesn't cover snapshots.

## Next steps

Backups need a place to go first. Set up a repository in cloud storage or on a Persistent Volume:

[Configure storage for backups :material-arrow-right:](backups-storage.md){.md-button}
