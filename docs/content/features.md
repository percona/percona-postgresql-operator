# Features

Percona Operator for PostgreSQL runs [Percona Distribution for PostgreSQL :octicons-link-external-16:](https://www.percona.com/software/postgresql-distribution) on Kubernetes and manages the full lifecycle of each cluster: deployment, high availability, backups, scaling, upgrades and security. You describe the cluster you want in a Custom Resource, and the Operator creates and maintains the Kubernetes objects that run it.

Percona Operator for PostgreSQL is open source and is based on the Crunchy Data PostgreSQL Operator. It uses standard PostgreSQL tools: [Patroni :octicons-link-external-16:](https://patroni.readthedocs.io/) for high availability, [pgBackRest :octicons-link-external-16:](https://pgbackrest.org/) for backups and [pgBouncer :octicons-link-external-16:](https://www.pgbouncer.org/) for connection pooling.

## Core capabilities

Here is what the Operator brings to your infrastructure, by feature area.

### High availability and topology

**What PostgreSQL and Patroni give you**: streaming replication from one primary to its replicas. Patroni runs in every database Pod, elects the primary and fails over when the primary stops renewing its leader lock.

**What the Operator adds**: it deploys and configures Patroni for you, so a cluster is highly available from the start. The [High availability and topology](ha-topology.md) overview explains the cluster layout, failover and replication modes.

* **Automatic failover**: Patroni keeps its leader lock in a Kubernetes object, so the cluster needs no separate configuration store. See [Failover and recovery](debug-failover.md) for how long recovery takes and which writes you can lose.
* **Synchronous replication**: with the default asynchronous replication, a failover can lose writes that the primary acknowledged but had not yet sent to a replica. [Enable synchronous replication](ha-deploy.md#configure-synchronous-replication) when you can't accept that.
* **Controlled switchover**: [change the primary instance](change-primary.md) before planned maintenance.
* **Pod placement**: use [affinity, anti-affinity and tolerations](constraints.md) to spread instances across nodes and zones, so one failure doesn't take down several of them.

### Backup and restore

The Operator runs pgBackRest in the cluster and archives the write-ahead log (WAL) continuously. The [Backup and restore](backups.md) overview explains backup methods, repositories, types and storage.

* **Scheduled and on-demand backups**: full, differential and incremental backups, [on a schedule](backups-schedule.md) or [when you need one](backups-ondemand.md).
* **Backup storage**: Amazon S3 and S3-compatible storage, Google Cloud Storage, Microsoft Azure Blob Storage (tech preview) or a Persistent Volume. See [Configure storage for backups](backups-storage.md).
* **Restore**: [restore to the same cluster or to a new one](backups-restore.md).
* **Point-in-time recovery**: [restore the database to a specific moment](backups-pitr.md) from the archived WAL.
* **PVC snapshots** (tech preview): storage-level copies of the data volumes for faster backups and restores of large clusters. They need the `BackupSnapshots` feature gate. See [About PVC snapshots](backups-pvc-snapshots.md).
* **Encryption, retention and faster archiving**: [encrypt backups](backup-encryption.md), [remove old backups automatically](backup-retention.md) and [speed up WAL archiving](async-archiving.md).

### Disaster recovery

A standby cluster in another namespace or Kubernetes cluster follows your primary site and can take over when that site fails. The [Disaster recovery](standby.md) overview explains the standby types and the recovery point objective.

* **Three replication methods**: replicate [from backups in a shared repository](standby-backup.md), [by streaming replication](standby-streaming.md), or [by streaming with the backup repository as a fallback](standby.md#types-of-standby-clusters) when streaming falls behind.
* **Lag detection**: the Operator reports how far the standby cluster is behind in the cluster status.
* **Failover and role swap**: [promote the standby cluster](standby-failover.md) when the primary site fails, or [swap the roles of the sites](standby-switchover.md) for a planned move.

### Scaling and storage

Change the size and shape of a cluster in the Custom Resource. The Operator applies the change. See [Scaling](scaling.md).

* **Horizontal scaling**: [add replicas or instance sets](scaling-horizontal.md).
* **Vertical scaling**: [change CPU, memory and storage](scaling-vertical.md). With the `AutoGrowVolumes` feature gate, the Operator [grows data volumes automatically](scaling-vertical.md#automated-scaling-with-auto-growable-disks) as they fill up.
* **Logical replicas** (tech preview): [read-only copies for reporting](logical-replication.md) that take read load off the primary. They don't take part in failover and need PostgreSQL 17 or later.
* **Huge pages**: [use huge pages](huge-pages.md) for more predictable memory use on large instances.
* **Tablespaces**: [place tablespaces on dedicated volumes](tablespaces.md).

### Security

* **Users and credentials**: the Operator creates users and databases from the Custom Resource and stores each user's password and connection details in a Secret. See [Application and system users](users.md).
* **LDAP authentication**: [authenticate database users against an LDAP server](LDAP.md).
* **Transport encryption (TLS)**: client traffic and traffic between cluster components is encrypted. Use certificates that the Operator generates, that cert-manager issues or that you provide. See [About TLS](TLS.md).
* **Data-at-rest encryption** (tech preview): [`pg_tde`](encryption.md) encrypts tables and indexes on disk, and optionally WAL, with keys in HashiCorp Vault. It needs PostgreSQL 17 or later.

### Monitoring and observability

* **Percona Monitoring and Management (PMM)**: [connect the cluster to PMM](monitoring.md) for dashboards and query analytics. Query statistics come from `pg_stat_monitor` by default.
* **Kubernetes monitoring**: [monitor the Kubernetes layer](monitor-kubernetes.md) alongside the database.
* **Prometheus metrics**: [expose PostgreSQL metrics with `postgres_exporter`](postgres-exporter.md) running as a sidecar.
* **Logging**: [keep PostgreSQL and pgBackRest logs across Pod restarts](persistent-logging.md) with Fluent Bit, and [rotate them](log-rotation.md).

### Networking and connection pooling

* **pgBouncer**: the Operator deploys pgBouncer in front of the primary and applies the pool settings, such as `pool_mode`, from the Custom Resource. See [Expose the cluster](expose.md).
* **Read and write pools**: [send read traffic to the replicas](expose.md#configure-separate-read-and-write-pools) through a separate pool.
* **Pause and resume**: [pause client traffic through pgBouncer](pause-pgbouncer.md) for a restart or a planned switchover, without dropping client connections.
* **External access**: expose the cluster outside Kubernetes through pgBouncer or [without it](expose.md#exposing-the-cluster-without-pgbouncer).
* **DNS suffix**: [set the cluster domain](dns-suffix.md) when your Kubernetes cluster doesn't use `cluster.local`.

### PostgreSQL extensions

* **Built-in extensions**: turn on `pg_stat_monitor`, `pg_stat_statements`, `pg_audit`, `pgvector`, `pg_repack`, `pg_cron`, `set_user` and `pg_tde` in the Custom Resource. See [Manage PostgreSQL extensions](custom-extensions.md).
* **Custom extensions**: [load extensions that aren't built in](custom-extensions.md#add-custom-extensions) from external storage, without building your own Operator image.
* **PostGIS**: [add geospatial support](postgis.md) with the PostGIS extension.

### Data migration

Move a cluster from the Crunchy Data PostgreSQL Operator with a standby cluster, backup and restore, or the existing data volumes. See [Migrate from Crunchy](migrate-from-crunchy.md) to choose a method. Whatever the method run the [pre-migration compatibility checks](migrate-checklist.md) first.

### Customization and extensibility

* **PostgreSQL configuration**: [change PostgreSQL options and `pg_hba` rules](options.md), and [run SQL commands when the cluster is created](initsql.md).
* **What runs beside PostgreSQL**: [add sidecar containers](sidecar.md) and [mount extra volumes](extra-volumes.md).
* **Labels, annotations and environment variables**: [add labels and annotations](annotations.md) and [set environment variables](env-vars.md) for the Operator and the cluster components.
* **Images**: [use a private registry](custom-registry.md) or [run community PostgreSQL images](install-community.md).
* **Many clusters**: [manage clusters in several namespaces](cluster-wide.md) and [reconcile them concurrently](reconciliation-concurrency.md).

## Limits and comparison

Before you choose the Operator, check the [known limitations](limitations.md), the [supported versions and platforms](versions.md) and the [comparison with other solutions](compare.md).

## Understand how it works

[Cluster architecture](architecture.md) explains the components the Operator manages and how they work together.

## Next steps

Install the Operator, connect to PostgreSQL and take your first backup in a few minutes.

[Try the Operator :material-arrow-right:](quickstart.md){.md-button}
