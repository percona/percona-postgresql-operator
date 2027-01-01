# Deploy a streaming standby cluster

A streaming standby cluster receives the write-ahead logs (WAL) of the Main site by streaming replication from the Main site's primary. It stays only seconds behind under normal conditions, and after a [role swap](standby-switchover.md) the old Main site follows the new primary without a rebuild. To compare it with the other standby types, see [Choose a standby type](standby.md#choose-a-standby-type).

![A streaming standby: the DR site streams WAL from the primary of the Main site](assets/images/dr-stream.svg)

The examples use the cluster `main` at the Main site and the cluster `dr` at the DR site, the same names as the [failover](standby-failover.md) and [role swap](standby-switchover.md) guides.

## Before you start

* The Operator installed at both sites. See [Installation guidelines](System-Requirements.md#installation-guidelines).
* A network path from the DR site to port 5432 of the Main site's `main-ha` Service. In one Kubernetes cluster, the default `ClusterIP` Service works across namespaces. Between Kubernetes clusters, [expose](expose.md#exposing-the-cluster-without-pgbouncer) the Service, for example as a `LoadBalancer`.
* TLS certificates for both sites, signed by the same certificate authority (CA). See [Prepare the certificates](#prepare-the-certificates).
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

## Prepare the certificates

The DR cluster authenticates to the Main site as the default replication user `_crunchyrepl` with a client certificate. For this, the certificates of both sites must be signed by the same CA.

To ensure authentication, choose one of these options for the server certificate:

* **One shared server certificate.** Create one server certificate that contains the Service names of both sites, and use it on both clusters. Copy the Secrets with the certificates from the Main site to the DR namespace. Reissue the server certificate first, so that it contains the DR names, and apply it to the Main site too. This option needs the fewest certificates.
* **A server certificate for each site.** Create a separate server certificate for the DR site, with the names of the DR site only, and sign it with the same CA that signed the certificates of the Main site. The Main site keeps its server certificate.

Follow these rules when you generate the certificates:

1. Certificates for both Main and Standby clusters must be signed by the same CA. The replication user needs this to authenticate with the Main site, and the same CA lets each site trust the other after a [role swap](standby-switchover.md).
2. `customReplicationTLSSecret` must have a Common Name (CN) setting that matches `_crunchyrepl`, which is a default replication user.
3. The server certificate of each site must contain the names of its own `<cluster>-primary` and `<cluster>-replicas` Services, each as `<name>`, `<name>.<namespace>`, `<name>.<namespace>.svc` and `<name>.<namespace>.svc.cluster.local`. A shared certificate contains the names of both sites. pgBouncer checks the `<cluster>-primary` name of its own cluster. If the certificate has only the names of the Main site, pgBouncer on the DR site can't connect to PostgreSQL after a promotion, and its log shows `name 'dr-primary' not present in server certificate`.

You can find more about certificates in the [TLS doc](TLS.md).

## Configure the Main site {.power-number}

1. If the DR site runs in another Kubernetes cluster, expose the `main-ha` Service in the Custom Resource of the Main cluster, for example:

    ```yaml
    metadata:
      name: main
    spec:
      expose:
        type: LoadBalancer
    ```

2. If you use one shared server certificate, reference it in `spec.secrets.customTLSSecret` of the Main cluster too. When you set or change `customTLSSecret` or `customReplicationTLSSecret` on a running Main cluster, the Operator restarts its database Pods, so plan the change for a quiet time.

3. Apply the Custom Resource:

    ```bash
    kubectl apply -f deploy/cr.yaml -n $MAIN_NAMESPACE
    ```

    ??? example "Expected output"

        ```{.text .no-copy}
        perconapgcluster.pgv2.percona.com/main created
        ```

4. Get the address of the `main-ha` Service. The DR site connects to it:

    ```bash
    kubectl get svc main-ha -n $MAIN_NAMESPACE
    ```

## Configure the DR site {.power-number}

1. Create the Secrets with the certificates in the DR namespace. The examples call them `dr-custom-cluster-cert` and `dr-custom-replication-cert`. Don't use the names `<cluster-name>-cluster-cert` and `<cluster-name>-replication-cert`: the Operator uses them for the certificates it generates, and keeps those Secrets after a cluster is deleted.

2. In the Custom Resource of the DR cluster, reference the Secrets and configure the `standby` subsection:

    ```yaml
    metadata:
      name: dr
    spec:
      secrets:
        customTLSSecret:
          name: dr-custom-cluster-cert
        customReplicationTLSSecret:
          name: dr-custom-replication-cert
      standby:
        enabled: true
        host: main-ha.main-pg.svc
        port: 5432
        # maxAcceptableLag: 10Mi
    ```

    * `standby.enabled: true` makes the cluster a standby.
    * `standby.host` is the address of the Main site's `main-ha` Service. The example uses its name in the `main-pg` namespace of the same Kubernetes cluster. Between Kubernetes clusters, use the external address.
    * `standby.maxAcceptableLag` is optional. It turns on [lag detection](standby-lag.md).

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

3. Check that changes reach the DR site. Create a table at the Main site, then read it at the DR site:

    ```bash
    kubectl exec -n $MAIN_NAMESPACE "$MAIN_PRIMARY" -c database -- \
      psql -c "CREATE TABLE dr_check (id int); INSERT INTO dr_check VALUES (1);"

    kubectl exec -n $DR_NAMESPACE "$DR_PRIMARY" -c database -- \
      psql -c "SELECT * FROM dr_check;"
    ```

    When the row is there, drop the table at the Main site with `DROP TABLE dr_check;`.

    Applications can also connect to the standby through pgBouncer, about a minute after you [copy the pgBouncer password](standby-prepare.md#copy-the-pgbouncer-password). The connections are read-only until you promote the cluster.

## Troubleshooting

### The standby cluster doesn't start and the Operator reports `InvalidStandbyConfiguration`

**Symptom:** The cluster stays in the `initializing` state. `kubectl describe postgrescluster dr -n $DR_NAMESPACE` shows a warning event with the reason `InvalidStandbyConfiguration` and the message `spec.standby: Invalid value: "dr": Standby requires a host or repoName to be enabled`. `kubectl describe pg dr` doesn't show this event.

**Cause:** `standby.enabled` is `true`, but the Custom Resource sets neither `standby.repoName` nor `standby.host`.

**Fix:** Set `standby.repoName`, `standby.host`, or both, and apply the Custom Resource again.

### pgBouncer can't connect to PostgreSQL after a promotion

**Symptom:** After you promote the DR cluster, the pgBouncer log shows `name 'dr-primary' not present in server certificate`.

**Cause:** The server certificate of the DR site has only the names of the Main site. pgBouncer checks the `<cluster>-primary` name of its own cluster.

**Fix:** Reissue the server certificate with the names of the DR site, as [Prepare the certificates](#prepare-the-certificates) describes, and update the Secret.

For other failures, see [Troubleshooting](debug.md).

## Next steps

The standby follows the Main site. To get a signal when it falls behind, turn on lag detection:

[Monitor standby lag :material-arrow-right:](standby-lag.md){.md-button}

## See also

* [Fail over to the standby cluster](standby-failover.md) when the Main site is lost.
* [Swap roles between the Main and DR sites](standby-switchover.md) for a planned move. With certificates from the same CA, the old Main site follows the new primary without a rebuild.
