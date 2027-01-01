# Google Cloud Storage

Use [Google Cloud Storage :octicons-link-external-16:](https://cloud.google.com/storage) as a backup repository. pgBackRest authenticates to the bucket with a Google service account key that you store in a Kubernetes Secret.

## Before you start

To use Google Cloud Storage service for backups, you need the following:

* A bucket.
* A Google service account with access to the bucket.
* The namespace of your cluster in an environment variable:

    --8<-- "set-namespace.txt"

## Configure the repository {.power-number}

1. Create a key for the service account, as the [Google Cloud documentation :octicons-link-external-16:](https://cloud.google.com/iam/docs/creating-managing-service-account-keys) describes. In the Google Cloud console, go to *IAM & Admin* → *Service Accounts*, select your account, then *KEYS* → *ADD KEY* → *Create new key* → *JSON*. Save the downloaded file as `gcs-key.json`.

    ![Service account key in Google Cloud console](assets/images/gcs-service-account.svg)

2. Create the `gcs.conf` file. It tells pgBackRest where to find the key. The examples use the repository name `repo3`:

    ```ini title="gcs.conf"
    [global]
    repo3-gcs-key=/etc/pgbackrest/conf.d/gcs-key.json
    ```

3. Encode `gcs-key.json` and `gcs.conf` with base64. Run the command once for each file:

    === ":simple-linux: Linux"

        ```bash
        base64 --wrap=0 <filename>
        ```

    === ":simple-apple: macOS"

        ```bash
        base64 -i <filename>
        ```

4. Create the Secret manifest, for example `cluster1-pgbackrest-secrets.yaml`, with both encoded files:

    ```yaml
    apiVersion: v1
    kind: Secret
    metadata:
      name: cluster1-pgbackrest-secrets
    type: Opaque
    data:
      gcs-key.json: <base64-encoded-json-file-contents>
      gcs.conf: <base64-encoded-conf-file-contents>
    ```

    To store credentials for several repositories in one Secret, add a data key for each.

5. Create the Secret:

    ```bash
    kubectl apply -f cluster1-pgbackrest-secrets.yaml -n $NAMESPACE
    ```

6. In the `deploy/cr.yaml` Custom Resource, configure the `backups.pgbackrest` subsection:

    * In `configuration`, reference the Secret.
    * In `repos`, add the repository with the bucket name. Use the repository name from `gcs.conf`.
    * Optional: in [`global`](operator.md#backupspgbackrestglobal), set a path in the bucket with `repo3-path`, such as `/pgbackrest/postgres-operator/cluster1/repo3`, which includes the namespace and the cluster name. Without it, the Operator uses `/pgbackrest/repo3`. If other clusters use the same bucket, set a path unique to this cluster. Otherwise, [backups fail in one of the clusters](debug-backups.md#repository-path-shared). If you change the path later, [create the stanza at the new path](debug-backups.md#repository-path-changed) yourself, because the Operator doesn't do it.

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
          repo3-path: /pgbackrest/postgres-operator/cluster1/repo3
        ...
        repos:
        - name: repo3
          gcs:
            bucket: "<YOUR_GCS_BUCKET_NAME>"
    ```

7. Apply the Custom Resource:

    ```bash
    kubectl apply -f deploy/cr.yaml -n $NAMESPACE
    ```

## Verify

When the Operator can reach the bucket, it creates the pgBackRest stanza in the repository. Check the repository status:

```bash
kubectl get pg cluster1 -n $NAMESPACE \
  -o jsonpath='{range .status.pgbackrest.repos[*]}{.name}{": stanzaCreated="}{.stanzaCreated}{"\n"}{end}'
```

The `repo3` repository is ready when its line shows `stanzaCreated=true`.

## Next steps

Your repository is ready. To make backups to it regularly, set a schedule:

[Schedule backups :material-arrow-right:](backups-schedule.md){.md-button}

## See also

* [Make an on-demand backup](backups-ondemand.md) to take a backup now, for example before an upgrade.
* [Backup encryption](backup-encryption.md) to encrypt the backups in the storage.
* [Backup retention](backup-retention.md) to control how many backups the repository keeps.
