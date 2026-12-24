# Disaster recovery

A standby cluster is a read-only copy of your PostgreSQL cluster at another site: another namespace, Kubernetes cluster, region or cloud. It follows your cluster all the time and can take over when your cluster's site fails. The docs call the site of your working cluster the *Main site* and the site of the standby cluster the *DR site*.

Use this page to understand how a standby cluster works, choose a standby type and see what you need to do yourself. When you know what you need, go to the setup guide for your standby type.

## How disaster recovery works

The standby cluster runs as a Patroni standby cluster. One instance, the *standby leader*, follows the Main site. The other instances of the standby cluster replicate from the standby leader. All instances are read-only.

The standby leader gets the write-ahead logs (WAL) of the Main site in one or both of these ways:

* **From a pgBackRest repository** that both sites can reach. The Main site archives WAL to the repository, and the standby leader fetches it from there.
* **By streaming replication** from the primary of the Main site, through its `<cluster-name>-ha` Service.

Learn more about types of a standby cluster in the [Choose a standby type](#choose-a-standby-type).

```mermaid
flowchart LR
  subgraph main["Main site"]
    primary["Primary"]
  end
  repo[("pgBackRest repository<br/>shared object storage")]
  subgraph dr["DR site: standby cluster"]
    leader["Standby leader"] --> replicas["Replicas"]
  end
  primary -- "WAL archiving" --> repo
  repo -- "repo-based" --> leader
  primary -- "streaming replication" --> leader
```

The first copy of the data comes from the repository when you set `standby.repoName`, and otherwise from the Main site with `pg_basebackup`. The Operator rejects a standby cluster that has neither `standby.repoName` nor `standby.host` and reports the `InvalidStandbyConfiguration` event.

To promote the standby cluster, you set `standby.enabled` to `false`. Patroni then promotes the standby leader to primary, and the cluster accepts writes.

The following table lists what the Operator does and what you do:

| The Operator | You |
| --- | --- |
| Configures the standby cluster from the `standby` section of the Custom Resource | Provide the network path or the shared repository between the sites, the TLS certificates and the storage credentials |
| Replays the WAL of the Main site and, if you enable it, [reports the lag](standby-lag.md) | Copy the user and pgBouncer passwords from the Main site to the DR site before a promotion |
| Promotes the cluster when you set `standby.enabled` to `false`, then applies the user passwords and starts the scheduled backups | Decide when to fail over, and make sure the Main site no longer accepts writes |
| | Switch application traffic to the new primary |
| | Bring the old Main site back as a standby |

## Choose a standby type

| Standby type | WAL source | What the sites need | Swap roles without a rebuild | Setup guide |
| --- | --- | --- | --- | --- |
| Repo-based | The pgBackRest repository | Object storage that both sites reach, with the same repository path. No network path between the clusters | No. After a swap, you rebuild the old Main site | [Deploy a repo-based standby cluster](standby-backup.md) |
| Streaming | The primary of the Main site | A network path to the Main site's `-ha` Service, and TLS certificates of both sites signed by the same certificate authority | Yes | [Deploy a streaming standby cluster](standby-streaming.md) |
| Streaming with a repository | Streaming, and the repository when streaming falls behind | Both of the above | Yes | [Deploy a streaming standby cluster with a repository](standby-streaming-repo.md) |

How much data you can lose depends on the standby type too. See [Recovery point objective](#recovery-point-objective).

On a new standby cluster, pgBouncer can't log in to PostgreSQL until you [copy the pgBouncer password](standby-prepare.md#copy-the-pgbouncer-password) from the Main site. About a minute after you copy it, applications can connect through pgBouncer. The connections are read-only until you promote the cluster. Before you copy the password, connect to the database Service of the standby directly.

## Plan the operations

A standby cluster is one part of a disaster recovery strategy. You also decide how to keep the DR site ready to take over, when to fail over, send applications to the new primary and return to two sites. Plan for these tasks:

| When | Task | Guide |
| --- | --- | --- |
| Before an outage | Decide how you confirm that the Main site is down and how applications switch to the DR site | [Automate the failover](standby-failover.md#automate-the-failover) |
| When you deploy the standby, and after each password change on the Main site | Copy the user and pgBouncer passwords, so that applications can log in after a promotion | [Prepare the DR site for promotion](standby-prepare.md) |
| While the standby runs | Get a signal when the standby falls behind | [Monitor standby lag](standby-lag.md) |
| When the Main site is lost | Promote the standby cluster | [Fail over to the standby cluster](standby-failover.md) |
| For maintenance, a drill or a move to another region | Swap the roles of the sites, without losing data | [Swap roles between the Main and DR sites](standby-switchover.md) |
| If both sites accept writes | Detect and recover from a split brain | [Split brain](standby-failover.md#split-brain) |
| After a failover or a swap | Bring the old Main site back as a standby of the new primary | After a swap: [What happens to the old primary](standby-switchover.md#what-happens-to-the-old-primary). After a failover: [Recover from split brain](standby-failover.md#recover-from-split-brain) |

## Recovery point objective

How much data you lose when the Main site is gone depends on the standby type.

A repo-based standby receives WAL only through the pgBackRest repository. PostgreSQL archives a WAL segment when it fills or after `archive_timeout`, whichever comes first. The Operator sets `archive_timeout` to 60 seconds by default. If you lose the Main site, you can lose the last 60 seconds of writes plus the time that archiving takes to reach the repository.

A standby that also streams loses only what had not yet streamed, usually seconds.

To shorten the window for a repo-based standby, lower `archive_timeout` on the Main site. The Operator lets you override it under `patroni.dynamicConfiguration.postgresql.parameters`. See [PostgreSQL parameters that can be overridden](immutable-options.md#postgresql-parameters-that-can-be-overridden).

```yaml
spec:
  patroni:
    dynamicConfiguration:
      postgresql:
        parameters:
          archive_timeout: 15s
```

The change applies without restarting the database Pods. A lower value creates more WAL segments in the repository. It also makes the lag of a repo-based standby jump more often, as described in [Choose the lag threshold](standby-lag.md#choose-the-lag-threshold).

## Limits you should know

* The Operator doesn't fail over between sites. You promote the standby cluster. To automate it, see [Automate the failover](standby-failover.md#automate-the-failover).
* The Operator doesn't detect a [split brain](standby-failover.md#split-brain). If both sites accept writes, both clusters stay `ready`.
* While the cluster is a standby, the Operator doesn't apply the passwords from its user Secrets. At the promotion, it applies them, so copy the passwords of the Main site first.
* The Operator doesn't run scheduled backups while the cluster is a standby.
* After a role swap, a repo-based Main site can't follow the DR site. You rebuild it. See [What happens to the old primary](standby-switchover.md#what-happens-to-the-old-primary).
* For a repo-based standby, lag detection works only when the Operator can find the Main site in the same Kubernetes cluster. See [Known limitation for a repo-based standby cluster](standby-lag.md#known-limitation-for-a-repo-based-standby-cluster).

## Next step

Now that you know which standby to deploy, pick the right guide:

[Choose a standby type](#choose-a-standby-type){.md-button}
