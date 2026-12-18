---
title: Get credentials for your app
description: Find where the Operator stores your database user's password and connection strings, what the user Secret contains, and how to get a dedicated user.
keywords: [user, credentials, secret, password, database, application]
---

# Get credentials for your app

The Operator stores the credentials of every database user in a Kubernetes Secret. The Secret holds the user's password and ready-made connection strings, so your application reads them from there and you never set or copy a password by hand. This page shows where the Secret is, what it contains, and how to get a user of your own.

## Before you start

* A running cluster. See [Get a cluster](get-a-cluster.md).
* The cluster name and namespace. The examples use `cluster1` and `<namespace>`.

## Where the credentials are stored

Each database user has a Secret named `<cluster-name>-pguser-<user-name>` in the cluster's namespace.

When you create a cluster, the Operator creates a user and a database with the cluster's name. For a cluster named `cluster1`, that is the user `cluster1`, the database `cluster1` and the Secret `cluster1-pguser-cluster1`.

1. List the user Secrets in your namespace:

    ```bash
    kubectl get secrets -n <namespace> | grep pguser
    ```

2. Read a value from a Secret, for example the password:

    ```bash
    kubectl get secret cluster1-pguser-cluster1 -n <namespace> \
      -o jsonpath='{.data.password}' | base64 --decode && echo
    ```

Your application doesn't need these commands: it gets the values from the Secret through its Pod spec. See [Connect your application](connect-from-app.md).

## What the Secret contains

| Key | Value |
|---|---|
| `user` | The user name |
| `password` | The password. The Operator generates it unless you set one |
| `verifier` | The SCRAM-SHA-256 hash of the password. The Operator uses it to set the password in PostgreSQL |
| `dbname` | The first database in the user's `databases` list |
| `host` | The primary Service, `<cluster-name>-primary.<namespace>.svc` |
| `port` | The PostgreSQL port, `5432` by default |
| `uri` | A connection string to the primary |
| `jdbc-uri` | The same connection string for JDBC drivers |
| `pgbouncer-host` | The pgBouncer Service, `<cluster-name>-pgbouncer.<namespace>.svc` |
| `pgbouncer-port` | The pgBouncer port |
| `pgbouncer-uri` | A connection string through pgBouncer |
| `pgbouncer-jdbc-uri` | The same connection string for JDBC drivers, with `prepareThreshold=0` so the driver doesn't use server-side prepared statements through pgBouncer |

The `dbname` and all `*uri` keys appear only when the user has at least one database. The `pgbouncer-*` keys appear only when pgBouncer is enabled, which it is by default.

The password in the `*uri` keys is URL-encoded, because generated passwords can contain characters such as `/`, `(` or `^`. If you build a connection string yourself from the `password` key, encode the password the same way.

## Get a dedicated user for your application

The default user is shared by everything that uses the cluster. Give each application its own user and database. The user is defined in the cluster's Custom Resource, so usually your platform team creates it. Ask them for:

* A **user** and a **database** for your application, for example both named `myapp`.
* The name of the user's **Secret**, `cluster1-pguser-myapp` by default.

If you run the cluster yourself, add the user to `spec.users` as [Custom users and databases](users.md#custom-users-and-databases) describes.

The app user has no superuser privileges. By default, the Operator creates a schema named after the user in each of the user's databases, so your application can create its tables there.

## When the password changes

The platform team can change the user's password in the Secret. See [Managing user passwords](users.md#managing-user-passwords).

Environment variables are read when a container starts. After a password change, restart your application Pods so they get the new password:

```bash
kubectl rollout restart deployment/myapp -n <namespace>
```

## Next steps

You know which Secret holds your application's credentials. Get the connection string from it and pass it to your application.

[Connect your application :material-arrow-right:](connect-from-app.md){.md-button}

## See also

* [Application and system users](users.md) for privileges, superusers and the `public` schema
* [Troubleshoot connection issues](troubleshoot-connection.md) if the user can't log in
