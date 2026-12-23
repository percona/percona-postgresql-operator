# About backups

In this section you will learn how to set up and manage backups of your data using the Operator.

You can make backups in two ways:

* _On-demand_. You can do them manually at any moment.
* _Schedule backups_. Configure backups and their schedule in the
[deploy/cr.yaml :octicons-link-external-16:](https://github.com/percona/percona-postgresql-operator/blob/main/deploy/cr.yaml)
file. The Operator makes them automatically according to the schedule. 

## What you need to know

### Backup methods

By default, the Operator uses the open source [pgBackRest :octicons-link-external-16:](https://pgbackrest.org/) backup
and restore utility to make backups and restores, including [point-in-time recovery](backups-pitr.md).

Starting with version 2.9.0, the Operator also supports [PVC snapshots](backups-pvc-snapshots.md) - storage-level copies of your data volumes. PVC snapshots offer much faster backups and restores. When used with `pgBackRest` WAL archiving, they maintain data consistency and enable you to make a [point-in-time recovery](backups-pvc-usage.md#in-place-restore-with-point-in-time-recovery) of your database.

PVC snapshots feature is in the tech preview stage. You must explicitly enable it for the Operator deployment.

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


### Backup types

You can make the following types of backups:

* `full`: A full backup of all the contents of the PostgreSQL cluster,
* `differential`: A backup of only the files that have changed since
the last full backup,
* `incremental`: Default. A backup of only the files that have changed since the
last backup of any type: full, differential, or incremental.

### Backup storage

You have the following options to store PostgreSQL backups:

* Cloud storage:

    * [Amazon S3](backups-storage-s3.md) or any S3-compatible storage
    * [Google Cloud Storage](backups-storage-gcs.md)
    * [Azure Blob Storage](backups-storage-azure.md)

* A [Persistent Volume](backups-storage-pv.md) attached to the pgBackRest Pod.

## Next steps

Ready to move forward? 

[Configure backup storage](backups-storage.md){.md-button}
