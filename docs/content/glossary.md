---
title: Glossary
description: Definitions of the PostgreSQL, pgBackRest and Kubernetes terms used in the Percona Operator for PostgreSQL documentation.
keywords: [glossary, terms, pgbackrest, stanza, wal, repository]
---

# Glossary

This page explains the terms used in the Operator documentation. The examples use a cluster named `cluster1`.

## Backup repository {: #backup-repository}

A storage location where pgBackRest keeps the backups and the archived [write-ahead logs](#wal) of a cluster. It is a bucket in cloud storage or a Persistent Volume in your Kubernetes cluster. A cluster can have up to four repositories, `repo1` to `repo4`, defined in the `backups.pgbackrest.repos` subsection of the Custom Resource.

See [Backup and restore](backups.md#backup-repositories).

## Repository host {: #repository-host}

The Pod that runs pgBackRest beside your cluster, named `cluster1-repo-host-0`. The Operator creates it from a StatefulSet. A [repository](#backup-repository) on a Persistent Volume is mounted in this Pod. The PostgreSQL Pods reach it through the headless Service `cluster1-pods`.

See [Backup and restore](backups.md#backup-repositories).

## Stanza {: #stanza}

pgBackRest's name for one PostgreSQL cluster inside a [repository](#backup-repository): its backups, its [WAL archive](#wal-archive) and the PostgreSQL version and system ID they belong to. Backups and WAL archiving work only after the stanza exists. The Operator creates it and names it `db`. The `stanzaCreated` field of each repository in the cluster status shows whether it exists.

See [Troubleshoot backup failures](debug-backups.md).

## WAL archive {: #wal-archive}

The copies of [write-ahead log](#wal) files that pgBackRest stores in each [repository](#backup-repository). The primary archives WAL all the time, not only during backups. A restore replays the archived WAL after the backup, so the restored data can be newer than the backup. Point-in-time recovery needs an unbroken WAL archive from the backup to the target time.

See [About point-in-time recovery](backups-pitr.md).

## Write-ahead log (WAL) {: #wal}

The log in which PostgreSQL records every change before it writes the change to the data files. PostgreSQL uses it to recover after a crash and to send changes to replicas. The log is split into files called segments.

See [Write-Ahead Logging :octicons-link-external-16:](https://www.postgresql.org/docs/current/wal-intro.html) in the PostgreSQL documentation.
