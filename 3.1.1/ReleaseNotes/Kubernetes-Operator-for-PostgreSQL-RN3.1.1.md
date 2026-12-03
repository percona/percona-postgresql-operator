> For the complete documentation index, see [llms.txt](https://docs.percona.com/percona-operator-for-postgresql/3.1.1/llms.txt).

# Percona Operator for PostgreSQL 3.1.1 (2026-12-01)

[Get started with the Operator](https://docs.percona.com/percona-operator-for-postgresql/3.1.1/quickstart.md)

This release includes the fixes for security vulnerabilities, among which are CVE-2026-111943, CVE-2026-114406. It also adds support for PostgreSQL 19, improves Operator behavior with PgBouncer 1.26 and provides updated images for Percona Distribution for PostgreSQL.

## Release highlights

### Support for PostgreSQL 19

You can deploy PostgreSQL 19 on Kubernetes with the Operator. This release includes Percona Distribution for PostgreSQL 19.0.1, built from PostgreSQL 19.0.

PostgreSQL 19 adds these abilities:

- Reclaim table bloat while reads and writes continue, with `REPACK (CONCURRENTLY)`.
- Pin or adjust a query plan without changing the application, using the `pg_plan_advice` and `pg_stash_advice` extensions.
- Vacuum indexes in parallel, and vacuum the tables that need it first.
- Turn on logical replication without a server restart, and copy sequence values to a subscriber when you refresh the subscription.
- Return the existing row when an insert conflicts, with `INSERT ... ON CONFLICT DO SELECT`.

Read more about PostgreSQL 19 in:

- [Percona Distribution for PostgreSQL 19.0.1 release notes](https://docs.percona.com/postgresql/19/release-notes/release-notes-v19.0.1.html)
- [What’s left in Postgres 19](https://percona.community/blog/2026/11/20/whats-left-in-postgres-19/)
- [PostgreSQL 19.0 release notes](https://www.postgresql.org/docs/release/19.0/)

### Improved PgBouncer compatibility for pause and resume operations

Percona Operator for PostgreSQL can pause and resume PgBouncer during some operations. When it does, it sends PgBouncer the `PAUSE` and `RESUME` commands. Whether the pooler is already paused or isn’t paused, the Operator recognizes PgBouncer’s reply and treats the command as already done instead of failing.

PgBouncer 1.26 changed the wording of those replies:

- `already suspended/paused` became `already paused`
- `pooler is not paused/suspended` became `pooler is not paused`

The Operator now recognizes both the old and the new wording. Pause and resume work with PgBouncer 1.26 as well as with earlier versions. You don’t need to change any configuration.

## Changelog

### New Features

- [K8SPG-1283](https://perconadev.atlassian.net/browse/K8SPG-1283) - Added Percona Distribution for PostgreSQL 19 so you can run PostgreSQL 19 on Kubernetes.

### Improvements

- [K8SPG-1188](https://perconadev.atlassian.net/browse/K8SPG-1188) - Fixed the issue where the Operator failed to pause and resume PgBouncer 1.26 because PgBouncer changed the text of its “already paused” and “not paused” replies. The Operator now recognizes both the old and the new text

### Documentation updates

- [K8SPG-1227](https://perconadev.atlassian.net/browse/K8SPG-1227) - Added a Failover and recovery guide that describes how Patroni handles a primary failure, how to recover after permanent node loss, and how to troubleshoot failover.
- [K8SPG-1234](https://perconadev.atlassian.net/browse/K8SPG-1234) - Added documentation for a planned switchover (role swap) between primary and standby clusters and how to handle a split-brain scenario
- [K8SPG-1230](https://perconadev.atlassian.net/browse/K8SPG-1230) - Improved Migration guides from Crunchy Data PGO to Percona Operator for PostgreSQL by adding a page that lists the Custom Resource differences between them
- [K8SPG-1231](https://perconadev.atlassian.net/browse/K8SPG-1231), [K8SPG-1232](https://perconadev.atlassian.net/browse/K8SPG-1232), [K8SPG-1233](https://perconadev.atlassian.net/browse/K8SPG-1233) - Improved the guides for migrating from Crunchy Data PGO: clarified backup strategies, persistent volume handling, expected downtime and configuration requirements, and added examples
- [K8SPG-1228](https://perconadev.atlassian.net/browse/K8SPG-1228) - Documented how the repository number in the Secret, the global path and `repo.name` must match when you restore or clone a cluster from `dataSource.pgbackrest`, and made the required options for cloning from a `PostgresCluster` easier to follow
- [K8SPG-1167](https://perconadev.atlassian.net/browse/K8SPG-1167) - Reworked the restore documentation to make the page that helps you choose a restore method, explained how to get restore values from the source cluster for a cluster clone, and added a restore troubleshooting page
- [K8SPG-154](https://perconadev.atlassian.net/browse/K8SPG-154) - Documented how to configure separate read and write pools for PgBouncer and the known limitation of this setup

## Supported software

This Operator version is developed and tested with Percona Distribution for PostgreSQL and PostgreSQL Community.

### Percona Distribution for PostgreSQL

- **PostgreSQL** 14.25-2, 15.20-2, 16.16-2, 17.12.1-2, 18.7.1-2, 19.0.1-2 as the database. Other versions may also work but have not been tested.
- **pgBackRest** 2.60.1-2 for backup and recovery
- **pgBouncer** 1.26.1-2 for connection pooling
- **Patroni** version 4.1.5 for high-availability
- **PostGIS** version 3.5.7
- **PMM Client** version 3.11.0
- **cert-manager** 1.21.1

### PostgreSQL Community

- PostgreSQL 14.24, 15.19, 16.15, 17.11, 18.6, and 19 (tech preview) as the database.
- pgBackRest 2.59.1 for backup and recovery
- pgBouncer 1.25.2 for connection pooling

## Supported platforms

Percona Operators are designed for compatibility with all [CNCF-certified](https://www.cncf.io/training/certification/software-conformance/) Kubernetes distributions.

Our release process includes targeted testing and validation on major cloud provider platforms and OpenShift, as detailed below:

- [Google Kubernetes Engine (GKE)](https://cloud.google.com/kubernetes-engine) 1.34 - 1.36
- [Amazon Elastic Kubernetes Service (EKS)](https://aws.amazon.com) 1.34 - 1.37
- [Azure Kubernetes Service (AKS)](https://azure.microsoft.com/en-us/services/kubernetes-service/) 1.34 - 1.36
- [OpenShift](https://www.redhat.com/en/technologies/cloud-computing/openshift) 4.19 - 4.22
- [Minikube](https://github.com/kubernetes/minikube) 1.39.0 with Kubernetes v1.35.1
- [Rancher](https://rancher.com/docs/rke2/latest/en/) 2.15.3 with Rancher Kubernetes Engine (RKE2) - 1.34 - 1.36

This list only includes the platforms that the Percona Operators are specifically tested on as part of the release process. Other Kubernetes flavors and versions depend on the backward compatibility offered by Kubernetes itself.

## PostgreSQL Community images

Community images are available on UBI 9 and UBI 8. pgBouncer and pgBackRest community images are compatible with both UBI 8 and 9. See [PostgreSQL community images](https://docs.percona.com/percona-operator-for-postgresql/3.1.1/images-community.md).

## Percona certified images

The following tables list the images that you can use with the Percona Operator for PostgreSQL.

The Operator, pgBouncer, pgBackRest, Fluent Bit, and PMM images are the same on every UBI.

PostgreSQL, PostGIS, and the upgrade images are built separately for each UBI version. The Fluent Bit image is identical for UBI 8 and UBI 9 because both use a compatible version of the `GLIBC` library. For UBI 10, a separate Fluent Bit image is provided due to incompatibility with the earlier `GLIBC` versions.

### Shared images

| Image                                              | Digest                                                           |
| -------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-postgresql-operator:3.1.1 (x86_64) | 44a420ef076472c746fd4cbb9c029f7cb1c27f06574c327449190152a459dda8 |
| percona/percona-postgresql-operator:3.1.1 (ARM64)  | 6b42ce89105d964f6693ca21aca7befd460ce3ec00e95dfb2f0f3a4296523f72 |
| percona/percona-pgbouncer:1.26.1-2 (x86_64)        | b287badba4efcbbffdfe7ddefdee48f5e137e8b41c7592f974d9c0848dc4e499 |
| percona/percona-pgbouncer:1.26.1-2 (ARM64)         | 440cb20fc3c2c0db600546b3ca6d7c74a35fc8571d8ff0630959ad3977274683 |
| percona/percona-pgbackrest:2.60.1-2 (x86_64)       | d2df21807ebb6f878647491e056621575d930bec3b22b4340e32951db2a70940 |
| percona/percona-pgbackrest:2.60.1-2 (ARM64)        | da98bbca9167b1523832352cb8a4656b745f06493c0a96809912b82fc9ca7084 |
| percona/fluentbit:5.1.4-2 (x86_64)                 | efbf283bd8922c66c5e05e638f1409ce2c8f2481f4ca099ec9e6fbf62c7d8136 |
| percona/fluentbit:5.1.4-2 (ARM64)                  | 63e2c8ee4bf413f6aebc1a97940e165ccdee9dc71b0adb302c3b6807c98eb14a |
| percona/pmm-client:3.11.0 (x86_64)                 | 39c7a93467cfbbd85603c788011acc09efdf18c2208824486f2aff0c00d63fd4 |
| percona/pmm-client:3.11.0 (ARM64)                  | fe1097d4ad6966b31a3bf4c907cb583ca64fb24e25a7a5f32ae22b5382662c8c |
| percona/pmm-server:3.11.0 (x86_64)                 | 7acf355d224bd41531e4b2bd5769caf64db9e24ee403d53d8a97f3ccfd5fcef6 |
| percona/pmm-server:3.11.0 (ARM64)                  | 855278c3fc43118628926ad266de69cecaa36cce7a87afff857eb03278ff061b |

### Percona Distribution for PostgreSQL images by UBI

**UBI 9 (default)**

| Image                                                                                  | Digest                                                           |
| -------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3 (x86_64) | 59da4236b0406fd5370cc500073005406763fbd5bf2237b16a421f6ab5696751 |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3 (ARM64)  | fdba7552fb2fe70577721ba292bb06aa400e8affd6406d83802501c262ab0fd7 |
| percona/percona-distribution-postgresql:19.0.1-2 (x86_64)                              | 887b5f5438333e18038dd567fca81cce78658d00f44337735033aa2e9b9fdc68 |
| percona/percona-distribution-postgresql:19.0.1-2 (ARM64)                               | 9c3fcf3200d53a25d53712942862750955e820dab668198623edebd87513d36f |
| percona/percona-distribution-postgresql:18.7.1-2 (x86_64)                              | 4a3b461dbf1d3971e1bb9b5ebf45eeb8cb59af5b1ce8c3f3a45a8ef1c474770a |
| percona/percona-distribution-postgresql:18.7.1-2 (ARM64)                               | c3285aa46f18d7ff36effc0ada84c498db2e922870fcd4c0accd5e234d66def7 |
| percona/percona-distribution-postgresql:17.12.1-2 (x86_64)                             | c40c0830440d1e730e3f56e0d04652c473c2517a5ac15b57ffbc70cd2a6df87e |
| percona/percona-distribution-postgresql:17.12.1-2 (ARM64)                              | 9b7d626aa8de835b5cfca10f72a197c6227b19a65d8497b976acdf46f37ba60d |
| percona/percona-distribution-postgresql:16.16-2 (x86_64)                               | 11e20945f58d6e0407f5321385f84996b724160aff2fac3c29ee9ff4d18f06af |
| percona/percona-distribution-postgresql:16.16-2 (ARM64)                                | e347306d88b98fa65ed7efcfa5fe9f47b9b4c0b81d445e95d76441708c2d4c1a |
| percona/percona-distribution-postgresql:15.20-2 (x86_64)                               | e86420a51306b42c4f696ef5dc8e221e9a588b02006f74613489c63cba43885c |
| percona/percona-distribution-postgresql:15.20-2 (ARM64)                                | 5ba900efdc326d431a564d3f49249031adafa67bb5b9b29098dbbc28d0b5b8e6 |
| percona/percona-distribution-postgresql:14.25-2 (x86_64)                               | 12e70d04d8c920caceba2c8fb52e8443e34a6f053de61292d8a46ae0a56409f8 |
| percona/percona-distribution-postgresql:14.25-2 (ARM64)                                | 2bd75fb835c092a19b175709ce3834b792da7ace2cc7b3c93f57e9c49bb266d9 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-2 (x86_64)                 | 39e9478847c69b4d5d2e333540ee34de742cb3fb0f5030cda42bd3a94046a1d4 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-2 (ARM64)                  | f06df4473179c273daab69be869b06ef762d3fca0068850056e7797c0dd0fedd |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-2 (x86_64)                 | 6452ef405d44318df25e2385d0de07cf39f7392bcf1c2260035d9e1feea60bb7 |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-2 (ARM64)                  | a0aac25ddfec25d9fd1b16818ec01403cb8170a2f647613eef6db013462bcecb |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-2 (x86_64)                | 96326f25f95dc53117c0b8f9299cffa8ba841e6f2a0e01538f64ae54a1a0177d |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-2 (ARM64)                 | a74ac9a060db88edbe336e0a9a3129d8937cced22c9adf2a7dc504873128ecf0 |
| percona/percona-distribution-postgresql-with-postgis:16.16-2 (x86_64)                  | 14659b2fae771409b3b5aca3bc5e32b90950e2bfa298df1b25e352f84fb49691 |
| percona/percona-distribution-postgresql-with-postgis:16.16-2 (ARM64)                   | 88d98410bfefdde6e16dda74d0a2f966e9010afe7b8a2b08d077c1ea5d12cbfe |
| percona/percona-distribution-postgresql-with-postgis:15.20-2 (x86_64)                  | 770996dfe15471976bbb2380d8bd5cc1238ae5029b97b98e79abc96a29b6e0dd |
| percona/percona-distribution-postgresql-with-postgis:15.20-2 (ARM64)                   | 73e113339ab108b0abef8fe2db894a8a3511909413177125c77f6310a68efa18 |
| percona/percona-distribution-postgresql-with-postgis:14.25-2 (x86_64)                  | 0c2c5caec0618077111eab6dd058daa8d0ff86d9677aa9806db640d975118ef7 |
| percona/percona-distribution-postgresql-with-postgis:14.25-2 (ARM64)                   | d16faf58ae848bbcfe928f937f61b1fd7afd969473e3121afc07a2f07114c042 |

**UBI 8**

| Image                                                                                       | Digest                                                           |
| ------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3-ubi8 (x86_64) | 55d7d56c0e8f25cb6274af0894c616a38b2638a3389e87e3cb908dd29a80bfac |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3-ubi8 (ARM64)  | 7e01f4e4aacbe420ce8b5a770067fa30ddf5cea1159f8f7ad4e59c0a2d54e171 |
| percona/percona-distribution-postgresql:19.0.1-2-ubi8 (x86_64)                              | 7d3a62c39eec0ec2b6350262e56fc22074f0f66c098f1216f204c6f6d32ef6df |
| percona/percona-distribution-postgresql:19.0.1-2-ubi8 (ARM64)                               | 7b191e852fcebdd151f487c3893c064377dc8fb7aa9c3e514064b2b44d8ccebb |
| percona/percona-distribution-postgresql:18.7.1-2-ubi8 (x86_64)                              | 170b8c6d818ae17fd8df1314350cb1ee4c2ed44ab793b512d4235a523fade63b |
| percona/percona-distribution-postgresql:18.7.1-2-ubi8 (ARM64)                               | b4fef5747fcf331774728a5c93e2773d93e71426fedc5d02558beea359256aa6 |
| percona/percona-distribution-postgresql:17.12.1-2-ubi8 (x86_64)                             | da41d129405dbe1d7b8a85ffcd0d66646d37b62e090b4af5630708e1f7acf7da |
| percona/percona-distribution-postgresql:17.12.1-2-ubi8 (ARM64)                              | aecc207337e2290521de3f66a8e152c9f81fdb502f9043a3e7c70442101899f1 |
| percona/percona-distribution-postgresql:16.16-2-ubi8 (x86_64)                               | ba2227caf10313763c73a6b6a695763762dc6c24c91dad0ef2c1d51bd4849ae4 |
| percona/percona-distribution-postgresql:16.16-2-ubi8 (ARM64)                                | 1958d9d026c24d967669f310d35309425d4b02a28594a1a338878b3ae7d5023b |
| percona/percona-distribution-postgresql:15.20-2-ubi8 (x86_64)                               | 26a030411e140e42f4e4250caec0d9ff7be021a922095b57e88509d84eb4d043 |
| percona/percona-distribution-postgresql:15.20-2-ubi8 (ARM64)                                | 0b9eb21d5167e9f8a518d4b3037a4d4a7e43fd7a471b924cb0db09403f481daf |
| percona/percona-distribution-postgresql:14.25-2-ubi8 (x86_64)                               | 9f2f9d5196cbc6f89091db57031e2f2648efd16c423f8759b78c51fd9136f248 |
| percona/percona-distribution-postgresql:14.25-2-ubi8 (ARM64)                                | ff7c8093a7c10338ef0e1ceb67ba9cfe1eb7d9ca32997ad8762fc4dab962ed95 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-2-ubi8 (x86_64)                 | 24520a89b1ccb97f7f55cb1e97009f15cbcb7a2d8d1b7d81527c8ae796032e66 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-2-ubi8 (ARM64)                  | 5bf557a8b9fa15beb3b5a586350fe803b398c15208a801af6dbbc82769b6e56f |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-2-ubi8 (x86_64)                 | a32005a16e11571f529e5acbe83900dbccdac5a179dc937bec9cfe9847d74027 |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-2-ubi8 (ARM64)                  | 8086d7077911d35f0bd45c46e76924a6ac22af0720262bb94bad612812760740 |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-2-ubi8 (x86_64)                | d3c8e7c16d640c7f6204752fe68bd34a951feabe8efed9a1b96192eba5f21ee6 |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-2-ubi8 (ARM64)                 | 48774f891e3f987c0dac2fdd8c0119adea2050caafe465bbffa34b50e425ff17 |
| percona/percona-distribution-postgresql-with-postgis:16.16-2-ubi8 (x86_64)                  | 1685653a1d61839431606da905925140a4962a6fdf377dfb7629c0f728b7e110 |
| percona/percona-distribution-postgresql-with-postgis:16.16-2-ubi8 (ARM64)                   | 6c63545f98032658cff1d4bd87f227a08d272dcd80585ac0c5f1cb3c1b07ea23 |
| percona/percona-distribution-postgresql-with-postgis:15.20-2-ubi8 (x86_64)                  | 6a59b3c7fa091e10e34e02c2b136b48d7215bf0c1a84e5bd68a3dc93918f3020 |
| percona/percona-distribution-postgresql-with-postgis:15.20-2-ubi8 (ARM64)                   | 7393a9d98644f7eb702443d81905632c8cb9da7057c880c462e999509c29d95d |
| percona/percona-distribution-postgresql-with-postgis:14.25-2-ubi8 (x86_64)                  | d2960c98f52a635ed9ada208961d73eb20e2f20a485935f2560a3c4e4e829c63 |
| percona/percona-distribution-postgresql-with-postgis:14.25-2-ubi8 (ARM64)                   | a14fccc9890a4a0a50a906b21ab22f0ca0ab3f2cd1601e265aeb06add9ac9e43 |

**UBI 10**

| Image                                                                                        | Digest                                                           |
| -------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3-ubi10 (x86_64) | a30e4dc61bac6719e6f926d65fbdb37e06027b6a37a2f0d09d26dc3159eb6898 |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-3-ubi10 (ARM64)  | abd126e41c890408d5dd56468e014a03a8667f155c854f5773e9399c65d15b6b |
| percona/percona-distribution-postgresql:19.0.1-2-ubi10 (x86_64)                              | a4a927d88adbafbeeee1bfae19ed1359504628b21d98ed05ed1011ca68cdbd5b |
| percona/percona-distribution-postgresql:19.0.1-2-ubi10 (ARM64)                               | dfc2bd97577bf7c68c4537e0eddc885f89ddbd191852704a907177ef05a433fe |
| percona/percona-distribution-postgresql:18.7.1-2-ubi10 (x86_64)                              | cc649ad4cf4afaab20702e7d360be745766432c9beb99854bd275aa8a47f0070 |
| percona/percona-distribution-postgresql:18.7.1-2-ubi10 (ARM64)                               | d0c2519e820522bd39eeddbbd9c15c113fca5d8aac0713722dea606de8a8157a |
| percona/percona-distribution-postgresql:17.12.1-2-ubi10 (x86_64)                             | b3a94b78b84e61ebd0616981767f793cc584e29b1e422b4d73d337c105cc1eb7 |
| percona/percona-distribution-postgresql:17.12.1-2-ubi10 (ARM64)                              | fde115316cfdfc3e5d8bbf5c10a7c0f8f6aa55f3de28c9b8872a267ce76d70a9 |
| percona/percona-distribution-postgresql:16.16-2-ubi10 (x86_64)                               | 57e4bcd39ca58c68eceb04cd08bd6f390e6e26dba495b2dec332054a6ba141f6 |
| percona/percona-distribution-postgresql:16.16-2-ubi10 (ARM64)                                | 29a67c4ef81b22105c58ca0a16ee2a4a610d7657451a75a0c82f8fd328c0b34e |
| percona/percona-distribution-postgresql:15.20-2-ubi10 (x86_64)                               | ed97637b75c2aa0bb37bdfc73e1c8272cd0e0f238aee5aa21ac42616eb859181 |
| percona/percona-distribution-postgresql:15.20-2-ubi10 (ARM64)                                | 30b8bae876fab2caa1be122b3c787168feb06d90ef1234c2d79a1cb00c07a86f |
| percona/percona-distribution-postgresql:14.25-2-ubi10 (x86_64)                               | be32fd7e2232906936e69723e5512a8955804b2b08a5a551526814a7b995b45b |
| percona/percona-distribution-postgresql:14.25-2-ubi10 (ARM64)                                | 6ac859b79827d6a19764a732c11625d0016f66253a73c9d4f3aee6a29da2ecfc |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-2-ubi10 (x86_64)                 | 777336b2e76e360e0d2df5ef040a6e952bc4c1eeb732ad97a6f03ec59811d122 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-2-ubi10 (ARM64)                  | 1ea78c9d6febff794a767ea8708e0e1750177f2846bbe79574bc466319fb0bce |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-2-ubi10 (x86_64)                 | 29e149c6253d7c37972e4c19b200faea64e6a349f6371e3dc1ae69b0a2d19da9 |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-2-ubi10 (ARM64)                  | 17c9f03f3a0df1498256dd1ae19b91dcc9eb912e7c50bf687be42b5c7c3ccb1b |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-2-ubi10 (x86_64)                | 48de996ebd4b4f9eb799667460265a0a44f47ce500374153f4bf67aa67449b2c |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-2-ubi10 (ARM64)                 | 0728a20ad7ffa5d601d0fb21311418f3d840e4aab8657dc66b2f41ad8b1a9f6d |
| percona/percona-distribution-postgresql-with-postgis:16.16-2-ubi10 (x86_64)                  | f9b98866e95b19eacf920e053a6f7b7c921049b9c8a700f601fae778d858b496 |
| percona/percona-distribution-postgresql-with-postgis:16.16-2-ubi10 (ARM64)                   | 86375794093588c4c7ba97efa6ac283bccd7af13c10ecdca8e6986b38a30afce |
| percona/percona-distribution-postgresql-with-postgis:15.20-2-ubi10 (x86_64)                  | 05f59cea77004930d8911cd349f7d14b661662dd10da941d420b4f6a462704a9 |
| percona/percona-distribution-postgresql-with-postgis:15.20-2-ubi10 (ARM64)                   | 45d22509a769d8c24cb3dcd03b5c84186901387d2afd9ecec8b9aa5147f9320d |
| percona/percona-distribution-postgresql-with-postgis:14.25-2-ubi10 (x86_64)                  | e2e2ed24e7dac8b321f468b7eeb81a8e5000e3322098e53eff78646523ba3634 |
| percona/percona-distribution-postgresql-with-postgis:14.25-2-ubi10 (ARM64)                   | 4440af416d5575773fdb788e790f82a98b6c923e54340d3218397106d526adcb |
| percona/fluentbit:5.1.4-2-ubi10 (x86_64)                                                     | b47868d05d0f888f7f1c66629e9be0018692f9dd471aacdaddd341930c830ad6 |
| percona/fluentbit:5.1.4-2-ubi10 (ARM64)                                                      | 624073bce9ee7990ef19bb7f2a88acb5b1dbf9888a5822b97fe05ec7e3be452f |
