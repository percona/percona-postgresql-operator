#!/usr/bin/env bash
# shellcheck disable=SC2154  # log, abort, component_name, ... come from generate.sh
set -euo pipefail

# Community bundles use the images of e2e-tests/release_versions: the
# PostgreSQL, PgBouncer and pgBackRest images of the deploy/cr.yaml major for
# the example cluster, and of the deploy/upgrade.yaml target major for the
# example upgrade.

set_release_image_ref() {
	local variable="$1"
	local key="$2"
	local image

	image="$(release_version_value "${key}")" || return

	printf -v "${variable}" '%s' "$(qualified_image "${image}")"
}

build_distribution_data() {
	local operator postgres pgbouncer pgbackrest pmm logcollector
	local upgrade upgrade_postgres upgrade_pgbouncer upgrade_pgbackrest
	local pg_major
	local to_major
	local image_ref

	pg_major="$(example_pg_major)"
	[[ ${pg_major} =~ ^[0-9]+$ ]] || abort "unable to read spec.postgresVersion from deploy/cr.yaml"
	to_major="$(upgrade_pg_major)"
	[[ ${to_major} =~ ^[0-9]+$ ]] || abort "unable to read spec.toPostgresVersion from deploy/upgrade.yaml"

	for image_ref in \
		"operator IMAGE_OPERATOR" \
		"postgres IMAGE_POSTGRESQL${pg_major}" \
		"pgbouncer IMAGE_PGBOUNCER${pg_major}" \
		"pgbackrest IMAGE_BACKREST${pg_major}" \
		"pmm IMAGE_PMM_CLIENT" \
		"logcollector IMAGE_LOGCOLLECTOR" \
		"upgrade IMAGE_UPGRADE" \
		"upgrade_postgres IMAGE_POSTGRESQL${to_major}" \
		"upgrade_pgbouncer IMAGE_PGBOUNCER${to_major}" \
		"upgrade_pgbackrest IMAGE_BACKREST${to_major}"; do
		# shellcheck disable=SC2086  # word splitting intended: "<variable> <key>"
		set_release_image_ref ${image_ref} || return
	done

	jq -nc \
		--arg operator "${operator}" \
		--arg postgres "${postgres}" \
		--arg pgbouncer "${pgbouncer}" \
		--arg pgbackrest "${pgbackrest}" \
		--arg pmm "${pmm}" \
		--arg logcollector "${logcollector}" \
		--arg upgrade "${upgrade}" \
		--arg upgrade_postgres "${upgrade_postgres}" \
		--arg upgrade_pgbouncer "${upgrade_pgbouncer}" \
		--arg upgrade_pgbackrest "${upgrade_pgbackrest}" \
		'{
			images: {
				operator: $operator,
				postgres: $postgres,
				pgbouncer: $pgbouncer,
				pgbackrest: $pgbackrest,
				pmm: $pmm,
				logcollector: $logcollector,
				upgrade: $upgrade,
				upgradePostgres: $upgrade_postgres,
				upgradePgbouncer: $upgrade_pgbouncer,
				upgradePgbackrest: $upgrade_pgbackrest
			}
		}'
}

distribution_package_name() {
	echo -n "${component_name}"
}

# The community operator registries show these image labels.
customize_annotations() {
	yq --inplace '
		.annotations["org.opencontainers.image.authors"] = "info@percona.com" |
		.annotations["org.opencontainers.image.url"] = "https://percona.com" |
		.annotations["org.opencontainers.image.vendor"] = "Percona"
	' "$1"
}

customize_csv() {
	:
}
