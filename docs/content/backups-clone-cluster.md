---
title: Clone from an existing cluster
description: Create a new PostgreSQL cluster from the backups of a running cluster with dataSource.postgresCluster, in the same or another namespace.
keywords: [cluster clone, dataSource, postgresCluster, restore, pgbackrest, db-include]
---

# Clone from an existing cluster

Create a new cluster from the backups of a cluster that still runs in the same Kubernetes cluster. The new cluster restores the data from a pgBackRest repository of the source cluster, then makes its own backups. The source cluster keeps running.

To clone a cluster, configure the `dataSource.postgresCluster` subsection in the Custom Resource of the **new** cluster. The new cluster can be in the same namespace as the source or a different one. 

* If you clone in the **same namespace** as the source cluster, the new cluster needs a different name. The Operator already manages multiple clusters within one namespace, so no extra configuration is needed.

* If you clone **into a different namespace**, the cluster names can match, but the Operator watching the source namespace won't see a Custom Resource created in the new one. Either deploy a second, separate Operator into that namespace or switch the Operator you already run to the [cluster-wide mode](cluster-wide.md#install-the-operator-cluster-wide) so it watches both namespaces. 

## Before you start

* A source cluster with at least one successful backup in the repository you restore from. To check, run `kubectl get pg-backup -n <source-namespace>`.

## Make a full data clone

To create an independent copy of your cluster, configure the Custom Resource for the **new** cluster as follows: 

* Add the `dataSource.postgresCluster` section. Copy the values from the *source cluster*:
  
  * `clusterName` is the `metadata.name` of the source cluster Custom Resource.
  * `clusterNamespace` is the namespace of the source cluster. Set it when the new cluster is in a different namespace.
  * `repoName` is the `pgBackRest` repository on the source cluster that holds the backup you restore. That repository must exist on the source.
  * `options` are extra `pgBackRest` options for the restore. Use them for [point-in-time recovery](backups-pitr-cluster-clone.md) or to [restore specific databases](#restore-specific-databases).

* Set `postgresVersion` to the PostgreSQL major version of the source cluster.

* Define storage and backups on the new cluster:

  * In `instances`, set `dataVolumeClaimSpec` for the cloned data. This creates the PersistentVolumeClaim (PVC), including its size and access mode.
  * In `backups.pgbackrest.repos`, add a backup repository that belongs to the new cluster. Give it the same name as `dataSource.postgresCluster.repoName`, and configure its storage. The new cluster restores from the source repository, then uses this repository for its own backups.

The following example creates a cluster named `cluster2` as a clone of `cluster1` in the `percona-db-1` namespace:

```yaml
apiVersion: pgv2.percona.com/v2
kind: PerconaPGCluster
metadata:
  name: cluster2
spec:
  crVersion: {{ release }}
  postgresVersion: 18
  dataSource:
    postgresCluster:
      clusterName: cluster1
      clusterNamespace: percona-db-1
      repoName: repo1
  instances:
    - name: instance1
      replicas: 1
      dataVolumeClaimSpec:
        accessModes:
          - ReadWriteOnce
        resources:
          requests:
            storage: 1Gi
  backups:
    pgbackrest:
      repos:
      - name: repo1
        volume:
          volumeClaimSpec:
            accessModes:
              - ReadWriteOnce
            resources:
              requests:
                storage: 1Gi
```

Deploy the new cluster:

```bash
kubectl apply -f deploy/cr.yaml -n percona-db-2
```

Wait until the cluster is ready:

```bash
kubectl wait perconapgcluster/cluster2 \
  -n percona-db-2 \
  --for=jsonpath='{.status.state}'=ready \
  --timeout=600s
```

??? example "Sample output"

    ```{.text .no-copy}
    perconapgcluster.pgv2.percona.com/cluster2 condition met
    ```

If the command times out and the cluster stays in the `initializing` state, check the restore Job logs. See [Troubleshoot restore failures](debug-restore.md).

This configuration allows your new cluster to both restore data from the source backup and operate as a fully functioning, independently backed-up PostgreSQL cluster.

To restore the clone to a specific moment, see [Cluster clone with point-in-time recovery](backups-pitr-cluster-clone.md).

## Restore specific databases

You might need to restore only specific databases on a new cluster. For example, for performance reasons or due to storage limits. 

!!! important

    Note that **only the specified databases** will be restored and available on a new cluster. All other databases from a backup will **not** be accessible. This means that if you have `db1`, `db2` and `db3` in a backup and you specify only `db1`, you will have access only to this `db1`. `db2` and `db3` will not be restored. 

    Also check [pgBackRest limitations for restoring specific databases](https://pgbackrest.org/user-guide.html#restore/option-db-include)

To restore only specific databases to a new cluster, start with [the basic cluster clone configuration](#make-a-full-data-clone), and add the `--db-include` flag under `options` to list the databases you want to restore. For example, to restore just the `app1` database, use:

```yaml
spec:
  dataSource:
    postgresCluster:
      clusterName: cluster1
      clusterNamespace: percona-db-1
      repoName: repo1
      options:
      - --db-include=app1
```

List additional databases with separate `--db-include` flags as needed.

## See also

* [Cluster clone with point-in-time recovery](backups-pitr-cluster-clone.md) to restore the clone to a specific moment.
* [Troubleshoot restore failures](debug-restore.md) if the new cluster stays in the `initializing` state.
