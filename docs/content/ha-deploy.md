# Configure high availability

A cluster that the Operator deploys is highly available by default: Patroni fails over to a replica when the primary fails. This page shows how to change that behavior: turn on synchronous replication, and keep logical replicas working after a failover.

To understand the cluster topology, the replication modes and how failover works before you change them, see [About high availability and topology](ha-topology.md).

## Configure synchronous replication

Synchronous replication confirms that a transaction has reached one or more synchronous standbys before the primary considers the commit complete. The trade-off is higher write latency and lower write throughput.

Turn on synchronous replication with `patroni.dynamicConfiguration`:

* Set `synchronous_mode` to `on`.
* Set `synchronous_node_count` to the number of standbys that should run in synchronous mode (default is `1`).

Example:

```yaml
...
  patroni:
    dynamicConfiguration:
      synchronous_mode: "on"
      synchronous_node_count: 2
      ...
```

Apply the Custom Resource:

```bash
kubectl apply -f deploy/cr.yaml
```

After you apply the configuration, the requested number of standbys operate in synchronous mode.

Find more options useful to tune how your database cluster should operate in synchronous mode [in the official Patroni documentation :octicons-link-external-16:](https://patroni.readthedocs.io/en/latest/replication_modes.html#synchronous-mode).

## Logical replicas and failover

[Logical replicas](logical-replication.md) are not Patroni members and don't take part in failover. A failover often breaks their replication. To keep their replication slots on the new primary and to recover a disabled subscription, see [Logical replicas and failover](logical-replication.md#logical-replicas-and-failover).
