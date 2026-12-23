# Backup retention

The Operator supports setting pgBackRest retention policies for full and
differential backups. When a full backup expires according to the retention
policy, pgBackRest cleans up all the files related to this backup and to the
write-ahead log. Thus, the expiration of a full backup with some incremental backups
based on it results in expiring of all these incremental backups.

You can control backup retention by the following `pgBackRest` options:

* `--<repo name>-retention-full` number of full backups to retain,
* `--<repo name>-retention-diff` number of differential backups to retain.

You can also specify retention type for full backups as `<repo name>-retention-full-type`,
setting it to either `count` (the number of full backups to keep) or `time`
(the number of days to keep a backup for).

You can set both backup type and retention policy for each of 4 repositories
as follows.

```yaml
backups:
    pgbackrest:
...
      global:
        repo1-retention-full: "14"
        repo1-retention-full-type: time
        ...
```

Differential retention can be set in a similar way:

```yaml
backups:
    pgbackrest:
...
      global:
        repo1-retention-diff: "3"
        ...
```

## How retention applies to your backups

* pgBackRest applies retention after each successful backup in a repository, through its [`expire-auto` option :octicons-link-external-16:](https://pgbackrest.org/configuration.html#section-backup/option-expire-auto), which is on by default. Scheduled and on-demand backups run the same backup command, so retention covers both.
* Every full backup in the repository counts toward `retention-full`, including on-demand ones and the initial backup the Operator makes when it creates the cluster. For example, with `repo1-retention-full: "2"`, an on-demand full backup before an upgrade can expire your oldest scheduled full backup, together with the differential and incremental backups that depend on it.
* Backups expire only when a new backup succeeds in that repository. If backups stop or keep failing, nothing expires. Setting or changing a retention option doesn't delete any backups until then.
* When a backup expires, the Operator also deletes its `pg-backup` object. This can happen with a delay.
* Each repository counts only its own backups. Set retention for each repository with its own `repoN-retention-*` options.
* Retention doesn't cover [PVC snapshots](backups-pvc-snapshots.md). Delete old snapshots yourself.

## See also

* [Schedule backups](backups-schedule.md) to make the backups that retention keeps in check.
* [Delete a backup](backups-delete.md) to remove a specific backup before retention does.
