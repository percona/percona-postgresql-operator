# Microsoft Azure Blob Storage

!!! admonition ""

    Azure Blob Storage support is currently in tech preview.

Use [Microsoft Azure Blob Storage :octicons-link-external-16:](https://azure.microsoft.com/en-us/services/storage/blobs/) as a backup repository. pgBackRest authenticates to the container with the storage account name and key that you store in a Kubernetes Secret.

## Before you start

To use Microsoft Azure Blob Storage for backups, you need the following:

* An Azure Storage account and a container in it for backups.
* The name and an access key of the storage account.
* The namespace of your cluster in an environment variable:

    --8<-- "set-namespace.txt"

## Configure the repository {.power-number}

1. Encode the storage account credentials for the repository with base64. The examples use the repository name `repo4`:

    === ":simple-linux: Linux"

        ```bash
        cat <<EOF | base64 --wrap=0
        [global]
        repo4-azure-account=<AZURE_STORAGE_ACCOUNT_NAME>
        repo4-azure-key=<AZURE_STORAGE_ACCOUNT_KEY>
        EOF
        ```

    === ":simple-apple: macOS"

        ```bash
        cat <<EOF | base64
        [global]
        repo4-azure-account=<AZURE_STORAGE_ACCOUNT_NAME>
        repo4-azure-key=<AZURE_STORAGE_ACCOUNT_KEY>
        EOF
        ```

2. Create the Secret manifest, for example `cluster1-pgbackrest-secrets.yaml`. Set `data.azure.conf` to the encoded string:

    ```yaml
    apiVersion: v1
    kind: Secret
    metadata:
      name: cluster1-pgbackrest-secrets
    type: Opaque
    data:
      azure.conf: <base64-encoded-configuration-contents>
    ```

    To store credentials for several repositories in one Secret, add a data key for each.

3. Create the Secret:

    ```bash
    kubectl apply -f cluster1-pgbackrest-secrets.yaml -n $NAMESPACE
    ```

4. In the `deploy/cr.yaml` Custom Resource, configure the `backups.pgbackrest` subsection:

    * In `configuration`, reference the Secret.
    * In `repos`, add the repository with the container name. Use the same repository name as in the credentials.
    * Optional: in [`global`](operator.md#backupspgbackrestglobal), set a path in the container with `repo4-path`, such as `/pgbackrest/postgres-operator/cluster1/repo4`, which includes the namespace and the cluster name. Without it, the Operator uses `/pgbackrest/repo4`. If other clusters use the same container, set a path unique to this cluster. Otherwise, [backups fail in one of the clusters](debug-backups.md#repository-path-shared). If you change the path later, [create the stanza at the new path](debug-backups.md#repository-path-changed) yourself, because the Operator doesn't do it.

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
          repo4-path: /pgbackrest/postgres-operator/cluster1/repo4
        ...
        repos:
        - name: repo4
          azure:
            container: "<YOUR_AZURE_CONTAINER>"
    ```

5. Apply the Custom Resource:

    ```bash
    kubectl apply -f deploy/cr.yaml -n $NAMESPACE
    ```

## Verify

When the Operator can reach the container, it creates the pgBackRest stanza in the repository. Check the repository status:

```bash
kubectl get pg cluster1 -n $NAMESPACE \
  -o jsonpath='{range .status.pgbackrest.repos[*]}{.name}{": stanzaCreated="}{.stanzaCreated}{"\n"}{end}'
```

The `repo4` repository is ready when its line shows `stanzaCreated=true`.

## Next steps

Your repository is ready. To make backups to it regularly, set a schedule:

[Schedule backups :material-arrow-right:](backups-schedule.md){.md-button}

## See also

* [Make an on-demand backup](backups-ondemand.md) to take a backup now, for example before an upgrade.
* [Backup encryption](backup-encryption.md) to encrypt the backups in the storage.
* [Backup retention](backup-retention.md) to control how many backups the repository keeps.
