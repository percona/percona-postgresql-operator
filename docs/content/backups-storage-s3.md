# Amazon S3 storage

Use [Amazon S3 :octicons-link-external-16:](https://aws.amazon.com/s3/) or an S3-compatible service, such as SeaweedFS, to keep your backups in object storage outside the Kubernetes cluster. If you lose the cluster, you can still restore from the bucket.

## Before you start

To use Amazon S3 or an S3-compatible service for backups, you need the following:

* A bucket and the region where it is.
* For S3-compatible storage, the endpoint URL of the service.
* One way to authenticate to the bucket:

    * **S3 access keys** stored in a Kubernetes Secret. This works on any Kubernetes platform and is the only option for S3-compatible services. You manage and rotate the keys yourself.
    * **[IAM role for Service Accounts (IRSA) :octicons-link-external-16:](https://docs.aws.amazon.com/eks/latest/userguide/iam-roles-for-service-accounts.html)** on Amazon EKS. pgBackRest authenticates with the identity of its Pod, and AWS gives it temporary credentials, so you don't store keys.

* The namespace of your cluster in an environment variable:

    --8<-- "set-namespace.txt"

## Choose the bucket region

pgBackRest archives write-ahead logs (WAL) to the repository all the time, and a backup waits for the WAL it needs. By default, pgBackRest waits up to 60 seconds for each WAL segment to reach the repository, set by its [`archive-timeout` option :octicons-link-external-16:](https://pgbackrest.org/configuration.html#section-archive/option-archive-timeout). A bucket far from your cluster slows archiving, and a backup fails when a segment takes longer than that.

Keep the bucket in the same region as your cluster. To keep a copy in another region, use [Amazon S3 Cross-Region Replication :octicons-link-external-16:](https://docs.aws.amazon.com/AmazonS3/latest/userguide/replication.html).

## Configure the repository

The examples use the repository name `repo2`. Use the same name in the Secret, in `global` and in `repos`.

!!! note

    If you configure both an IAM role and S3 keys in a Secret, pgBackRest uses the keys from the Secret.

=== "S3 access keys"

    Store the keys in a Secret and reference it in the Custom Resource.
    {.power-number}

    1. Encode the S3 credentials for the repository with base64:

        === ":simple-linux: Linux"

            ```bash
            cat <<EOF | base64 --wrap=0
            [global]
            repo2-s3-key=<YOUR_AWS_S3_KEY>
            repo2-s3-key-secret=<YOUR_AWS_S3_KEY_SECRET>
            EOF
            ```

        === ":simple-apple: macOS"

            ```bash
            cat <<EOF | base64
            [global]
            repo2-s3-key=<YOUR_AWS_S3_KEY>
            repo2-s3-key-secret=<YOUR_AWS_S3_KEY_SECRET>
            EOF
            ```

    2. Create the Secret manifest, for example `cluster1-pgbackrest-secrets.yaml`. Set `data.s3.conf` to the encoded string from the previous step:

        ```yaml
        apiVersion: v1
        kind: Secret
        metadata:
          name: cluster1-pgbackrest-secrets
        type: Opaque
        data:
          s3.conf: <base64-encoded-configuration-contents>
        ```

        To store credentials for several repositories in one Secret, add a data key for each.

    3. Create the Secret:

        ```bash
        kubectl apply -f cluster1-pgbackrest-secrets.yaml -n $NAMESPACE
        ```

    4. In the `deploy/cr.yaml` Custom Resource, configure the `backups.pgbackrest` subsection:

        * In `configuration`, reference the Secret.
        * In `repos`, add the repository with the bucket and region. For S3-compatible storage, also set the endpoint.
        * Optional: in [`global`](operator.md#backupspgbackrestglobal), set a path in the bucket with `repo2-path`, such as `/pgbackrest/postgres-operator/cluster1/repo2`, which includes the namespace and the cluster name. Without it, the Operator uses `/pgbackrest/repo2`. If other clusters use the same bucket, set a path unique to this cluster. Otherwise, [backups fail in one of the clusters](debug-backups.md#repository-path-shared). If you change the path later, [create the stanza at the new path](debug-backups.md#repository-path-changed) yourself, because the Operator doesn't do it.
        * For S3-compatible storage, also set in `global`:

            * [`repo2-s3-uri-style` :octicons-link-external-16:](https://pgbackrest.org/configuration.html#section-repository/option-repo-s3-uri-style) to `path`. Most S3-compatible services need it. Without it, backup jobs may log a "host not found" error.
            * `repo2-storage-verify-tls` to `y`, so pgBackRest checks the service's TLS certificate.
            * Any other [repository options :octicons-link-external-16:](https://pgbackrest.org/configuration.html#section-repository) your service needs.

        === ":fontawesome-brands-aws: Amazon S3 storage"

            ```yaml
            ...
            backups:
              pgbackrest:
                ...
                configuration:
                  - secret:
                      name: cluster1-pgbackrest-secrets
                ...
                global:
                  repo2-path: /pgbackrest/postgres-operator/cluster1/repo2
                ...
                repos:
                - name: repo2
                  s3:
                    bucket: "<YOUR_AWS_S3_BUCKET_NAME>"
                    region: "<YOUR_AWS_S3_REGION>"
            ```

        === ":simple-minio: S3-compatible storage"

            ```yaml
            ...
            backups:
              pgbackrest:
                ...
                configuration:
                  - secret:
                      name: cluster1-pgbackrest-secrets
                ...
                global:
                  repo2-path: /pgbackrest/postgres-operator/cluster1/repo2
                  repo2-storage-verify-tls: "y"
                  repo2-s3-uri-style: path
                ...
                repos:
                - name: repo2
                  s3:
                    bucket: "<YOUR_S3_BUCKET_NAME>"
                    endpoint: "<YOUR_S3_ENDPOINT>"
                    region: "<YOUR_S3_REGION>"
            ```

    5. Apply the Custom Resource:

        ```bash
        kubectl apply -f deploy/cr.yaml -n $NAMESPACE
        ```

=== "IAM role for Service Account"

    Create the role in AWS, then point the cluster to it.
    {.power-number}

    1. Create an IAM role for the OIDC provider of your EKS cluster and attach a policy that allows access to the bucket. See the [AWS documentation :octicons-link-external-16:](https://docs.aws.amazon.com/eks/latest/userguide/associate-service-account-role.html).

    2. In the `deploy/cr.yaml` Custom Resource:

        * Annotate the cluster with the Amazon Resource Name (ARN) of the role in `metadata.annotations`.
        * In `global`, set `repo2-s3-key-type` to `web-id`. Optionally, set the path with `repo2-path`, as the "S3 access keys" tab describes.
        * In `repos`, add the repository with the bucket and region.

        ```yaml
        spec:
          crVersion: {{ release }}
          metadata:
            annotations:
              eks.amazonaws.com/role-arn: arn:aws:iam::1191:role/role-pgbackrest-access-s3-bucket
          ...
          backups:
            pgbackrest:
              ...
              global:
                repo2-path: /pgbackrest/postgres-operator/cluster1/repo2
                repo2-s3-key-type: web-id
              ...
              repos:
              - name: repo2
                s3:
                  bucket: "<YOUR_AWS_S3_BUCKET_NAME>"
                  region: "<YOUR_AWS_S3_REGION>"
        ```

    3. Apply the Custom Resource:

        ```bash
        kubectl apply -f deploy/cr.yaml -n $NAMESPACE
        ```

## Verify

When the Operator can reach the bucket, it creates the pgBackRest stanza in the repository. Check the repository status:

```bash
kubectl get pg cluster1 -n $NAMESPACE \
  -o jsonpath='{range .status.pgbackrest.repos[*]}{.name}{": stanzaCreated="}{.stanzaCreated}{"\n"}{end}'
```

The repository is ready when its line shows `stanzaCreated=true`.

## Next steps

Your repository is ready. To make backups to it regularly, set a schedule:

[Schedule backups :material-arrow-right:](backups-schedule.md){.md-button}

## See also

* [Make an on-demand backup](backups-ondemand.md) to take a backup now, for example before an upgrade.
* [Backup encryption](backup-encryption.md) to encrypt the backups in the bucket.
* [Backup retention](backup-retention.md) to control how many backups the repository keeps.
