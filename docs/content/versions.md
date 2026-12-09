# Versions compatibility

Versions of the cluster components and platforms tested with different Operator releases are shown below. Other version combinations may also work but have not been tested.

Cluster components:

| Operator | [PostgreSQL :octicons-link-external-16:](https://www.postgresql.org/) | [pgBackRest :octicons-link-external-16:](https://pgbackrest.org/) | [pgBouncer :octicons-link-external-16:](http://pgbouncer.github.io/) |
|:---------|:--------|:-----|:-------|
| [3.1.2](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN3.1.2.md) | 14 - 19 | 2.60.1-4 | 1.26.1-4 |
| [3.1.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN3.1.1.md) | 14 - 19 | 2.60.1-2 | 1.26.1-2 |
| [3.1.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN3.1.0.md) | 14 - 18 | 2.59.1-2 | 1.25.2-8 |
| [3.0.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN3.0.0.md) | 14 - 18 | 2.58.0-2 | 1.25.2-1 |
| [2.9.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.9.0.md) | 14 - 18 | 2.58.0-1 | 1.25.1-1 | 
| [2.8.2](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.8.2.md) | 13 - 18 | 2.57.0 | 1.25.0 |
| [2.8.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.8.1.md) | 13 - 18 | 2.57.0 | 1.25.0 |
| [2.8.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.8.0.md) | 13 - 17 | 2.56.0 | 1.24.1 |
| [2.7.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.7.0.md) | 13 - 17 | 2.55.0 | 1.24.1 |
| [2.6.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.6.0.md) | 13 - 17 | 2.54.2 for PostgreSQL 13-16 and 17.4, <br> 2.54.0 for PostgreSQL 17.2  | 1.24.0 for PostgreSQL 13-16 and 17.2, <br> 1.23.1 for PostgreSQL 17 |
| [2.5.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.5.1.md) | 12 - 16 | 2.54.2 | 1.24.0 |
| [2.5.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.5.0.md) | 12 - 16 | 2.53-1 | 1.23.1 |
| [2.4.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.4.1.md) | 12 - 16 | 2.51   | 1.22.1 |
| [2.4.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.4.0.md) | 12 - 16 | 2.51   | 1.22.1 |
| [2.3.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.3.1.md) | 12 - 16 | 2.48   | 1.18.0 |
| [2.3.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.3.0.md) | 12 - 16 | 2.48   | 1.18.0 |
| [2.2.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.2.0.md) | 12 - 15 | 2.43   | 1.18.0 |
| [2.1.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.1.0.md) | 12 - 15 | 2.43   | 1.18.0 |
| [2.0.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.0.0.md) | 12 - 14 | 2.41   | 1.17.0 |
| [1.6.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.6.0.html) | 12 - 14 | 2.50 | 1.22.0 |
| [1.5.1](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.5.1.html) | 12 - 14 | 2.47 | 1.20.0 |
| [1.5.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.5.0.html) | 12 - 14 | 2.47 | 1.20.0 |
| [1.4.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.4.0.html) | 12 - 14 | 2.43 | 1.18.0 |
| [1.3.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.3.0.html) | 12 - 14 | 2.38 | 1.17.0 |
| [1.2.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.2.0.html) | 12 - 14 | 2.37 | 1.16.1 |
| [1.1.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.1.0.html) | 12 - 14 | 2.34 | 1.16.0 for PostgreSQL 12, <br> 1.16.1 for other versions |
| [1.0.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.0.0.html) | 12 - 13 | 2.33 | 1.13.0 |

Platforms:

| Operator | [GKE :octicons-link-external-16:](https://cloud.google.com/kubernetes-engine)         | [EKS :octicons-link-external-16:](https://aws.amazon.com)         | [Openshift :octicons-link-external-16:](https://www.redhat.com/en/technologies/cloud-computing/openshift) | [Azure Kubernetes Service (AKS) :octicons-link-external-16:](https://azure.microsoft.com/en-us/services/kubernetes-service/) | [Minikube :octicons-link-external-16:](https://github.com/kubernetes/minikube)                          | [Rancher (RKE2) :octicons-link-external-16:](https://rancher.com/docs/rke2/latest/en/) |
|:--------|:------------|:------------|:------------|:------------|:----------------------------------|:------------|
| [3.1.2](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN3.1.2.md) | 1.34 - 1.36 | 1.34 - 1.37 | 4.19 - 4.22 | 1.34 - 1.36 | 1.39.0 | 1.34 - 1.36 |
| [3.1.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN3.1.1.md) | 1.34 - 1.36 | 1.34 - 1.37 | 4.19 - 4.22 | 1.34 - 1.36 | 1.39.0 | 1.34 - 1.36 |
| [3.1.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN3.1.0.md) | 1.34 - 1.35 | 1.34 - 1.36 | 4.19 - 4.22 | 1.34 - 1.36 | 1.38.1 | 1.34 - 1.36 |
| [3.0.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN3.0.0.md) | 1.33 - 1.35 | 1.33 - 1.35 | 4.18 - 4.21 | 1.33 - 1.35 | 1.38.1 | - |
| [2.9.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.9.0.md) | 1.32 - 1.34 | 1.33 - 1.35 | 4.17 - 4.21 | 1.33 - 1.35 | 1.38.1 | - |
| [2.8.2](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.8.2.md) | 1.31 - 1.33 | 1.31 - 1.34 | 4.16 - 4.20| 1.32 - 1.34 | 1.37.0 | - |
| [2.8.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.8.1.md) | 1.31 - 1.33 | 1.31 - 1.34 | 4.16 - 4.20| 1.32 - 1.34 | 1.37.0 | - |
| [2.8.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.8.0.md) | 1.31 - 1.33 | 1.31 - 1.34 | 4.16 - 4.20| 1.32 - 1.34 | 1.37.0 | - |
| [2.7.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.7.0.md) |1.30 - 1.32 | 1.30 - 1.33 | 4.15 - 4.19| 1.30 - 1.33 | 1.36.0 | - |
| [2.6.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.6.0.md) | 1.29 - 1.31 | 1.29 - 1.32 | 4.14 - 4.18| 1.29 - 1.31 | 1.35.0 | - |
| [2.5.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.5.1.md) | 1.28 - 1.30 | 1.28 - 1.30 | 4.13.46 - 4.16.7 | 1.28 - 1.30 | 1.33.1 | - |
| [2.5.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.5.0.md) | 1.28 - 1.30 | 1.28 - 1.30 | 4.13.46 - 4.16.7 | 1.28 - 1.30 | 1.33.1 | - |
| [2.4.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.4.1.md) | 1.27 - 1.29 | 1.27 - 1.30 | 4.12.59 - 4.15.18| -           | 1.33.1 | - |
| [2.4.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.4.0.md) | 1.27 - 1.29 | 1.27 - 1.30 | 4.12.59 - 4.15.18| -           | 1.33.1 | - |
| [2.3.1](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.3.1.md) | 1.24 - 1.28 | 1.24 - 1.28 | 4.11.55 - 4.14.6 | -           | 1.32 | - |
| [2.3.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.3.0.md) | 1.24 - 1.28 | 1.24 - 1.28 | 4.11.55 - 4.14.6 | -           | 1.32 | - |
| [2.2.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.2.0.md) | 1.23 - 1.26 | 1.23 - 1.27 | -                | -           | 1.30.1 | - |
| [2.1.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.1.0.md) | 1.23 - 1.25 | 1.23 - 1.25 | -                | -           | - | - |
| [2.0.0](ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN2.0.0.md) | 1.22 - 1.25 |      -      | -                | -           | - | - |
| [1.6.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.6.0.html) | 1.26 - 1.29 | 1.26 - 1.29 | 4.12.57 - 4.15.13 | - | 1.33 | - |
| [1.5.1](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.5.1.html) | 1.24 - 1.28 | 1.24 - 1.28 | 4.11 - 4.14       | - | 1.32 | - |
| [1.5.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.5.0.html) | 1.24 - 1.28 | 1.24 - 1.28 | 4.11 - 4.14       | - | 1.32 | - |
| [1.4.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.4.0.html) | 1.22 - 1.25 | 1.22 - 1.25 | 4.10 - 4.12       | - | 1.28 | - |
| [1.3.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.3.0.html) | 1.21 - 1.24 | 1.20 - 1.22 | 4.7 - 4.10        | - | - | - |
| [1.2.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.2.0.html) | 1.19 - 1.22 | 1.19 - 1.21 | 4.7 - 4.10        | - | - | - |
| [1.1.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.1.0.html) | 1.19 - 1.22 | 1.18 - 1.21 | 4.7 - 4.9         | - | - | - |
| [1.0.0](https://docs.percona.com/percona-operator-for-postgresql/1.0/ReleaseNotes/Kubernetes-Operator-for-PostgreSQL-RN1.0.0.html) | 1.17 - 1.21 | 1.21        | 4.6 - 4.8         | - | - | - |

