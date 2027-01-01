#!/bin/bash

set -e
set -o xtrace

IFS=',' read -ra extensions <<<"$INSTALL_EXTENSIONS"

declare -a args=(
	-type "${STORAGE_TYPE}"
	-region "${STORAGE_REGION}"
	-bucket "${STORAGE_BUCKET}"
	-extension-path "${PGDATA_EXTENSIONS}"
)

if [[ -n $STORAGE_ENDPOINT ]]; then
	args+=(-endpoint "$STORAGE_ENDPOINT")
fi

if [[ ${STORAGE_DISABLE_SSL} == "true" ]]; then
	args+=(-disable-ssl)
fi

if [[ ${STORAGE_FORCE_PATH_STYLE} == "true" ]]; then
	args+=(-force-path-style)
fi

for installed in "${PGDATA_EXTENSIONS}"/*.installed; do
	if [[ ! -e ${installed} ]]; then
		continue
	fi
	filename=$(basename -- "${installed}")
	key=${filename%.*}

	requested=false
	for ext in "${extensions[@]}"; do
		if [[ ${ext} == "${key}" ]]; then
			requested=true
			break
		fi
	done

	if [[ ${requested} == "false" ]]; then
		echo "Uninstalling extension: ${key}"
		/usr/local/bin/extension-installer \
			"${args[@]}" \
			-key "${key}" \
			-uninstall
		# Clear sibling version markers for this extension so any remaining requested version is reinstalled
		# after uninstall removes shared .so/.control files (e.g., stale markers left by previous releases).
		rm -f "${installed}" "${PGDATA_EXTENSIONS}/${key%-pg*}"-pg*.installed
	fi
done

for key in "${extensions[@]}"; do
	if [ -f "${PGDATA_EXTENSIONS}"/"${key}".installed ]; then
		echo "Extension ${key} already installed"
		continue
	fi

	echo "Installing extension: ${key}"
	/usr/local/bin/extension-installer \
		"${args[@]}" \
		-key "${key}" \
		-install
done
