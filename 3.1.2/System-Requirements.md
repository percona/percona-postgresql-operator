> For the complete documentation index, see [llms.txt](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/llms.txt).

# System requirements

The Operator is validated for deployment on Kubernetes, GKE and EKS clusters. The Operator is cloud native and storage agnostic, working with a wide variety of storage classes, hostPath, and NFS.

## Supported versions

The Operator 3.1.2 is developed and tested with:

### Percona Distribution for PostgreSQL

- **PostgreSQL** 14.25-4, 15.20-4, 16.16-4, 17.12.1-4, 18.7.1-4, 19.0.1-4 as the database. Other versions may also work but have not been tested.
- **pgBackRest** 2.60.1-6 for backup and recovery
- **pgBouncer** 1.26.2-6 for connection pooling
- **Patroni** version 4.1.5 for high-availability
- **PostGIS** version 3.5.7, and 3.7.0 for PostgreSQL 19
- **PMM Client** version 3.12.0
- **Fluent Bit** version 5.2.2-1 for log collection
- **cert-manager** 1.21.1

### PostgreSQL Community

- PostgreSQL 14.25, 15.20, 16.16, 17.12, 18.7, and 19.0 as the database.
- pgBackRest 2.60.1-1 for backup and recovery
- pgBouncer 1.26.2-42 for connection pooling

## Supported platforms

The following platforms were tested and are officially supported by the Operator 3.1.2:

- [Google Kubernetes Engine (GKE)](https://cloud.google.com/kubernetes-engine) 1.34 - 1.36
- [Amazon Elastic Kubernetes Service (EKS)](https://aws.amazon.com) 1.34 - 1.37
- [Azure Kubernetes Service (AKS)](https://azure.microsoft.com/en-us/services/kubernetes-service/) 1.34 - 1.36
- [OpenShift](https://www.redhat.com/en/technologies/cloud-computing/openshift) 4.19 - 4.22
- [Minikube](https://github.com/kubernetes/minikube) 1.39.0 with Kubernetes v1.35.0
- [Rancher](https://rancher.com/docs/rke2/latest/en/) 2.15.3 with Rancher Kubernetes Engine (RKE2) - 1.34 - 1.36

Other Kubernetes platforms may also work but have not been tested.

## Huge pages

We strongly recommend [enabling huge pages](https://kubernetes.io/docs/tasks/manage-hugepages/scheduling-hugepages/) on worker nodes for better stability and performance.

## Installation guidelines

Choose how you wish to install Percona Operator for PostgreSQL:

- [with Helm](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/helm.md)
- [with `kubectl`](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/kubectl.md)
- [on Minikube](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/minikube.md)
- [on Google Kubernetes Engine (GKE)](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/gke.md)
- [on Amazon Elastic Kubernetes Service (AWS EKS)](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/eks.md)
- [on Azure Kubernetes Service (AKS)](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/aks.md)
- [in a general Kubernetes-based environment](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/kubernetes.md)
