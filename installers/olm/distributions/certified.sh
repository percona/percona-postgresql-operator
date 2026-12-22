#!/usr/bin/env bash
# shellcheck disable=SC2154  # sed, log, component_name, relatedImages, ... come from generate.sh
set -euo pipefail

# Certified bundles resolve their images through the Red Hat catalog.
redhat_release="${CSV_VERSION:-${VERSION}}"
redhat_registry="${REDHAT_REGISTRY:-registry.connect.redhat.com}"
redhat_catalog_api="${REDHAT_CATALOG_API:-https://catalog.redhat.com/api/containers/v1}"
redhat_catalog_curl_timeout="${REDHAT_CATALOG_CURL_TIMEOUT:-20}"
redhat_catalog_curl_retries="${REDHAT_CATALOG_CURL_RETRIES:-3}"
redhat_operator_repository="${REDHAT_OPERATOR_REPOSITORY:-percona/percona-postgresql-operator}"
redhat_containers_repository="${REDHAT_CONTAINERS_REPOSITORY:-percona/percona-postgresql-operator-containers}"
redhat_operator_tag="${REDHAT_OPERATOR_TAG:-${redhat_release}}"
redhat_git_remote="${REDHAT_GIT_REMOTE:-https://github.com/percona/percona-postgresql-operator}"
redhat_related_images="[]"
redhat_missing_digests=()

# Certified bundles skip every released version from 2.5.0 up to this one,
# taken from the git tags (see certified_skips), plus the published versions
# that have no tag, minus the tagged versions that were never published.
redhat_skips_first="2.5.0"
redhat_untagged_skips=(
	"2.6.1"
	"2.9.0-cw"
)
redhat_excluded_skips=(
	"2.5.1"
)

digest_key() {
	echo -n "$1" \
		| "${sed}" -E 's/[^[:alnum:]]+/_/g' \
		| tr '[:lower:]' '[:upper:]'
}

catalog_digest() {
	local repository="$1"
	local tag="$2"
	local digest

	debug "Resolving Red Hat digest for ${redhat_registry}/${repository}:${tag}"

	digest="$(
		curl -fsSL \
			--connect-timeout 5 \
			--retry "${redhat_catalog_curl_retries}" \
			--retry-delay 2 \
			--max-time "${redhat_catalog_curl_timeout}" \
			"${redhat_catalog_api}/repositories/registry/${redhat_registry}/repository/${repository}/tag/${tag}" \
			2>/dev/null \
			| jq -er '.docker_image_digest // .data.docker_image_digest // .data[0].docker_image_digest' 2>/dev/null
	)" || digest="$(
		curl -fsSL \
			--connect-timeout 5 \
			--retry "${redhat_catalog_curl_retries}" \
			--retry-delay 2 \
			--max-time "${redhat_catalog_curl_timeout}" \
			"${redhat_catalog_api}/repositories/registry/${redhat_registry}/repository/${repository}/images?page_size=500" \
			2>/dev/null \
			| jq -er \
				--arg tag "${tag}" \
				'first(.data[] | select(any(.repositories[]?.tags[]?; .name == $tag)) | .docker_image_digest)' \
				2>/dev/null
	)" || digest=""

	if [[ -n ${digest} && ${digest} != "null" ]]; then
		echo -n "sha256:${digest#sha256:}"
		return
	fi

	return 1
}

# Prints the image reference for one related image. REDHAT_IMAGE_DIGEST_<NAME>
# (for example REDHAT_IMAGE_DIGEST_OPERATOR or REDHAT_IMAGE_DIGEST_POSTGRES_18)
# pins a digest instead of resolving it.
set_image_ref() {
	local key="$1"
	local name="$2"
	local repository="$3"
	local tag="$4"
	local digest_var
	local digest
	local dev_image

	digest_var="REDHAT_IMAGE_DIGEST_$(digest_key "${name}")"
	digest="${!digest_var:-}"

	if [[ -z ${digest} ]]; then
		digest="$(catalog_digest "${repository}" "${tag}")" || digest=""
	fi

	# A development bundle of an unreleased version has no certified images yet:
	# use the development image of e2e-tests/release_versions, as community does.
	# require_release_image has checked that the key is set.
	if [[ -z ${digest} && ${BUNDLE_DEV_IMAGES:-0} == "1" ]]; then
		dev_image="${!key}"
		log "No Red Hat digest for ${repository}:${tag}; using the development image ${dev_image}"
		qualified_image "${dev_image}"
		return
	fi

	if [[ -z ${digest} ]]; then
		if [[ ${BUNDLE_SKIP_DIGEST_FAILURE:-0} != "1" ]]; then
			abort "unable to resolve digest for ${redhat_registry}/${repository}:${tag}; set BUNDLE_SKIP_DIGEST_FAILURE=1 to continue with <DIGEST>"
		fi

		digest="<DIGEST>"
	fi

	if [[ ${digest} != "<DIGEST>" ]]; then
		digest="sha256:${digest#sha256:}"
	fi

	echo -n "${redhat_registry}/${repository}@${digest}"
}

add_related_image() {
	local key="$1"
	local name="$2"
	local repository="$3"
	local tag="$4"
	local image

	# set_image_ref runs in a subshell: its abort only ends that subshell, and
	# it cannot update redhat_missing_digests. Both are handled here.
	image="$(set_image_ref "${key}" "${name}" "${repository}" "${tag}")" || exit $?
	[[ -n ${image} ]] || abort "empty image reference for ${name}"
	if [[ ${image} == *"@<DIGEST>" ]]; then
		redhat_missing_digests+=("${name}:${redhat_registry}/${repository}:${tag}")
	fi

	log "Related image ${name}: ${image}"

	redhat_related_images="$(
		jq -c \
			--arg name "${name}" \
			--arg image "${image}" \
			'. + [{ name: $name, image: $image }]' \
			<<<"${redhat_related_images}"
	)"
}

# The PostgreSQL majors of release_versions, newest first: one per
# IMAGE_POSTGRESQL<major> key. Suffixed keys such as IMAGE_POSTGRESQL18_UBI8
# are e2e variants, not certified images.
pg_majors() {
	local key

	for key in $(compgen -A variable IMAGE_POSTGRESQL); do
		[[ ${key} =~ ^IMAGE_POSTGRESQL[0-9]+$ ]] || continue
		echo "${key#IMAGE_POSTGRESQL}"
	done | sort -rn
}

related_image_by_name() {
	local name="$1"

	jq --raw-output \
		--arg name "${name}" \
		'map(select(.name == $name)) | last.image // ""' \
		<<<"${redhat_related_images}"
}

require_release_image() {
	local key="$1"

	if [[ -z ${!key:-} ]]; then
		abort "${key} is required in ${release_versions_file}"
	fi
}

report_missing_digests() {
	local item

	[[ ${#redhat_missing_digests[@]} -eq 0 ]] && return

	log "Digest resolution failed for the following image(s); <DIGEST> was used because BUNDLE_SKIP_DIGEST_FAILURE is enabled:"
	for item in "${redhat_missing_digests[@]}"; do
		log "  - ${item}"
	done
}

build_redhat_related_images() {
	local key
	local major
	local majors
	local newest
	local pg_major
	local to_major

	log "Building Red Hat related images from ${release_versions_file}"

	[[ -f ${release_versions_file} ]] \
		|| abort "release versions file not found: ${release_versions_file}"

	# shellcheck source=/dev/null
	source "${release_versions_file}"

	majors="$(pg_majors)"
	[[ -n ${majors} ]] || abort "no IMAGE_POSTGRESQL<major> keys in ${release_versions_file}"
	newest="$(head -1 <<<"${majors}")"

	for key in \
		IMAGE_OPERATOR \
		$(for major in ${majors}; do echo "IMAGE_POSTGRESQL${major} IMAGE_POSTGIS${major}"; done) \
		"IMAGE_PGBOUNCER${newest}" \
		"IMAGE_BACKREST${newest}" \
		IMAGE_PMM_CLIENT \
		IMAGE_LOGCOLLECTOR \
		IMAGE_UPGRADE; do
		require_release_image "${key}"
	done

	for major in ${majors}; do
		key="IMAGE_POSTGRESQL${major}"
		add_related_image "${key}" "postgres-${major}" "${redhat_containers_repository}" \
			"${redhat_release}-pg-$(image_tag "${!key}")"

		key="IMAGE_POSTGIS${major}"
		add_related_image "${key}" "postgis-${major}" "${redhat_containers_repository}" \
			"${redhat_release}-postgis-$(image_tag "${!key}")"
	done

	key="IMAGE_BACKREST${newest}"
	add_related_image "${key}" pgbackrest "${redhat_containers_repository}" \
		"${redhat_release}-pgbackrest-$(image_tag "${!key}")"
	key="IMAGE_PGBOUNCER${newest}"
	add_related_image "${key}" pgbouncer "${redhat_containers_repository}" \
		"${redhat_release}-pgbouncer-$(image_tag "${!key}")"
	add_related_image IMAGE_PMM_CLIENT pmm "${redhat_containers_repository}" "${redhat_release}-pmm3"
	add_related_image IMAGE_LOGCOLLECTOR logcollector "${redhat_containers_repository}" "${redhat_release}-logcollector"
	add_related_image IMAGE_OPERATOR operator "${redhat_operator_repository}" "${redhat_operator_tag}"
	add_related_image IMAGE_UPGRADE pgupgrade "${redhat_containers_repository}" "${redhat_release}-upgrade"

	report_missing_digests

	pg_major="$(example_pg_major)"
	to_major="$(upgrade_pg_major)"
	[[ -n $(related_image_by_name "postgres-${pg_major}") ]] \
		|| abort "deploy/cr.yaml uses PostgreSQL ${pg_major}, which has no IMAGE_POSTGRESQL${pg_major}"
	[[ -n $(related_image_by_name "postgres-${to_major}") ]] \
		|| abort "deploy/upgrade.yaml upgrades to PostgreSQL ${to_major}, which has no IMAGE_POSTGRESQL${to_major}"

	jq -nc \
		--arg operator "$(related_image_by_name operator)" \
		--arg postgres "$(related_image_by_name "postgres-${pg_major}")" \
		--arg pgbouncer "$(related_image_by_name pgbouncer)" \
		--arg pgbackrest "$(related_image_by_name pgbackrest)" \
		--arg pmm "$(related_image_by_name pmm)" \
		--arg logcollector "$(related_image_by_name logcollector)" \
		--arg upgrade "$(related_image_by_name pgupgrade)" \
		--arg upgrade_postgres "$(related_image_by_name "postgres-${to_major}")" \
		--argjson related_images "${redhat_related_images}" \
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
				upgradePgbouncer: $pgbouncer,
				upgradePgbackrest: $pgbackrest
			},
			relatedImages: $related_images,
			initContainer: true
		}'
}

# True if $1 is strictly less than $2 in version order (2.9.0 < 3.1.0).
version_lt() {
	[[ $1 != "$2" ]] || return 1
	[[ "$(printf '%s\n%s\n' "$1" "$2" | sort -t. -k1,1n -k2,2n -k3,3n | head -1)" == "$1" ]]
}

# Release versions from the git tags of the GitHub repository: v3.1.0, v.3.1.0
# and 3.1.0 all become 3.1.0. The tags are listed, never fetched.
released_versions() {
	local tags

	tags="$(git ls-remote --tags --refs "${redhat_git_remote}" 2>/dev/null)" \
		|| abort "unable to list the tags of ${redhat_git_remote}"

	sed -E 's|.*refs/tags/||; s/^v\.?//' <<<"${tags}" \
		| grep -E '^[0-9]+\.[0-9]+\.[0-9]+$' \
		| sort -u -t. -k1,1n -k2,2n -k3,3n
}

# The certified bundles use spec.skips: every released version from
# redhat_skips_first up to (not including) this one, plus redhat_untagged_skips,
# minus redhat_excluded_skips.
certified_skips() {
	local package_name="$1"
	local version
	local -a versions=()

	while IFS= read -r version; do
		[[ -n ${version} ]] || continue
		version_lt "${version}" "${redhat_release}" || continue
		version_lt "${version}" "${redhat_skips_first}" && continue
		[[ " ${redhat_excluded_skips[*]} " == *" ${version} "* ]] && continue
		versions+=("${version}")
	done < <({ released_versions; printf '%s\n' "${redhat_untagged_skips[@]}"; } \
		| sort -u -t. -k1,1n -k2,2n -k3,3n -k3,3)

	log "Skips: ${versions[*]}"

	printf '%s\n' "${versions[@]}" \
		| jq -R --arg package "${package_name}" '"\($package).v\(.)"' \
		| jq -sc '.'
}

distribution_package_name() {
	echo -n "${component_name}-certified"
}

customize_csv() {
	local skips
	local related_images
	skips="$(certified_skips "${package}" | yq -p=json -o=yaml -P '.')" || exit $?
	related_images="$(yq -p=json -o=yaml -P '.' <<<"${relatedImages}")"
	export skips related_images

	yq --inplace '
		.spec.relatedImages = (strenv(related_images) | from_yaml) |
		.spec.skips = (strenv(skips) | from_yaml) |
		del(.metadata.annotations["olm.skipRange"]) |
		.metadata.annotations.certified = "true" |
		.metadata.annotations["features.operators.openshift.io/disconnected"] = "true" |
		(.spec.installModes[] | select(.type == "MultiNamespace") | .supported) = true
	' "$1"
}

build_distribution_data() {
	local redhat_data

	redhat_data="$(build_redhat_related_images)" || return

	jq -e \
		'.images.operator and (.relatedImages | type == "array")' \
		>/dev/null \
		<<<"${redhat_data}" \
		|| abort "Invalid Red Hat image data"

	echo -n "${redhat_data}"
}
