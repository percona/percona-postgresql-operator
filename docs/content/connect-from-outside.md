---
title: Connect from your laptop or CI
description: Reach a PostgreSQL cluster in Kubernetes from your laptop with a port-forward, or from CI and other networks through an exposed Service.
keywords: [port-forward, loadbalancer, nodeport, external access, psql, ci]
---

# Connect from your laptop or CI

Applications in the Kubernetes cluster connect through a Service. To reach the database from your laptop, a CI job or another network, either forward a port for a short session or use a Service that your platform team exposes.

## Before you start

* A running cluster and a user Secret. See [Get credentials for your app](app-credentials.md).
* `kubectl` access to the cluster's namespace.
* A PostgreSQL client, such as `psql`, on your machine.

## Option 1: Port-forward (local development)

Use a port-forward for a short session from your own machine. It needs no change to the cluster and goes through your `kubectl` access.

1. Forward a local port to the pgBouncer Service:

    ```bash
    kubectl port-forward svc/cluster1-pgbouncer 5432:5432 -n <namespace>
    ```

    Keep this command running. If it exits, for example after a failed connection, start it again.

2. In another terminal, get the password and connect:

    ```bash
    PGPASSWORD=$(kubectl get secret cluster1-pguser-cluster1 -n <namespace> \
      -o jsonpath='{.data.password}' | base64 --decode) \
    psql "host=localhost port=5432 user=cluster1 dbname=cluster1 sslmode=require"
    ```

`sslmode=require` encrypts the connection but doesn't check the server certificate. `sslmode=verify-full` fails, because `localhost` isn't one of the names in the certificate. To check the certificate authority without the host name, use `sslmode=verify-ca sslrootcert=<path-to-ca.crt>`, with the `root.crt` key of the `cluster1-cluster-ca-cert` Secret saved to a file.

## Option 2: Connect through an exposed Service (CI and other networks)

When a CI system or another network needs steady access, the cluster's pgBouncer Service must be reachable from outside Kubernetes, as a LoadBalancer or a NodePort Service. Exposing it changes the cluster's Custom Resource, so usually your platform team does it. Ask them for:

* The **external address** and port of the pgBouncer Service.
* Access from **your networks only**, such as your CI runners or office network. With a LoadBalancer, they set this with `loadBalancerSourceRanges`.

If you run the cluster yourself, see [Expose the cluster](expose.md).

Then connect with the user's credentials and `sslmode=require`:

```bash
psql "host=<external-address> port=5432 user=cluster1 dbname=cluster1 sslmode=require"
```

A new load balancer can take a few minutes to accept connections after its external address appears.

The external address isn't in the certificates the Operator generates, so `sslmode=verify-full` fails with them. `sslmode=verify-ca` checks the certificate authority without the host name. To verify the host name too, the platform team can [provide certificates](tls-manual.md) that include the external name.

## Summary

| Option | Good for | Who sets it up | Certificate check |
|---|---|---|---|
| Port-forward | Your own short sessions | You, with `kubectl` | `verify-ca` at most |
| Exposed Service | CI, other networks, steady access | The platform team | `verify-ca`, or `verify-full` with certificates that include the external name |

## Next steps

You can reach the cluster from where you work. See how to connect from application code.

[Connection examples :material-arrow-right:](connection-examples.md){.md-button}

## See also

* [Expose the cluster](expose.md) for all Service types and the replicas
* [Troubleshoot connection issues](troubleshoot-connection.md) for refused connections and TLS errors
