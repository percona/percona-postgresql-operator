---
title: Connect your application
description: Get a ready-made PostgreSQL connection string from the user Secret, check it, and pass it with certificate verification to an application in Kubernetes.
keywords: [connection string, uri, pgbouncer, secret, application, tls]
---

# Connect your application

Your application gets its connection string from the user's Secret, instead of building it by hand. This page shows how to choose an endpoint, get the connection string, check it and pass it to an application that runs in the same Kubernetes cluster.

## Before you start

* A running cluster. See [Get a cluster](get-a-cluster.md).
* The cluster name and namespace. The examples use `cluster1` and `<namespace>`. Replace the `<namespace>` placeholder with your namespace value in the following commands.
* A database user for your application and its Secret. See [Get credentials for your app](app-credentials.md). The examples use the default user that the Operator creates, `cluster1`, with the `cluster1-pguser-cluster1` Secret. Replace them with your application's user and Secret.

## Choose an endpoint

| Endpoint | Secret key | Use it for |
|---|---|---|
| pgBouncer, the default | `pgbouncer-uri` | Most applications. pgBouncer pools connections and sends them to the current primary |
| The primary, directly | `uri` | Applications that rely on session state, such as prepared statements, `LISTEN` or `SET`, when the cluster runs pgBouncer in `transaction` pool mode. In the default `session` mode, pgBouncer keeps session state, so you don't need this |
| The replicas | No key. See [Connect to the replicas](#connect-to-the-replicas) | Read-only queries that you want to keep off the primary |

The `pgbouncer-*` keys exist only when pgBouncer is enabled in the cluster, which it is by default. For all keys in the Secret, see [Get credentials for your app](app-credentials.md#what-the-secret-contains).

## Get the connection string

Read the connection string for the endpoint from the user's Secret. For pgBouncer:

```bash
kubectl get secret cluster1-pguser-cluster1 -n <namespace> \
  -o jsonpath='{.data.pgbouncer-uri}' | base64 --decode && echo
```

For the primary, use `{.data.uri}`. For JDBC drivers, use `{.data.pgbouncer-jdbc-uri}` or `{.data.jdbc-uri}`.

??? example "Sample output"

    ```text
    postgresql://cluster1:<password>@cluster1-pgbouncer.<namespace>.svc:5432/cluster1
    ```

The host in the string is the full Service name, `<service>.<namespace>.svc`, so it works from any namespace in the Kubernetes cluster.

## Verify the connection string

Run a temporary PostgreSQL client Pod and connect with the string:

```bash
PGBOUNCER_URI=$(kubectl get secret cluster1-pguser-cluster1 -n <namespace> \
  -o jsonpath='{.data.pgbouncer-uri}' | base64 --decode)
kubectl run -i --rm --tty pg-client -n <namespace> \
  --image=percona/percona-distribution-postgresql:{{postgresrecommended}} \
  --restart=Never -- psql "$PGBOUNCER_URI" -c '\conninfo'
```

The output names the user, the database and the host, and shows that the connection uses SSL.

## Connect over TLS

The cluster accepts only encrypted connections from applications. pgBouncer requires TLS from its clients, and PostgreSQL accepts password logins only over TLS. Most PostgreSQL drivers use TLS when the server offers it, so the connection string works as it is.

To also make sure that your application talks to the real server, have it verify the server certificate. It needs two things:

* **The certificate authority.** With the certificates that the Operator generates, it's the `root.crt` key of the `cluster1-cluster-ca-cert` Secret. If the cluster uses cert-manager or your own certificates, ask your platform team for the certificate authority.
* **`sslmode=verify-full`.** It checks that the host name in the connection string is in the server certificate. The Service names in the Secret's connection strings are. `localhost` and load balancer addresses aren't, unless the platform team [provides certificates](tls-manual.md) that include them.

The Deployment in the next section sets up both.

## Use the connection string in your application

Pass the connection string to your application from the Secret, so it never appears in your manifests or code. This Deployment:

* sets `DATABASE_URL` from the `pgbouncer-uri` key of the user's Secret;
* mounts the certificate authority from the `root.crt` key at `/etc/pg-ca/ca.crt`;
* sets `PGSSLMODE` and `PGSSLROOTCERT`, the standard PostgreSQL client variables for certificate verification. Most drivers that use `libpq`, and drivers such as pgx, read them. See [Connection examples](connection-examples.md) for Node.js, Python and Go.

```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: myapp
  namespace: <namespace>
spec:
  replicas: 1
  selector:
    matchLabels:
      app: myapp
  template:
    metadata:
      labels:
        app: myapp
    spec:
      containers:
        - name: myapp
          image: <your-app-image>
          env:
            - name: DATABASE_URL
              valueFrom:
                secretKeyRef:
                  name: cluster1-pguser-cluster1
                  key: pgbouncer-uri
            - name: PGSSLMODE
              value: verify-full
            - name: PGSSLROOTCERT
              value: /etc/pg-ca/ca.crt
          volumeMounts:
            - name: pg-ca
              mountPath: /etc/pg-ca
              readOnly: true
      volumes:
        - name: pg-ca
          secret:
            secretName: cluster1-cluster-ca-cert
            items:
              - key: root.crt
                path: ca.crt
```

A Pod can read a Secret only from its own namespace. If your application runs in another namespace, copy the values into a Secret there, or run the application in the cluster's namespace. A copied Secret doesn't follow password changes.

## Connect to the replicas

The Secret has no connection string for the replicas. Build it from the same Secret:

* **User and password:** the `user` and `password` keys.
* **Host:** `cluster1-replicas.<namespace>.svc`.
* **Port:** the `port` key, `5432` by default.
* **Database:** the `dbname` key.

The replicas Service connects to PostgreSQL directly, not through pgBouncer, and requires TLS like the primary. To send reads to the replicas through pgBouncer instead, the platform team can [set up separate read and write pools](expose.md#configure-separate-read-and-write-pools).

## What your application sees during a failover

When the primary fails, Patroni promotes a replica. Writes are unavailable until then. If the primary disappears without stepping down, the replicas first wait for its leader lock to expire, 30 seconds by default. See [How failover works](ha-topology.md#how-failover-works).

Prepare your application for it:

* **Retry on connection errors** with a backoff that outlasts the leader lock, so a failover doesn't turn into failed requests.
* **Set a query or statement timeout on the client.** If the primary's node loses power or the network, a client connected through pgBouncer gets no error at all: pgBouncer waits on its dead server connection. Without a client timeout, the application hangs until the network comes back.
* **Expect open connections to close.** A connection that was open during a switchover gets errors such as `terminating connection due to administrator command` or `server conn crashed?`. Reconnect and retry.

For all failure types and what data can be lost, see [Failover and recovery](debug-failover.md).

## Troubleshooting

If the application can't connect, see [Troubleshoot connection issues](troubleshoot-connection.md).

## Next steps

Your application connects from inside Kubernetes. To work with the database from your laptop or a CI job, reach the cluster from outside.

[Connect from your laptop or CI :material-arrow-right:](connect-from-outside.md){.md-button}

## See also

* [Connection examples](connection-examples.md) for Node.js, Python and Go
* [Services that clients connect to](architecture.md#services-that-clients-connect-to) for all the cluster's Services
