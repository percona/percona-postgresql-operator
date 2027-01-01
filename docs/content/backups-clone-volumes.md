---
title: Clone from data volumes
description: Start a new PostgreSQL cluster on the existing data volumes of a stopped cluster with dataSource.volumes, without restoring a backup.
keywords: [cluster clone, dataSource, volumes, pvc, persistent volume, cutover]
---

# Clone from data volumes

Instead of restoring from a `pgBackRest` backup, you can start a **new** cluster on the PersistentVolumeClaims that already hold your PostgreSQL data. The Operator takes ownership of those volumes and starts PostgreSQL on the existing data directory, without copying a backup over the network.

Use this when:

* Your dataset is large and a full restore would take too long
* You can accept downtime while the source cluster is stopped
* The source and target run in the same Kubernetes cluster, and you can set the PersistentVolume reclaim policy to `Retain` before you delete the source cluster.

!!! important

    This operation moves volume ownership to the new cluster. After the new cluster accepts writes, you cannot roll back by simply restarting the old cluster on the same disks. Take a backup first if you may need a fallback.

Choose the right procedure based on whether your clusters are in the same or different namespaces. Read the [Choose your approach](#choose-your-approach) subsection first to understand which steps to follow.


## Choose your approach

A PersistentVolumeClaim (PVC) is a namespaced object. How you hand the disks to the target depends on whether source and target share a namespace:

| Source and target | Approach |
| --- | --- |
| Same namespace | Keep the existing PVCs and point `dataSource.volumes` at their names. Follow the procedure in this section. |
| Different namespaces | You cannot reference a PVC from another namespace. Instead, rebind the underlying PersistentVolumes. For the full steps, see [Migrate from Crunchy to Percona Operator for PostgreSQL by reusing persistent volumes](migrate-from-crunchy-data-volumes.md). The same PV rebind pattern applies when you move a Percona cluster between namespaces. |

## Prepare the source cluster

Export the namespace where your source cluster runs:

```bash
export NAMESPACE=<namespace>
```

Complete these steps on the **source** cluster before you create the target.
{.power-number}

1. Stop application writes to the source cluster. Downtime starts here.

2. Identify the primary Pod, its data PVC, and (if you use a local `pgBackRest` repo) the repository PVC:

    ```bash
    PRIMARY=$(kubectl get pod -n $NAMESPACE \
      --selector postgres-operator.crunchydata.com/cluster=cluster1,postgres-operator.crunchydata.com/role=primary \
      -o jsonpath='{.items[0].metadata.name}')

    PGDATA_PVC=$(kubectl get pod -n $NAMESPACE "$PRIMARY" \
      -o jsonpath='{.spec.volumes[?(@.name=="postgres-data")].persistentVolumeClaim.claimName}')

    echo "Primary pod: $PRIMARY"
    echo "Data PVC:    $PGDATA_PVC"
    kubectl get pvc -n $NAMESPACE | grep -E "$PGDATA_PVC |cluster1-repo"
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        Primary pod: cluster1-instance1-abcd-0
        Data PVC:    cluster1-instance1-abcd-pgdata
        NAME                             STATUS   VOLUME   CAPACITY   ACCESS MODES   STORAGECLASS   AGE
        cluster1-instance1-abcd-pgdata   Bound    ...      10Gi       RWO            standard-rwo   3d
        cluster1-repo1                   Bound    ...      10Gi       RWO            standard-rwo   3d
        ```

    If the source uses a separate WAL volume (`walVolumeClaimSpec`), also note the `*-pgwal` PVC bound to the primary Pod.

3. Confirm the data directory name on the volume. It is usually `pg<major>` (for example `pg18` for PostgreSQL 18):

    ```bash
    kubectl exec -n $NAMESPACE "$PRIMARY" -c database -- \
      ls -1 /pgdata
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        latest_commit_timestamp.txt
        lost+found
        pg18
        pg18_wal
        pgbackrest
        pgbackrest-spool
        ```

    You will use that directory name later in `dataSource.volumes.pgDataVolume.directory`.

4. Identify the PersistentVolume your cluster's PVC is bound to and update the PersistentVolume reclaim policy to `Retain` for every volume you plan to reuse (data, and optionally WAL and the local pgBackRest repo). Dynamically provisioned volumes often default to `Delete`, which destroys the disk when its PVC is removed.

    ```bash
    PGDATA_PV=$(kubectl get pvc -n $NAMESPACE "$PGDATA_PVC" \
      -o jsonpath='{.spec.volumeName}')

    kubectl patch pv "$PGDATA_PV" \
      -p '{"spec":{"persistentVolumeReclaimPolicy":"Retain"}}'
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        persistentvolume/pvc-e57276f9-359d-4ca6-81d8-5ed2114ec50b patched
        ```

    Repeat for the repository PVC (and WAL PVC, if you use one):

    ```bash
    REPO_PVC=cluster1-repo1
    REPO_PV=$(kubectl get pvc -n $NAMESPACE "$REPO_PVC" \
      -o jsonpath='{.spec.volumeName}')

    kubectl patch pv "$REPO_PV" \
      -p '{"spec":{"persistentVolumeReclaimPolicy":"Retain"}}'
    ```

    Confirm the policy:

    ```bash
    kubectl get pv "$PGDATA_PV" "$REPO_PV" \
      -o custom-columns=NAME:.metadata.name,RECLAIM:.spec.persistentVolumeReclaimPolicy
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        NAME                                       RECLAIM
        pvc-e57276f9-359d-4ca6-81d8-5ed2114ec50b   Retain
        pvc-0f26234a-7a5d-4c38-bd59-ec22e731cb07   Retain
        ```

5. (Recommended) Take a full backup of the source cluster so you can recover with [`dataSource.pgbackrest`](backups-clone-cloud.md) or an [in-place restore](backups-restore-inplace.md) if the volume cutover fails.

6. Delete the source cluster Custom Resource:

    ```bash
    kubectl delete perconapgcluster <cluster-name> -n $NAMESPACE
    ```

7. Confirm the data (and repo) PVCs are still present:

    ```bash
    kubectl get pvc -n $NAMESPACE
    ```

## Create the new cluster from the volumes

Create a new `PerconaPGCluster` that points `dataSource.volumes` at the retained PVCs.

Key options are:

* `dataSource.volumes.pgDataVolume` – the PVC (and optional directory) with the PostgreSQL data directory
* `dataSource.volumes.pgWALVolume` – optional; use it if the source cluster stored WAL on a separate volume
* `dataSource.volumes.pgBackRestVolume` – the PVC (and optional directory) for the local pgBackRest repository

For all options, see the [Custom Resource reference](operator.md#datasourcevolumespgdatavolumepvcname).
{.power-number}

1. Edit `deploy/cr.yaml` for the **new** cluster. Set:

    * A new cluster name (for example `cluster2`), or reuse the old name if you prefer
    * Set the same `postgresVersion` (and matching images) as the source
    * Set the `instances[].replicas ` to `1` for the first start
    * Set the `dataVolumeClaimSpec` storage size and access mode at least as large as the existing data PVC
    * Set the `dataSource.volumes` with the PVC names and directories you collected

    Example configuration:

    ```yaml
    apiVersion: pgv2.percona.com/v2
    kind: PerconaPGCluster
    metadata:
      name: cluster2
    spec:
      crVersion: {{ release }}
      postgresVersion: 18
      dataSource:
        volumes:
          pgDataVolume:
            pvcName: cluster1-instance1-abcd-pgdata
            directory: pg18
          pgBackRestVolume:
            pvcName: cluster1-repo1
          # Include only if the source used a separate WAL volume:
          # pgWALVolume:
          #   pvcName: cluster1-instance1-abcd-pgwal
      instances:
        - name: instance1
          replicas: 1
          dataVolumeClaimSpec:
            accessModes:
              - ReadWriteOnce
            resources:
              requests:
                storage: 10Gi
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
                    storage: 10Gi
      proxy:
        pgBouncer:
          replicas: 1
          image: docker.io/percona/percona-pgbouncer:{{pgbouncerrecommended}}
    ```

    !!! note

        Set `directory` under `pgDataVolume` to the directory you listed under `/pgdata` on the source (for example `pg18`). Add `pgWALVolume` only when the source stored WAL on a separate PVC. If you reuse a local pgBackRest repo PVC, set `pgBackRestVolume.pvcName` to that claim (for example `cluster1-repo1`).

2. Deploy the new cluster:

    ```bash
    kubectl apply -f deploy/cr.yaml -n $NAMESPACE
    ```

3. Wait until the cluster is ready:

    ```bash
    kubectl wait perconapgcluster/cluster2 \
      -n $NAMESPACE \
      --for=jsonpath='{.status.state}'=ready \
      --timeout=600s
    ```

4. Verify that PostgreSQL is writable on the primary:

    ```bash
    PRIMARY=$(kubectl get pod -n $NAMESPACE \
      --selector postgres-operator.crunchydata.com/cluster=cluster2,postgres-operator.crunchydata.com/role=primary \
      -o jsonpath='{.items[0].metadata.name}')

    kubectl exec -n $NAMESPACE "$PRIMARY" -c database -- \
      psql -t -c "SELECT pg_is_in_recovery();"
    ```

    Expect `f` for a primary that can accept writes. Spot-check application data as needed.

5. Remove `spec.dataSource.volumes` from the manifest and re-apply it. The volumes already belong to the new cluster; the bootstrap configuration is no longer required.

6. If you need high availability, increase `instances[].replicas` after the primary is healthy so the Operator creates fresh PVCs for the additional replicas.

## See also

* [Restore options](backups-restore.md) to compare this method with backup-based restores.
* [Troubleshoot restore failures](debug-restore.md) if the new cluster doesn't become ready.
