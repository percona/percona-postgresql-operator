# OLM bundles and catalogs: notes for coding agents

Usage, targets and variables are in [`README.md`](README.md); keep it the
source of truth and update it with any change here.

## What lives here

- `generate.sh` renders a bundle (CSV, CRDs, metadata) into
  `bundles/<community|certified>` from the files in `deploy/`;
  `distributions/<type>.sh` holds what differs per bundle type (the images,
  the package name, the CSV changes).
- `build-bundle.sh` builds and pushes bundle images.
- `build-catalog.sh` downloads previous bundles from the OperatorHub GitHub
  repositories, builds catalog images and applies the CatalogSource.
- `validate-image.sh` and `validate-directory.sh` validate a bundle.
- `Makefile` wraps these; `make help` lists the targets.

Vocabulary: a **bundle** is one operator version as an image, its main
manifest is the **CSV**, a **catalog** indexes bundles, a **channel** is an
upgrade stream inside it (`stable`), and a cluster installs from a
catalog through a **Subscription** and **InstallPlans**.

## Rules

- Keep the two bundle types, `community` and `certified`. A distribution file
  defines `build_distribution_data`, `distribution_package_name` and
  `customize_csv`; `generate.sh` fails when one is missing.
- Versions come from `VERSION`/`CSV_VERSION`; `CSV_VERSION` must be a plain
  `x.y.z`. Do not hardcode a release number in scripts. Images come from
  `e2e-tests/release_versions`; the only version lists kept in a script are the
  certified untagged and excluded skips in `distributions/certified.sh`.
- Dev targets push to `DEV_REPOSITORY` (default `perconalab`). Use a personal
  namespace for experiments, `make deploy/community DEV_REPOSITORY=<you>`, and
  never point dev targets at `percona`. Keep `CONFIRM_PUSH=1` for interactive
  runs.
- Community bundles use `olm.skipRange`; certified bundles use `spec.skips`,
  as the published bundles do. Dev catalogs have the layout of the published
  catalogs: one `stable` channel with every bundle, skipping every older
  version. Add other catalog content behind a variable (such as
  `CATALOG_PREVIOUS_MINORS`) and leave the old content when it is unset.
- Production certified bundles must resolve every Red Hat digest. Do not make
  `<DIGEST>` or a development image the default outside the dev targets.
- `generate.sh` reads `deploy/` and never modifies it.
- `yq` is mikefarah/yq v4.
- Scripts run under `set -euo pipefail` on Linux and on macOS (bash 3.2, BSD
  `awk`/`sed`, GNU make 3.81). An empty array is "unbound" under `set -u` in
  bash 3.2: check its length before expanding it.
- On macOS, `opm` needs `~/.config/containers/policy.json` to pull bundles;
  Linux ships it in `/etc/containers/policy.json`.
- Run `make validate` after changing bundle generation, and compare a
  production bundle of a released version (`make bundles-prod` on its tag)
  with the one published in OperatorHub.
