# Make an on-demand backup

An on-demand backup runs once, when you create a `PerconaPGBackup` object. Make one before a risky change, such as an upgrade or a schema migration, or when you need a restore point outside the schedule. For backups that run on their own, see [Schedule backups](backups-schedule.md).

## Before you start

* A running cluster. The examples use `cluster1`.
* A backup repository defined in the `backups.pgbackrest.repos` subsection of the Custom Resource. To set one up, see [Configure storage for backups](backups-storage.md).
* The namespace of your cluster in an environment variable:

    --8<-- "set-namespace.txt"

## Make a backup {.power-number}

1. Create the backup configuration file. You can start from the example [deploy/backup.yaml :octicons-link-external-16:](https://raw.githubusercontent.com/percona/percona-postgresql-operator/v{{ release }}/deploy/backup.yaml):

    ```yaml title="backup.yaml"
    apiVersion: pgv2.percona.com/v2
    kind: PerconaPGBackup
    metadata:
      name: backup1
    spec:
      pgCluster: cluster1
      repoName: repo1
    #  options:
    #  - --type=full
    ```

    * `pgCluster` is the name of your cluster.
    * `repoName` is one of the repositories defined in `backups.pgbackrest.repos`, such as `repo1`.
    * `options` takes [pgBackRest command line options :octicons-link-external-16:](https://pgbackrest.org/command.html#command-backup). For example, `--type=full` makes a full backup. Without `--type`, pgBackRest makes an incremental backup, or a full one if the repository has none yet.

    The Operator copies the repository name and options from this object to the `backups.pgbackrest.manual` subsection of the cluster's Custom Resource when the backup starts. You don't need to edit that subsection, and any values you set there are replaced.

2. Start the backup:

    ```bash
    kubectl apply -f backup.yaml -n $NAMESPACE
    ```

    ??? example "Expected output"

        ``` {.text .no-copy}
        perconapgbackup.pgv2.percona.com/backup1 created
        ```

## Verify

A backup takes time, depending on the size of your data. Check its status:

```bash
kubectl get pg-backup backup1 -n $NAMESPACE
```

The backup is complete when its status is `Succeeded`.

??? example "Expected output"

    ``` {.text .no-copy}
    NAME      CLUSTER    REPO    DESTINATION   STATUS      TYPE   COMPLETED   AGE
    backup1   cluster1   repo1                 Succeeded   incr   3m38s       3m53s
    ```

To list all backups of the clusters in the namespace, run `kubectl get pg-backup -n $NAMESPACE`.

## Troubleshooting

### The backup doesn't start while another backup runs

**Cause:** The Operator runs one backup per cluster at a time. A new backup waits until the running one finishes. While it waits, its `STATUS` column is empty.

**Fix:** Wait for the running backup to finish. To see which backups are running, list them with `kubectl get pg-backup -n $NAMESPACE`. To confirm that a backup is waiting, run `kubectl describe pg-backup <backup-name> -n $NAMESPACE` and look for the `LeaseAlreadyHeld` reason in the conditions.

For other failures, see [Troubleshooting](debug.md).

## Next steps

Check that you can restore from your backups. Choose a restore method for your case:

[Restore options :material-arrow-right:](backups-restore.md){.md-button}

## See also

* [Schedule backups](backups-schedule.md) to make backups on a regular basis.
* [Backup retention](backup-retention.md) to control how many backups the repository keeps.
* [Delete a backup](backups-delete.md) to remove backups you no longer need.
