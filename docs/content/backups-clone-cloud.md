---
title: Clone from cloud storage
description: Create a new PostgreSQL cluster from pgBackRest backups in S3, GCS or Azure Blob Storage, even when the source cluster no longer exists.
keywords: [cluster clone, dataSource, pgbackrest, s3, gcs, azure, disaster recovery]
---

# Clone from cloud storage

You can create a new cluster when the source cluster no longer exists but backups remain in a cloud storage (AWS S3, Google Cloud Storage, or Azure Blob Storage). This is useful for disaster recovery, for keeping data compressed on cheaper storage and restoring it when needed, or for creating a standalone copy from archived backups.

To clone from cloud storage, configure the `dataSource.pgbackrest` subsection in the Custom Resource of the **new** cluster. 

Key options are:

* `dataSource.pgbackrest.stanza` - the name of `pgBackRest` stanza - a unique identifier for a source PostgreSQL cluster's backup configuration
* `dataSource.pgbackrest.configuration.secret.name` - the name of the Secret object with the credentials to the cloud storage where backups are located. The restore Pod reads the backups with these credentials.
* `dataSource.pgbackrest.global` is the location of a backup.
* `dataSource.pgbackrest.repo` is the `pgBackRest` repository to restore from: its name and storage settings.

The repository number in `repo.name`, in the `global.repo<N>-path` option, and in the credentials in the Secret must be the same. See [Match the repository number](#match-the-repository-number).

For all options, see the [Get the backup settings from the source cluster](#get-the-backup-settings-from-the-source-cluster).


Don't combine `dataSource.pgbackrest` with `dataSource.postgresCluster`. If both are set in the same Custom Resource, `dataSource.postgresCluster` takes precedence and the Operator ignores the `dataSource.pgbackrest` configuration.

## Before you start

You need the backup configuration from the original cluster: the path where backups were stored, the Secret with cloud credentials, and the storage settings (bucket, endpoint, region). 

If the source cluster is still running and you plan to delete it, take a full backup first for best results, then delete the cluster once the backup completes.

## Get the backup settings from the source cluster

The Operator doesn't check the `dataSource.pgbackrest` values before it starts the restore. If the stanza, path, or Secret doesn't match the source, the restore Job fails and the new cluster stays in the `initializing` state. To avoid this, read the values from the running source cluster. Do this before you delete the source cluster, and save the output.

Export the namespace where your **source** cluster runs:

```bash
export NAMESPACE=<namespace>
```

Run these commands against the **source** cluster. The examples use `cluster1`:
{.power-number}

1. Get the name of the Secret with the cloud storage credentials. Use it in `dataSource.pgbackrest.configuration.secret.name`:

    ```bash
    kubectl get pg cluster1 -n $NAMESPACE \
      -o jsonpath='{.spec.backups.pgbackrest.configuration[*].secret.name}'
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        cluster1-pgbackrest-secrets
        ```

    The `configuration` field is a list. If the command returns several names, use the Secret that holds the credentials file for your cloud storage.

2. Check that the Secret holds the credentials for the repository you restore from. List the keys in the Secret:

    ```bash
    kubectl describe secret cluster1-pgbackrest-secrets -n $NAMESPACE
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        ...
        Data
        ====
        s3.conf:  104 bytes
        ```

    Decode the credentials file. For S3, the key is `s3.conf`. The output contains your access keys, so don't share it:

    ```bash
    kubectl get secret cluster1-pgbackrest-secrets -n $NAMESPACE \
      -o jsonpath='{.data.s3\.conf}' | base64 --decode
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        [global]
        repo2-s3-key=<your-access-key>
        repo2-s3-key-secret=<your-secret-key>
        ```

    The `repo<N>` prefix of the options must match the repository name you set in `dataSource.pgbackrest.repo.name`. In this example, it is `repo2`. The Secret stores only credentials. The bucket, endpoint, and region come from the next step.

3. Get the repository settings that the source cluster uses. The Operator stores the generated pgBackRest configuration in the `<cluster-name>-pgbackrest-config` ConfigMap:

    ```bash
    kubectl get configmap cluster1-pgbackrest-config -n $NAMESPACE \
      -o jsonpath='{.data.pgbackrest_instance\.conf}'
    ```

    ??? example "Sample output"

        ```{.text .no-copy hl_lines="5 6 7 8 9 11"}
        [global]
        archive-async = y
        log-path = /pgdata/pgbackrest/log
        ...
        repo2-path = /pgbackrest/postgres-operator/cluster1/repo2
        repo2-s3-bucket = my-bucket
        repo2-s3-endpoint = s3.amazonaws.com
        repo2-s3-region = us-east-1
        repo2-type = s3
        spool-path = /pgdata/pgbackrest-spool
        [db]
        pg1-path = /pgdata/pg18
        ...
        ```

    Map the output to the new cluster's Custom Resource as follows:

    * `repo<N>-path` → `dataSource.pgbackrest.global.repo<N>-path`. To use a different repository number in the new cluster, see [Match the repository number](#match-the-repository-number).
    * `repo<N>-s3-bucket`, `repo<N>-s3-endpoint`, `repo<N>-s3-region` → `dataSource.pgbackrest.repo.s3`
    * `repo<N>` → `dataSource.pgbackrest.repo.name`
    * Section name in square brackets after `[global]` → `dataSource.pgbackrest.stanza`

    The ConfigMap shows the effective path. The `spec.backups.pgbackrest.global` field in the source Custom Resource shows only paths you set explicitly. If you didn't set one, the Operator uses `/pgbackrest/<repo-name>`.

4. Confirm the stanza name and that the repository has backups. Run `pgbackrest info` in the `database` container of the primary Pod. Replace `2` with the number of your repository:

    ```bash
    PRIMARY=$(kubectl get pod -n $NAMESPACE \
      --selector postgres-operator.crunchydata.com/cluster=cluster1,postgres-operator.crunchydata.com/role=primary \
      -o jsonpath='{.items[0].metadata.name}')

    kubectl exec -n $NAMESPACE "$PRIMARY" -c database -- \
      pgbackrest info --repo=2
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        stanza: db
            status: ok
            cipher: none

            db (current)
                wal archive min/max (18): 000000010000000000000004/00000001000000000000000F

                full backup: 20261012-160223F
                    timestamp start/stop: 2026-10-12 16:02:23+00 / 2026-10-12 16:04:56+00
                    wal start/stop: 00000001000000000000000D / 00000001000000000000000E
                    database size: 39.5MB, database backup size: 39.5MB
                    repo2: backup set size: 6.7MB, backup size: 6.7MB
        ```

    The Operator always creates the stanza named `db`. A different name appears only if the backups were not made by the Operator.

## Clone from S3 storage

1. Configure the `dataSource.pgbackrest` subsection in the new cluster Custom Resource. If you haven't gathered these values yet, see [Get the backup settings from the source cluster](#get-the-backup-settings-from-the-source-cluster).

    **Configure these fields correctly:**

    | Section | Field | Purpose |
    | ------- | ----- | ------- |
    | `dataSource.pgbackrest` | `stanza` | pgBackRest stanza name (usually `db`). Required for cloud restore. |
    | `dataSource.pgbackrest` | `configuration.secret.name` | Secret with cloud credentials. The `repo<N>` prefix of the credentials must match `repo.name`. |
    | `dataSource.pgbackrest` | `global.repo<N>-path` | Path where the **source** cluster stored its backups. Use the same path as in the original cluster's `backups.pgbackrest.global`. |
    | `dataSource.pgbackrest` | `repo` | Storage config (bucket, endpoint, region) matching the source. Single object, not an array. |
    | `backups.pgbackrest` | `global.repo<N>-path` | Path for the **new** cluster's backups. Use a different path (e.g., with the new cluster name) so the clone backs up to its own location and does not overwrite the original backups. |

    Set `postgresVersion` to the PostgreSQL major version of the source cluster.

    The following example creates `cluster2` from backups that `cluster1` stored in the S3 storage. The source cluster may already be deleted. It uses the `repo2` values from [Get the backup settings from the source cluster](#get-the-backup-settings-from-the-source-cluster).

    ```yaml
    apiVersion: pgv2.percona.com/v2
    kind: PerconaPGCluster
    metadata:
      name: cluster2
    spec:
      crVersion: {{ release }}
      postgresVersion: 18
      dataSource:
        pgbackrest:
          stanza: db
          configuration:
            - secret:
                name: cluster1-pgbackrest-secrets
          global:
            repo2-path: /pgbackrest/postgres-operator/cluster1/repo2
          repo:
            name: repo2
            s3:
              bucket: my-bucket
              endpoint: https://s3.amazonaws.com
              region: us-east-1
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
          configuration:
            - secret:
                name: cluster1-pgbackrest-secrets
          global:
            repo2-path: /pgbackrest/postgres-operator/cluster2/repo2
          repos:
          - name: repo2
            s3:
              bucket: my-bucket
              endpoint: s3.amazonaws.com
              region: us-east-1
    ```

2. Deploy the cluster:

    ```bash
    kubectl apply -f deploy/cr.yaml -n <target-namespace>
    ```

3. Wait until the cluster is ready:

    ```bash
    kubectl wait perconapgcluster/cluster2 \
      -n <target-namespace> \
      --for=jsonpath='{.status.state}'=ready \
      --timeout=600s
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        perconapgcluster.pgv2.percona.com/cluster2 condition met
        ```

If the command times out and the cluster stays in the `initializing` state, check the restore Job logs. See [Troubleshoot restore failures](debug-restore.md). To fix a cluster clone, correct the `dataSource.pgbackrest` values in the new cluster's Custom Resource and apply it again. The Operator starts a new restore Job.

## Match the repository number

The restore Job runs `pgbackrest restore --repo=<N>`, where `<N>` is the number from `dataSource.pgbackrest.repo.name`. pgBackRest then reads the backup path from the `dataSource.pgbackrest.global.repo<N>-path` option and the credentials from the `repo<N>-*` options in the Secret. These three must use the same number:

* `dataSource.pgbackrest.repo.name`, for example `repo2`
* the path option in `dataSource.pgbackrest.global`, for example `repo2-path`
* the credentials in the Secret, for example `repo2-s3-key` and `repo2-s3-key-secret`

Only the path must point to the location of the source cluster’s backups. The repository number can differ from the one the source cluster used. This gives you two ways to configure the new cluster:

* Keep the source cluster's repository number and reuse its Secret as is. The [example in Clone from S3 storage](#clone-from-s3-storage) does this with `repo2`.
* Use a different repository number, for example `repo1`. In this case, create a new Secret with credentials for that number. You can't reuse the source cluster's Secret, because its credentials have the source number in their names. 

If the numbers don't match, the restore Job fails. For example, if `repo.name` is `repo1` but the Secret contains `repo2-*` credentials, the restore Job log shows:

```{.text .no-copy}
+ pgbackrest restore --stanza=db --pg1-path=/pgdata/pg18 --repo=1 --delta --link-map=pg_wal=/pgdata/pg18_wal
P00  ERROR: [037]: restore command requires option: repo1-s3-key
```

### Restore with a different repository number

The following steps create `cluster2` with the `repo1` repository from backups that `cluster1` stored in its `repo2` repository:
{.power-number}

1. Create a file named `s3.conf` with the storage credentials. Use the number of the new repository in the option names:

    ```ini
    [global]
    repo1-s3-key=<your-access-key>
    repo1-s3-key-secret=<your-secret-key>
    ```

2. Create the Secret in the namespace of the new cluster:

    ```bash
    kubectl create secret generic cluster2-restore-secret \
      --from-file=s3.conf=s3.conf -n <target-namespace>
    ```

3. In the new cluster's Custom Resource, reference this Secret and use `repo1` in both `repo.name` and the path option. Set the path to the location of the source cluster's `repo2` backups:

    ```yaml
    spec:
      dataSource:
        pgbackrest:
          stanza: db
          configuration:
            - secret:
                name: cluster2-restore-secret
          global:
            repo1-path: /pgbackrest/postgres-operator/cluster1/repo2 # The location of the backup on the source cluster
          repo:
            name: repo1
            s3:
              bucket: my-bucket
              endpoint: https://s3.amazonaws.com
              region: us-east-1
    ```

    Configure the rest of the Custom Resource, including `backups.pgbackrest` for the new cluster's own backups, as in [Clone from S3 storage](#clone-from-s3-storage).

4. Deploy the cluster and wait until it is ready, as in steps 2 and 3 of [Clone from S3 storage](#clone-from-s3-storage).

## Clone from cloud, backup to local storage

You can restore from cloud storage but configure the new cluster to use a local Persistent Volume for its own backups. Replace the `backups.pgbackrest` section with a volume-based repo:

```yaml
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

The `dataSource.pgbackrest` section stays the same; only the new cluster's backup destination changes.

## GCS and Azure Blob Storage

For Google Cloud Storage or Azure Blob Storage, use the same structure but replace the `repo.s3` block with `repo.gcs` or `repo.azure` and the matching configuration. See [Google Cloud Storage](backups-storage-gcs.md) and [Microsoft Azure Blob Storage](backups-storage-azure.md) for examples. To get the values from the source cluster, follow the steps in [Get the backup settings from the source cluster](#get-the-backup-settings-from-the-source-cluster). The credentials file name in the Secret and the `repo<N>-*` options in the ConfigMap differ for each storage type. If the cluster doesn't become ready, troubleshoot it the same way as for [S3 storage](#clone-from-s3-storage).

## See also

* [Cluster clone with point-in-time recovery](backups-pitr-cluster-clone.md) to restore the clone to a specific moment.
* [Troubleshoot restore failures](debug-restore.md) if the new cluster stays in the `initializing` state.
