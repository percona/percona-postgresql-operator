# Percona Operator for PostgreSQL OLM bundles

This directory contains the automation used to generate, validate, build, publish,
and deploy OLM bundle content for Percona Operator for PostgreSQL.

Two bundle types are supported:

| Type | Package | Upgrade graph |
| --- | --- | --- |
| `community` | `percona-postgresql-operator` | `olm.skipRange: <x.y.z` |
| `certified` | `percona-postgresql-operator-certified` | `spec.skips` |

Both bundle types declare `clusterPermissions` (from `deploy/cw-rbac.yaml`) and
`permissions` (from `deploy/rbac.yaml`), and run the operator Deployment of
`deploy/operator.yaml` with `WATCH_NAMESPACE` set from the OperatorGroup's
`olm.targetNamespaces`. The certified bundle also supports the `MultiNamespace`
install mode. `generate.sh` reads `deploy/` and never modifies it.

## Requirements

Install the host tools checked by `make`:

```bash
curl
git
yq        # mikefarah/yq v4
yamllint
envsubst
docker
kubectl   # deploy targets only
```

The Makefile downloads the OLM helper tools into:

```text
installers/olm/tools/<os>-<arch>
```

```bash
make tools
```

Downloaded tools:

- `jq`
- `operator-sdk`
- `opm`

The scripts run under `bash` 3.2 (macOS) and later.

## Variables

Most workflows only require `VERSION`. It defaults to the branch name on a
release branch (for example `release-3.1.2`), and otherwise to the operator
version in `../../percona/version/version.txt`.

```bash
export VERSION=3.1.2
```

Useful optional variables:

| Variable | Description | Example |
| --- | --- | --- |
| `CSV_VERSION` | CSV version. Defaults to the `x.y.z` parsed from `VERSION`. | `3.1.2` |
| `REGISTRY` | Registry used for bundle and catalog images. | `docker.io` |
| `PROD_REPOSITORY` | Repository namespace used for production bundle images. | `percona` |
| `DEV_REPOSITORY` | Repository namespace used for development bundle images and all catalog images. | `perconalab` |
| `BUNDLE_DEV_REPO` | Repository used by development bundle images. | `docker.io/perconalab/percona-postgresql-operator` |
| `BUNDLE_PROD_REPO` | Repository used by production bundle images. | `docker.io/percona/percona-postgresql-operator` |
| `CATALOG_REPO` | Repository used to build, push and apply catalog images, for both development and release targets. | `docker.io/perconalab/percona-postgresql-operator` |
| `BUNDLE_PLATFORM` | Platform used when building current bundle images locally. | `linux/amd64` |
| `BUNDLE_PACKAGE_CHANNEL` | Package channel used for the generated current bundle. | `stable` |
| `CONFIRM_PUSH` | Ask for confirmation before pushing bundle and catalog images. Set to `0` for non-interactive runs. | `1` |
| `CATALOG_BUNDLE_LIMIT` | Number of previous OperatorHub bundle versions to include in rendered catalogs, in addition to the current release bundle. Ignored when `CATALOG_PREVIOUS_MINORS` is set. | `2` |
| `CATALOG_PREVIOUS_MINORS` | Include every previous OperatorHub version of the N newest minor lines older than the current one, all patches included, plus older patches of the current minor line, instead of a fixed number of versions. Versions newer than the current one are ignored. Empty by default. | `2` |
| `CATALOG_PLATFORM` | Platform used when building previous OperatorHub bundle images and catalog images. | `linux/amd64` |
| `CATALOG_BUILD_PUSH` | Build and push catalog images during deploy targets when enabled. | `1` |
| `BUNDLE_SKIP_DIGEST_FAILURE` | Continue certified bundle generation when a digest cannot be resolved. Missing digests are rendered as `<DIGEST>`. | `1` |
| `BUNDLE_DEV_IMAGES` | Set by the development targets (`bundle/<type>`, `deploy/<type>`): a certified image whose Red Hat digest cannot be resolved is replaced by the development image from `../../e2e-tests/release_versions`, so the example CR of an unreleased version is deployable. Production targets leave it unset. | `1` |
| `OPENSHIFT_VERSIONS` | Value of `com.redhat.openshift.versions`. Defaults to `v<OPENSHIFT_MIN>-v<OPENSHIFT_MAX>` (major.minor) from `../../e2e-tests/release_versions`. | `v4.19-v4.22` |

## Example images

The CSV `alm-examples` are built from `deploy/cr.yaml`, `deploy/backup.yaml`,
`deploy/restore.yaml` and `deploy/upgrade.yaml`, with `crVersion` set to
`CSV_VERSION`. The images come from the bundle type:

- `community` uses the images from `../../e2e-tests/release_versions`. The
  example cluster uses the PostgreSQL, PgBouncer and pgBackRest images of the
  `spec.postgresVersion` of `deploy/cr.yaml` (for example `IMAGE_POSTGRESQL18`,
  `IMAGE_PGBOUNCER18` and `IMAGE_BACKREST18`); the example upgrade uses those
  of its `spec.toPostgresVersion`.
- `certified` uses the Red Hat images of the same versions and also sets
  `spec.initContainer` to the certified operator image.

---

# Development

Development bundle targets generate bundle directories only. Build bundle
images explicitly with `make build/<type>` and push existing local images with
`make push/<type>`.

Development catalog sources use `CATALOG_ENV=dev` by default, while package
names keep the production names. Release targets override `CATALOG_ENV=prod`.

Catalog sources:

- `community-dev`
- `certified-dev`

## Generate bundles

```bash
make bundles VERSION=3.1.2
make bundle/community VERSION=3.1.2
make bundle/certified VERSION=3.1.2
```

## Build and push bundle images

```bash
make build/community VERSION=3.1.2
make build/certified VERSION=3.1.2
make push/community VERSION=3.1.2
make push/certified VERSION=3.1.2
```

The manual development bundle workflow is:

```text
make bundle/community
    ↓
make build/community
    ↓
make push/community
```

## Build catalogs

Catalog build targets render and push the catalog image to `CATALOG_REPO`
with the `-dev-catalog` suffix. The current release bundle image must already
exist in `BUNDLE_DEV_REPO` with the normal bundle tag.

For the latest `CATALOG_BUNDLE_LIMIT` previous versions already published in
OperatorHub, `build-catalog.sh` downloads the bundle manifests from the GitHub
community (`k8s-operatorhub/community-operators`) or certified
(`redhat-openshift-ecosystem/certified-operators`) repositories, builds bundle
images with the `-dev-catalog` suffix, and pushes them before rendering the
catalog. Certified-only versions such as `2.9.0-cw` are never included.

With the default `CATALOG_BUNDLE_LIMIT=2` and `VERSION=3.1.2`, the community
catalog uses:

```text
docker.io/perconalab/percona-postgresql-operator:3.1.2-community-bundle
docker.io/perconalab/percona-postgresql-operator:3.1.1-community-bundle-dev-catalog
docker.io/perconalab/percona-postgresql-operator:3.1.0-community-bundle-dev-catalog
```

To include whole minor lines instead, set `CATALOG_PREVIOUS_MINORS`. With
`VERSION=3.2.0`, `CATALOG_PREVIOUS_MINORS=2` and previous GitHub versions
`2.9.0`, `3.0.0`, `3.1.0`, `3.1.1` and `3.1.2`, the catalog gets `3.0.0`,
`3.1.0`, `3.1.1` and `3.1.2`. The build stops when OperatorHub has fewer minor
lines than requested.

All bundles are rendered into one channel, as in the published catalogs.
`BUNDLE_PACKAGE_CHANNEL` sets its name (`stable` by default). Each version
skips every older one through `olm.skipRange`, so OLM upgrades any older
version straight to the newest.

```bash
make catalog-build-push/community VERSION=3.1.2
make catalog-build-push/certified VERSION=3.1.2
```

## Personal catalog testing

Override `DEV_REPOSITORY` to build and push development bundles and catalog
images to a personal repository namespace. Use `CATALOG_NAMESPACE=olm` on
clusters where the OpenShift console reads the software catalog from `olm`.

```bash
make deploy/community \
  VERSION=3.1.2 \
  DEV_REPOSITORY=my-repository \
  CATALOG_NAMESPACE=olm
```

This publishes images such as:

```text
docker.io/my-repository/percona-postgresql-operator:3.1.2-community-bundle
docker.io/my-repository/percona-postgresql-operator:3.1.1-community-bundle-dev-catalog
docker.io/my-repository/percona-postgresql-operator:community-dev-catalog
```

## Deploy catalogs

Deploy generates the bundle, builds and pushes the current bundle image, builds
and pushes the catalog image, and applies the CatalogSource.

```bash
make deploy/community VERSION=3.1.2
make deploy/certified VERSION=3.1.2
make deploy VERSION=3.1.2
```

After deployment, verify the packages:

```bash
kubectl get packagemanifest percona-postgresql-operator -n openshift-marketplace
kubectl get packagemanifest percona-postgresql-operator-certified -n openshift-marketplace
```

or search in the OpenShift console for:

```text
Percona Operator for PostgreSQL
```

On a Kubernetes cluster without OLM (not OpenShift), install it first:

```bash
make install-olm
```

---

# Release (`*-prod`)

Release targets use the `-prod` suffix.

## Generate release bundles

```bash
make bundles-prod VERSION=3.1.2
make bundle-prod/community VERSION=3.1.2
make bundle-prod/certified VERSION=3.1.2
```

The generated directories are what goes to the OperatorHub repositories:

```text
bundles/community -> k8s-operatorhub/community-operators/operators/percona-postgresql-operator/<version>
bundles/certified -> redhat-openshift-ecosystem/certified-operators/operators/percona-postgresql-operator-certified/<version>
```

Copy `manifests/` and `metadata/`; the `Dockerfile` is only used to build
bundle images.

## Deploy release catalogs

Release deploy targets generate production bundles, build and push production
bundle images, and build and push catalog images through
`build-catalog.sh build` when `CATALOG_BUILD_PUSH=1`. Catalog images use
`CATALOG_REPO` with the `-prod-catalog` suffix; production deploys switch the
bundle image repository to `BUNDLE_PROD_REPO`.

```bash
make deploy-prod/community VERSION=3.1.2
make deploy-prod/certified VERSION=3.1.2
make deploy-prod VERSION=3.1.2
```

Build or push a production bundle image manually:

```bash
make build-prod BUNDLE_TYPE=community VERSION=3.1.2
make push-prod BUNDLE_TYPE=certified VERSION=3.1.2
```

Each deploy performs the complete release workflow:

```text
generate production bundle
    ↓
build production bundle image
    ↓
push production bundle image
    ↓
build and push catalog image pointing to the production bundle
    ↓
apply CatalogSource
```

Before a release, update `description.md` (the CSV `spec.description`) with
the features added in the release.

---

# Validation

Validate every generated bundle:

```bash
make validate VERSION=3.1.2
```

Or validate a single bundle:

```bash
make validate/community VERSION=3.1.2
make validate/certified VERSION=3.1.2
```

Validation uses:

- `validate-image.sh`: builds the bundle image, pushes it to a local registry
  container and runs `opm alpha bundle validate` with the `operatorhub` and
  `bundle-objects` validators;
- `validate-directory.sh`: `operator-sdk bundle validate --select-optional='suite=operatorframework'`.

`generate.sh` also runs `yamllint` on every bundle.

If image validation fails with an error similar to
`cannot find Containerfile or Dockerfile in context directory: stat /mnt/Dockerfile: permission denied`,
the container runtime may be blocked by SELinux.

---

# Certified Metadata

Certified bundles resolve image metadata and related image digests through
`distributions/certified.sh`, from the Red Hat catalog API and the image
versions in `../../e2e-tests/release_versions`.

Generated certified bundle files are written under:

```text
installers/olm/bundles/certified
```

The bundle image tag uses the `certified` name, for example:

```text
<BUNDLE_PROD_REPO>:3.1.2-certified-bundle
```

Related images use these Red Hat tags, where `<release>` is `CSV_VERSION`:

| Related image | Red Hat tag | `release_versions` key |
| --- | --- | --- |
| `operator` | `<release>` in `percona/percona-postgresql-operator` | `IMAGE_OPERATOR` |
| `postgres-<major>` | `<release>-pg-<tag>` | `IMAGE_POSTGRESQL<major>` |
| `postgis-<major>` | `<release>-postgis-<tag>` | `IMAGE_POSTGIS<major>` |
| `pgbackrest` | `<release>-pgbackrest-<tag>` | `IMAGE_BACKREST<newest major>` |
| `pgbouncer` | `<release>-pgbouncer-<tag>` | `IMAGE_PGBOUNCER<newest major>` |
| `pmm` | `<release>-pmm3` | `IMAGE_PMM_CLIENT` |
| `logcollector` | `<release>-logcollector` | `IMAGE_LOGCOLLECTOR` |
| `pgupgrade` | `<release>-upgrade` | `IMAGE_UPGRADE` |

`<major>` is every `IMAGE_POSTGRESQL<major>` key (suffixed keys such as
`IMAGE_POSTGRESQL18_UBI8` are e2e variants and are ignored), and `<tag>` is the
tag of the matching image. Every image except the operator lives in
`percona/percona-postgresql-operator-containers`.

Bundle generation fails when:

- a required image is missing from `release_versions`;
- a digest cannot be resolved, unless `BUNDLE_DEV_IMAGES=1` or
  `BUNDLE_SKIP_DIGEST_FAILURE=1` is set.

Development targets set `BUNDLE_DEV_IMAGES=1`: an image whose digest cannot be
resolved, which is every image of an unreleased version, is replaced by the
development image from `../../e2e-tests/release_versions`, so the dev catalog's
example CR deploys. Production targets fail instead.

When `BUNDLE_SKIP_DIGEST_FAILURE=1`, missing digests are rendered as
`<DIGEST>` and reported in the build output. Replace them before submitting
the bundle.

To pin a digest manually, set `REDHAT_IMAGE_DIGEST_<NAME>`, where `<NAME>` is
the related image name in upper case with other characters replaced by `_`:

```bash
export REDHAT_IMAGE_DIGEST_OPERATOR=sha256:...
export REDHAT_IMAGE_DIGEST_POSTGRES_18=sha256:...
```

## Certified skips

Some previous certified releases needed `skips` instead of `replaces` because
the replaced bundle was not present in every OpenShift index (the supported
OpenShift range changes between releases). Certified bundles therefore list
the versions they skip in `spec.skips`: every `x.y.z` tag of
`https://github.com/percona/percona-postgresql-operator` from 2.5.0 up to, not
including, `CSV_VERSION`. `distributions/certified.sh` adds the published
versions that have no tag (`redhat_untagged_skips`: 2.6.1 and the
certified-only 2.9.0-cw) and drops the tags that were never published
(`redhat_excluded_skips`: 2.5.1). The tags are listed with `git ls-remote`;
nothing is fetched. For 3.1.2 the list goes from v2.5.0 to v3.1.1.

See
https://olm.operatorframework.io/docs/concepts/olm-architecture/operator-catalog/creating-an-update-graph/
for background.

---

# Cleanup

Remove generated bundles, catalogs, and downloaded tools:

```bash
make clean
```

Display all available targets:

```bash
make help
```
