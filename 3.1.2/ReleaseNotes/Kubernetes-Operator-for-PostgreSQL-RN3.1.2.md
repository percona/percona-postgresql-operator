> For the complete documentation index, see [llms.txt](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/llms.txt).

# Percona Operator for PostgreSQL 3.1.2 (2026-12-22)

[Get started with the Operator](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/quickstart.md)

This release includes fixes for security vulnerabilities in pgBouncer and Golang, improved WAL segment handling when pgBackrest `archive_command` fails and updated images for Percona Distribution for PostgreSQL and PostgreSQL Community.

## Release highlights

### Update pgBouncer to 1.26.2

This release ships pgBouncer version 1.26.2. That version fixes 10 security issues, CVE-2026-145678 through CVE-2026-145687 preventing an unauthenticated client to bypass authentication.

Percona Distribution uses pgBouncer 1.26.2-6. Community images use pgBouncer 1.26.2-42. Upgrade the Operator to pick up the new image. You do not need to change the cluster configuration.

See the [pgBouncer changelog](https://www.pgbouncer.org/changelog.html) for the full list of fixes.

### PostgreSQL 19 Community is generally available

PostgreSQL 19 Community is generally available enabling you to deploy it on Kubernetes. For guidelines, use our [deployment guide](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/install-community.md).

Community PostgreSQL 19 images ship on UBI 9. The published community tags are for evaluation. For production, build, sign and use your own images.

### Keep WAL when the backup repository is unavailable

Starting with version 3.1.2, a failed pgBackRest archive push is treated as a failure. PostgreSQL keeps the write-ahead log (WAL) segment and retries the push. On version 3.1.1 and earlier, a failed push could exit successfully when `spec.backups.trackLatestRestorableTime` was enabled. PostgreSQL then removed the segment, and point-in-time recovery could not cross that gap.

The Operator applies the new archive command with a configuration reload. Pods do not restart.

After you upgrade, monitor:

- `pg_stat_archiver.failed_count`
- the number of `.ready` files in `pg_wal/archive_status`
- usage of the data volume

Size the data volume so WAL can accumulate while the repository is unavailable, and fix archiving failures promptly. If the repository was unavailable on version 3.1.1 or earlier, take a new full backup after you upgrade. WAL lost before this fix cannot be recovered.

## Changelog

### Bug Fixes

- [K8SPG-1276](https://perconadev.atlassian.net/browse/K8SPG-1276) - Fixed write-ahead log (WAL) archiving so PostgreSQL retries a failed pgBackRest archive push instead of dropping the WAL segment. With `spec.backups.trackLatestRestorableTime` enabled, a failed push used to exit successfully, which removed the segment from the archive and blocked point-in-time recovery across that gap. (Thank you Andre Hilsendeger for reporting this issue)

## Supported software

This Operator version is developed and tested with Percona Distribution for PostgreSQL and PostgreSQL Community.

### Percona Distribution for PostgreSQL

- **PostgreSQL** 14.25-4, 15.20-4, 16.16-4, 17.12.1-4, 18.7.1-4, 19.0.1-4 as the database. Other versions may also work but have not been tested.
- **pgBackRest** 2.60.1-6 for backup and recovery
- **pgBouncer** 1.26.2-6 for connection pooling
- **Patroni** version 4.1.5 for high-availability
- **PostGIS** version 3.5.7, and 3.7.0 for PostgreSQL 19
- **PMM Client** version 3.12.0
- **Fluent Bit** version 5.2.2-1 for log collection
- **cert-manager** 1.21.1

### PostgreSQL Community

- PostgreSQL 14.25, 15.20, 16.16, 17.12, 18.7, and 19.0 as the database.
- pgBackRest 2.60.1-1 for backup and recovery
- pgBouncer 1.26.2-42 for connection pooling

## Supported platforms

Percona Operators are designed for compatibility with all [CNCF-certified](https://www.cncf.io/training/certification/software-conformance/) Kubernetes distributions.

Our release process includes targeted testing and validation on major cloud provider platforms and OpenShift, as detailed below:

- [Google Kubernetes Engine (GKE)](https://cloud.google.com/kubernetes-engine) 1.34 - 1.36
- [Amazon Elastic Kubernetes Service (EKS)](https://aws.amazon.com) 1.34 - 1.37
- [Azure Kubernetes Service (AKS)](https://azure.microsoft.com/en-us/services/kubernetes-service/) 1.34 - 1.36
- [OpenShift](https://www.redhat.com/en/technologies/cloud-computing/openshift) 4.19 - 4.22
- [Minikube](https://github.com/kubernetes/minikube) 1.39.0 with Kubernetes v1.35.0
- [Rancher](https://rancher.com/docs/rke2/latest/en/) 2.15.3 with Rancher Kubernetes Engine (RKE2) - 1.34 - 1.36

This list only includes the platforms that the Percona Operators are specifically tested on as part of the release process. Other Kubernetes flavors and versions depend on the backward compatibility offered by Kubernetes itself.

## PostgreSQL Community images

Community images are available on UBI 9 and UBI 8. pgBouncer and pgBackRest community images are compatible with both UBI 8 and 9. See [PostgreSQL community images](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/images-community.md).

## Percona certified images

The following tables list the images that you can use with the Percona Operator for PostgreSQL.

The Operator, pgBouncer, pgBackRest, Fluent Bit, and PMM images are the same on every UBI.

PostgreSQL, PostGIS, and the upgrade images are built separately for each UBI version. The Fluent Bit image is identical for UBI 8 and UBI 9 because both use a compatible version of the `GLIBC` library. For UBI 10, a separate Fluent Bit image is provided due to incompatibility with the earlier `GLIBC` versions.

### Shared images

| Image                                              | Digest                                                           |
| -------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-postgresql-operator:3.1.2 (x86_64) | 13987c5f9466aa57a1a4f28fa12cb60be2bafae3abbeeafd299823a6bfc69a69 |
| percona/percona-postgresql-operator:3.1.2 (ARM64)  | 60d82ad4819a8c0be5f463512a91fc32f6910c5253080c177d42d8db66f7b3c7 |
| percona/percona-pgbouncer:1.26.2-6 (x86_64)        | caad0c982c2c41797e285baf67ee59d0b74b7d655eb428dff11dda0e46468348 |
| percona/percona-pgbouncer:1.26.2-6 (ARM64)         | 1a353cac7a8dc675afa5ebd37365d1cfa75788a8cd1b9af6e461749b19dae116 |
| percona/percona-pgbackrest:2.60.1-6 (x86_64)       | d692d9f59051eecd49a74a25c4c50d2ae96a063f0801b247b0f283fc4d24d6a5 |
| percona/percona-pgbackrest:2.60.1-6 (ARM64)        | a2fe6900f634d1b2d844e0cae280a6969e6ddb93f5a5d90e769a3cdfe7f8c373 |
| percona/fluentbit:5.2.2-1 (x86_64)                 | 0534205bb750d44316255cf0b278752dd75b9158676e63fa2f116c3844dcab9e |
| percona/fluentbit:5.2.2-1 (ARM64)                  | 84da46151e46ff73f89dc65412266afb0a91019b6cc8b31aa4c7d45537e3e404 |
| percona/pmm-client:3.12.0 (x86_64)                 | fb06a3b42deb0f487cf107b0ab1f769f13587479ab3219d478f2d6e51a15aaed |
| percona/pmm-client:3.12.0 (ARM64)                  | 476b0c2c0f80985ace9f313cc32d0ddccdbf84adafa4b3085b06ddf74985d6cb |
| percona/pmm-server:3.12.0 (x86_64)                 | 4490c7fdff1c5f88ce7863c19f83e69305eed0514575e88f8a30448d3a662534 |
| percona/pmm-server:3.12.0 (ARM64)                  | 124f681e3f05aee8ceddd53748389c40fac5bc8df876e34e7661678232f596dc |

**UBI 9 (default)**

| Image                                                                                  | Digest                                                           |
| -------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-6 (x86_64) | a777dc3eb87c18487c5344f4fadb75922f87dd6f55ec901078f9345b835c37c7 |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-6 (ARM64)  | 58aaf26838e5ce9179f604538bf638fc1faebe0470a27cf4b258a5fba71b1b87 |
| percona/percona-distribution-postgresql:19.0.1-4 (x86_64)                              | 0af74ea01718efeff1ceaf2f21cac3d04683166e0d5e47784486732337dbdd12 |
| percona/percona-distribution-postgresql:19.0.1-4 (ARM64)                               | b2e178247c238f4a3341634f0662d8960a43b00ddb958b21208788105421e9ef |
| percona/percona-distribution-postgresql:18.7.1-4 (x86_64)                              | d8681a400d976cf57163664de63957a6cea4dc8b2c95c5096ad11901f6e04b51 |
| percona/percona-distribution-postgresql:18.7.1-4 (ARM64)                               | 4d65d336f38f08b76194635d583c31bba6193f378cc0fd68f580a62e590f4004 |
| percona/percona-distribution-postgresql:17.12.1-4 (x86_64)                             | 8f3c1ccb40c5725215d4242d4cf1438aba15647c4428d0826d1015d3b6553658 |
| percona/percona-distribution-postgresql:17.12.1-4 (ARM64)                              | 0186e682eab32f050f6d7bbfed8043fa3256ffeb553064fa96aff21b88fbd018 |
| percona/percona-distribution-postgresql:16.16-4 (x86_64)                               | 9c7ca6c4a048cd28a025e88e3105363aa9427fb3ada0d9723e0df63b3239e8c8 |
| percona/percona-distribution-postgresql:16.16-4 (ARM64)                                | ec9da03e676bd0e6aa1847ab6a3bb6aefa01c8a07b90786c2294fb234c3d0f2d |
| percona/percona-distribution-postgresql:15.20-4 (x86_64)                               | de0c6df4e142ef04b7a97a10ec3979ac1ff9d04c908428476bff1566ffd8ff6f |
| percona/percona-distribution-postgresql:15.20-4 (ARM64)                                | e230a176fbaa6af8ae228d4e40ceea2e4f2971d63026fa608bdae84f2df2e6c8 |
| percona/percona-distribution-postgresql:14.25-4 (x86_64)                               | 9ab3094d16751b0ac6cb67866468a8da511a84131b39b23820533844513e0b95 |
| percona/percona-distribution-postgresql:14.25-4 (ARM64)                                | a073c83083c6b628a8e4d91e4b4878908363707e330cea889fbbd79edee093e6 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-4 (x86_64)                 | 0563beec8fc6a1a78c64da97df875aada922f2bf077411c458ea2e0610d044cc |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-4 (ARM64)                  | 857f10cc544daf291578e67c658f288c6bde7a6344f77201c23f7acc476b34c4 |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-4 (x86_64)                 | 01876208dcc6f6939935a435028ef52137dbd83455f1ea510373feddc7801d72 |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-4 (ARM64)                  | 16e1a78b6d8561060a4820ba3e3bed8ddac6708a2dffedbdfdc59c538eaa8900 |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-4 (x86_64)                | 9c40c65c8c8b99d499682497a5c38b1d337d5b229de19e930b8f30c077ed2416 |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-4 (ARM64)                 | f5444107dc2d5912f3069470ec689c39a154ecc97046ecbcbbcb628b32e4f322 |
| percona/percona-distribution-postgresql-with-postgis:16.16-4 (x86_64)                  | 87bdb701a8a1d3744b64f41edca51e688e325860660aace1903abf1175daaec5 |
| percona/percona-distribution-postgresql-with-postgis:16.16-4 (ARM64)                   | 8ca2c8bc5c8a51b79c70005c84b80879a490b88280b628b6c9e7eb3581c724be |
| percona/percona-distribution-postgresql-with-postgis:15.20-4 (x86_64)                  | 692f4f560c16f35f09150261920a0e77811e3d8b8a691b655f3be51bd9d04d95 |
| percona/percona-distribution-postgresql-with-postgis:15.20-4 (ARM64)                   | f8d46f7f78e6d951dc560642e5eed87433582835451c53a44f3034c18f34930b |
| percona/percona-distribution-postgresql-with-postgis:14.25-4 (x86_64)                  | 8823b1823abb27f8d1824ced5d965b28a178c2f8a7e51d485ddf7ff0b862cb68 |
| percona/percona-distribution-postgresql-with-postgis:14.25-4 (ARM64)                   | 131a4eb1bf33feec5c6ce80d4a284b6d9d335766816e3c8b11d085c350cf451f |

**UBI 8**

| Image                                                                                       | Digest                                                           |
| ------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-6-ubi8 (x86_64) | 1a0a18396b5e83f407fc97f007c78b8dec74bf635bf90a10878624524992c3d7 |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-6-ubi8 (ARM64)  | e399468a67e1a1008c06c0d4df2641a5d689648fbd42e793b837184c47e089d3 |
| percona/percona-distribution-postgresql:19.0.1-4-ubi8 (x86_64)                              | f71d5274243d71790a0f289cffc6347f1b82b63a0b1ee40251f18e9bc949282f |
| percona/percona-distribution-postgresql:19.0.1-4-ubi8 (ARM64)                               | aa78007d427b6c95d14d023578d927e0ec454089aafb52df938e9da9152e58a2 |
| percona/percona-distribution-postgresql:18.7.1-4-ubi8 (x86_64)                              | 77ecc912669461d20181253e38a431af640e9a937c405cd592031f51932f52a8 |
| percona/percona-distribution-postgresql:18.7.1-4-ubi8 (ARM64)                               | 591892dd33ddd54a734aff48c31ca72cae9351b318c0f8f37723fcb4fdfc73b0 |
| percona/percona-distribution-postgresql:17.12.1-4-ubi8 (x86_64)                             | 819c6dcd8bb66a6e00ed450beaacd2b9caa3f488472153a7a41963b5a488a8a9 |
| percona/percona-distribution-postgresql:17.12.1-4-ubi8 (ARM64)                              | f1d16fb93351cac21a8e4e997ce0504c5bf3a7dfca6cc8cc8cbdb6a21f9185fb |
| percona/percona-distribution-postgresql:16.16-4-ubi8 (x86_64)                               | 7a3d23aa487708a8476f66a2146ee513413bb33be83e100006b4741bc229e44c |
| percona/percona-distribution-postgresql:16.16-4-ubi8 (ARM64)                                | e21c57988d8de558e8ebff1d3f62e975307f6c031fb9f0337533c83154dc94af |
| percona/percona-distribution-postgresql:15.20-4-ubi8 (x86_64)                               | 43ce24068a1c8ad8a417a857333122163201ad9c51de77427974f96c000b2151 |
| percona/percona-distribution-postgresql:15.20-4-ubi8 (ARM64)                                | 449e46d9295091597283ac104ad13c92880e1dcf73874e9205ed3ccb59496ca6 |
| percona/percona-distribution-postgresql:14.25-4-ubi8 (x86_64)                               | 780b740ae274038f5df18364e24b3444f51b12732d7817ed47298a60cc6e6ba1 |
| percona/percona-distribution-postgresql:14.25-4-ubi8 (ARM64)                                | 32d003c21fffcd67e06197706eba3f0d64fbb1451f5f0432decaaeb372349fa9 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-4-ubi8 (x86_64)                 | 5fa648820fec2df0106f4fa163b61a533b896dd088276d35192b4152d66f8588 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-4-ubi8 (ARM64)                  | ae8fddd1df8908da0c4595c846ab583d89c38fa3afc15636addff377d614464e |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-4-ubi8 (x86_64)                 | fa10a5ec538c0fa81ff5e3655ea1474eb1831bc6865b80057110113ce02b86a1 |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-4-ubi8 (ARM64)                  | 88b2a9dc3047397337dae730b1a27ff777633d21d0a1a4ca1d776aa989108da6 |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-4-ubi8 (x86_64)                | 07c3b3504a857b8c6c237cb89f2223dd344d3df43ef93340ff601defcd3e4102 |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-4-ubi8 (ARM64)                 | 10ed4c6b0da814e0a489783f0e05a73d4f043013b2a0e1e25c93eb82f42dd724 |
| percona/percona-distribution-postgresql-with-postgis:16.16-4-ubi8 (x86_64)                  | 6b0c8420ecf273ec79e4ff2b96256dd308752c3d983dd14de23967cfb1406dd4 |
| percona/percona-distribution-postgresql-with-postgis:16.16-4-ubi8 (ARM64)                   | 180a2a15c78b339e8adc452779edbfffc8820acab5ea40c20774be55ad608c02 |
| percona/percona-distribution-postgresql-with-postgis:15.20-4-ubi8 (x86_64)                  | 85400d09ead7a53bfed5932c5ef7d8e6051abe7d3988cc0ec6e760ade5921652 |
| percona/percona-distribution-postgresql-with-postgis:15.20-4-ubi8 (ARM64)                   | e61f7871dcc8db9c34cb9cb245cc06f25922689afcb71e6f3db9d5f51857046e |
| percona/percona-distribution-postgresql-with-postgis:14.25-4-ubi8 (x86_64)                  | fb517dfe2e55b8d01c1dfc55f411564df5f2b1aa0af9ba2798ca6cee42e0b6a1 |
| percona/percona-distribution-postgresql-with-postgis:14.25-4-ubi8 (ARM64)                   | ae2ec5c35bf10a3d8f491c2455b4f3411a27bcfddeccdf5ef0b90e578e7109e0 |

**UBI 10**

| Image                                                                                        | Digest                                                           |
| -------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-6-ubi10 (x86_64) | 6d72d516a9a445c1852f8d3ad434609468488008ea5f20afa64d52d441c690bf |
| percona/percona-distribution-postgresql-upgrade:19.0-18.7-17.12-16.16-15.20-6-ubi10 (ARM64)  | 72aa73217bc70e19d451a9e838c05b802aae939e2bdcb346f1b4f3dd15cb6d57 |
| percona/percona-distribution-postgresql:19.0.1-4-ubi10 (x86_64)                              | 7b558a22b5841227fb9e8e87851ac8e050d6b83a4fbb0aeac56ab296cd5b04b5 |
| percona/percona-distribution-postgresql:19.0.1-4-ubi10 (ARM64)                               | f4d3608cd5a7c96e6a572962dd3ff71f108a231877f8e4801b88d2b934a00fa9 |
| percona/percona-distribution-postgresql:18.7.1-4-ubi10 (x86_64)                              | f0c2c48242ed010d61a4a5aff74c13e82b59af12f7c3aef468a05716eb5b599d |
| percona/percona-distribution-postgresql:18.7.1-4-ubi10 (ARM64)                               | 6b920abf8b16a10aff182f5eaf162e47700b06d68541a84f01a6b8f5ee21ad33 |
| percona/percona-distribution-postgresql:17.12.1-4-ubi10 (x86_64)                             | d2c7f053ba67557124ba867001419d8c3476139037876bd0a273c7e875518f9c |
| percona/percona-distribution-postgresql:17.12.1-4-ubi10 (ARM64)                              | ceb908dba4e77698bebcbdf1defeffccb22d154dadf3691b8796b3f2e432ca2a |
| percona/percona-distribution-postgresql:16.16-4-ubi10 (x86_64)                               | b7f580854b99918e64fc58a82af56081c5de83d6526d61a9e0bca73a1636803d |
| percona/percona-distribution-postgresql:16.16-4-ubi10 (ARM64)                                | 2e13496bc18cc2d821376805e170bafb446e79e222804bac7b308f736e8a4ac0 |
| percona/percona-distribution-postgresql:15.20-4-ubi10 (x86_64)                               | 5bbc7a943c92fac77419869b3ceef282a31f7862a70f7886e7ecc51e4d90a920 |
| percona/percona-distribution-postgresql:15.20-4-ubi10 (ARM64)                                | 7b09631411074fb9e4ce0279bdaa95a94a8fb9a579a4256f37b5c14ceec53e42 |
| percona/percona-distribution-postgresql:14.25-4-ubi10 (x86_64)                               | bb8278b33eed5af2973c661999baab502b19a8f6e685d0760c45d9290326efe9 |
| percona/percona-distribution-postgresql:14.25-4-ubi10 (ARM64)                                | ed4113f2ded4afbea2ae4c514424648e20d4ec2db72b532086bafa9578c10043 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-4-ubi10 (x86_64)                 | 218959b50fc7357cac727260ccf14abcdca6898aad1a69dd8f1fb4aac3b07790 |
| percona/percona-distribution-postgresql-with-postgis:19.0.1-4-ubi10 (ARM64)                  | e6dc41e40ac4b893d30da21a5b113d3ea582dac5a108b2dfe479b52b2b76ab2d |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-4-ubi10 (x86_64)                 | 1970ab47799b70e6ba197e20a597258e5fa9c2639280bd25319e99929d536a34 |
| percona/percona-distribution-postgresql-with-postgis:18.7.1-4-ubi10 (ARM64)                  | c65533091c8636331c5d843f2eb0dc19500474daacb3233ee562722ef5b7b204 |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-4-ubi10 (x86_64)                | b2c7c9064c08a7271cdfe491df00976dc1be055b5421734bd13299da2c43e748 |
| percona/percona-distribution-postgresql-with-postgis:17.12.1-4-ubi10 (ARM64)                 | ffe185d1ff1c6e87fdacde260a471612d9b322bf8539238b56467733137d1b35 |
| percona/percona-distribution-postgresql-with-postgis:16.16-4-ubi10 (x86_64)                  | 00f15ce48628f523adc313fc1dff3139d9d33ce72c8ab7d06bc90b2261ee0143 |
| percona/percona-distribution-postgresql-with-postgis:16.16-4-ubi10 (ARM64)                   | 18728ece5392f34f3b6009279feb965854c1fa6083e396770b660a7b13095acc |
| percona/percona-distribution-postgresql-with-postgis:15.20-4-ubi10 (x86_64)                  | 1669f25422d3f6952dcd2d027388e79dbb53e8f24b7a5f22853a5a55419aee69 |
| percona/percona-distribution-postgresql-with-postgis:15.20-4-ubi10 (ARM64)                   | 7b1d32525a2b3f1bec6d286a38acec3157978bceb5d379f7b307c6506c106367 |
| percona/percona-distribution-postgresql-with-postgis:14.25-4-ubi10 (x86_64)                  | b7e62c410e1e791f60af82b89d217d354543465dad32ea326aa6b6c91969fc4e |
| percona/percona-distribution-postgresql-with-postgis:14.25-4-ubi10 (ARM64)                   | b081ab5e0ab4cf92ca62c7ac51552053c54234f9b24524b95fc068df29cf610e |
| percona/fluentbit:5.2.2-1-ubi10 (x86_64)                                                     | 0b9d8c8824ef74282882a2528c7a44e31c6fb1a53fd23910879c0db3ac824a0b |
| percona/fluentbit:5.2.2-1-ubi10 (ARM64)                                                      | 89c61da1abc172cf1cf8751c27361c93618469f7d4924e06273ec74d247fde74 |
