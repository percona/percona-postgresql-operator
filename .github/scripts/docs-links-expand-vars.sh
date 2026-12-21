#!/bin/sh
# Expand top-level placeholders from docs/variables.yml, such as {{ release }},
# so lychee checks the URLs that readers see after the MkDocs build.
# Lychee runs this as: command PATH
set -eu

file=${1:?usage: docs-links-expand-vars.sh FILE}

script_dir=$(CDPATH='' cd -- "$(dirname "$0")" && pwd)
vars_file=$(CDPATH='' cd -- "$script_dir/../.." && pwd)/docs/variables.yml

if [ ! -f "$vars_file" ]; then
  echo "docs-links-expand-vars: cannot find $vars_file" >&2
  exit 1
fi

awk -v vars_file="$vars_file" '
BEGIN {
  while ((getline line < vars_file) > 0) {
    if (line ~ /^[A-Za-z0-9_]+:[[:space:]]*[^[:space:]#]/) {
      colon = index(line, ":")
      key = substr(line, 1, colon - 1)
      val = substr(line, colon + 1)
      gsub(/^[[:space:]]+|[[:space:]]+$/, "", val)
      if (val ~ /^".*"$/ || val ~ /^'\''.*'\''$/) {
        val = substr(val, 2, length(val) - 2)
      }
      vars[key] = val
    }
  }
  close(vars_file)
}
{
  line = $0
  for (key in vars) {
    pattern = "\\{\\{[[:space:]]*" key "[[:space:]]*\\}\\}"
    gsub(pattern, vars[key], line)
  }
  print line
}
' "$file"
