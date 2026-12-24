# Scaling and storage

As your workload grows, you give the cluster more capacity by changing the Custom Resource. The Operator then changes the Pods, their resources or their volumes to match. Use this page to choose how to add capacity, how to move read load off the primary and which volumes a cluster uses.

Scaling is about capacity. Surviving failures is a different goal, even though adding members helps both. For failover, replication modes and how many members to run, see [High availability and topology](ha-topology.md).

## Choose how to add capacity

| What you need | Use | What changes | Guide |
| --- | --- | --- | --- |
| More CPU or memory for queries | Vertical scaling | The `resources` of the existing Pods | [Vertical scaling](scaling-vertical.md#scale-compute-resources) |
| More read capacity or more failover candidates | Horizontal scaling | The number of PostgreSQL members. Only the primary accepts writes, so write capacity stays the same | [Horizontal scaling](scaling-horizontal.md) |
| More disk space | Storage scaling | The size of existing volumes, by hand or automatically | [Scale storage](scaling-vertical.md#scale-storage) |
| Data on storage of a different speed or cost | Tablespaces | Extra volumes for selected tables, indexes or databases | [Use tablespaces](tablespaces.md) |
| Less memory and CPU overhead with a large `shared_buffers` | Huge pages | How PostgreSQL's shared memory is allocated | [Huge pages](huge-pages.md) |

## Choose how to offload reads

All writes go to the primary. To keep read load away from it, send read-only queries to one of these:

| Option | What it is | Data it has | Use it for | Guide |
| --- | --- | --- | --- | --- |
| The `<cluster-name>-replicas` Service | The standbys of the cluster, without pgBouncer | Everything, by streaming replication from the primary | Read-only queries from applications that can use a second connection string | [Exposing the cluster without pgBouncer](expose.md#exposing-the-cluster-without-pgbouncer) |
| A pgBouncer read pool | A separate pgBouncer database name that connects to the standbys | Everything, as for the `-replicas` Service | Read-only queries from applications that connect through pgBouncer | [Configure separate read and write pools](expose.md#configure-separate-read-and-write-pools) |
| A logical replica | A separate PostgreSQL instance with its own volume and Service, outside Patroni | Row changes of the databases you choose, after a full first copy | Reporting and other heavy reads that must not affect the cluster members. Tech preview | [Deploy a logical replica](logical-replication.md) |

The standbys behind the first two options are also failover candidates. To add read capacity for them, add members with [horizontal scaling](scaling-horizontal.md). A logical replica never becomes the primary.

## Volumes of a cluster

| Volume | What it holds | Configure it in | Guide |
| --- | --- | --- | --- |
| Data volume, one for each PostgreSQL instance | The data directory | [`instances.dataVolumeClaimSpec`](operator.md#instancesdatavolumeclaimspecaccessmodes) | [Scale storage](scaling-vertical.md#scale-storage) |
| WAL volume, optional, one for each instance | The write-ahead logs, on separate storage | [`instances.walVolumeClaimSpec`](operator.md#instanceswalvolumeclaimspecaccessmodes) | |
| Tablespace volumes, optional | Tablespaces that you create in PostgreSQL | [`instances.tablespaceVolumes`](operator.md#instancestablespacevolumesname) | [Use tablespaces](tablespaces.md) |
| Repository volume, optional | pgBackRest backups, when a repository is on a Persistent Volume | `backups.pgbackrest.repos.volume` | [Persistent Volume](backups-storage-pv.md) |
| Logical replica volume | The data of a logical replica | [`logicalReplicas.dataVolumeClaimSpec`](operator.md#logicalreplicasdatavolumeclaimspec) | [Deploy a logical replica](logical-replication.md) |
| Extra volumes | Volumes that you mount into the database container, such as ConfigMaps | `instances.extraVolumes` | [Mount extra volumes](extra-volumes.md) |

## What a change restarts

Plan changes that restart the database Pods for a quiet time. Such a change rolls through the Pods of the instance set: standbys first, then a switchover to an updated standby, then the former primary. Writes stop for a short time during the switchover, about 10 seconds in a test on a small cluster.

| Change | What restarts | Effect on clients |
| --- | --- | --- |
| Add members to an instance set | Nothing | None |
| Remove members from an instance set | The removed standbys. The primary stays | None |
| Remove the instance set that holds the primary | All members of the set, the primary included. Patroni fails over to another set | Writes stop until the failover finishes. [Move the primary](change-primary.md) first |
| CPU or memory of an instance set | All database Pods of the set, with a switchover | A short stop of writes |
| Add or remove a tablespace volume | All database Pods of the set, with a switchover | A short stop of writes |
| pgBouncer resources | The pgBouncer Pods, one at a time | A connection attempt can fail |
| Fewer pgBouncer Pods | The removed pgBouncer Pods | Connections through them break |
| pgBackRest repository host resources | The repository host Pod | None |

Scaling down keeps the volumes of the removed members, and removing a tablespace volume keeps its volumes. Delete their PVCs by hand to free the storage.

## Limits you should know

* You can grow a volume but not shrink it. Growing needs a storage class that allows volume expansion.
* Only the primary accepts writes. Adding members doesn't add write capacity.
* Automatic storage growth needs the `AutoGrowVolumes` feature gate, which is off by default.
* Neither the Operator nor PostgreSQL deletes a tablespace for you.
* Logical replicas are in tech preview and need PostgreSQL 17 or later.
