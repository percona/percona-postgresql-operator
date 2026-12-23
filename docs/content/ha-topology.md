# About high availability and topology

A PostgreSQL cluster that the Operator manages keeps accepting writes when a Pod or a node fails. How many failures it survives, how fast it recovers and which writes it can lose depend on how many instances you run, the replication mode and where the Pods run. This page explains these choices so you can make them before you configure the cluster.

## What a cluster is made of

You define the cluster in the `deploy/cr.yaml` Custom Resource. The default cluster has 3 PostgreSQL instances, 3 pgBouncer Pods and a pgBackRest repository host.

| Component | Custom Resource field | What it does |
|---|---|---|
| PostgreSQL instances | `spec.instances[].replicas` | One instance is the primary and accepts writes. The others are replicas: they stream changes from the primary and can take over if it fails. Patroni runs in every instance Pod. |
| Instance sets | `spec.instances[]` | Groups of instances with the same settings, such as storage, resources and affinity rules. The primary can be in any set. |
| pgBouncer | `spec.proxy.pgBouncer.replicas` | Pools client connections and sends them to the current primary. |
| pgBackRest repository host | `spec.backups.pgbackrest` | Stores backups and archived WAL. It isn't part of failover. |

To choose between more replicas in one set and a second instance set, see [Horizontal scaling](scaling-horizontal.md#choose-between-replicas-and-instance-sets).

### Copies of your data that aren't part of failover

Two other kinds of copies exist. Neither takes over automatically when the primary fails.

| Copy | Where it runs | Use it for |
|---|---|---|
| [Logical replica](logical-replication.md) (tech preview) | In the same cluster, outside Patroni | Reporting and other heavy reads that must not load the primary |
| [Standby cluster](standby.md) | In another namespace or Kubernetes cluster | Disaster recovery. You promote it yourself when the primary site fails |

## How failover works

These rules explain how long a failover takes and why it behaves the way it does.

* **Patroni, not the Operator, decides which instance is the primary.** Each database Pod runs Patroni. Patroni stores the leader lock in the annotations of the `<cluster-name>-ha` Kubernetes Endpoints object, which serves as its distributed configuration store (DCS).
* **The leader lock expires after `patroni.leaderLeaseDurationSeconds`** (Patroni `ttl`, default `30`). The primary renews the lock every `patroni.syncPeriodSeconds` (Patroni `loop_wait`, default `10`). When the primary disappears without releasing the lock, replicas wait for the lock to expire before one promotes itself. This is why an *unplanned* failover takes about one lease duration plus up to 10 seconds before Kubernetes routes new connections to the new primary. See [`patroni.leaderLeaseDurationSeconds`](operator.md#patronileaderleasedurationseconds).
* **A primary that can't reach the Kubernetes API demotes itself.** If the primary can't renew the lock, Patroni demotes it to read-only after its own retry timeout, about 10 seconds by default. This happens well before the lock expires and a replica takes over, so two writable primaries never exist at once.
* **Clients reach the primary through the `<cluster-name>-ha` Service.** Patroni updates that Service's Endpoints directly. A Pod's Kubernetes readiness state does not route traffic to the primary. `<cluster-name>-primary` and pgBouncer both resolve to the same `<cluster-name>-ha` Service underneath.
* **The Operator is not in the failover path.** If the Operator is down, Patroni still fails over on its own, and the StatefulSet controller still recreates deleted Pods.

Whether the failover loses acknowledged writes depends on the [replication mode](#choose-a-replication-mode). For the write outage and data loss of each failure, such as a deleted Pod, a lost node or a network partition, see [Failover and recovery](debug-failover.md).

## Choose a replication mode

| Mode | How a commit works | Acknowledged writes lost on failover | Cost |
|---|---|---|---|
| Asynchronous, the default | The primary confirms a `COMMIT` before any replica has the change | Possible: what the primary confirmed but hadn't sent yet | None |
| Synchronous | The primary waits until at least one replica confirms the change | None | Higher write latency and lower write throughput |

To turn on synchronous replication, see [Configure synchronous replication](ha-deploy.md#configure-synchronous-replication).

## Size the cluster

Run 3 or more PostgreSQL instances in production. After one instance fails, the cluster still has a replica to fail over to while the failed Pod comes back. A cluster with 2 instances fails over once, then runs without a replica until the failed instance recovers.

To add or remove instances, see [Horizontal scaling](scaling-horizontal.md).

## Where Pods run

Extra instances only help if they don't fail together.

* **Spread across nodes and zones**: the default `deploy/cr.yaml` asks Kubernetes to place PostgreSQL instances on different nodes, but only as a preference. With fewer nodes than instances, two instances can share a node. Use [anti-affinity, topology spread constraints and tolerations](constraints.md) to spread them across nodes or availability zones.
* **Limit voluntary disruptions**: the Operator creates a PodDisruptionBudget for each instance set and for pgBouncer. When a set has more than one replica, it keeps at least one Pod running while Kubernetes drains nodes, for example during a Kubernetes upgrade. Set `minAvailable` on the instance set or on pgBouncer to change this.

## Connections during failover

* **Direct connections** through the `<cluster-name>-primary` or `<cluster-name>-ha` Service reach the new primary when the client reconnects.
* **Connections through pgBouncer** can stay on the old primary after a failover. See [the known limitation and how to recycle the connections](expose.md#known-limitation-connections-are-not-re-routed-after-a-failover).
* **Read-only traffic** can go to the replicas through the `<cluster-name>-replicas` Service. See [Expose the cluster](expose.md).

## Limitations

Logical replicas often break after a failover, and other features place their own limits on topology. See [Known limitations](limitations.md).

## Next steps

The default cluster is already highly available. To remove the risk of losing acknowledged writes on failover, turn on synchronous replication.

[Configure high-availability](ha-deploy.md){.md-button}

## See also

* [Change the primary instance](change-primary.md) before planned maintenance
* [Control Pod scheduling](constraints.md) to spread instances across nodes and zones
* [Failover and recovery](debug-failover.md) for recovery times and data loss by failure type
* [Disaster recovery](standby.md) to survive the loss of a whole site
