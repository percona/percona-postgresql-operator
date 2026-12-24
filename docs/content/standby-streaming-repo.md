---
title: Deploy a streaming standby cluster with a repository
description: Set up a PostgreSQL standby cluster that streams from the Main site and falls back to a shared pgBackRest repository when streaming falls behind.
keywords: [standby cluster, disaster recovery, streaming replication, pgbackrest, repository, fallback]
---

# Deploy a streaming standby cluster with a repository

This standby cluster combines the other two types. It streams the write-ahead logs (WAL) from the Main site's primary, and when streaming is interrupted or falls behind, it fetches the missing WAL from a pgBackRest repository that both sites share. Its first copy of the data also comes from the repository, so the initial sync doesn't run over the network between the sites.

Choose this type when you want the short data-loss window of streaming, but the standby must catch up on its own after a network outage between the sites. To compare it with the other types, see [Choose a standby type](standby.md#choose-a-standby-type).

The examples use the cluster `main` at the Main site and the cluster `dr` at the DR site, with the repository in Google Cloud Storage (GCS), the same as the [repo-based](standby-backup.md) and [streaming](standby-streaming.md) guides.

## Before you start

You need what both other types need:

* The Operator installed at both sites. See [Installation guidelines](System-Requirements.md#installation-guidelines).
* A bucket that both sites can reach, the credentials for it, and the same repository path at both sites. See [Use the same repository path at both sites](standby-backup.md#use-the-same-repository-path-at-both-sites).
* A network path from the DR site to port 5432 of the Main site's `main-ha` Service.
* TLS certificates for both sites, signed by the same certificate authority. See [Prepare the certificates](standby-streaming.md#prepare-the-certificates).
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

2. In the Custom Resource of the Main cluster, configure the repository. If the DR site runs in another Kubernetes cluster, also expose the `main-ha` Service. If you use one shared server certificate, reference it in `spec.secrets.customTLSSecret`:

    ```yaml
    metadata:
      name: main
    spec:
      # Only between Kubernetes clusters:
      # expose:
      #   type: LoadBalancer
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

## Configure the DR site {.power-number}

1. In the DR namespace, create a Secret with the same storage credentials, `dr-pgbackrest-secrets`, and the Secrets with the certificates, `dr-custom-cluster-cert` and `dr-custom-replication-cert`.

2. In the Custom Resource of the DR cluster, configure the repository, the certificates and the `standby` subsection with both `host` and `repoName`:

    ```yaml
    metadata:
      name: dr
    spec:
      secrets:
        customTLSSecret:
          name: dr-custom-cluster-cert
        customReplicationTLSSecret:
          name: dr-custom-replication-cert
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
        host: main-ha.main-pg.svc
        port: 5432
        repoName: repo1
        # maxAcceptableLag: 10Mi
    ```

    * `standby.host` and `standby.port` are the address of the Main site's `main-ha` Service. Between Kubernetes clusters, use the external address.
    * `standby.repoName` is the repository that the standby reads from when it doesn't get the WAL by streaming. The Operator also restores the first copy of the data from it.
    * `standby.maxAcceptableLag` is optional. It turns on [lag detection](standby-lag.md), which checks the streaming lag first and the repository lag when streaming isn't available.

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

    One member is the `Standby Leader` in the `streaming` state.

3. Check that the repository fallback is configured. The command shows a `pgbackrest` command with `archive-get` and `--repo=1`:

    ```bash
    kubectl exec -n $DR_NAMESPACE "$DR_PRIMARY" -c database -- \
      psql -t -A -c "SHOW restore_command;"
    ```

4. Check that changes reach the DR site. Create a table at the Main site, then read it at the DR site:

    ```bash
    kubectl exec -n $MAIN_NAMESPACE "$MAIN_PRIMARY" -c database -- \
      psql -c "CREATE TABLE dr_check (id int); INSERT INTO dr_check VALUES (1);"

    kubectl exec -n $DR_NAMESPACE "$DR_PRIMARY" -c database -- \
      psql -c "SELECT * FROM dr_check;"
    ```

    When the row is there, drop the table at the Main site with `DROP TABLE dr_check;`.

## Troubleshooting

### The standby cluster doesn't start and the Operator reports `InvalidStandbyConfiguration`

**Symptom:** The cluster stays in the `initializing` state. `kubectl describe postgrescluster dr -n $DR_NAMESPACE` shows a warning event with the reason `InvalidStandbyConfiguration` and the message `spec.standby: Invalid value: "dr": Standby requires a host or repoName to be enabled`. `kubectl describe pg dr` doesn't show this event.

**Cause:** `standby.enabled` is `true`, but the Custom Resource sets neither `standby.repoName` nor `standby.host`.

**Fix:** Set `standby.repoName`, `standby.host`, or both, and apply the Custom Resource again.

For certificate problems, see [Troubleshooting](standby-streaming.md#troubleshooting) in the streaming guide. For other failures, see [Troubleshooting](debug.md).

## Next steps

The standby follows the Main site. To get a signal when it falls behind, turn on lag detection:

[Monitor standby lag :material-arrow-right:](standby-lag.md){.md-button}

## See also

* [Fail over to the standby cluster](standby-failover.md) when the Main site is lost. The split-brain recovery for this type uses the shared repository.
* [Swap roles between the Main and DR sites](standby-switchover.md) for a planned move. The old Main site follows the new primary without a rebuild.
