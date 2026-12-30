#!/usr/bin/env bash
set -euo pipefail
shopt -s inherit_errexit 2>/dev/null || true

DISTRIBUTION="${1:?Distribution argument required (community|certified)}"

cd "${BASH_SOURCE[0]%/*}"

# shellcheck disable=SC2034  # sed, component_name and relatedImages are used by distributions/*.sh
sed=$(command -v gsed || command -v sed)
date=$(command -v gdate || command -v date)
repo_root="$(cd ../.. && pwd)"
release_versions_file="${repo_root}/e2e-tests/release_versions"
icon_file="${repo_root}/kubernetes.svg"
bundle_name="${BUNDLE_NAME:-${DISTRIBUTION}}"
bundle_directory="bundles/${bundle_name}"

# Used as the package name and the CSV name stem.
# shellcheck disable=SC2034
component_name="percona-postgresql-operator"

relatedImages="[]"
containerImage=""
distribution_data="{}"
work_directory=""

log() {
	echo >&2 "[olm] $*"
}

abort() {
	echo >&2 "[olm] ERROR: $*"
	exit 1
}

debug() {
	if [[ ${OLM_VERBOSE:-0} == "1" || ${OLM_VERBOSE:-false} == "true" ]]; then
		log "$@"
	fi
}

run_quiet() {
	local description="$1"
	shift

	if [[ ${OLM_VERBOSE:-0} == "1" || ${OLM_VERBOSE:-false} == "true" ]]; then
		"$@"
		return
	fi

	local capture_file
	capture_file="$(mktemp)"

	"$@" >"${capture_file}" 2>&1 && {
		rm -f "${capture_file}"
		return
	}

	cat "${capture_file}" >&2
	rm -f "${capture_file}"
	abort "${description} failed"
}

require() {
	command -v "$1" >/dev/null 2>&1 || abort "$1 not found in PATH"
}

check_tools() {
	local command

	for command in awk base64 curl git yq jq yamllint envsubst; do
		require "${command}"
	done

	# The expressions below use mikefarah/yq v4 syntax.
	[[ "$(yq --version 2>&1)" == *mikefarah* ]] \
		|| abort "yq must be mikefarah/yq v4 (https://github.com/mikefarah/yq)"
}

release_version_value() {
	local key="$1"

	local version
	version="$(awk -F= -v key="${key}" '$1 == key { print $2 }' "${release_versions_file}" \
		| tr -d '"' \
		| tail -1)"

	if [[ -z ${version} ]]; then
		abort "Missing ${key} in ${release_versions_file}"
	fi

	echo -n "${version}"
}

# An image reference with a registry host: docker.io/ is added when it has none.
qualified_image() {
	local image="$1"

	case "${image}" in
		*.*/* | *:*/* | localhost/*) echo -n "${image}" ;;
		*) echo -n "docker.io/${image}" ;;
	esac
}

image_tag() {
	local image="$1"

	echo -n "${image##*:}"
}

# The PostgreSQL major of the deploy/cr.yaml example cluster.
example_pg_major() {
	yq '.spec.postgresVersion' "${repo_root}/deploy/cr.yaml"
}

# The PostgreSQL major the deploy/upgrade.yaml example upgrades to.
upgrade_pg_major() {
	yq '.spec.toPostgresVersion' "${repo_root}/deploy/upgrade.yaml"
}

resolve_openshift_versions() {
	local openshift_min
	local openshift_max

	if [[ -n ${OPENSHIFT_VERSIONS:-} ]]; then
		echo -n "${OPENSHIFT_VERSIONS}"
		return
	fi

	[[ -f ${release_versions_file} ]] \
		|| abort "OPENSHIFT_VERSIONS is not set and ${release_versions_file} does not exist"

	openshift_min="$(release_version_value "OPENSHIFT_MIN" | awk -F. '{ print "v" $1 "." $2 }')"
	openshift_max="$(release_version_value "OPENSHIFT_MAX" | awk -F. '{ print "v" $1 "." $2 }')"

	[[ -n ${openshift_min} && -n ${openshift_max} ]] \
		|| abort "OPENSHIFT_MIN and OPENSHIFT_MAX must be set in ${release_versions_file}"

	echo -n "${openshift_min}-${openshift_max}"
}

load_distribution_hooks() {
	local hook_file="distributions/${DISTRIBUTION}.sh"
	local hook

	[[ ${DISTRIBUTION} == "community" || ${DISTRIBUTION} == "certified" ]] \
		|| abort "Unknown distribution: ${DISTRIBUTION}"
	[[ -f ${hook_file} ]] || abort "Distribution hooks not found: ${hook_file}"

	log "Loading distribution hooks from ${hook_file}"
	# shellcheck source=/dev/null
	source "${hook_file}"

	for hook in build_distribution_data distribution_package_name customize_csv; do
		declare -F "${hook}" >/dev/null || abort "Missing distribution hook: ${hook}"
	done

	# Optional hook: extra bundle annotations.
	if ! declare -F customize_annotations >/dev/null; then
		customize_annotations() {
			:
		}
	fi
}

# Both clusterPermissions (from cw-rbac.yaml) and permissions (from rbac.yaml)
# are generated. The deploy files are read, never modified.
render_operator_manifests() {
	log "Reading operator manifests from deploy/"

	work_directory="$(mktemp -d)"
	# shellcheck disable=SC2064
	trap "rm -rf '${work_directory}'" EXIT

	yq 'select(.kind == "Deployment")' "${repo_root}/deploy/operator.yaml" >"${work_directory}/deployments.yaml"
	yq 'select(.kind == "ServiceAccount")' "${repo_root}/deploy/rbac.yaml" >"${work_directory}/accounts.yaml"
	yq 'select(.kind == "ClusterRole")' "${repo_root}/deploy/cw-rbac.yaml" >"${work_directory}/cluster_roles.yaml"
	yq 'select(.kind == "Role")' "${repo_root}/deploy/rbac.yaml" >"${work_directory}/ns_roles.yaml"
}

create_bundle_directory() {
	log "Creating bundle directory ${bundle_directory}"

	rm -rf "${bundle_directory}"
	install -d \
		"${bundle_directory}/manifests" \
		"${bundle_directory}/metadata"
}

render_bundle_metadata() {
	local annotations_file="${bundle_directory}/metadata/annotations.yaml"

	log "Rendering bundle metadata"

	export package="${PACKAGE_NAME_OVERRIDE:-$(distribution_package_name)}"
	export package_channel="${BUNDLE_PACKAGE_CHANNEL:-stable}"
	export openshift_supported_versions
	openshift_supported_versions="$(resolve_openshift_versions)"

	yq '
		.annotations["operators.operatorframework.io.bundle.channels.v1"] = strenv(package_channel) |
		.annotations["operators.operatorframework.io.bundle.channel.default.v1"] = strenv(package_channel) |
		.annotations["operators.operatorframework.io.bundle.package.v1"] = strenv(package) |
		.annotations["com.redhat.openshift.versions"] = strenv(openshift_supported_versions) |
		... comments = ""
	' bundle.annotations.yaml >"${annotations_file}"

	customize_annotations "${annotations_file}"
}

render_bundle_dockerfile() {
	local labels

	labels="$(yq -o=json '.annotations' "${bundle_directory}/metadata/annotations.yaml" \
		| jq -r 'to_entries[] | "LABEL \(.key)=\(.value | tostring | @json)"')"

	# shellcheck disable=SC2016  # envsubst substitutes ${LABELS} only
	LABELS="${labels}" envsubst '${LABELS}' <bundle.Dockerfile >"${bundle_directory}/Dockerfile"
}

# Splits deploy/crd.yaml into one file per CRD, byte for byte.
write_crd_manifests() {
	local crd_names

	log "Writing CRD manifests"

	crd_names="$(yq -N '.metadata.name' "${repo_root}/deploy/crd.yaml" | tr '\n' ' ')"

	awk -v names="${crd_names}" -v directory="${bundle_directory}/manifests" '
		BEGIN { count = split(names, name, " "); index_ = 0 }
		/^---[[:space:]]*$/ { next }
		/^apiVersion: apiextensions\.k8s\.io\/v1$/ {
			if (file != "") close(file)
			index_++
			if (index_ > count) { print "more CRDs than names" > "/dev/stderr"; exit 1 }
			file = directory "/" name[index_] ".crd.yaml"
		}
		file != "" { print > file }
		END {
			if (index_ != count) { print "expected " count " CRDs, found " index_ > "/dev/stderr"; exit 1 }
		}
	' "${repo_root}/deploy/crd.yaml" || abort "Failed to split deploy/crd.yaml"
}

validate_manifest_inputs() {
	local file
	local kind

	for file in deployments accounts ns_roles cluster_roles; do
		case "${file}" in
			deployments) kind="Deployment" ;;
			accounts) kind="ServiceAccount" ;;
			ns_roles) kind="Role" ;;
			cluster_roles) kind="ClusterRole" ;;
		esac

		yq ea '[.] | length == 1' "${work_directory}/${file}.yaml" --exit-status >/dev/null \
			|| abort "expected exactly one ${kind} in deploy/"
	done
}

prepare_distribution() {
	distribution_data="$(build_distribution_data)" || exit $?

	jq -e '
		(.images | type == "object") and
		((["operator", "postgres", "pgbouncer", "pgbackrest", "pmm", "logcollector",
			"upgrade", "upgradePostgres", "upgradePgbouncer", "upgradePgbackrest"]
			- (.images | keys)) | length == 0)
	' >/dev/null <<<"${distribution_data}" \
		|| abort "Distribution data is missing required images"

	jq -e '[.images[] | select(type != "string" or . == "")] | length == 0' >/dev/null <<<"${distribution_data}" \
		|| abort "Distribution data has empty images: $(jq -c '.images | with_entries(select(.value == "" or .value == null)) | keys' <<<"${distribution_data}")"

	containerImage="$(jq -er '.images.operator' <<<"${distribution_data}")"
	# shellcheck disable=SC2034
	relatedImages="$(jq -c '.relatedImages // []' <<<"${distribution_data}")"
}

build_examples() {
	local examples_json

	examples_json="$(jq -s '.' \
		<(yq -o=json "${repo_root}/deploy/cr.yaml") \
		<(yq -o=json "${repo_root}/deploy/backup.yaml") \
		<(yq -o=json "${repo_root}/deploy/restore.yaml") \
		<(yq -o=json "${repo_root}/deploy/upgrade.yaml"))" || return

	# Set the example crVersion to the bundle version and the images to the ones
	# of the bundle. Certified bundles also set initContainer to the certified
	# operator image, right after crVersion.
	jq \
		--argjson data "${distribution_data}" \
		--arg version "${CSV_VERSION:-${VERSION}}" \
		'($data.images) as $images
		| map(
			if .kind == "PerconaPGCluster" then
				.spec.crVersion = $version
				| .spec.image = $images.postgres
				| .spec.proxy.pgBouncer.image = $images.pgbouncer
				| .spec.backups.pgbackrest.image = $images.pgbackrest
				| .spec.pmm.image = $images.pmm
				| .spec.logcollector.image = $images.logcollector
				| .spec.backups.volumeSnapshots = {
					className: "default",
					mode: "offline",
					offlineConfig: {
						checkpoint: {
							enabled: true,
							timeoutSeconds: 300
						}
					}
				}
				| .spec.backups.pgbackrest.restore = {
					enabled: false,
					repoName: "repo1"
				}
				| .spec.extensions = {
					pg_tde: {
						vault: null
					}
				}
				| if ($data.initContainer // false) then
					.spec = (
						{crVersion: .spec.crVersion, initContainer: {image: $images.operator}}
						+ (.spec | del(.crVersion, .initContainer))
					)
				else
					.
				end
			elif .kind == "PerconaPGUpgrade" then
				.spec.image = $images.upgrade
				| .spec.toPostgresImage = $images.upgradePostgres
				| .spec.toPgBouncerImage = $images.upgradePgbouncer
				| .spec.toPgBackRestImage = $images.upgradePgbackrest
			else
				.
			end
		)' <<<"${examples_json}"
}

# The CRDs owned by the CSV, one entry per served version.
build_crd_descriptions() {
	yq ea -o=json '[.]' "${repo_root}/deploy/crd.yaml" \
		| jq '
			[
				.[] as $crd
				| $crd.spec.versions[]
				| select(.served)
				| {
					name: $crd.metadata.name,
					version: .name,
					kind: $crd.spec.names.kind,
					displayName: $crd.spec.names.kind,
					description: "\($crd.spec.names.kind) CRD"
				}
			]
			| sort_by(.name)
		'
}

render_csv() {
	local csv_file
	local version

	log "Rendering CSV"

	[[ -f ${icon_file} ]] || abort "the CSV requires an icon: ${icon_file}"

	version="${CSV_VERSION:-${VERSION}}"
	export name="${CSV_NAME_OVERRIDE:-${package}.v${version}}"
	csv_file="${bundle_directory}/manifests/${package}.clusterserviceversion.yaml"

	export version
	export timestamp
	timestamp="$("${date}" -u +"%Y-%m-%dT%H:%M:%SZ")"
	export skip_range="<${version}"
	export containerImage
	export description
	description="$(<description.md)"
	export icon
	icon="$(base64 <"${icon_file}" | tr -d '\n')"
	export account
	account="$(yq '.metadata.name' "${work_directory}/accounts.yaml")"
	export deployments_file="${work_directory}/deployments.yaml"
	export cluster_roles_file="${work_directory}/cluster_roles.yaml"
	export ns_roles_file="${work_directory}/ns_roles.yaml"
	export examples
	examples="$(build_examples)" || abort "failed to build alm-examples"
	[[ -n ${examples} ]] || abort "empty alm-examples"
	export crds
	crds="$(build_crd_descriptions | yq -p=json -o=yaml -P '.')" || abort "failed to build CRD descriptions"

	yq '
		.metadata.annotations["alm-examples"] = strenv(examples) |
		.metadata.annotations["alm-examples"] style="literal" |
		.metadata.annotations["containerImage"] = strenv(containerImage) |
		.metadata.annotations["olm.skipRange"] = strenv(skip_range) |
		.metadata.annotations["createdAt"] = strenv(timestamp) |
		.metadata.name = strenv(name) |
		.spec.version = strenv(version) |
		.spec.description = strenv(description) |
		.spec.description style="literal" |
		.spec.icon = [{"base64data": strenv(icon), "mediatype": "image/svg+xml"}] |
		.spec.customresourcedefinitions.owned = (strenv(crds) | from_yaml) |
		.spec.install.spec.clusterPermissions = [load(strenv(cluster_roles_file)) | {"serviceAccountName": strenv(account), "rules": .rules}] |
		.spec.install.spec.permissions = [load(strenv(ns_roles_file)) | {"serviceAccountName": strenv(account), "rules": .rules}] |
		.spec.install.spec.deployments = [load(strenv(deployments_file)) | {"name": .metadata.name, "spec": .spec}] |
		.spec.install.spec.deployments[].spec.template.spec.containers[].image = strenv(containerImage)
	' bundle.csv.yaml >"${csv_file}"

	# Watch the namespaces of the OperatorGroup.
	yq --inplace '
		(.spec.install.spec.deployments[].spec.template.spec.containers[].env[] | select(.name == "WATCH_NAMESPACE")).valueFrom.fieldRef.fieldPath =
			"metadata.annotations['"'"'olm.targetNamespaces'"'"']"
	' "${csv_file}"

	# OpenShift feature annotations. The certified hook sets disconnected to "true".
	yq --inplace '
		.metadata.annotations["features.operators.openshift.io/disconnected"] = "false" |
		.metadata.annotations["features.operators.openshift.io/fips-compliant"] = "false" |
		.metadata.annotations["features.operators.openshift.io/proxy-aware"] = "false" |
		.metadata.annotations["features.operators.openshift.io/tls-profiles"] = "false" |
		.metadata.annotations["features.operators.openshift.io/token-auth-aws"] = "false" |
		.metadata.annotations["features.operators.openshift.io/token-auth-azure"] = "false" |
		.metadata.annotations["features.operators.openshift.io/token-auth-gcp"] = "false" |
		.metadata.annotations["features.operators.openshift.io/cnf"] = "false" |
		.metadata.annotations["features.operators.openshift.io/cni"] = "false" |
		.metadata.annotations["features.operators.openshift.io/csi"] = "false"
	' "${csv_file}"

	customize_csv "${csv_file}"

	# Delete comments.
	yq --inplace '... comments = ""' "${csv_file}"
}

normalize_bundle_permissions() {
	chmod -R a+rX "${bundle_directory}"
}

validate_bundle() {
	if [[ ${OLM_VERBOSE:-0} == "1" || ${OLM_VERBOSE:-false} == "true" ]] && command -v tree >/dev/null 2>&1; then
		tree -C "${bundle_directory}"
	fi

	run_quiet "YAML validation" \
		yamllint -d '{extends: default, rules: {line-length: disable, indentation: disable, document-start: disable}}' "${bundle_directory}"
}

main() {
	check_tools
	load_distribution_hooks
	render_operator_manifests
	create_bundle_directory
	render_bundle_metadata
	render_bundle_dockerfile
	write_crd_manifests
	validate_manifest_inputs
	prepare_distribution
	render_csv
	normalize_bundle_permissions
	validate_bundle

	log "Bundle stored in installers/olm/${bundle_directory}"
}

main "$@"
