---
title: Connection examples
description: Connect to PostgreSQL managed by the Operator from Node.js, Python and Go, with the connection string from the user Secret and server certificate verification.
keywords: [node.js, python, go, psycopg, pgx, connection string, tls]
---

# Connection examples

These examples connect to the cluster from Node.js, Python and Go. Each one reads the connection string from the `DATABASE_URL` environment variable and verifies the server certificate.

## Before you start

* A user Secret. See [Get credentials for your app](app-credentials.md).
* The application runs in the same Kubernetes cluster, deployed as [Use the connection string in your application](connect-from-app.md#use-the-connection-string-in-your-application) shows. That Deployment sets `DATABASE_URL`, mounts the certificate authority at `/etc/pg-ca/ca.crt`, and sets `PGSSLMODE=verify-full` and `PGSSLROOTCERT=/etc/pg-ca/ca.crt`. From outside Kubernetes, see [Connect from your laptop or CI](connect-from-outside.md).

## Node.js

Uses the [`pg` :octicons-link-external-16:](https://node-postgres.com/) package:

```javascript
const fs = require('fs');
const { Client } = require('pg');

async function main() {
  const client = new Client({
    connectionString: process.env.DATABASE_URL,
    ssl: { ca: fs.readFileSync(process.env.PGSSLROOTCERT, 'utf8') },
  });
  await client.connect();
  const res = await client.query('SELECT version()');
  console.log(res.rows[0].version);
  await client.end();
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
```

Passing `ssl.ca` turns on certificate and host name checks.

## Python

Uses [psycopg 3 :octicons-link-external-16:](https://www.psycopg.org/psycopg3/docs/), which reads `PGSSLMODE` and `PGSSLROOTCERT` from the environment:

```python
import os
import psycopg

with psycopg.connect(os.environ["DATABASE_URL"]) as conn:
    print(conn.execute("SELECT version()").fetchone()[0])
```

## Go

Uses [pgx :octicons-link-external-16:](https://github.com/jackc/pgx), which also reads `PGSSLMODE` and `PGSSLROOTCERT`. The current pgx v5 release needs Go 1.25 or later:

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"
)

func main() {
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close(ctx)

	var version string
	if err := conn.QueryRow(ctx, "SELECT version()").Scan(&version); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(version)
}
```

## Retries and connection pooling

* **Retry on connection errors, and set a client timeout.** During a failover, writes are unavailable until a replica takes over, and a client connected through pgBouncer may get no error at all. See [What your application sees during a failover](connect-from-app.md#what-your-application-sees-during-a-failover).
* **Keep the application pool small.** pgBouncer already pools connections to PostgreSQL, so a few connections per application instance are usually enough. The Operator keeps pgBouncer's default limits: each pgBouncer Pod accepts up to 100 client connections (`max_client_conn`) and opens up to 20 connections to PostgreSQL for each user and database pair (`default_pool_size`). With the default 3 pgBouncer Pods, keep the total of all application pools well below 300 connections. To raise the limits, ask your platform team to set them in `spec.proxy.pgBouncer.config.global`.
* **Check the pgBouncer pool mode.** The default is `session`, where prepared statements, `SET` and other session features work as usual. If your cluster uses `transaction` mode, don't rely on `SET`, temporary tables, session-level advisory locks, `LISTEN` or prepared statements. Connect to the primary with the `uri` key instead.

## Next steps

If a connection fails, find the error you see and its fix.

[Troubleshoot connection issues :material-arrow-right:](troubleshoot-connection.md){.md-button}
