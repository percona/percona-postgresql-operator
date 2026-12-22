#!/bin/bash
# Lists e2e tests from e2e-tests/tests.yaml. Requires yq v4.

set -o errexit
set -o pipefail

E2E_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
TESTS_YAML="${E2E_ROOT}/tests.yaml"

usage() {
	cat <<EOF
Usage:
  $(basename "$0") list [options]   list tests of a suite
  $(basename "$0") check            check that tests.yaml lists every test directory and its skips are valid

Options of list:
  -s, --suite SUITE       suite from tests.yaml (default: pr)
  -p, --platform NAME     apply platformSkips for the platform (gke, eks, aks, openshift, ...)
  -a, --arch ARCH         apply archSkips for the architecture (arm64)
  -u, --ubi UBI           apply ubiSkips for the UBI version of the images (ubi8, ubi9, ubi10)
  -i, --image FLAVOR      apply imageGroups and imageSkips for the image flavor (official, postgis,
                          custom, community); imageGroups of the suite keep only the tests of the
                          flavor's groups;
                          a release pillar such as 16-postgis also sets --pg-version
  -v, --pg-version MAJOR  apply pgVersionSkips for the PostgreSQL major version
  -g, --group GROUP       only tests of the group; repeatable
  -o, --format FORMAT     lines (default) or csv

Examples:
  $(basename "$0") list --suite pr
  $(basename "$0") list --suite release --platform openshift --pg-version 16 --ubi ubi10
  $(basename "$0") list --suite release --platform eks --image 17-postgis
  $(basename "$0") list --suite arm-smoke --arch arm64
  $(basename "$0") list --suite pr --group backup --group pitr --format csv
EOF
}

cmd_list() {
	local suite=pr platform="" arch="" ubi="" image="" pg_version="" groups="" format=lines
	while [[ $# -gt 0 ]]; do
		case "$1" in
			-s | --suite) suite="$2"; shift 2 ;;
			-p | --platform) platform="$2"; shift 2 ;;
			-a | --arch) arch="$2"; shift 2 ;;
			-u | --ubi) ubi="$(echo "$2" | tr '[:upper:]' '[:lower:]')"; [[ $ubi == ubi* ]] || ubi="ubi${ubi}"; shift 2 ;;
			-i | --image) image="$(echo "$2" | tr '[:upper:]' '[:lower:]')"; shift 2 ;;
			-v | --pg-version) pg_version="$2"; shift 2 ;;
			-g | --group) groups="${groups:+${groups},}$2"; shift 2 ;;
			-o | --format) format="$2"; shift 2 ;;
			-h | --help) usage; exit 0 ;;
			*) echo "unknown option: $1" >&2; usage >&2; exit 1 ;;
		esac
	done

	# A release pillar: 16 (official images), 16-postgis, 16-community.
	if [[ $image =~ ^([0-9]+)(-(.+))?$ ]]; then
		pg_version="${pg_version:-${BASH_REMATCH[1]}}"
		image="${BASH_REMATCH[3]:-official}"
	fi

	if [[ -z $(SUITE="$suite" yq '[.tests[].suites[]] | unique | .[] | select(. == strenv(SUITE))' "$TESTS_YAML") ]]; then
		echo "unknown suite: ${suite}" >&2
		exit 1
	fi
	if [[ -n $platform && $(PLATFORM="$platform" yq '.platformSkips | has(strenv(PLATFORM))' "$TESTS_YAML") != true ]]; then
		echo "warning: unknown platform '${platform}', no platform skips applied" >&2
	fi
	if [[ -n $ubi && $(UBI="$ubi" yq '.ubiSkips | has(strenv(UBI))' "$TESTS_YAML") != true ]]; then
		echo "warning: unknown UBI version '${ubi}', no UBI skips applied" >&2
	fi
	if [[ -n $image && $(IMAGE="$image" yq '(.imageSkips // {} | has(strenv(IMAGE))) or ([(.imageGroups // {})[] | has(strenv(IMAGE))] | any)' "$TESTS_YAML") != true ]]; then
		echo "warning: unknown image flavor '${image}', no image skips applied" >&2
	fi

	local tests
	tests=$(
		SUITE="$suite" PLATFORM="$platform" ARCH="$arch" UBI="$ubi" IMAGE="$image" PG_VERSION="$pg_version" GROUPS_FILTER="$groups" yq '
			(
				(.platformSkips[strenv(PLATFORM)] // [])
				+ (.archSkips[strenv(ARCH)] // [])
				+ (.ubiSkips[strenv(UBI)] // [])
				+ (.imageSkips[strenv(IMAGE)] // [])
				+ [(.pgVersionSkips // [])[] | select(.versions | any_c(tostring == strenv(PG_VERSION))) | .tests[]]
			) as $skips
			| ($skips | map(select(.name != null) | .name)) as $skip
			| ($skips | map(select(.group != null) | .group)) as $skip_groups
			| (strenv(GROUPS_FILTER) | split(",")) as $groups
			| (((.imageGroups // {})[strenv(SUITE)] // {})[strenv(IMAGE)] // []) as $image_groups
			| .tests | to_entries | .[]
			| select(.value.suites | any_c(. == strenv(SUITE)))
			| select(.key as $name | $skip | any_c(. == $name) | not)
			| select(strenv(GROUPS_FILTER) == "" or (.value.groups | any_c(. as $g | $groups | any_c(. == $g))))
			| select(($image_groups | length) == 0 or (.value.groups | any_c(. as $g | $image_groups | any_c(. == $g))))
			| select(.value.groups | any_c(. as $g | $skip_groups | any_c(. == $g)) | not)
			| .key
		' "$TESTS_YAML" | sort
	)

	case "$format" in
		lines) [[ -n $tests ]] && echo "$tests" ;;
		csv) echo "$tests" | paste -sd, - ;;
		*) echo "unknown format: ${format}" >&2; exit 1 ;;
	esac
	return 0
}

cmd_check() {
	local errors=0 name

	local listed on_disk
	listed=$(yq '.tests | keys | .[]' "$TESTS_YAML" | sort)
	on_disk=$(find "${E2E_ROOT}/tests" -mindepth 1 -maxdepth 1 -type d -exec basename {} \; | sort)

	for name in $(comm -13 <(echo "$listed") <(echo "$on_disk")); do
		echo "${name}: directory e2e-tests/tests/${name} is not listed in tests.yaml" >&2
		errors=$((errors + 1))
	done
	for name in $(comm -23 <(echo "$listed") <(echo "$on_disk")); do
		echo "${name}: listed in tests.yaml, but e2e-tests/tests/${name} does not exist" >&2
		errors=$((errors + 1))
	done

	# Every message must use the selected node: yq prints a bare string literal even when
	# nothing was selected.
	local problems
	problems=$(yq '
		(.tests | keys) as $tests
		| ([.tests[].groups[]] | unique) as $all_groups
		| ([.tests[].suites[]] | unique) as $all_suites
		| (
			(.tests | to_entries | .[] | select(.value.suites == null) | .key + ": missing suites (use `suites: []` for a test no CI job runs)"),
			(.tests | to_entries | .[] | select((.value.groups // []) | length == 0) | .key + ": missing groups"),
			(.tests | to_entries | .[] | select(.value | keys | any_c(. != "suites" and . != "groups" and . != "operatorModes")) | .key + ": unknown keys, only suites, groups and operatorModes are allowed"),
			(.tests | to_entries | .[] | select((.value.operatorModes // []) | length == 0) | .key + ": missing operatorModes (cluster-wide, namespaced)"),
			(.tests | to_entries | .[] | .key as $name | (.value.operatorModes // [])[] | select(. != "cluster-wide" and . != "namespaced") | $name + ": unknown operator mode " + .),
			(((.platformSkips // {}), (.archSkips // {}), (.ubiSkips // {}), (.imageSkips // {})) | to_entries | .[] | .key as $where | .value[]
				| select(((.name == null) == (.group == null)) or .reason == null)
				| $where + ": every skip needs a reason and either a name or a group: " + (. | to_json(0))),
			(((.platformSkips // {}), (.archSkips // {}), (.ubiSkips // {}), (.imageSkips // {})) | to_entries | .[] | .key as $where | .value[]
				| select(.name != null and (.name as $n | $tests | any_c(. == $n) | not)) | $where + ": skips unknown test " + .name),
			(((.platformSkips // {}), (.archSkips // {}), (.ubiSkips // {}), (.imageSkips // {})) | to_entries | .[] | .key as $where | .value[]
				| select(.group != null and (.group as $g | $all_groups | any_c(. == $g) | not)) | $where + ": skips group " + .group + ", which no test has"),
			((.imageGroups // {}) | to_entries | .[] | select(.key as $s | $all_suites | any_c(. == $s) | not) | "imageGroups: unknown suite " + .key),
			((.imageGroups // {}) | to_entries | .[] | .key as $suite | (.value // {}) | to_entries | .[] | select((.value // []) | length == 0)
				| "imageGroups: " + $suite + "." + .key + " needs at least one group"),
			((.imageGroups // {}) | to_entries | .[] | .key as $suite | (.value // {}) | to_entries | .[] | .key as $flavor | (.value // [])[]
				| select(. as $g | $all_groups | any_c(. == $g) | not) | "imageGroups: " + $suite + "." + $flavor + " lists group " + . + ", which no test has"),
			((.pgVersionSkips // [])[] | select((.versions // []) | length == 0) | "pgVersionSkips: every entry needs versions: " + (. | to_json(0))),
			((.pgVersionSkips // [])[] | .tests[] | select(((.name == null) == (.group == null)) or .reason == null)
				| "pgVersionSkips: every skip needs a reason and either a name or a group: " + (. | to_json(0))),
			((.pgVersionSkips // [])[] | .tests[] | select(.name != null and (.name as $n | $tests | any_c(. == $n) | not)) | "pgVersionSkips: skips unknown test " + .name),
			((.pgVersionSkips // [])[] | .tests[] | select(.group != null and (.group as $g | $all_groups | any_c(. == $g) | not)) | "pgVersionSkips: skips group " + .group + ", which no test has")
		)
	' "$TESTS_YAML")
	if [[ -n $problems ]]; then
		echo "$problems" >&2
		errors=$((errors + $(echo "$problems" | wc -l)))
	fi

	if [[ $errors -gt 0 ]]; then
		echo "${errors} problem(s) in tests.yaml" >&2
		exit 1
	fi
	echo "tests.yaml OK for $(echo "$listed" | wc -l | tr -d ' ') tests"
}

case "${1:-}" in
	list) shift; cmd_list "$@" ;;
	check) shift; cmd_check "$@" ;;
	-h | --help | "") usage ;;
	*) echo "unknown command: $1" >&2; usage >&2; exit 1 ;;
esac
