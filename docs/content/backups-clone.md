# Restore the backup to a new cluster (cluster clone)

Apart from [restoring the data on the same database cluster](backups-restore-inplace.md), you can restore a backup to a new cluster and run it alongside the existing one.

This is useful for:

* Cloning a cluster to a new namespace or Kubernetes environment
* Creating a copy for development, testing, or reporting
* Restoring from a cloud storage when the source cluster no longer exists
* Bootstrapping a new cluster from existing data volumes

The guides in this section make a full restore to a new cluster. For a restore to a specific moment, see [Cluster clone with point-in-time recovery](backups-pitr-cluster-clone.md).

For each restore scenario, you must define the Custom Resource for a **new** cluster with these configuration options:

* `dataSource` section - where to take the data from
* `backups` section. The new cluster needs its own backup configuration.

## Choose a `dataSource` option

The `dataSource` section of the new cluster's Custom Resource tells the Operator where to take the data from when the new cluster starts. Use one of its three subsections:

| Subsection | Data source | Guide |
| --- | --- | --- |
| `dataSource.postgresCluster` | Backups of a cluster that still runs in this Kubernetes cluster | [Clone from an existing cluster](backups-clone-cluster.md) |
| `dataSource.pgbackrest` | pgBackRest backups in cloud storage, for example when the source cluster no longer exists | [Clone from cloud storage](backups-clone-cloud.md) |
| `dataSource.volumes` | The data volumes of a stopped cluster, without restoring a backup | [Clone from data volumes](backups-clone-volumes.md) |

To compare their pros and cons, see [If you clone: choose a data source](backups-restore.md#if-you-clone-choose-a-data-source).

!!! note

    You cannot use both `dataSource.postgresCluster` and `dataSource.pgbackrest` at the same time. If both are present in the Custom Resource, the `dataSource.postgresCluster` option will take precedence and the Operator will use it to restore the data.
