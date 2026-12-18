---
title: Troubleshoot connection issues
description: Find the error your application or psql shows when it can't connect to PostgreSQL managed by the Operator, its cause and the fix.
keywords: [connection refused, authentication failed, pg_hba, ssl, tls, troubleshooting]
---

# Troubleshoot connection issues

Find the error your application or `psql` shows. Each entry says which side to fix, your application or the cluster, why it happens and how to fix it.

## Before you start

Check that the cluster is ready and get the names of its Services:

```bash
kubectl get pg cluster1 -n <namespace>
kubectl get svc -n <namespace>
```

If the cluster isn't `ready`, connection errors are a symptom. Start with [Initial troubleshooting](debug.md).

## Connection refused or timed out

**Symptom:** `Connection refused` or `timeout expired`. On some platforms, a wrong port on a Service times out instead of being refused.

**Which side to fix:** usually the application: the host or port is wrong. Sometimes the cluster or the network.

**Find the cause:**

1. Compare the host and port your application uses with the Secret:

    ```bash
    kubectl get secret cluster1-pguser-cluster1 -n <namespace> \
      -o jsonpath='{.data.pgbouncer-host}' | base64 --decode && echo
    ```

    If they differ, the cause is a wrong connection string. Fix: use the connection string from the Secret, as in [Connect your application](connect-from-app.md#get-the-connection-string).

2. If the host is right, check that the Service has endpoints:

    ```bash
    kubectl get endpointslices -n <namespace> -l kubernetes.io/service-name=cluster1-pgbouncer
    ```

    If the endpoints are empty, the cause is that no Pod behind the Service is ready. Fix: see [Initial troubleshooting](debug.md).

3. If the Service has endpoints, the cause is the network between your application and the cluster, such as a NetworkPolicy or a firewall. Fix: allow traffic from your application to the Service port. From outside Kubernetes, see [Connect from your laptop or CI](connect-from-outside.md).

## Could not translate host name

**Symptom:** `could not translate host name "<name>" to address`.

**Which side to fix:** the application.

**Cause:** the application uses a short Service name, such as `cluster1-pgbouncer`, from another namespace. A short name resolves only inside its own namespace.

**Fix:**

1. Use the full name from the Secret, such as `cluster1-pgbouncer.<namespace>.svc`.
2. If your Kubernetes cluster doesn't use the `cluster.local` domain, [set the DNS suffix](dns-suffix.md).

## Password authentication failed

**Symptom:** `SASL authentication failed` through pgBouncer, or `password authentication failed for user "<user>"` when you connect to PostgreSQL directly.

If the error has two lines, the second comes from the client retrying without TLS. Fix the first one.

**Which side to fix:** the application.

**Cause:** the application uses a password that isn't the current one. Most often, the password changed in the Secret, and the application still has the old one in its environment.

**Fix:**

1. Check that the application reads the Secret of the right user: `<cluster-name>-pguser-<user-name>`.
2. Restart the application Pods so they read the current password:

    ```bash
    kubectl rollout restart deployment/<app> -n <namespace>
    ```

## No pg_hba.conf entry, no encryption

**Symptom:** `no pg_hba.conf entry for host "<address>", user "<user>", database "<database>", no encryption`.

If the error has two lines, the second comes from the client retrying without TLS. Fix the first one.

**Which side to fix:** the application.

**Cause:** the application connects to PostgreSQL directly without TLS. PostgreSQL accepts password logins only over TLS.

**Fix:** remove `sslmode=disable` from the connection string, or set `sslmode=require` or stricter. See [Connect over TLS](connect-from-app.md#connect-over-tls).

## pgBouncer requires SSL

**Symptom:** the connection through pgBouncer fails with `SSL required`.

If the error has two lines, the second comes from the client retrying without TLS. Fix the first one.

**Which side to fix:** the application.

**Cause:** the application connects to pgBouncer without TLS. pgBouncer accepts only encrypted client connections.

**Fix:** remove `sslmode=disable` from the connection string, or set `sslmode=require` or stricter.

## Server certificate doesn't match the host name

**Symptom:** `server certificate for "<name>" (and <N> other names) does not match host name "<host>"`, or `certificate verify failed`. Drivers can word it differently, for example `certificate signed by unknown authority` or `self-signed certificate in certificate chain`.

**Which side to fix:** the application, or the cluster certificates.

**Find the cause:**

* If the host is `localhost` or an external address, the cause is that the name isn't in the server certificate. Fix: use `sslmode=verify-ca` for these connections, or [provide certificates](tls-manual.md) that include the name.
* If the host is a Service name, the cause is the wrong certificate authority. Fix: use the `root.crt` key of the `<cluster-name>-cluster-ca-cert` Secret, or your own certificate authority if you use cert-manager or custom certificates.

## Application Pod stuck in CreateContainerConfigError

**Symptom:** the application Pod doesn't start. `kubectl describe pod` shows `CreateContainerConfigError` and `secret "<name>" not found`.

**Which side to fix:** the application.

**Cause:** the Secret is in another namespace, or its name is wrong. A Pod reads Secrets only from its own namespace.

**Fix:** check the Secret name with `kubectl get secrets -n <namespace> | grep pguser`. If the application runs in another namespace, copy the values into a Secret there.

## Connection closed during a switchover or failover

**Symptom:** a connection that was open when the primary changed fails with `terminating connection due to administrator command`, `server conn crashed?` or `connection to server was lost`.

**Which side to fix:** the application.

**Cause:** the old primary closes its connections when it steps down. Connections through pgBouncer are closed too.

**Fix:** reconnect and retry. New connections reach the new primary. See [What your application sees during a failover](connect-from-app.md#what-your-application-sees-during-a-failover).

## Writes fail after a failover through pgBouncer

**Symptom:** after a failover or a switchover under client traffic, writes through pgBouncer fail with `cannot execute <statement> in a read-only transaction`.

**Which side to fix:** the cluster.

**Cause:** a pgBouncer Pod keeps its server connections to the old primary, which is now a read-only replica.

**Fix:** ask your platform team to delete the pgBouncer Pod that stays on the old primary, as step 6 of [Change the primary instance](change-primary.md) describes. The Deployment creates a replacement.

## More help

* [Initial troubleshooting](debug.md) when the cluster itself isn't ready
* [Get help from Percona](get-help.md)

## Next steps

Your application connects. See what to set up before it goes to production.

[What's next for developers :material-arrow-right:](what-next-developers.md){.md-button}
