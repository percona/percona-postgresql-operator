# Scale a PostgreSQL cluster horizontally

Horizontal scaling means adding members to your PostgreSQL cluster. New members join as standbys via streaming replication.

Horizontal scaling enhances your cluster’s **read** capacity and increases the number of available failover candidates. However, it does not increase write throughput. PostgreSQL still has only **one primary** member that handles all write operations. Standbys are read-only.

You can add extra nodes in two ways:

* Change the number of replicas in the existing instance set
* Change the number of instance sets

Key concepts to understand:

* An **instance set** is one entry under `spec.instances`. Members in the same set share the same resources, storage, sidecars, and related settings. The Operator manages each PostgreSQL member as its own StatefulSet within that set.
* **`replicas`** is how many PostgreSQL members belong to that instance set. One member becomes primary; the others are standbys.

## Before you start

* A running cluster. The examples use `cluster1`.
* The namespace of your cluster in an environment variable. The commands on this page use it:

    ```bash
    export NAMESPACE=<namespace>
    ```

## Choose between replicas and instance sets

| Approach | What the Operator does | Prefer when |
|----------|------------------------|-------------|
| Increase `replicas` on one set | Adds or removes members in that instance set | Standard high availability and read replicas with the same settings (storage, compute resources, affinity rules)|
| Add another `instances` entry | Creates a new instance set with its own members and settings | Different configuration or hardware, migration |

## Add replicas in an instance set

Use this approach when you want a cluster with **identical** members for high availability or to serve more read traffic.

For example, you have three members (one primary and 2 standbys):

```yaml
spec:
...
  instances:
    - name: instance1
      replicas: 3
```

Increase the replica count:

```yaml hl_lines="5"
spec:
...
  instances:
    - name: instance1
      replicas: 5
```

Apply the Custom Resource:

```bash
kubectl apply -f deploy/cr.yaml -n $NAMESPACE
```

The Operator adds two more members in the same instance set. The new standbys are ready after they synchronize from the primary.

**Best practices**

* Prefer **3** members for production high availability. Two is a fragile minimum. See [High availability and topology](ha-topology.md).
* Pair scaling with [anti-affinity and topology spread](constraints.md) so members do not share a single Kubernetes node.
* More replicas do not increase write capacity. Only the primary accepts writes. To spread read load, connect read-only clients to the replica Service or pgBouncer. See [Choose how to offload reads](scaling.md#choose-how-to-offload-reads).
* Each new standby needs its own PVC and copies data from the primary. Plan for that storage and network load.
* Raise the replica count gradually. Wait until each new standby finishes syncing before you rely on it.
* If you reduce the number of replicas in the instance set, the Operator keeps the primary and removes standbys, several at once if needed. Writes continue. You can set the target count but you cannot define which standby Pod to remove.
* The volumes of removed members stay. When the set grows again, the Operator reuses them and the old member names. To free the storage, delete the PVCs of the removed members by hand.

## Add an extra instance set

Add another `spec.instances` entry when members need a **different** configuration, or when you want to scale one group independently of another.

Each instance set can have its own configuration for resources, storage class, sidecars, and more. The Operator creates a separate StatefulSet for each member of each set. However, all these sets remain part of the same PostgreSQL/Patroni cluster and synchronize the data through replication.

Typical use cases:

* Migrate to new hardware or a new storage class
* Blue-green style rollout of a new configuration
* Try new sidecar versions or sizing next to the existing set
* Control **which group** of members you add, drain, or stop, and in which sequence you apply those Custom Resource changes.

For example, migrate from `old-ssd` to `new-ssd` while keeping the existing instance set intact:

```yaml
spec:
...
  instances:
    - name: instance1
      replicas: 2
      dataVolumeClaimSpec:
        storageClassName: old-ssd
        accessModes:
        - ReadWriteOnce
        resources:
          requests:
            storage: 100Gi
    - name: instance2
      replicas: 2
      dataVolumeClaimSpec:
        storageClassName: new-ssd
        accessModes:
        - ReadWriteOnce
        resources:
          requests:
            storage: 100Gi
```

Apply the Custom Resource, wait until the new members are healthy and caught up, then scale down or remove the old instance set when you are ready.

**Best practices**

* Extra instance sets fit migration and mixed configuration. For identical members, increasing `replicas` on one set is usually simpler.
* Name instance sets clearly (for example `instance1`, `instance2-new-ssd`).
* Members in each instance set get dedicated PVC. When you deploy several instance sets, you need storage and replication capacity for all of them. Plan for that before you scale.
* Before you remove a set, move the primary to another set with [Change the primary](change-primary.md). If you remove the set that holds the primary, the Operator deletes the primary with the other members of the set, and Patroni fails over to another set without a planned switchover.
* Apply [affinity and topology rules](constraints.md) so new members are spread across failure domains.
* Scale each set on its own: for example, bring `instance2` up first, move the primary to it, then remove the `instance1` entry from `spec.instances`. An instance set needs at least 1 replica, so you can't set `replicas` to `0`. The volumes of the removed set stay, as after a scale-down.

## Scale pgBouncer

pgBouncer runs as its own Pods, separate from the PostgreSQL members. To handle more client connections, change [`proxy.pgBouncer.replicas`](operator.md#proxypgbouncerreplicas) and apply the Custom Resource:

```yaml
spec:
  proxy:
    pgBouncer:
      replicas: 3
```

Each pgBouncer Pod keeps its own connection pools. Adding pgBouncer Pods doesn't affect clients. When you remove Pods, the connections that clients hold through them break, and a client can get one failed connection attempt.

## Verify

Check that every member runs and that the standbys stream from the primary. Get the primary Pod and list the members:

```bash
PRIMARY=$(kubectl get pod -n $NAMESPACE \
  -l postgres-operator.crunchydata.com/cluster=cluster1,postgres-operator.crunchydata.com/role=primary \
  -o jsonpath='{.items[0].metadata.name}')

kubectl exec -n $NAMESPACE "$PRIMARY" -c database -- patronictl list
```

The output has one `Leader` and one `Replica` in the `streaming` state for each standby. A new standby shows `streaming` once it has copied the data from the primary.

## See also

* [Choose how to offload reads](scaling.md#choose-how-to-offload-reads) to send read-only queries to the standbys.
* [Control Pod scheduling](constraints.md) to spread the members over nodes and zones.
* [High availability and topology](ha-topology.md) for how many members to run.
