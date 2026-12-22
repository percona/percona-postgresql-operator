> For the complete documentation index, see [llms.txt](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/llms.txt).

# Upgrading the Operator and CRD

Upgrading Percona Operator for PostgreSQL and its Custom Resource Definitions (CRDs) lets you use new features, fixes, and supported Kubernetes versions.

Use this page to prepare for the upgrade and choose the right upgrade path.

## Quick summary

- Upgrade the CRD and the Operator together whenever possible.
- Upgrade incrementally by minor version (for example `2.7.x -> 2.8.x -> 2.9.x`).
- CRD supports the latest 3 Operator minor versions.
- **If you upgrade to `3.0.0+`**, Crunchy CRDs are renamed to a new API group. This change is irreversible. Review [Renamed upstream CRDs for Operator 3.0.0 and later](#renamed-upstream-crds-operator-300-and-later) before running upgrade steps.

[Pre-upgrade checklist](#pre-upgrade-checklist)

## Version and compatibility rules

### Kubernetes Cluster versions and upgrades

1. Before upgrading the Kubernetes cluster, make sure you have a tested disaster recovery plan and a fresh backup.

1. Plan your Kubernetes cluster or Operator upgrades using version compatibility. Check supported Kubernetes versions in the Operator [release notes](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/ReleaseNotes/index.md).

   Note that the Operator might run on unsupported or untested Kubernetes versions, but this is risky and not recommended. The Operator may fail if deprecated API versions have been removed.

1. During a Kubernetes cluster upgrade, also upgrade the `kubelet`. Drain the nodes hosting the database Pods during the upgrade process.

1. During the `kubelet` upgrade, nodes transition between `Ready` and `NotReady` states. Older nodes may also be replaced entirely with new nodes. Ensure that nodes hosting database or proxy pods remain healthy and in a stable state after the upgrade.

1. Regardless of the upgrade approach, pods will be rescheduled or recycled. Plan your Kubernetes cluster upgrade accordingly to minimize downtime and service disruption.

### Operator and CRD compatibility

1. The Operator version follows the format `major.minor.patch`. Here’s how you can understand the version `2.6.0`:

   - `2` - major version
   - `6` - minor version
   - `0` - patch version

1. You can upgrade the Operator only to the nearest `major.minor.patch` version. For example, you can go directly from 2.6.0 to 2.7.1 without any intermediate steps.

   If your target version is more than one minor release ahead, make several incremental upgrades sequentially.

   For example, to upgrade the CRD and Operator from the 2.4.0 to 2.6.0, upgrade it as follows: 2.4.0 -> 2.5.1 -> 2.6.0.

1. CRD is compatible **with the newest Operator and the two previous minor versions**. If the Operator is no more than two minor versions behind the CRD, you can use it. Even so, we recommend updating both the CRD and Operator Deployment.

1. You can use newer CRDs with older Operator to upgrade multiple [single-namespace Operator deployments](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/cluster-wide.md#namespace-scope) in one Kubernetes cluster, where each Operator controls a database cluster in its own namespace. In this case upgrading Operator deployments will look as follows:

   - upgrade the CRD (not 3 minor versions far from the oldest Operator installation in the Kubernetes cluster) first
   - upgrade the Operators in each namespace incrementally to the nearest minor version (e.g. first 2.4.0 to 2.5.1, then 2.5.1 to 2.6.0)

## Renamed upstream CRDs (Operator 3.0.0 and later)

Earlier releases of Percona Operator for PostgreSQL reused upstream Crunchy CRDs that had the `postgres-operator.crunchydata.com` API group. That made it impossible to run Percona Operator for PostgreSQL alongside [Crunchy PostgreSQL Operator](https://github.com/CrunchyData/postgres-operator) in the same Kubernetes cluster, because both saw the same CRDs and interfered with each other.

Starting with version 3.0.0, Crunchy CRDs are renamed and now have the new API group `upstream.pgv2.percona.com` instead. In this way resources managed by Percona Operator for PostgreSQL are isolated from Crunchy’s CRDs. This change enables both Operators to coexist in the same cluster.

When you upgrade to **3.0.0 or newer**, apply the new CRDs and roll out the new Operator image as usual. New CRDs are installed alongside the legacy ones so existing workloads keep running during the transition. This means you can continue using the Operator Deployment version 2.8.0 through 2.9.0.

Important

This change is irreversible. As soon as you update the Operator to version 3.0.0, it can no longer use Crunchy CRDs from previous versions.

Also, renaming upstream CRDs affects all database clusters managed by the Operator.

The Operator detects the legacy upstream CRDs and:

- Finds child objects that belong to a legacy `PostgresCluster`. These child objects are: StatefulSets, Deployments, Services, Secrets, ConfigMaps, PVCs, ServiceAccounts, Endpoints, Roles, RoleBindings, Jobs, CronJobs, PodDisruptionBudgets, plus the optional CSI snapshot (VolumeSnapshot).
- Updates their `ownerReferences` to the new API group CRDs.

As part of the API group migration, the common name in the `pgBackRest` client certificate is updated. The Operator automatically updates both the `pgBackRest` configuration and the related certificate Secret. However, you may experience brief disruptions to `pgBackRest` operations while Kubernetes propagates these changes to the containers. This process typically completes within 1–2 minutes.

The `PerconaPGCluster` status condition `APIGroupMigration` informs you about the resource migration state. Run the `kubectl describe pg <cluster-name>` command and check the `status.conditions` list to see full details.

If no legacy CRDs exist, the Operator creates resources with the new API group from the start.

## Pre-upgrade checklist

- Backup is complete and restorable.
- Target Operator version and Kubernetes version are compatible.
- CRD version is compatible with the oldest Operator still running.
- You know your install method (`kubectl`, Helm, OpenShift).
- For target `3.0.0+`, you reviewed the [rename behavior](#renamed-upstream-crds-operator-300-and-later).
- For target `3.1.2` with `backups.trackLatestRestorableTime` enabled, which is the default, you checked whether the backup repository was unavailable on an earlier Operator version. If it was, take a new full backup after the upgrade.

## Choose your upgrade path

Choose the upgrade instructions below based on how you originally deployed the Operator:

| You use             | Go to                                                                                                      |
| ------------------- | ---------------------------------------------------------------------------------------------------------- |
| `kubectl` manifests | [Manual upgrade](#manual-upgrade)                                                                          |
| Helm chart          | [Upgrade via Helm](#upgrade-via-helm)                                                                      |
| OpenShift guide     | [Upgrade on OpenShift](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/update-openshift.md) |

## Manual upgrade

You can upgrade the Operator and CRD as follows, considering the Operator uses `postgres-operator` namespace, and you are upgrading it to the version 3.1.2.

1. Update the CRD for the Operator and the Role-based access control. You must use the [server-side](https://kubernetes.io/docs/reference/using-api/server-side-apply/) flag when you update the CRD. Otherwise you can encounter a number of errors caused by applying the CRD client-side: the command may fail, the built-in PostgreSQL extensions can be lost during such upgrade, etc.

   Take the latest versions of the CRD and Role-based access control manifest from the official repository on GitHub with the following commands:

   ```bash
   kubectl apply --server-side -f https://raw.githubusercontent.com/percona/percona-postgresql-operator/v3.1.2/deploy/crd.yaml
   kubectl apply --server-side -f https://raw.githubusercontent.com/percona/percona-postgresql-operator/v3.1.2/deploy/rbac.yaml -n postgres-operator
   ```

   Note

   In case of [cluster-wide installation](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/cluster-wide.md), use `deploy/cw-rbac.yaml` instead of `deploy/rbac.yaml`.

1. Update the Percona Operator for PostgreSQL Deployment in Kubernetes by changing the container image of the Operator Pod to the latest version. Find the image name for the current Operator release [in the list of certified images](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/images.md). Use the following command to update the Operator to the `3.1.2` version:

   ```bash
   kubectl -n postgres-operator patch deployment percona-postgresql-operator \
   -p'{"spec":{"template":{"spec":{"containers":[{"name":"operator","image":"docker.io/percona/percona-postgresql-operator:3.1.2"}]}}}}'
   ```

1. The deployment rollout starts automatically after the patch. Track it with:

   ```bash
   kubectl rollout status deployments percona-postgresql-operator -n postgres-operator
   ```

   Expected output

   ```text
   deployment "percona-postgresql-operator" successfully rolled out
   ```

1. [Delete the previous version CRDs (For Operator 3.x.x)](#delete-the-legacy-crds-for-operator-3xx)

## Upgrade via Helm

If you have [installed the Operator using Helm](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/helm.md), you can upgrade the Operator deployment with the `helm upgrade` command.

The `helm upgrade` command updates only the Operator deployment. The [update flow for the database management system (Percona Distribution for PostgreSQL)](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/update-database.md) is the same for all installation methods, whether it was installed via Helm or `kubectl`.

1. You must have the compatible version of the Custom Resource Definition (CRD) in all namespaces that the Operator manages. Starting with version 2.7.0, you can check it using the following command:

   ```bash
   kubectl get crd perconapgclusters.pgv2.percona.com --show-labels
   ```

1. Update the [Custom Resource Definition](https://kubernetes.io/docs/concepts/extend-kubernetes/api-extension/custom-resources/) for the Operator, taking it from the official repository on GitHub.

   Refer to the [compatibility between CRD and the Operator](#upgrading-the-operator-and-crd) and how you can update the CRD if it is too old. Use the following command and replace the version to the required one until you are safe to update to the latest CRD version.

   ```bash
   kubectl apply --server-side --force-conflicts -f https://raw.githubusercontent.com/percona/percona-postgresql-operator/v3.1.2/deploy/crd.yaml
   ```

   If you already have the latest CRD version in one of namespaces, don’t re-run intermediate upgrades for it.

1. Upgrade the Operator deployment

   **With default parameters**

   To upgrade the Operator installed with default parameters, use the following command:

   ```bash
   helm upgrade my-operator percona/pg-operator --version 3.1.2
   ```

   The `my-operator` parameter in the above example is the name of a [release object](https://helm.sh/docs/intro/using_helm/#three-big-concepts) which you have chosen for the Operator when installing its Helm chart.

   **With customized parameters**

   If you installed the Operator with some [customized parameters](https://github.com/percona/percona-helm-charts/tree/main/charts/pg-operator#installing-the-chart) , list these options in the upgrade command.

   1. Get the list of used options in YAML format :

      ```bash
      helm get values my-operator -a > my-values.yaml
      ```

   1. Pass these options to the upgrade command as follows:

      ```bash
      helm upgrade my-operator percona/pg-operator --version 3.1.2 -f my-values.yaml
      ```

   During the upgrade, you may see a warning to manually apply the CRD if it has the outdated version. In this case, refer to step 2 to upgrade the CRD and then step 3 to upgrade the deployment.

1. [Delete the previous version CRDs (For Operator 3.x.x)](#delete-the-legacy-crds-for-operator-3xx)

## Delete the legacy CRDs (for Operator 3.x.x)

After the upgrade is complete, you can delete the legacy CRDs with the API group `postgres-operator.crunchydata.com`. Make sure to do this only if you have confirmed that no objects (such as clusters or related resources) are still referencing these CRDs as their parent. Deleting the CRDs while objects still depend on them can cause orphaned resources or disruptions.

1. Check if there are clusters that haven’t been migrated to use the new API group CRDs. The following command finds all `PerconaPGCluster` objects whose `APIGroupMigration` condition is missing or `False`, and prints their namespace, name, and condition status:

   ```bash
   kubectl get pg -A -o json | jq -r '
     .items[]
     | (
         [.status.conditions[]? | select(.type=="APIGroupMigration") | .status]
       ) as $conds
     | select(($conds | length == 0) or ($conds[] == "False"))
     | "\(.metadata.namespace)\t\(.metadata.name)\t\(($conds[0] // "MISSING"))"
   '
   ```

   If the output is empty, you can delete the legacy CRDs.

1. Patch each `PostgresCluster` object and remove the `postgres-operator.crunchydata.com/finalizer` finalizer. This ensures the CRDs can be deleted. Replace the `<cluster-name>` and `<namespace>` placeholders with your values in the following command:

   ```bash
   kubectl patch postgresclusters.postgres-operator.crunchydata.com <cluster-name> \
     -n <namespace> \
     --type=json \
     -p='[{"op":"remove","path":"/metadata/finalizers"}]'
   ```

1. Delete the CRDs with the API group `postgres-operator.crunchydata.com`.

   ```bash
   kubectl delete crd \
   crunchybridgeclusters.postgres-operator.crunchydata.com \
   pgadmins.postgres-operator.crunchydata.com \
   pgupgrades.postgres-operator.crunchydata.com  \
   postgresclusters.postgres-operator.crunchydata.com
   ```

   Note that deleting CRDs also deletes all `postgresclusters.postgres-operator.crunchydata.com` resources.

## Check WAL archiving after the upgrade to 3.1.2

Starting with version 3.1.2, the Operator updates `archive_command` so a failed pgBackRest archive push is a failure. PostgreSQL keeps the write-ahead log (WAL) segment and retries the push. In 3.1.1 and earlier, the step that tracks the latest restorable time hid such failures when `spec.backups.trackLatestRestorableTime` was enabled, which is the default. The Operator applies the new command with a configuration reload. Database Pods do not restart.

If the backup repository was unavailable while a cluster ran Operator 3.1.1 or earlier with tracking enabled, take a new full backup after the upgrade. WAL lost before the upgrade cannot be recovered. See [Keep the WAL archive continuous](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/backups-pitr.md#keep-the-wal-archive-continuous) for the values to monitor while the repository is unavailable.

## Next steps

[Upgrade the database](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/update-database.md)
