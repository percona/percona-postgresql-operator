> For the complete documentation index, see [llms.txt](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/llms.txt).

# PostgreSQL Community images

Community images are built from official PostgreSQL packages. Use Operator 3.1.0 or later. See [Deploy a cluster with community PostgreSQL images](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/install-community.md).

Evaluation images live under `percona/percona-postgresql-operator`. You still deploy the certified Operator image from [Percona certified images](https://docs.percona.com/percona-operator-for-postgresql/3.1.2/images.md).

## Shared images

These pgBouncer and pgBackRest tags have no UBI suffix. Use them with UBI 8 or UBI 9.

| Image                                                                     | Digest                                                           |
| ------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-postgresql-operator:pgbouncer1.26.2-42-community (x86_64) | ed477427d59e37ffd9c4ed2b77c06c991eb74fc6af2743f4223e35f2f08019d8 |
| percona/percona-postgresql-operator:pgbouncer1.26.2-42-community (ARM64)  | b4614f48b6c2b89d18b5131cf411785561a0fd4c414d778eb1ddcad5b441d011 |
| percona/percona-postgresql-operator:pgbackrest2.60.1-1-community (x86_64) | 2d172f205766e678e17e31fd8eda862ebac3fcf4ebd3dfee89374a7f8ef6da33 |
| percona/percona-postgresql-operator:pgbackrest2.60.1-1-community (ARM64)  | adaadeb671f9cb4b9ad22c816bdb960112741be152d98bd163a7ea4f119e46ba |

## PostgreSQL images by UBI

PostgreSQL and the upgrade image include `-community-ubi9` or `-community-ubi8` in the tag. PostgreSQL 19 ships on UBI 9 only. The UBI 9 upgrade image includes PostgreSQL 19. The UBI 8 upgrade image covers PostgreSQL 14 through 18. Community images are not published for UBI 10.

**UBI 9**

| Image                                                                                                  | Digest                                                           |
| ------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------- |
| percona/percona-postgresql-operator:postgresql18.7-1-community-ubi9 (x86_64)                           | 6058d18fffc55761d81eeaf5331da2fd130fda152a2866090a6469a1b56adb06 |
| percona/percona-postgresql-operator:postgresql18.7-1-community-ubi9 (ARM64)                            | b80b4b8b32144c4f577b6ad12e8e2f1d9231914024e89eece72a040cafa7ca48 |
| percona/percona-postgresql-operator:postgresql17.12-1-community-ubi9 (x86_64)                          | 65db679ff423e117c85dd4124ef7d24d093a3981ebb7bcefec98ccf00f714839 |
| percona/percona-postgresql-operator:postgresql17.12-1-community-ubi9 (ARM64)                           | e9465ba92be32e2ba044e6484917671c30d9e1edcfbcc0291666092ff6ac999d |
| percona/percona-postgresql-operator:postgresql16.16-1-community-ubi9 (x86_64)                          | eeba914be10f5d97ec65abcc8eb1a7d6e00667123c9aa9fefe953149b4296033 |
| percona/percona-postgresql-operator:postgresql16.16-1-community-ubi9 (ARM64)                           | 48acbd3c88c5bdaffd35216e13eb6dca3ecc34710c346c1ffe0d812b8c130e69 |
| percona/percona-postgresql-operator:postgresql15.20-1-community-ubi9 (x86_64)                          | e8fe9fbbfa5e790ba31fc79c739d29cfa9d445be2dda5cf5ed87687fe32a2177 |
| percona/percona-postgresql-operator:postgresql15.20-1-community-ubi9 (ARM64)                           | 6a2fc38a8b12c6116aa5b1538ab0682ca1c0bb253c3c65eca94d91dd499f5e8b |
| percona/percona-postgresql-operator:postgresql14.25-1-community-ubi9 (x86_64)                          | a519837914a2d0d1055d9d21d524fb8bc3a7cc577645e29b6cb645a7e8568f6e |
| percona/percona-postgresql-operator:postgresql14.25-1-community-ubi9 (ARM64)                           | 3fda4bba13f4312d22427765f8f87c50d606be2e1e6734f17724006aa7ac4700 |
| percona/percona-postgresql-operator:postgresql19.0-1-community-ubi9 (x86_64)                           | 7a3a3b633d65535d36b96d11ee4b230c81223f3416a851946e9598f0182daabf |
| percona/percona-postgresql-operator:postgresql19.0-1-community-ubi9 (ARM64)                            | 49b84a78e2894493f69bd46eac451ef523b45dbab062d457ecf4761a95282ca6 |
| percona/percona-postgresql-operator:upgrade19.0-18.7-17.12-16.16-15.20-14.25-1-community-ubi9 (x86_64) | 01611f8d06eed5786880dc3c859ae8cefc0d993f3c1cfee121b6d886bf533660 |
| percona/percona-postgresql-operator:upgrade19.0-18.7-17.12-16.16-15.20-14.25-1-community-ubi9 (ARM64)  | 476cf33c3c7c3433cea7dff4c53bb152396f7134e90570894a04f56b79d010bf |

**UBI 8**

| Image                                                                                             | Digest                                                           |
| ------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| percona/percona-postgresql-operator:postgresql18.7-1-community-ubi8 (x86_64)                      | d6fcc6ec52de6c480e94dc089116f0d9aefd860d19fce50428a4d4e5b10621c5 |
| percona/percona-postgresql-operator:postgresql18.7-1-community-ubi8 (ARM64)                       | e3360ae6516506432e7dc53e92d16d30a6639de60507a02d2e66890871d39aa5 |
| percona/percona-postgresql-operator:postgresql17.12-1-community-ubi8 (x86_64)                     | f80e170f3d20f7f86d0a8b726591340e508fdcea70a6f8b2a1ef73556ef947db |
| percona/percona-postgresql-operator:postgresql17.12-1-community-ubi8 (ARM64)                      | d990077bcd381a6846ab4fe5551318843101676977c1a7680ec64aed32b64a0c |
| percona/percona-postgresql-operator:postgresql16.16-1-community-ubi8 (x86_64)                     | 95a4adcb54d6234735d36fd36e7dfc6f1a65854a4866be5451543adee77243ed |
| percona/percona-postgresql-operator:postgresql16.16-1-community-ubi8 (ARM64)                      | 5eaa710fa7fcb820114ab9191948aa8c83fa5772c7a96df2fe9d2564dfe78d07 |
| percona/percona-postgresql-operator:postgresql15.20-1-community-ubi8 (x86_64)                     | 23fe97b31ceab7c97c0c55d4406dee42b706674e70b620c88dc6fd6358ab9f5a |
| percona/percona-postgresql-operator:postgresql15.20-1-community-ubi8 (ARM64)                      | c85dbc83390625e786008438567844efbb3fd6a5346465b7e06e2bff9dc24519 |
| percona/percona-postgresql-operator:postgresql14.25-1-community-ubi8 (x86_64)                     | 52d830ed6b88998ea49d70047582ba17983cd799f55e05018873f88126518776 |
| percona/percona-postgresql-operator:postgresql14.25-1-community-ubi8 (ARM64)                      | 250b0d2bc59d07ea7195042fe9329308a210b190b62ff7fffcac2dbc1d442c9c |
| percona/percona-postgresql-operator:upgrade18.7-17.12-16.16-15.20-14.25-1-community-ubi8 (x86_64) | 251808520b3cbc0bf9e42839f0ee34459b002bcfa47877e10bc5028525c9fc3f |
| percona/percona-postgresql-operator:upgrade18.7-17.12-16.16-15.20-14.25-1-community-ubi8 (ARM64)  | a9fd999e0dca7e0fd55aa1cad6bf446b81611dd6be5a5a4dffb345cdb113164d |
