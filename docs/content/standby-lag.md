---
title: Monitor standby lag
description: Detect when a standby cluster falls behind the Main site with standby.maxAcceptableLag, read the lag in the cluster status and choose a threshold.
keywords: [standby, lag, maxAcceptableLag, StandbyLagging, disaster recovery, replication]
---

# Monitor standby lag

If your primary cluster has a large volume of WAL files, the standby cluster may not be able to apply them quickly enough. This may cause the standby to fall behind. This lag can result in replication issues and temporarily leave some data unavailable on the standby cluster.

You can enable replication lag detection for any standby type by setting the [`standby.maxAcceptableLag`](operator.md#standbymaxacceptablelag) option in the Custom Resource. 

## Before you start

* A standby cluster at the DR site. See [Disaster recovery](standby.md#choose-a-standby-type) to choose a type and deploy it.
* For a repo-based standby, check the [known limitation](#known-limitation-for-a-repo-based-standby-cluster) first.

## How replication lag is detected and handled

The Operator checks the WAL source based on the standby type: from the primary site or from an external repository. 

For a standby cluster configured with both streaming and external repository, the Operator detects the replication lag as follows:

1. The Operator first attempts to check streaming replication lag.
2. If it fails to retrieve the streaming lag, the Operator falls back to checking the WAL replication lag from an external pgBackRest repository. Note the [known limitation for the repo-based standby](#known-limitation-for-a-repo-based-standby-cluster).
3. If streaming lag is successfully detected, this value is used.
   
When the WAL lag exceeds the value you specified in the `standby.maxAcceptableLag` option, the following occurs:

* The primary pod in the standby cluster is marked as `Unready`
* The cluster goes into the `initializing` state
* The `StandbyLagging` condition is set in the cluster status. You can check the conditions with the `kubectl describe pg <cluster-name> -n <namespace>` command. See [Custom resource statuses](cr-statuses.md#conditions) for the full list of conditions.

## Enable lag detection

Set `standby.maxAcceptableLag` in the Custom Resource of the standby cluster. To pick a value, see [Choose the lag threshold](#choose-the-lag-threshold):

```yaml
spec:
  standby:
    enabled: true
    ...
    maxAcceptableLag: 64Mi
```

Apply the Custom Resource:

```bash
kubectl apply -f deploy/cr.yaml -n <namespace>
```

The Operator checks the lag right after you apply the change and shows it in the cluster status. See [Monitor lag in the cluster status](#monitor-lag-in-the-cluster-status).

## Monitor lag in the cluster status

When lag detection is enabled, the cluster status includes a `standby` section that shows the current lag and when it was last computed. Use `kubectl get pg <cluster-name> -n <namespace> -o yaml` and look at `status.standby`:

```yaml
status:
  standby:
    lagBytes: 2343212
    lagLastComputedAt: "2026-02-24T12:07:05Z"
```

* `lagBytes`: the current WAL lag in bytes. When the lag is 0, the field is missing.
* `lagLastComputedAt`: the time of the last lag check

A recent `lagLastComputedAt` without `lagBytes` means that the standby has no lag.

The Operator checks the lag every 5 minutes, so a short peak between two checks doesn't show in the status. For a streaming standby, see the current lag in the `pg_stat_replication` view on the primary of the Main site:

```bash
kubectl exec -n <main-namespace> <main-primary-pod> -c database -- \
  psql -c "SELECT application_name, sent_lsn, replay_lsn, replay_lag FROM pg_stat_replication;"
```

## Known limitation for a repo-based standby cluster

For WAL lag detection to work in this standby type, the Operator must find the Main site. It looks for a cluster that is not a standby and uses the same pgBackRest repository. Therefore, WAL lag detection is available in these setups:

* Primary and standby clusters are deployed in the same namespace
* Primary and standby are deployed in different namespaces of the same cluster and the Operator is installed in cluster-wide mode.

If the Operator can't find the Main site, for example when it runs in another Kubernetes cluster, the `StandbyLagging` condition is `Unknown` with the reason `MainSiteNotFound`, and no lag limit is enforced. The standby stays ready. To check the condition, run:

```bash
kubectl get pg <cluster-name> -n <namespace> \
  -o jsonpath='{.status.conditions[?(@.type=="StandbyLagging")]}'
```

## Choose the lag threshold

The lag of a repo-based standby is the amount of WAL that the Main site wrote and the standby has not yet replayed. It includes the WAL that is not archived yet. The standby replays WAL only when it fetches a whole segment from the repository, so the lag grows until the next segment is archived.

Every time the Main site switches to a new WAL segment, the lag can briefly jump by up to one segment (16 MiB) even when the write load is low. Set `standby.maxAcceptableLag` above 16 MiB plus the amount of WAL that the Main site writes during `archive_timeout`. For a light workload, `32Mi` to `64Mi` is a reasonable start. A value below 16 MiB marks the standby as unready on routine segment switches.

The Operator checks the lag every 5 minutes, or every minute while the standby is lagging. A new `maxAcceptableLag` value applies at the next check.

## Disable replication lag detection

To disable detecting the replication lag, remove the `standby.maxAcceptableLag` from the Custom Resource. The changes apply without restarting the database Pods.

## See also

* [Disaster recovery](standby.md) for how the standby types get WAL from the Main site.
* [Custom resource statuses](cr-statuses.md#conditions) for the `StandbyLagging` condition and its reasons.
