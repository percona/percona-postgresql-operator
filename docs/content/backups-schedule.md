# Make scheduled backups

Backups schedule is defined on the per-repository basis in the
`backups.pgbackrest.repos` subsection of the `deploy/cr.yaml` file. 

You can supply each repository with a `schedules.<backup type>` key equal to an
actual schedule that you specify in crontab format.
{.power-number}

1. Before you start, make sure you have [configured a backup storage](backups-storage.md).

2. Configure backup schedule in the `deploy/cr.yaml` file. The schedule is specified in crontab format as explained in
   [Custom Resource options](operator.md#backupspgbackrestreposschedulesfull). The repository name must be the same as the one you defined in the [backup storage configuration](backups-storage.md). The following example shows the schedule for `repo1` repository. Update the `name` with your repository:

    ```yaml
    ...
    backups:
      pgbackrest:
        ...
        repos:
        - name: repo1
          schedules:
            full: "0 0 * * 6"
            differential: "0 1 * * 1-6"
          ...
    ```

3. Update the cluster:

    ```bash
    kubectl apply -f deploy/cr.yaml -n <namespace>
    ```

## Verify

The Operator runs the schedule itself. For each scheduled run, it creates a `pg-backup` object with a name that starts with `<cluster-name>-<repo-name>-<backup-type>`.

After the scheduled time passes, list the backups:

```bash
kubectl get pg-backup -n <namespace>
```

??? example "Expected output"

    ``` {.text .no-copy}
    NAME                         CLUSTER    REPO    DESTINATION   STATUS      TYPE   COMPLETED   AGE
    cluster1-repo1-full-rxgp5    cluster1   repo1                 Succeeded   full   41s         55s
    ```

## Next steps

Check that you can restore from your backups. Choose a restore method for your case:

[Restore options :material-arrow-right:](backups-restore.md){.md-button}

## See also

* [Make an on-demand backup](backups-ondemand.md) to take a backup now, for example before an upgrade.
* [Backup retention](backup-retention.md) to control how many backups the repository keeps.
* [Delete a backup](backups-delete.md) to remove backups you no longer need.

