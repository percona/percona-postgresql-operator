# Deploy a repo-based standby cluster

A repo-based standby cluster gets the data and the write-ahead logs (WAL) of the Main site from a pgBackRest repository in object storage. Both sites reach the same repository, so the two clusters don't need a network path to each other. To compare it with the other standby types, see [Choose a standby type](standby.md#choose-a-standby-type).

![A repo-based standby: the Main site writes backups and WAL to object storage, and the DR site reads them](assets/images/dr1.svg)

The examples use the cluster `main` at the Main site and the cluster `dr` at the DR site, the same names as the [failover](standby-failover.md) and [role swap](standby-switchover.md) guides. The repository is in Google Cloud Storage (GCS). For other storage, see [Configure storage for backups](backups-storage.md).

## Before you start

* The Operator installed at both sites. See [Installation guidelines](System-Requirements.md#installation-guidelines).
* A bucket that both sites can reach, and the credentials for it.
* The namespaces of both clusters in environment variables. The commands on this page use them:

    ```bash
    export MAIN_NAMESPACE=main-pg
    export DR_NAMESPACE=dr-pg
    ```

    If the namespaces don't exist yet, create them. When the sites run in different Kubernetes clusters, run each command against its own cluster:

    ```bash
    kubectl create namespace $MAIN_NAMESPACE
    kubectl create namespace $DR_NAMESPACE
    ```

## Configure the Main site {.power-number}

1. Create the Secret with the storage credentials in the Main namespace, as [Google Cloud Storage](backups-storage-gcs.md) describes. The examples call it `main-pgbackrest-secrets`.

2. In the Custom Resource of the Main cluster, configure the repository in the `backups.pgbackrest` subsection:

    ```yaml
    metadata:
      name: main
    spec:
      backups:
        pgbackrest:
          configuration:
            - secret:
                name: main-pgbackrest-secrets
          repos:
          - name: repo1
            gcs:
              bucket: <YOUR_GCS_BUCKET>
    ```

3. Apply the Custom Resource:

    ```bash
    kubectl apply -f deploy/cr.yaml -n $MAIN_NAMESPACE
    ```

    ??? example "Expected output"

        ```{.text .no-copy}
        perconapgcluster.pgv2.percona.com/main created
        ```

4. Check that the Main site writes to the repository. The repository is ready when its line shows `stanzaCreated=true`, and the initial backup reaches `Succeeded`:

    ```bash
    kubectl get pg main -n $MAIN_NAMESPACE \
      -o jsonpath='{range .status.pgbackrest.repos[*]}{.name}{": stanzaCreated="}{.stanzaCreated}{"\n"}{end}'
    kubectl get pg-backup -n $MAIN_NAMESPACE
    ```

## Use the same repository path at both sites

The DR site reads the backups and WAL from the same bucket and the same path as the Main site. Without `repo1-path` in `backups.pgbackrest.global`, the Operator uses `/pgbackrest/repo1`. The examples on this page set no path at either site, so both use `/pgbackrest/repo1`.

If you use another repo name, change it in the following commands.

If your Main site sets a path, use the same path at the DR site. To check, read the effective path of the Main site:

```bash
kubectl get configmap main-pgbackrest-config -n $MAIN_NAMESPACE \
  -o jsonpath='{.data.pgbackrest_instance\.conf}' | grep repo1-path
```

Also use the same repository name at both sites. The name is part of the option names, such as `repo1-path` and the `repo1-` credentials in the Secret.

## Configure the DR site {.power-number}

1. Create a Secret with the same storage credentials in the DR namespace. The examples call it `dr-pgbackrest-secrets`.

2. In the Custom Resource of the DR cluster, configure the same repository and the `standby` subsection:

    ```yaml
    metadata:
      name: dr
    spec:
      backups:
        pgbackrest:
          configuration:
            - secret:
                name: dr-pgbackrest-secrets
          # Only if the Main site sets a path:
          # global:
          #   repo1-path: <the path of the Main site>
          repos:
          - name: repo1
            gcs:
              bucket: <YOUR_GCS_BUCKET>
      standby:
        enabled: true
        repoName: repo1
        # maxAcceptableLag: 64Mi
    ```

    * `standby.enabled: true` makes the cluster a standby.
    * `standby.repoName` is the repository that the standby reads from.
    * `standby.maxAcceptableLag` is optional. It turns on lag detection. For a repo-based standby, read the [known limitation](standby-lag.md#known-limitation-for-a-repo-based-standby-cluster) and [choose the threshold](standby-lag.md#choose-the-lag-threshold) first.

3. Apply the Custom Resource:

    ```bash
    kubectl apply -f deploy/cr.yaml -n $DR_NAMESPACE
    ```

    ??? example "Expected output"

        ```{.text .no-copy}
        perconapgcluster.pgv2.percona.com/dr created
        ```

4. Copy the user and pgBouncer passwords from the Main site to the DR site, so that applications and pgBouncer can log in after a promotion. Follow [Prepare the DR site for promotion](standby-prepare.md).

## Verify

1. Get the primary Pod of each cluster:

    ```bash
    DR_PRIMARY=$(kubectl get pod -n $DR_NAMESPACE \
      -l postgres-operator.crunchydata.com/cluster=dr,postgres-operator.crunchydata.com/role=primary \
      -o jsonpath='{.items[0].metadata.name}')
    MAIN_PRIMARY=$(kubectl get pod -n $MAIN_NAMESPACE \
      -l postgres-operator.crunchydata.com/cluster=main,postgres-operator.crunchydata.com/role=primary \
      -o jsonpath='{.items[0].metadata.name}')
    ```

2. Check the Patroni state of the DR cluster:

    ```bash
    kubectl exec -n $DR_NAMESPACE "$DR_PRIMARY" -c database -- patronictl list
    ```

    One member is the `Standby Leader` in the `in archive recovery` state.

3. Check that changes reach the DR site. Create a table at the Main site:

    ```bash
    kubectl exec -n $MAIN_NAMESPACE "$MAIN_PRIMARY" -c database -- \
      psql -c "CREATE TABLE dr_check (id int); INSERT INTO dr_check VALUES (1);"
    ```

    A repo-based standby gets the change when the WAL segment is archived, by default within 60 seconds. Then read the table at the DR site:

    ```bash
    kubectl exec -n $DR_NAMESPACE "$DR_PRIMARY" -c database -- \
      psql -c "SELECT * FROM dr_check;"
    ```

    When the row is there, drop the table at the Main site with `DROP TABLE dr_check;`.

## Troubleshooting

### The standby cluster doesn't start and the Operator reports `InvalidStandbyConfiguration`

**Symptom:** The cluster stays in the `initializing` state. `kubectl describe postgrescluster dr -n $DR_NAMESPACE` shows a warning event with the reason `InvalidStandbyConfiguration` and the message `spec.standby: Invalid value: "dr": Standby requires a host or repoName to be enabled`. `kubectl describe pg dr` doesn't show this event.

**Cause:** `standby.enabled` is `true`, but the Custom Resource sets neither `standby.repoName` nor `standby.host`.

**Fix:** Set `standby.repoName`, `standby.host`, or both, and apply the Custom Resource again.

For other failures, see [Troubleshooting](debug.md).

## Next steps

The standby follows the Main site. To get a signal when it falls behind, turn on lag detection:

[Monitor standby lag :material-arrow-right:](standby-lag.md){.md-button}

## See also

* [Fail over to the standby cluster](standby-failover.md) when the Main site is lost.
* [Swap roles between the Main and DR sites](standby-switchover.md) for a planned move. A repo-based Main site needs a rebuild after the swap.
