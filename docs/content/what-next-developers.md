---
title: What's next for developers
description: The steps worth taking before an application that uses PostgreSQL managed by the Operator goes to production.
keywords: [production, application, tls, users, backups, failover]
---

# What's next for developers

You have an application talking to the database. These are the things worth doing before you call it production-ready.

* **[Verify the server certificate](connect-from-app.md#connect-over-tls)**: use `sslmode=verify-full` so your application only talks to the real server.
* **[Use a dedicated user](app-credentials.md)**: give each application its own user and database instead of the default user.
* **[Plan for failover](ha-topology.md)**: learn what happens to connections when the primary fails, and retry in your code.
* **[Send reads to the replicas](expose.md#configure-separate-read-and-write-pools)**: take read load off the primary.
* **[Understand backups and restore](backups.md)**: see what point-in-time recovery means for your data.

Operating the cluster rather than building against it? See [What's next for operators](what-next.md).
