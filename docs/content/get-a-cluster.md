---
title: Get a cluster
description: Get a running Percona Distribution for PostgreSQL cluster on Kubernetes, or the details you need from the team that runs one, before you connect your application.
keywords: [postgresql, kubernetes, application, cluster, get started]
---

# Get a cluster

You need a running PostgreSQL cluster before you can connect your application. Choose one of the options.

## Option 1: Quick install (you run Kubernetes)

If you have a Kubernetes cluster, such as Minikube, kind or one from a cloud provider, you can install the Operator and a database cluster in a few minutes.

* **[Install with kubectl](kubectl.md)**: apply the Operator and database manifests. Best if you prefer standard Kubernetes workflows.
* **[Install with Helm](helm.md)**: use Helm charts for the same result.

After the installation, note the cluster name and the namespace. List the clusters with:

```bash
kubectl get pg -n <namespace>
```

You need both values to create your application's credentials and get its connection string.

## Option 2: Your team already has a cluster

If your platform or SRE team runs Percona Operator for PostgreSQL, ask them for:

* The **cluster name** and the **namespace** where it runs.
* A **database user** for your application and the name of the **Secret** that holds its credentials. The Secret is usually named `<cluster-name>-pguser-<user-name>`. To create the user yourself, see [Get credentials for your app](app-credentials.md).
* **Network access** from where your application runs. Applications in the same Kubernetes cluster connect through a Service. Applications outside it need the cluster [exposed](connect-from-outside.md).

## Next steps

With the cluster name and the namespace, find where your application's credentials are stored.

[Get credentials for your app :material-arrow-right:](app-credentials.md){.md-button}
