---
title: Troubleshoot backup failures
description: Find out why backups and WAL archiving fail in a cluster managed by the Operator, and fix the cause.
keywords: [backup, pgbackrest, stanza, repository path, wal archiving, troubleshooting]
---

# Troubleshoot backup failures

This page helps you fix backups that fail although the cluster is running. The examples use the `cluster1` cluster and the `repo2` repository.

The cluster status doesn't show these failures: the cluster stays `ready` and the repository still shows `stanzaCreated=true`. A failing on-demand backup stays in the `Running` status while its Job retries. To find the error, check the logs of the backup Job:
{.power-number}

1. Get the name of the Job:

    ```bash
    kubectl get pg-backup <backup-name> -n <namespace> -o jsonpath='{.status.jobName}'
    ```

2. Check its logs:

    ```bash
    kubectl logs job/<job-name> -n <namespace>
    ```

Then find the error in the following sections.

## Backups fail after you change the repository path { #repository-path-changed }

**Symptom:** After you change `repoN-path` in `spec.backups.pgbackrest.global`, the backup Job logs show this error:

```{.text .no-copy}
ERROR: [055]: unable to load info file '<new-path>/backup/db/backup.info' or '<new-path>/backup/db/backup.info.copy'
HINT: has a stanza-create been performed?
```

**Recovers by itself:** No.

**Risk to data:** Your database isn't affected, but WAL archiving to this repository fails too. WAL files accumulate in the data volume until you fix the problem.

**Cause:** The Operator doesn't create a pgBackRest stanza at the new path.

**Fix:**

1. Find the primary Pod:

    ```bash
    kubectl get pod -n <namespace> \
      -l postgres-operator.crunchydata.com/cluster=cluster1,postgres-operator.crunchydata.com/role=primary
    ```

2. Check that the Pod uses the new path. It can take about a minute after you apply the change. Set `--repo` to the number of your repository:

    ```bash
    kubectl exec -n <namespace> <primary-pod> -c database -- \
      pgbackrest --stanza=db --repo=2 info
    ```

    Continue when the output shows `missing stanza path`:

    ```{.text .no-copy}
    stanza: db
        status: error (missing stanza path)
    ```

3. Create the stanza:

    ```bash
    kubectl exec -n <namespace> <primary-pod> -c database -- \
      pgbackrest --stanza=db stanza-create
    ```

4. [Make a full backup](backups-ondemand.md) with the `--type=full` option to have a backup at the new path.

The backups at the old path stay in the storage, but the Operator deletes their `pg-backup` objects. If you return to the old path, the objects don't come back. Make a new full backup there too: the WAL archived in the meantime is missing from the old path, so you can't recover from its older backups to a time after the path change.

## Backups fail after another cluster uses the same repository path { #repository-path-shared }

**Symptom:** Backups worked before, and now the backup Job logs show this error:

```{.text .no-copy}
ERROR: [051]: PostgreSQL version 18, system-id 7722533914456469612 do not match stanza version 18, system-id 7722534497746686059
HINT: is this the correct stanza?
```

**Recovers by itself:** No.

**Risk to data:** Your database isn't affected, but WAL archiving to this repository fails too. WAL files accumulate in the data volume, and you can't recover to a point in time after the failure started.

**Cause:** A newer cluster stores its backups in the same bucket or container at the same path, and took over the repository. This happens when both clusters use the default path, `/pgbackrest/<repository name>`, even if their names or namespaces differ. Backups in the newer cluster work.

**Fix:**

1. In the `deploy/cr.yaml` Custom Resource of the failing cluster, set a path that no other cluster uses:

    ```yaml
    spec:
      backups:
        pgbackrest:
          global:
            repo2-path: /pgbackrest/<namespace>/cluster1/repo2
    ```

2. Apply the Custom Resource:

    ```bash
    kubectl apply -f deploy/cr.yaml -n <namespace>
    ```

3. Create the stanza at the new path and make a full backup. See [Backups fail after you change the repository path](#repository-path-changed) for the steps.

For other issues, see [Troubleshooting](debug.md).
