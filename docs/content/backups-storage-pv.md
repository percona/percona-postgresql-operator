# Persistent Volume

A volume repository keeps backups on a [Persistent Volume :octicons-link-external-16:](https://kubernetes.io/docs/concepts/storage/persistent-volumes/) attached to the pgBackRest repository host Pod. It needs no credentials, and the default Custom Resource already defines one, `repo1`. The volume is in the same Kubernetes cluster as your database, so it doesn't protect your data if you lose the cluster. For that, add a [cloud repository](backups-storage.md#choose-your-storage) too.

## Before you start

You need the following:

* A Storage Class that can provision the volume. Without `storageClassName`, Kubernetes uses the default Storage Class of your cluster.
* The namespace of your cluster in an environment variable:

    --8<-- "set-namespace.txt"

## Configure the repository {.power-number}

1. In the `deploy/cr.yaml` Custom Resource, define the repository in `backups.pgbackrest.repos`. The default configuration looks like this:

    ```yaml
    ...
    backups:
      pgbackrest:
        ...
        repos:
        - name: repo1
          volume:
            volumeClaimSpec:
              accessModes:
              - ReadWriteOnce
              resources:
                requests:
                  storage: 1Gi
    ```

    * Set `storage` to a size that fits your backups and the archived WAL.
    * To use a specific [Storage Class :octicons-link-external-16:](https://kubernetes.io/docs/concepts/storage/storage-classes/), set [`storageClassName`](operator.md#backupspgbackrestreposvolumevolumeclaimspecstorageclassname) in `volumeClaimSpec`.
    * You don't need to set `repo1-path`. The volume is mounted at `/pgbackrest/repo1`, and the Operator uses this path by default. If you set another path, keep it inside this directory. Otherwise, pgBackRest can't create the repository and the cluster has no backups.

2. Apply the Custom Resource:

    ```bash
    kubectl apply -f deploy/cr.yaml -n $NAMESPACE
    ```

## Verify

When the volume is bound, the Operator creates the pgBackRest stanza in the repository. Check the repository status:

```bash
kubectl get pg cluster1 -n $NAMESPACE \
  -o jsonpath='{range .status.pgbackrest.repos[*]}{.name}{": stanzaCreated="}{.stanzaCreated}{"\n"}{end}'
```

The `repo1` repository is ready when its line shows `stanzaCreated=true`.

## Next steps

Your repository is ready. To make backups to it regularly, set a schedule:

[Schedule backups :material-arrow-right:](backups-schedule.md){.md-button}

## See also

* [Make an on-demand backup](backups-ondemand.md) to take a backup now, for example before an upgrade.
* [Backup encryption](backup-encryption.md) to encrypt the backups in the repository.
* [Backup retention](backup-retention.md) to control how many backups the repository keeps.
