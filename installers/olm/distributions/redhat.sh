#!/usr/bin/env bash

# shellcheck disable=SC2016,SC2155
set -euo pipefail

redhat_release="${VERSION:?Environment variable VERSION is required}"
redhat_registry="registry.connect.redhat.com"
redhat_catalog_api="${REDHAT_CATALOG_API:-https://catalog.redhat.com/api/containers/v1}"
redhat_catalog_curl_timeout="${REDHAT_CATALOG_CURL_TIMEOUT:-90}"
redhat_operator_repository="percona/percona-postgresql-operator"
redhat_containers_repository="percona/percona-postgresql-operator-containers"
redhat_operator_tag="${REDHAT_OPERATOR_TAG:-${redhat_release}}"
redhat_upgrade_tag="${REDHAT_UPGRADE_TAG:-${redhat_release}-upgrade}"
redhat_logcollector_tag="${REDHAT_LOGCOLLECTOR_TAG:-${redhat_release}-logcollector}"
redhat_related_images="[]"

required_vars=(
	VERSION
	repo_root
	bundle_directory
	bundle_filename
)

for var in "${required_vars[@]}"; do
	: "${!var:?Environment variable ${var} is required}"
done

digest_key() {
	printf '%s' "$1" \
		| sed -E 's/[^[:alnum:]]+/_/g' \
		| tr '[:lower:]' '[:upper:]'
}

catalog_digest() {
	local repository="$1"
	local tag="$2"
	local digest

	log "Resolving Red Hat digest for ${redhat_registry}/${repository}:${tag}"

	digest="$(
		curl -fsSL \
			--connect-timeout 5 \
			--max-time "${redhat_catalog_curl_timeout}" \
			"${redhat_catalog_api}/repositories/registry/${redhat_registry}/repository/${repository}/tag/${tag}" \
			| jq -er '.docker_image_digest // .data.docker_image_digest // .data[0].docker_image_digest' 2>/dev/null
	)" || digest="$(
		curl -fsSL \
			--connect-timeout 5 \
			--max-time "${redhat_catalog_curl_timeout}" \
			"${redhat_catalog_api}/repositories/registry/${redhat_registry}/repository/${repository}/images?page_size=500" \
			| jq -er \
				--arg tag "${tag}" \
				'first(.data[] | select(any(.repositories[]?.tags[]?; .name == $tag)) | .docker_image_digest)' \
				2>/dev/null
	)" || digest="<DIGEST>"

	if [[ -z ${digest} || ${digest} == "null" ]]; then
		digest="<DIGEST>"
	fi

	if [[ ${digest} == "<DIGEST>" ]]; then
		log "Unable to resolve digest for ${redhat_registry}/${repository}:${tag}; using <DIGEST> placeholder"
	elif [[ ${digest} != sha256:* ]]; then
		digest="sha256:${digest#sha256:}"
	fi

	printf '%s\n' "${digest}"
}

image_ref() {
	local name="$1"
	local repository="$2"
	local tag="$3"
	local digest_var="REDHAT_IMAGE_DIGEST_$(digest_key "${name}")"
	local digest="${!digest_var:-}"

	if [[ -z ${digest} ]]; then
		digest="$(catalog_digest "${repository}" "${tag}")"
	fi

	if [[ -z ${digest} ]]; then
		abort "empty Red Hat image digest for ${redhat_registry}/${repository}:${tag}"
	fi

	if [[ ${digest} != "<DIGEST>" && ${digest} != sha256:* ]]; then
		digest="sha256:${digest#sha256:}"
	fi

	printf '%s/%s@%s\n' "${redhat_registry}" "${repository}" "${digest}"
}

release_component_tag() {
	printf '%s-%s-%s\n' "${redhat_release}" "$1" "$2"
}

add_related_image() {
	local name="$1"
	local repository="$2"
	local tag="$3"
	local image

	image="$(image_ref "${name}" "${repository}" "${tag}")"

	log "Related image ${name}: ${image}"

	redhat_related_images="$(
		jq -c \
			--arg name "${name}" \
			--arg image "${image}" \
			'. + [{ name: $name, image: $image }]' \
			<<<"${redhat_related_images}"
	)"
}

related_image_by_name() {
	local name="$1"

	jq --raw-output \
		--arg name "${name}" \
		'map(select(.name == $name)) | last.image // ""' \
		<<<"${redhat_related_images}"
}

build_redhat_related_images() {
	local repo_root="${repo_root}"
	local current_pg_major
	local pg_major
	local image_var
	local pg_versions

	log "Building Red Hat related images from release versions"

	# shellcheck source=/dev/null
	source "${repo_root}/e2e-tests/release_versions"

	# Official majors only (IMAGE_POSTGRESQL14). Flavor suffixes such as
	# _UBI8 / _UBI10 / _UBI9_COMMUNITY are e2e matrix variants, not certified
	# relatedImages.
	pg_versions="$(
		compgen -A variable IMAGE_POSTGRESQL \
			| sed 's/^IMAGE_POSTGRESQL//' \
			| grep -E '^[0-9]+$' \
			| sort -rn
	)"

	current_pg_major="$(yq --raw-output '.spec.postgresVersion' ../../deploy/cr.yaml)"

	for pg_major in ${pg_versions}; do
		image_var="IMAGE_POSTGRESQL${pg_major}"
		add_related_image \
			"postgres-${pg_major}" \
			"${redhat_containers_repository}" \
			"$(release_component_tag pg "$(image_version "${!image_var}")")"

		image_var="IMAGE_POSTGIS${pg_major}"
		add_related_image \
			"postgis-${pg_major}" \
			"${redhat_containers_repository}" \
			"$(release_component_tag postgis "$(image_version "${!image_var}")")"
	done

	add_related_image "pgbackrest" "${redhat_containers_repository}" \
		"$(release_component_tag pgbackrest "$(image_version "${IMAGE_BACKREST18}")")"

	add_related_image "pgbouncer" "${redhat_containers_repository}" \
		"$(release_component_tag pgbouncer "$(image_version "${IMAGE_PGBOUNCER18}")")"

	add_related_image "pmm" "${redhat_containers_repository}" "${redhat_release}-pmm3"
	add_related_image "logcollector" "${redhat_containers_repository}" "${redhat_logcollector_tag}"
	add_related_image "operator" "${redhat_operator_repository}" "${redhat_operator_tag}"
	add_related_image "pgupgrade" "${redhat_containers_repository}" "${redhat_upgrade_tag}"

	jq -nc \
		--arg operator_image "$(related_image_by_name operator)" \
		--arg postgres_image "$(related_image_by_name "postgres-${current_pg_major}")" \
		--arg pgbouncer_image "$(related_image_by_name pgbouncer)" \
		--arg pgbackrest_image "$(related_image_by_name pgbackrest)" \
		--arg pmm_image "$(related_image_by_name pmm)" \
		--arg logcollector_image "$(related_image_by_name logcollector)" \
		--arg upgrade_image "$(related_image_by_name pgupgrade)" \
		--argjson related_images "${redhat_related_images}" \
		'{
			operatorImage: $operator_image,
			postgresImage: $postgres_image,
			pgbouncerImage: $pgbouncer_image,
			pgbackrestImage: $pgbackrest_image,
			pmmImage: $pmm_image,
			logcollectorImage: $logcollector_image,
			upgradeImage: $upgrade_image,
			relatedImages: $related_images
		}'
}

apply_csv_overrides() {
	local bundle_directory="${bundle_directory}"
	local bundle_filename="${bundle_filename}"
	local csv_file="${bundle_directory}/manifests/${bundle_filename}.clusterserviceversion.yaml"
	local override_file="redhat.csv.overrides.yaml"

	log "Applying Red Hat certified CSV overrides"

	# yq --yaml-roundtrip encodes preserved comments as "__yq_comment*" string
	# entries inside sequences: guard .type lookups against them, then drop any
	# that yq fails to turn back into comments (they would otherwise be emitted
	# as literal list items and break the CSV schema). Sequences of real strings
	# such as keywords, skips and RBAC verbs are left untouched.
	yq --in-place --yaml-roundtrip \
		'
      .metadata.annotations.certified = "true"
      | (
          .spec.installModes[]
          | select((type == "object") and (.type == "MultiNamespace"))
          | .supported
        ) = true
      | walk(
          if type == "object" then
            with_entries(select((.key | tostring | startswith("__yq_comment_")) | not))
          elif type == "array" then
            map(select((type == "string" and startswith("__yq_comment_")) | not))
          else
            .
          end
        )
    ' \
		"${csv_file}"

	if [[ ! -f ${override_file} ]]; then
		log "No Red Hat CSV override file found, skipping"
		return
	fi

	log "Applying Red Hat CSV overrides from ${override_file}"

	yq eval-all \
		'select(fileIndex == 0) * select(fileIndex == 1)' \
		"${csv_file}" \
		"${override_file}" >"${csv_file}.tmp" \
		|| abort "Failed to merge Red Hat CSV overrides"

	mv "${csv_file}.tmp" "${csv_file}"

	log "Red Hat CSV overrides applied"
}

# True if $1 is strictly less than $2 using version sort (2.9.0 < 3.1.0).
version_lt() {
	[[ $1 != "$2" ]] || return 1
	[[ $(printf '%s\n%s\n' "$1" "$2" | sort -V) == "$1"$'\n'"$2" ]]
}

# Strip a leading "v" or "v." so v3.1.0, v.3.1.0, and 3.1.0 all become 3.1.0.
normalize_git_tag() {
	sed -E 's/^v\.?//' <<<"$1"
}

fetch_remote_tags() {
	local remote="https://github.com/percona/percona-postgresql-operator"

	log "Fetching tags from ${remote}"

	git -C "${repo_root}" fetch --tags --force "${remote}" \
		|| abort "Failed to fetch tags from ${remote}"
}

# Tags strictly after the last seed version and strictly before VERSION.
# Seed entries such as 2.9.0-cw are kept as-is and never inferred from git.
discovered_skip_versions() {
	local last_seed="$1"
	local current="$2"
	local tag version

	fetch_remote_tags

	while IFS= read -r tag; do
		[[ -n ${tag} ]] || continue

		version="$(normalize_git_tag "${tag}")"
		[[ ${version} =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || continue

		if version_lt "${last_seed}" "${version}" && version_lt "${version}" "${current}"; then
			printf '%s\n' "${version}"
		fi
	done < <(git -C "${repo_root}" tag --list) \
		| sort -u -V
}

prepare_redhat_csv_vars() {
	local file_name="$1"
	local last_seed extra_versions extra_json

	local seed_versions=(
		"2.5.0"
		"2.6.0"
		"2.6.1"
		"2.7.0"
		"2.8.0"
		"2.8.1"
		"2.8.2"
		"2.9.0"
		"2.9.0-cw"
		"3.0.0"
	)

	last_seed="${seed_versions[-1]}"
	extra_versions="$(discovered_skip_versions "${last_seed}" "${VERSION}")"

	if [[ -n ${extra_versions} ]]; then
		log "Adding Red Hat skips from git tags after ${last_seed} and before ${VERSION}: ${extra_versions//$'\n'/, }"
		extra_json="$(printf '%s\n' "${extra_versions}" | jq -R . | jq -s -c .)"
	else
		log "No git tags found between ${last_seed} and ${VERSION}; using the seed skip list"
		extra_json='[]'
	fi

	redhat_skips="$(
		jq -nc \
			--arg file_name "${file_name}" \
			--argjson extra "${extra_json}" \
			--args \
			'
        $ARGS.positional + $extra
        | map("\($file_name).v\(.)")
      ' \
			-- "${seed_versions[@]}"
	)"

	printf '%s\n' "${redhat_skips}"
}

rewrite_crd_examples_images() {
	local var_name="$1"
	local images="$2"
	local ref
	local rewritten

	ref="${!var_name}"

	rewritten="$(
		jq \
			--argjson images "${images}" \
			'
        map(
          if .kind == "PerconaPGCluster" then
            .spec = (
              {
                crVersion: .spec.crVersion,
                initContainer: {
                  image: $images.operatorImage
                }
              } + (
                .spec
                | del(
                    .crVersion,
                    .initContainer
                  )
              )
            )
            | .spec.image = $images.postgresImage
            | .spec.proxy.pgBouncer.image = $images.pgbouncerImage
            | .spec.backups.pgbackrest.image = $images.pgbackrestImage
            | .spec.pmm.image = $images.pmmImage
            | .spec.logcollector.image = $images.logcollectorImage

          elif .kind == "PerconaPGUpgrade" then
            .spec.image = $images.upgradeImage
            | .spec.toPostgresImage = $images.postgresImage
            | .spec.toPgBouncerImage = $images.pgbouncerImage
            | .spec.toPgBackRestImage = $images.pgbackrestImage

          else
            .
          end
        )
      ' \
			<<<"${ref}"
	)"

	printf -v "${var_name}" '%s' "${rewritten}"
}
