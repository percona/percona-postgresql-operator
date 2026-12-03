> For the complete documentation index, see [llms.txt](https://docs.percona.com/percona-operator-for-postgresql/3.1.1/llms.txt).

# Check the logs

Logs provide valuable information. It makes sense to check the logs of the database Pods and the Operator Pod.

If you enable [persistent logging](https://docs.percona.com/percona-operator-for-postgresql/3.1.1/persistent-logging.md), the Operator also runs a `logs` (Fluent Bit) sidecar container on each PostgreSQL instance Pod. That sidecar streams collected PostgreSQL and pgBackRest log records to its own stdout, and the source files remain on the instance data volume across Pod restarts.

The following flags are helpful for checking the logs with the `kubectl logs` command:

| Flag                                 | Description                                                                                                                                                                                                                                         |
| ------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `-c`, `--container=<container-name>` | Print log of a specific container in case of multiple containers in a Pod                                                                                                                                                                           |
| `-f`, `--follow`                     | Follows the logs for a live output                                                                                                                                                                                                                  |
| `--since=<time>`                     | Print logs newer than the specified time, for example: `--since="10s"`                                                                                                                                                                              |
| `--timestamps`                       | Print timestamp in the logs (timezone is taken from the container)                                                                                                                                                                                  |
| `-p`, `--previous`                   | Print previous instantiation of a container. This is extremely useful in case of container restart, where there is a need to check the logs on why the container restarted. Logs of previous instantiation might not be available in all the cases. |

In the following examples we will access containers of the `cluster1-instance1-b5mr-0` Pod.

- Check logs of the `database` container:

  ```bash
  kubectl logs cluster1-instance1-b5mr-0 --container database
  ```

- Check logs of the `pgbackrest` container:

  ```bash
  kubectl logs cluster1-instance1-b5mr-0 --container pgbackrest
  ```

- Check logs streamed by the Fluent Bit `logs` sidecar (when [persistent logging](https://docs.percona.com/percona-operator-for-postgresql/3.1.1/persistent-logging.md) is enabled):

  ```bash
  kubectl logs cluster1-instance1-b5mr-0 --container logs
  ```

- Filter logs of the `database` container which are not older than 600 seconds:

  ```bash
  kubectl logs cluster1-instance1-b5mr-0 --container database --since=600s
  ```

- Check logs of a previous instantiation of the `database` container, if any:

  ```bash
  kubectl logs cluster1-instance1-b5mr-0 --container database --previous
  ```

## Increase pgBackRest log verbosity

The pgBackRest tool used for backups [supports different log verbosity levels](https://pgbackrest.org/configuration.html#section-log/option-log-level-stderr) . By default, it logs warnings and errors, but sometimes fixing backup/restore issues can be simpler when you get more debugging information from it.

Log verbosity is controlled by pgBackRest [–log-level-stderr](https://pgbackrest.org/configuration.html#section-log/option-log-level-stderr) option.

You can add it to the `deploy/backup.yaml` file to use it with [on-demand backups](https://docs.percona.com/percona-operator-for-postgresql/3.1.1/backups-ondemand.md) as follows:

```yaml
apiVersion: pgv2.percona.com/v2
kind: PerconaPGBackup
metadata:
  name: backup1
spec:
  pgCluster: cluster1
  repoName: repo1
  options:
  - --log-level-stderr=debug
```
