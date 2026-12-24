# Configure storage for backups

The Operator stores backups in pgBackRest repositories. Each repository is one storage location. You can define up to four, `repo1` to `repo4`, in the `backups.pgbackrest.repos` subsection of the Custom Resource, and use several at once. For example, keep one copy on a volume in the cluster and another in a bucket in a different region. To learn how repositories fit into backups, see [Backup and restore](backups.md#backup-repositories).

## Choose your storage

The Operator supports the following storage services:

| Storage | Use it when | Credentials | Setup guide |
|---|---|---|---|
| Amazon S3 or an S3-compatible service, such as SeaweedFS | You want object storage in AWS or in a self-hosted service | Access keys in a Secret, or an IAM role on [Amazon EKS](eks.md) | [Amazon S3 storage](backups-storage-s3.md) |
| Google Cloud Storage | You run on Google Cloud | A service account key in a Secret | [Google Cloud Storage](backups-storage-gcs.md) |
| Azure Blob Storage (tech preview) | You run on Microsoft Azure | A storage account name and key in a Secret | [Microsoft Azure Blob Storage](backups-storage-azure.md) |
| Persistent Volume | You test the Operator, or want a fast local copy in addition to cloud storage | None | [Persistent Volume](backups-storage-pv.md) |

A persistent volume lives in the same Kubernetes cluster as your database, so it doesn't protect your data if you lose the cluster. For production, use cloud storage, alone or together with a volume.

## How a repository is configured

Each setup guide fills in the same three parts of the `backups.pgbackrest` subsection:

* `repos` names the repository and says where it is: a bucket, a container or a volume claim.
* `configuration` references the Secret with the credentials. You don't need a Secret if you use a volume or S3 with an IAM role on Amazon EKS.
* `global` holds pgBackRest options for the repository, such as its path, `repo2-path`. Without a path, the Operator uses `/pgbackrest/<repository name>`. If several clusters use the same bucket or container, give each cluster its own path. Otherwise, [backups fail in one of them](debug-backups.md#repository-path-shared).

After you configure storage, you choose when backups run: [on a schedule](backups-schedule.md) or [on demand](backups-ondemand.md).
