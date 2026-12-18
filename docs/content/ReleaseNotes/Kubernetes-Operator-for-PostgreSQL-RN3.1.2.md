# Percona Operator for PostgreSQL 3.1.2 ({{date.3_1_2}})

[Get started with the Operator :material-arrow-right:](../quickstart.md){.md-button}

This release includes fixes for security vulnerabilities and updated images for Percona Distribution for PostgreSQL.

## Changelog

### Bug Fixes

* [K8SPG-1276](https://perconadev.atlassian.net/browse/K8SPG-1276) - Fixed write-ahead log (WAL) archiving so PostgreSQL retries a failed pgBackRest archive push instead of dropping the WAL segment. With `spec.backups.trackLatestRestorableTime` enabled, a failed push used to exit successfully, which removed the segment from the archive and blocked point-in-time recovery across that gap. (Thank you Andre Hilsendeger for reporting this issue)

## Supported software

This Operator version is developed and tested with Percona Distribution for PostgreSQL and PostgreSQL Community.

--8<-- [start:software]

### Percona Distribution for PostgreSQL

* **PostgreSQL** 14.25-3, 15.20-3, 16.16-3, 17.12.1-3, 18.7.1-3, 19.0.1-3 as the database. Other versions may also work but have not been tested.
* **pgBackRest** 2.60.1-5 for backup and recovery
* **pgBouncer** 1.26.1-5 for connection pooling
* **Patroni** version 4.1.5 for high-availability
* **PostGIS** version 3.5.7, and 3.7.0 for PostgreSQL 19
* **PMM Client** version 3.12.0
* **Fluent Bit** version 5.2.1-1 for log collection
* **cert-manager** 1.21.1

### PostgreSQL Community

* PostgreSQL 14.24, 15.19, 16.15, 17.11, 18.6, and 19 (tech preview) as the database.
* pgBackRest 2.59.1-1 for backup and recovery
* pgBouncer 1.25.2-43 for connection pooling


--8<-- [end:software]

## Supported platforms

Percona Operators are designed for compatibility with all [CNCF-certified :octicons-link-external-16:](https://www.cncf.io/training/certification/software-conformance/) Kubernetes distributions. 

Our release process includes targeted testing and validation on major cloud provider platforms and OpenShift, as detailed below:

--8<-- [start:platforms]

* [Google Kubernetes Engine (GKE) :octicons-link-external-16:](https://cloud.google.com/kubernetes-engine) 1.34 - 1.36
* [Amazon Elastic Kubernetes Service (EKS) :octicons-link-external-16:](https://aws.amazon.com) 1.34 - 1.37
* [Azure Kubernetes Service (AKS) :octicons-link-external-16:](https://azure.microsoft.com/en-us/services/kubernetes-service/) 1.34 - 1.36
* [OpenShift :octicons-link-external-16:](https://www.redhat.com/en/technologies/cloud-computing/openshift) 4.19 - 4.22
* [Minikube :octicons-link-external-16:](https://github.com/kubernetes/minikube) 1.39.0 with Kubernetes v1.35.0
* [Rancher :octicons-link-external-16:](https://rancher.com/docs/rke2/latest/en/) 2.15.3 with Rancher Kubernetes Engine (RKE2) - 1.34 - 1.36

--8<-- [end:platforms]

This list only includes the platforms that the Percona Operators are specifically tested on as part of the release process. Other Kubernetes flavors and versions depend on the backward compatibility offered by Kubernetes itself.

## PostgreSQL Community images

Community images are available on UBI 9 and UBI 8. pgBouncer and pgBackRest community images are compatible with both UBI 8 and 9. See [PostgreSQL community images](../images-community.md).

## Percona certified images

The following tables list the images that you can use with the Percona Operator for PostgreSQL. 

--8<-- [start:images]

The Operator, pgBouncer, pgBackRest, Fluent Bit, and PMM images are the same on every UBI. 

PostgreSQL, PostGIS, and the upgrade images are built separately for each UBI version. The Fluent Bit image is identical for UBI 8 and UBI 9 because both use a compatible version of the `GLIBC` library. For UBI 10, a separate Fluent Bit image is provided due to incompatibility with the earlier `GLIBC` versions.

### Shared images

| Image | Digest |
| :------ | :------- |
| percona/percona-postgresql-operator:3.1.2 (x86_64) | |
| percona/percona-postgresql-operator:3.1.2 (ARM64) | |
| percona/percona-pgbouncer:1.26.1-5 (x86_64) | |
| percona/percona-pgbouncer:1.26.1-5 (ARM64) | |
| percona/percona-pgbackrest:2.60.1-5 (x86_64) | |
| percona/percona-pgbackrest:2.60.1-5 (ARM64) | |
| percona/fluentbit:5.2.1-1 (x86_64) | |
| percona/fluentbit:5.2.1-1 (ARM64) | |
| percona/pmm-client:3.12.0 (x86_64) | |
| percona/pmm-client:3.12.0 (ARM64) | |
| percona/pmm-server:3.12.0 (x86_64) | |
| percona/pmm-server:3.12.0 (ARM64) | |

### Percona Distribution for PostgreSQL images by UBI

=== "UBI 9 (default)"

    | Image | Digest |
    | :------ | :------- |
    | percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3 (x86_64) | |
    | percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3 (ARM64) | |
    | percona/percona-distribution-postgresql:19.0.1-3 (x86_64) | |
    | percona/percona-distribution-postgresql:19.0.1-3 (ARM64) | |
    | percona/percona-distribution-postgresql:18.7.1-3 (x86_64) | |
    | percona/percona-distribution-postgresql:18.7.1-3 (ARM64) | |
    | percona/percona-distribution-postgresql:17.12.1-3 (x86_64) | |
    | percona/percona-distribution-postgresql:17.12.1-3 (ARM64) | |
    | percona/percona-distribution-postgresql:16.16-3 (x86_64) | |
    | percona/percona-distribution-postgresql:16.16-3 (ARM64) | |
    | percona/percona-distribution-postgresql:15.20-3 (x86_64) | |
    | percona/percona-distribution-postgresql:15.20-3 (ARM64) | |
    | percona/percona-distribution-postgresql:14.25-3 (x86_64) | |
    | percona/percona-distribution-postgresql:14.25-3 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:19.0.1-3 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:19.0.1-3 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:18.7.1-3 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:18.7.1-3 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:17.12.1-3 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:17.12.1-3 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:16.16-3 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:16.16-3 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:15.20-3 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:15.20-3 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:14.25-3 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:14.25-3 (ARM64) | |

=== "UBI 8"

    | Image | Digest |
    | :------ | :------- |
    | percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql:19.0.1-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql:19.0.1-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql:18.7.1-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql:18.7.1-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql:17.12.1-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql:17.12.1-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql:16.16-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql:16.16-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql:15.20-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql:15.20-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql:14.25-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql:14.25-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:19.0.1-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:19.0.1-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:18.7.1-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:18.7.1-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:17.12.1-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:17.12.1-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:16.16-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:16.16-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:15.20-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:15.20-3-ubi8 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:14.25-3-ubi8 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:14.25-3-ubi8 (ARM64) | |

=== "UBI 10"

    | Image | Digest |
    | :------ | :------- |
    | percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql:19.0.1-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql:19.0.1-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql:18.7.1-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql:18.7.1-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql:17.12.1-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql:17.12.1-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql:16.16-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql:16.16-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql:15.20-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql:15.20-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql:14.25-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql:14.25-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:19.0.1-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:19.0.1-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:18.7.1-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:18.7.1-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:17.12.1-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:17.12.1-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:16.16-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:16.16-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:15.20-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:15.20-3-ubi10 (ARM64) | |
    | percona/percona-distribution-postgresql-with-postgis:14.25-3-ubi10 (x86_64) | |
    | percona/percona-distribution-postgresql-with-postgis:14.25-3-ubi10 (ARM64) | |
    | percona/fluentbit:5.2.1-1-ubi10 (x86_64) | |
    | percona/fluentbit:5.2.1-1-ubi10 (ARM64) | |

--8<-- [end:images]
