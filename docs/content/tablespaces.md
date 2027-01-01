# Use tablespaces

A tablespace lets PostgreSQL store some tables, indexes or databases outside the main data directory, on a separate volume. Use tablespaces to:

* put heavily used tables or indexes on fast storage, and archive data on cheaper, slower storage;
* add space when the data volume is full and you can't expand it;
* keep a tablespace layout when you move an existing database to Kubernetes.

To place whole Pods on specific nodes or storage instead, use [Pod scheduling constraints](constraints.md).

![Each tablespace is a separate Persistent Volume, mounted into the database container under /tablespaces](assets/images/tablespaces.svg)

Setting up a tablespace takes two steps:

1. **In the Custom Resource**, you add a tablespace volume. The Operator creates the volume and mounts it into every PostgreSQL Pod of the instance set.
2. **In PostgreSQL**, you create the tablespace on that volume and then place tables, indexes or databases in it.

## Before you start

* A running cluster. The examples use `cluster1`.

## Add tablespace storage

Configure the volume in the [`spec.instances.tablespaceVolumes`](operator.md#instancestablespacevolumesname) section of the instance set. The `name` must start with a lowercase letter and contain only lowercase letters and digits. It becomes part of the volume name and of the mount path `/tablespaces/<name>`.

=== ":simple-kubernetes: kubectl"

    1. Edit the `deploy/cr.yaml` file. Specify the volume name, access mode and size. This example creates a 1 GiB volume named `user`. See [Persistent Volumes :octicons-link-external-16:](https://kubernetes.io/docs/concepts/storage/persistent-volumes/) in the Kubernetes documentation for the other options:

        ```yaml
        spec:
          instances:
            ...
            tablespaceVolumes:
              - name: user
                dataVolumeClaimSpec:
                  accessModes:
                    - 'ReadWriteOnce'
                  resources:
                    requests:
                      storage: 1Gi
        ```

    2. Apply the configuration:

        ```bash
        kubectl apply -f deploy/cr.yaml -n <namespace>
        ```

=== ":simple-helm: Helm"

    1. Create or update the existing `values.yaml` file and specify the tablespace storage configuration:
     
        * the name for the storage
        * access mode
        * resource requests
       
        Refer to [official Kubernetes documentation on Persistent Volumes](https://kubernetes.io/docs/concepts/storage/persistent-volumes/) for details. 
     
        This example configuration shows how to create tablespace storage 1 GiB in size:
     
        ```yaml title="my-values.yaml"
        instances:
        - name: instance1
          replicas: 3
          dataVolumeClaimSpec:
            accessModes:
              - ReadWriteOnce
            resources:
              requests:
                storage: 5Gi
          tablespaceVolumes:
            - name: user
              dataVolumeClaimSpec:
                accessModes:
                  - 'ReadWriteOnce'
                resources:
                  requests:
                    storage: 1Gi
        ```
    
    2. Update your release object for the database cluster:
        
        ```bash
        helm upgrade -f my-values.yaml <release-name> percona/pg-db -n <namespace>
        ```

    3. Check if your settings took effect:
   
        ```bash
        helm get values <release-name> -n <namespace>
        ```

        ??? example "Expected output"

            ```{.yaml .no-copy}
            USER-SUPPLIED VALUES:
            instances:
            - dataVolumeClaimSpec:
                accessModes:
                - ReadWriteOnce
                resources:
                  requests:
                    storage: 5Gi
              name: instance1
              replicas: 3
              tablespaceVolumes:
              - dataVolumeClaimSpec:
                  accessModes:
                  - ReadWriteOnce
                  resources:
                    requests:
                      storage: 1Gi
                name: user
            ```

The Operator creates a volume for each PostgreSQL instance of the set and mounts it at `/tablespaces/user`. To mount the new volumes on an existing cluster, the Operator restarts the database Pods of the instance set one at a time. It restarts the standbys first, then switches the primary to a standby that already runs with the change, and restarts the former primary last. Writes stop for a short time while the primary changes. During that time, clients that connect through pgBouncer can get `server login has been failing, cached error: ... (server_login_retry)` from some pgBouncer Pods.

## Create a tablespace in PostgreSQL

Connect to the primary as a superuser. Get the primary Pod and start `psql`:

```bash
PRIMARY=$(kubectl get pod -n <namespace> \
  -l postgres-operator.crunchydata.com/cluster=cluster1,postgres-operator.crunchydata.com/role=primary \
  -o jsonpath='{.items[0].metadata.name}')

kubectl exec -it -n <namespace> "$PRIMARY" -c database -- psql
```

Create the tablespace in the `data` directory of the mount point, `/tablespaces/<name>/data`:

```sql
CREATE TABLESPACE user121 LOCATION '/tablespaces/user/data';
```

Then create objects in it. Add `TABLESPACE <tablespace-name>` to `CREATE TABLE`, `CREATE INDEX` or `CREATE DATABASE`:

```sql
CREATE TABLE products (
    product_sku character(10),
    quantity int,
    manufactured_date timestamptz)
TABLESPACE user121;
```

The user who creates objects in the tablespace needs the `CREATE` privilege on it. To make a tablespace the default for later `CREATE TABLE` and `CREATE INDEX` statements in a session, run `SET default_tablespace = user121;`. Set it to an empty string to go back to the default.

## Verify

List the tablespaces and their locations:

```sql
SELECT spcname, pg_tablespace_location(oid) FROM pg_tablespace;
```

The tablespace appears with the location `/tablespaces/user/data`.

## Delete a tablespace

Neither the Operator nor PostgreSQL deletes a tablespace for you. PostgreSQL drops a tablespace only when no object in any database uses it.
{.power-number}

1. Find the objects in the tablespace. Run the query in each database that may use it:

    ```sql
    SELECT relname FROM pg_class
    WHERE reltablespace = (SELECT oid FROM pg_tablespace WHERE spcname = 'user121');
    ```

2. Drop or move these objects. For example, `ALTER TABLE products SET TABLESPACE pg_default;` moves a table back to the main data directory.

3. As a superuser on the primary, drop the tablespace:

    ```sql
    DROP TABLESPACE user121;
    ```

4. Remove the volume from the `tablespaceVolumes` section of the Custom Resource and apply it. To unmount the volume, the Operator restarts the database Pods of the instance set one at a time. It restarts the standbys first, then switches the primary to a standby that already runs with the change, and restarts the former primary last. Writes stop for a short time while the primary changes, about 10 seconds in a test on a small cluster. During that time, clients that connect through pgBouncer can get `server login has been failing, cached error: ... (server_login_retry)` from some pgBouncer Pods.

5. The volumes stay after you remove them from the Custom Resource. If you add a tablespace volume with the same name later, the Operator reuses them. To free the storage, delete them. Their names end with `-<name>-tablespace`, for example `cluster1-instance1-abcd-user-tablespace`:

    ```bash
    kubectl get pvc -n <namespace> | grep -- '-user-tablespace'
    kubectl delete pvc <pvc-name> -n <namespace>
    ```

## See also

* [Known limitations](limitations.md#data-management) for tablespace deletion.
* [Scale storage](scaling-vertical.md#scale-storage) to grow the main data volume instead.
