---
title: Prepare the DR site for promotion
description: Copy the user and pgBouncer passwords from the Main site to the standby cluster, so applications and pgBouncer can log in after a promotion.
keywords: [standby cluster, disaster recovery, promotion, passwords, pgbouncer, secrets]
---

# Prepare the DR site for promotion

When you promote the standby cluster, the Operator applies the passwords from the DR site's own Secrets. If they differ from the Main site, applications and pgBouncer can't log in to the new primary. Copy the passwords right after you deploy the standby, and again after each password change on the Main site. Then a promotion works without extra steps both when it is planned or not.

## Before you start

* A standby cluster at the DR site. See [Choose a standby type](standby.md#choose-a-standby-type).
* Access to both sites. The commands use the namespaces in environment variables:

    ```bash
    export MAIN_NAMESPACE=main-pg
    export DR_NAMESPACE=dr-pg
    ```

    The examples use the cluster `main` at the Main site and the cluster `dr` at the DR site. When the sites run in different Kubernetes clusters, read from the Main cluster and write to the DR cluster. The commands keep the value in a shell variable in between.

## Copy the user passwords

A standby cluster replicates the users and their passwords from the Main site. While the cluster is read-only, the Operator doesn't apply the passwords from the Disaster Recovery (DR) cluster's own user Secrets. When you promote the cluster, the Operator sets the password of every user in `spec.users` to the value in the DR Secret `<cluster-name>-pguser-<user-name>`. If that value differs from the Main site password, applications that use the Main site credentials can't log in after the promotion.

If you don't set `spec.users`, there is nothing to copy. The DR cluster creates its own default user and database and leaves the default user of the Main site untouched, so the Main site credentials keep working.

For each user that you define in `spec.users`, copy the password from the Main site Secret to the DR Secret:

```bash
PASSWORD_B64=$(kubectl get secret main-pguser-<user-name> -n "${MAIN_NAMESPACE}" \
  -o jsonpath='{.data.password}')

kubectl patch secret dr-pguser-<user-name> -n "${DR_NAMESPACE}" \
  -p "{\"data\":{\"password\":\"${PASSWORD_B64}\"},\"stringData\":{\"verifier\":\"\"}}"
```

The command copies the encoded value as it is, so passwords with quotes, backslashes or non-ASCII characters stay intact. The Operator rebuilds the `verifier` from the new password within a few seconds.

The Operator creates the DR Secret together with the DR cluster, so you can run these commands right after you deploy the standby. The change takes effect when you promote the cluster.

## Copy the pgBouncer password

pgBouncer logs in to PostgreSQL as the `_crunchypgbouncer` user. Its password is in the Secret `<cluster-name>-pgbouncer`. When you promote the DR cluster, the Operator applies this user from the DR Secret, in the same way as the other users. Therefore, copy the pgBouncer password from the Main site to the DR site, so that both sites use the same one. This ensures that pgBouncer can authenticate in the new primary:

```bash
PGBOUNCER_PASSWORD_B64=$(kubectl get secret main-pgbouncer -n "${MAIN_NAMESPACE}" \
  -o jsonpath='{.data.pgbouncer-password}')

PGBOUNCER_VERIFIER_B64=$(kubectl get secret main-pgbouncer -n "${MAIN_NAMESPACE}" \
  -o jsonpath='{.data.pgbouncer-verifier}')

kubectl patch secret dr-pgbouncer -n "${DR_NAMESPACE}" \
  -p "{\"data\":{\"pgbouncer-password\":\"${PGBOUNCER_PASSWORD_B64}\",\"pgbouncer-verifier\":\"${PGBOUNCER_VERIFIER_B64}\"}}"
```

Copy the password and the verifier together. If you copy only the password, the Operator applies the old DR verifier when it promotes the cluster, and pgBouncer can't log in after you swap back. Don't set the verifier to an empty string, as you do for the user Secrets. The Operator then generates a new pgBouncer password and discards the one that you copied.

Repeat the copy after you change a password on the Main site. Clear the verifier after a promotion only if the passwords on the two sites differ. If they differ, for example because a password changed on one site after you copied it, see [Swap back](standby-switchover.md#swap-back).

About a minute after you copy the pgBouncer password, pgBouncer at the DR site can also log in while the cluster is still a standby. Applications then get read-only connections through it until you promote the cluster.

## Verify

Compare the values at both sites. The commands print only whether they match, not the passwords.

For each user in `spec.users`:

```bash
[ "$(kubectl get secret main-pguser-<user-name> -n "${MAIN_NAMESPACE}" -o jsonpath='{.data.password}')" = \
  "$(kubectl get secret dr-pguser-<user-name> -n "${DR_NAMESPACE}" -o jsonpath='{.data.password}')" ] \
  && echo "<user-name>: same" || echo "<user-name>: differs"
```

For pgBouncer, compare the password and the verifier:

```bash
for key in pgbouncer-password pgbouncer-verifier; do
  [ "$(kubectl get secret main-pgbouncer -n "${MAIN_NAMESPACE}" -o jsonpath="{.data.${key}}")" = \
    "$(kubectl get secret dr-pgbouncer -n "${DR_NAMESPACE}" -o jsonpath="{.data.${key}}")" ] \
    && echo "${key}: same" || echo "${key}: differs"
done
```

Every line must say `same`.

## Next steps

The DR site is ready to take over. When the Main site is lost, promote the standby cluster:

[Fail over to the standby cluster :material-arrow-right:](standby-failover.md){.md-button}

## See also

* [Swap roles between the Main and DR sites](standby-switchover.md) for a planned move, which needs the same passwords at both sites.
* [Swap back](standby-switchover.md#swap-back) if the passwords at the two sites differ after a promotion.
