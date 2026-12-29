# Percona Operator for PostgreSQL

Percona Operator for PostgreSQL runs and manages Percona Distribution for PostgreSQL inside Kubernetes for you. You describe the database you want in a Custom Resource, such as how many instances to run and where to store backups, and the Operator keeps the cluster running that way: it creates the Pods and Services, lets Patroni fail over when the primary fails, takes backups with pgBackRest and applies upgrades when you ask for them.

**Why use it?** You get a production-ready PostgreSQL cluster on Kubernetes without wiring every detail yourself. The Operator is open source and uses standard PostgreSQL tools, so your team keeps working with Patroni, pgBackRest and pgBouncer as it knows them, while the Operator handles provisioning, high availability, backups and scaling.

[Get started :material-arrow-down:](#get-started){.md-button}
[What's new in version {{release}}](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN{{release}}.md){.md-button}

!!! info "What's coming next"

    See what the team is working on in the
    [public roadmap :octicons-link-external-16:](https://github.com/orgs/percona/projects/10/views/6),
    and when to expect it in the
    [release timeline :octicons-link-external-16:](https://github.com/orgs/percona/projects/10/views/9).

---

## Understand the Operator

Just evaluating? See what the Operator does, how it's built and how it compares with other ways to run PostgreSQL on Kubernetes:

* [Features](features.md)
* [High availability and topology](ha-topology.md)
* [Cluster architecture](architecture.md)
* [Compare with other solutions](compare.md)
* [Known limitations](limitations.md)

---

## Get started

Choose how you want to use the Operator:

* **I'm building an application**: I need to connect my app to PostgreSQL on Kubernetes.  
  [Start integrating your application :material-arrow-right:](get-a-cluster.md)

* **I'm deploying or operating the cluster**: I install, back up and maintain the database.  
  [Try the Operator :material-arrow-right:](quickstart.md)

* **I'm running the Crunchy Data PostgreSQL Operator**: I want to move my clusters to the Percona Operator with minimal downtime.  
  [Migrate from Crunchy :material-arrow-right:](migrate-from-crunchy.md)

---

<div data-grid markdown>
<div data-banner markdown>

## :material-progress-download: Installation and upgrade { .title }

Ready to run production-grade PostgreSQL on Kubernetes, or keep an existing deployment current?

* [System requirements](System-Requirements.md)
* [Install with Helm](helm.md)
* [Install in multi-namespace mode](cluster-wide.md)
* [Upgrade the Operator and the database](update.md)

</div><div data-banner markdown>

## :material-file-document-multiple: Day-to-day operations { .title }

Configure, scale and secure your cluster for ongoing use.

* [Configure backups](backups-storage.md)
* [Configure TLS](TLS.md)
* [Encrypt data at rest](encryption.md)
* [Scale the cluster](scaling.md)
* [Monitor the database](monitoring.md)
* [Set up disaster recovery with a standby cluster](standby.md)

</div><div data-banner markdown>

## :material-wrench: Troubleshooting { .title }

Diagnose and resolve issues with your Operator installation and database.

* [Initial troubleshooting](debug.md)
* [Failover and recovery](debug-failover.md)
* [Troubleshoot the Operator installation](troubleshoot-operator.md)
* [Check the logs](debug-logs.md)
* [Troubleshoot restore failures](debug-restore.md)

</div><div data-banner markdown>

## :material-book-education: Reference materials { .title }

Explore Custom Resource options, statuses, certified images and version compatibility.

* [Custom Resource options](operator.md)
* [Backup resource options](backup-resource-options.md)
* [Restore resource options](restore-options.md)
* [Custom resource statuses](cr-statuses.md)
* [Percona certified images](images.md)
* [Versions compatibility](versions.md)

</div>
</div>
