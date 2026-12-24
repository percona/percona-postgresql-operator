# Fail over to the standby cluster

Promote the standby cluster when the Main site is lost, for example after an outage of its Kubernetes cluster or region. After the promotion, the standby cluster starts accepting writes and it starts to push write-ahead logs (WAL) to the pgBackRest repository.

Before you promote, make sure that the Main site can't accept writes. A Main site that you can't reach isn't necessarily down: the network can be split, or the site can come back after the promotion. Then both clusters run as primary and accept writes. This is a [split brain](#split-brain). To avoid it, shut down or delete the Main cluster before you promote the standby cluster.

## Before you start

* A standby cluster at the DR site. The examples use the `main` cluster and the `dr` cluster from the setup guides, such as [Deploy a streaming standby cluster](standby-streaming.md).
* Confirmation that the Main site can't accept writes: its cluster is shut down or deleted, or its site is gone.
* The namespaces of both clusters in environment variables, so that you can run the commands as they are:

    ```bash
    export MAIN_NAMESPACE=main-pg
    export DR_NAMESPACE=dr-pg
    ```

## Prepare the user passwords

Before you promote, make sure that the DR site has the user passwords and the pgBouncer password of the Main site. Otherwise, applications and pgBouncer can't log in to the new primary. If you didn't copy them when you deployed the standby, follow [Prepare the DR site for promotion](standby-prepare.md) now.

### Copy the pgBouncer password

Copy the pgBouncer password and its verifier together. See [Copy the pgBouncer password](standby-prepare.md#copy-the-pgbouncer-password).

## Promote the standby

Once the Main site can't accept writes, set `standby.enabled` to `false` in the Custom Resource of the DR cluster, for example:

```bash
kubectl patch pg dr -n "${DR_NAMESPACE}" --type=merge \
  -p '{"spec":{"standby":{"enabled":false}}}'
```

You can leave the other `standby` options, such as `host` and `repoName`, in the Custom Resource. The Operator ignores them when `standby.enabled` is `false`. They apply again if you set `enabled` back to `true`.

The cluster status is `ready` before and during the promotion, so don't use it as a signal. About 10 seconds after the promotion, the Operator applies the user passwords from the DR Secrets. Applications that connect through pgBouncer can fail to log in for up to 30 seconds.

The Operator doesn't run scheduled backups while the cluster is a standby, and starts them after the promotion.

If both sites are healthy and you want to exchange their roles, follow [Swap roles between the Main and DR sites](standby-switchover.md) instead. A planned swap loses no data.

## Verify

1. Get the primary Pod of the DR cluster and check that it accepts writes. The command returns `f`:

    ```bash
    DR_PRIMARY=$(kubectl get pod -n "${DR_NAMESPACE}" \
      -l postgres-operator.crunchydata.com/cluster=dr,postgres-operator.crunchydata.com/role=primary \
      -o jsonpath='{.items[0].metadata.name}')

    kubectl exec -n "${DR_NAMESPACE}" "${DR_PRIMARY}" -c database -- \
      psql -t -A -c "SELECT pg_is_in_recovery();"
    ```

2. Switch your applications to the DR site.

## Split brain

Split brain means that both clusters run as primary and accept writes. It happens when you promote the standby while the Main site is still running, or when the old primary comes back after you promoted the standby.

The Operator doesn't detect it. Both clusters stay `ready` and no condition or event is set. If the standby uses the same pgBackRest repository as the Main site, archiving also reports no failures, because both clusters successfully push WAL to the same repository on diverging timelines.

### Detect split brain

Run these checks on both sites. First, get the primary Pod of each cluster:

```bash
MAIN_PRIMARY=$(kubectl get pod -n "${MAIN_NAMESPACE}" \
  -l postgres-operator.crunchydata.com/cluster=main,postgres-operator.crunchydata.com/role=primary \
  -o jsonpath='{.items[0].metadata.name}')

DR_PRIMARY=$(kubectl get pod -n "${DR_NAMESPACE}" \
  -l postgres-operator.crunchydata.com/cluster=dr,postgres-operator.crunchydata.com/role=primary \
  -o jsonpath='{.items[0].metadata.name}')
```

1. Check that no more than one cluster is writable. In a split brain, `pg_is_in_recovery()` returns `f` on both:

    ```bash
    kubectl exec -n "${MAIN_NAMESPACE}" "${MAIN_PRIMARY}" -c database -- \
      psql -t -A -c "SELECT pg_is_in_recovery();"

    kubectl exec -n "${DR_NAMESPACE}" "${DR_PRIMARY}" -c database -- \
      psql -t -A -c "SELECT pg_is_in_recovery();"
    ```

2. Check the Patroni state. In a split brain, each site lists its own `Leader`. The `TL` (timeline) column usually differs, but both sites can also stay on the same timeline:

    ```bash
    kubectl exec -n "${MAIN_NAMESPACE}" "${MAIN_PRIMARY}" -c database -- patronictl list

    kubectl exec -n "${DR_NAMESPACE}" "${DR_PRIMARY}" -c database -- patronictl list
    ```

3. For a repo-based standby and for a streaming standby with a repository, both sites may use the same pgBackRest repository. In this case, check whether the old primary still writes WAL to it. Use this check when you can't reach the Main site. `pgbackrest info` isn't enough. After a promotion, it lists the backup that the Operator takes after the promotion, whether the old primary still runs or not, and it doesn't show which site wrote the WAL. First, list the WAL directories. The output has one directory for each PostgreSQL version, for example `18-1`:

    ```bash
    kubectl exec -n "${DR_NAMESPACE}" "${DR_PRIMARY}" -c database -- \
      pgbackrest --stanza=db repo-ls archive/db
    ```

    Then list the WAL files of the timeline that the Main site was on, twice, a minute apart. The first 8 characters of the directory name are the timeline, so `0000000100000000` is timeline 1:

    ```bash
    kubectl exec -n "${DR_NAMESPACE}" "${DR_PRIMARY}" -c database -- \
      pgbackrest --stanza=db repo-ls archive/db/<version-directory>/0000000100000000
    ```

    If new files appear on that timeline after the promotion, the old primary still writes. The absence of new files doesn't prove that the Main site is down, because an idle primary may not archive new WAL. If both sites stay on the same timeline, new files can come from either site, and this check can't tell them apart. This check doesn't apply to a streaming standby without a repository.

Checks 1 and 2 are the reliable ones when you can reach both sites. The cluster status from `kubectl get pg` and the `pg_stat_archiver` view don't show a split brain.

### Recover from split brain

The recovery steps depend on the type of your [standby cluster](standby.md#choose-a-standby-type):

* For a repo-based standby and for a streaming standby with a repository, both sites share the pgBackRest repository. Follow [Recover a repo-based standby or a streaming standby with a repository](#recover-a-repo-based-standby-or-a-streaming-standby-with-a-repository).
* For a streaming standby without a repository, follow [Recover a streaming standby without a repository](#recover-a-streaming-standby-without-a-repository).

In both cases, you choose the cluster that keeps being the Main site, stop the writes to the other cluster, and rebuild the other cluster as a standby of the kept one.

The examples keep the `main` cluster and rebuild the `dr` cluster. If you keep the DR cluster, exchange the cluster names and the namespace variables. Get the primary Pod of each cluster first, as in [Detect split brain](#detect-split-brain).

#### Recover a repo-based standby or a streaming standby with a repository

Taking a new full backup from one cluster isn't enough. The repository keeps the history and the WAL of the other timeline, so every restore and every new standby that uses the latest backup tries to follow the wrong timeline and fails.

To recover, move the cluster that you keep to a new repository path, create a full backup there, and recreate the other cluster with that path. The old repository path stays untouched, so you keep its history.

1. Stop the application writes to the other cluster, and export the rows that it accepted after the split. The writes that the kept cluster doesn't have are the rows that were written after you promoted the standby cluster. Select them with a column that records the time or the order of the writes. The example exports one table to a file on your computer:

    ```bash
    kubectl exec -n "${DR_NAMESPACE}" "${DR_PRIMARY}" -c database -- \
      psql -d <database-name> -c "COPY (SELECT <columns> FROM <table-name> WHERE created_at >= '<promotion-time>') TO STDOUT WITH CSV HEADER" \
      > <table-name>.csv
    ```

    Repeat the command for each table that has new rows. Then pause the other cluster, so that it stops accepting writes:

    ```bash
    kubectl patch pg dr -n "${DR_NAMESPACE}" --type=merge \
      -p '{"spec":{"pause":true}}'
    ```

    You can delete the cluster instead. In this case, only its PVCs are left to delete.

2. Set a new, unused repository path on the kept cluster:

    ```bash
    kubectl patch pg main -n "${MAIN_NAMESPACE}" --type=merge \
      -p '{"spec":{"backups":{"pgbackrest":{"global":{"repo1-path":"/pgbackrest/main-new"}}}}}'
    ```

3. Wait until the Pod of the kept cluster uses the new path. The new path reaches the Pod with a delay of up to about a minute. Run this command until the status changes to `missing stanza path`:

    ```bash
    kubectl exec -n "${MAIN_NAMESPACE}" "${MAIN_PRIMARY}" -c database -- \
      pgbackrest --stanza=db info
    ```

    ??? example "Sample output"

        ```{.text .no-copy}
        stanza: db
            status: error (missing stanza path)
        ```

    If you run `stanza-create` before the status changes, it reports success for the old path and doesn't create the stanza in the new one.

4. Create the pgBackRest stanza in the new path right away. The Operator doesn't do it when you change `repo1-path`:

    ```bash
    kubectl exec -n "${MAIN_NAMESPACE}" "${MAIN_PRIMARY}" -c database -- \
      pgbackrest --stanza=db stanza-create
    ```

    !!! warning

        Until the stanza exists in the new path, archive-push fails and the WAL segments are not stored in any repository. Create the stanza immediately.

        Starting with Operator 3.1.2, or on earlier versions with `trackLatestRestorableTime` disabled, PostgreSQL keeps those segments and retries the push. Watch the data volume: WAL accumulates until archiving succeeds.

        On Operator 3.1.1 and earlier with `trackLatestRestorableTime` enabled, which is the default, PostgreSQL reports every WAL segment as archived even though the segments are not stored. A failure of the kept cluster in this time leaves you without those WAL files.

5. Push the current timeline history file of the kept cluster to the new path. The new path doesn't have it yet, and a standby that restores from this path needs it to follow the timeline of the kept cluster. Get the timeline number from the `TL` column of `patronictl list`. The history file name has eight digits, for example `00000002.history` for timeline 2. Replace `<version>` with your PostgreSQL major version:

    ```bash
    kubectl exec -n "${MAIN_NAMESPACE}" "${MAIN_PRIMARY}" -c database -- \
      pgbackrest --stanza=db --no-archive-async archive-push /pgdata/pg<version>/pg_wal/<history-file>
    ```

    If the kept cluster is on timeline 1, it has no history file. Skip this step.

6. Create a full backup in the new path. Save this manifest as `deploy/backup.yaml`:

    ```yaml
    apiVersion: pgv2.percona.com/v2
    kind: PerconaPGBackup
    metadata:
      name: after-split-brain
    spec:
      pgCluster: main
      repoName: repo1
      options:
        - --type=full
    ```

    Apply the manifest and wait for the backup to complete:

    ```bash
    kubectl apply -f deploy/backup.yaml -n "${MAIN_NAMESPACE}"

    kubectl wait perconapgbackup/after-split-brain -n "${MAIN_NAMESPACE}" \
      --for=jsonpath='{.status.state}'=Succeeded \
      --timeout=600s
    ```

7. Delete the other cluster and its PVCs, then create it again with the same `repo1-path` as the kept cluster:

    ```bash
    kubectl delete pg dr -n "${DR_NAMESPACE}"

    kubectl delete pvc -n "${DR_NAMESPACE}" \
      -l postgres-operator.crunchydata.com/cluster=dr
    ```

    Apply the manifest of the cluster again with the new path. Keep the other options of your standby, such as `repoName`. For a streaming standby with a repository, also keep `host` and `port`, and point `host` to the `-ha` Service of the kept cluster:

    ```yaml
    spec:
      backups:
        pgbackrest:
          global:
            repo1-path: /pgbackrest/main-new
      standby:
        enabled: true
        repoName: repo1
    ```

    The Operator restores the data from the new path as a standby of the kept cluster. The user and pgBouncer Secrets stay in the namespace, so the passwords don't change. Check that every member is on the timeline of the kept cluster. Get a Pod of the rebuilt cluster, then run:

    ```bash
    kubectl exec -n "${DR_NAMESPACE}" <dr-pod-name> -c database -- patronictl list
    ```

8. Import the exported rows into the kept cluster:

    ```bash
    kubectl exec -i -n "${MAIN_NAMESPACE}" "${MAIN_PRIMARY}" -c database -- \
      psql -d <database-name> -c "COPY <table-name> (<columns>) FROM STDIN WITH CSV HEADER" \
      < <table-name>.csv
    ```

    Both clusters kept counting from the same sequence values, so the exported rows can have the same primary keys as existing rows. Leave the primary key column out of `<columns>` in both the export and the import, so that the kept cluster assigns new keys.

9. Keep the old repository path as long as you need its history for point-in-time recovery or for an investigation. Then delete it from your storage.

Removing the other timeline's files from the repository by hand also works, but it needs several manual deletions in the repository. A mistake destroys the history of the cluster that you keep, so this guide doesn't cover it.


#### Recover a streaming standby without a repository

Delete the cluster that you don't keep, together with its volumes, and create it again as a streaming standby of the kept cluster. A streaming standby without a repository can't restore from a backup, so deleting only its PVCs and Pods doesn't work. The new Pod waits forever with `waiting for standby_leader to bootstrap`.

1. Choose the cluster to keep. Stop the application writes to the other cluster, and export the rows that it accepted after the split.

    The other cluster loses these writes, because you delete its volumes in the next step. The writes that the kept cluster doesn't have are the rows that were written after you promoted the standby cluster. The cluster is still writable, so you can read its tables right away. Select the rows with a column that records the time or the order of the writes. The example exports one table to a file on your computer:

    ```bash
    kubectl exec -n "${DR_NAMESPACE}" "${DR_PRIMARY}" -c database -- \
      psql -d <database-name> -c "COPY (SELECT <columns> FROM <table-name> WHERE created_at >= '<promotion-time>') TO STDOUT WITH CSV HEADER" \
      > <table-name>.csv
    ```

    Repeat the command for each table that has new rows.

2. Delete the other cluster and its PVCs:

    ```bash
    kubectl delete pg dr -n "${DR_NAMESPACE}"

    kubectl delete pvc -n "${DR_NAMESPACE}" \
      -l postgres-operator.crunchydata.com/cluster=dr
    ```

3. Create the cluster again as a streaming standby of the kept cluster. Set `standby.host` to the `-ha` Service of the kept cluster and `standby.port` to `5432`:

    ```yaml
    spec:
      standby:
        enabled: true
        host: main-ha.main-pg.svc
        port: 5432
    ```

    The deletion keeps the user Secrets, the pgBouncer Secret and your TLS Secrets, so the new standby uses them again. If you deleted them, create the TLS Secrets again before you apply the manifest, as in [Configure the DR site](standby-streaming.md#configure-the-dr-site). Without them, the cluster doesn't start. Then copy the user and pgBouncer passwords from the kept cluster again, as in [Prepare the DR site for promotion](standby-prepare.md). Otherwise, pgBouncer on the new standby can't log in to PostgreSQL after a promotion.

4. Check that the new standby is on the timeline of the kept cluster. Get a Pod of the rebuilt cluster, then run:

    ```bash
    kubectl exec -n "${DR_NAMESPACE}" <dr-pod-name> -c database -- patronictl list
    ```

    The member shows as `Standby Leader` in the `streaming` state, and the `TL` column has the same value as the kept cluster.

## Automate the failover

The Operator doesn't fail over between sites. Automating it is up to you, and it shortens the time until the DR site takes over, your recovery time objective (RTO). Two parts need a decision:

* **Detect that the Main site failed.** Monitor both sites from a third site. Then you can tell a failed Main site from a network split between the sites, and avoid a [split brain](#split-brain).
* **Switch application traffic to the DR site.** How depends on your network and applications. Common options are a global load balancer from your cloud or vendor, Multi-Cluster Services, which most public clouds offer, and federation or other multi-cluster tools.

## See also

* [Prepare the DR site for promotion](standby-prepare.md) to make sure applications can log in after the next promotion.
* [Disaster recovery](standby.md) for the standby types and the limits of the Operator.
