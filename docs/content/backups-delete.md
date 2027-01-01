# Delete the unneeded backup

The maximum amount of stored backups is controlled by the [retention policies](backup-retention.md).
Older backups are automatically deleted. 

To delete a backup manually, remove both its files from the repository and its `pg-backup` object. Deleting only the `pg-backup` object leaves the backup files in the repository, where they continue to take up storage.

!!! warning

    You can't recover deleted backup files. pgBackRest also deletes all backups that depend on the deleted one.

    If you set [`repoN-retention-full`](backup-retention.md), pgBackRest also deletes the archived WAL that the remaining backups don't need. You can then no longer make a [point-in-time recovery](backups-pitr.md) to the time that this WAL covers.

You can't delete the only full backup in a repository. Make another full backup first.

To delete a backup:
{.power-number}

1. List the backups and find the name of the one to delete:

    ```bash
    kubectl get pg-backup -n <namespace>
    ```

2. Get the label of this backup in the repository:

    ```bash
    kubectl get pg-backup <backup-name> -n <namespace> -o jsonpath='{.status.backupName}'
    ```

    ??? example "Sample output"

        ``` {.text .no-copy}
        20261223-150558F
        ```

3. Delete the backup files. Replace `<backup-label>` with the label from the previous step. Set `--repo` to the number of the repository that stores the backup: `1` for `repo1`, `2` for `repo2`, and so on:

    ```bash
    kubectl exec -n <namespace> <cluster-name>-repo-host-0 -c pgbackrest -- \
      pgbackrest expire --stanza=db --repo=1 --set=<backup-label>
    ```

4. Delete the `pg-backup` object. If other backups depended on the deleted one, delete their objects too. The Operator may have already deleted these objects, so the command ignores the missing ones:

    ```bash
    kubectl delete pg-backup/<backup-name> -n <namespace> --ignore-not-found
    ```

5. Check that the backup is no longer in the repository:

    ```bash
    kubectl exec -n <namespace> <cluster-name>-repo-host-0 -c pgbackrest -- \
      pgbackrest info --stanza=db
    ```

## Delete backups on cluster deletion

You can enable [`percona.com/delete-backups` finalizer](operator.md#finalizers-delete-backups) in the Custom Resource (turned off by default) to ensure that all backups are removed when the cluster is deleted.
If the finalizer is enabled, the Operator will delete all the backups from all the configured repos on cluster deletion. Besides removing all the physical backup files, finalizer will also delete all `pg-backup` objects.

!!! warning

    This `percona.com/delete-backups` finalizer is in tech preview state, and it is not yet recommended for production environments.
