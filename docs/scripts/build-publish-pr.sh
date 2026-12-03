#!/usr/bin/env bash
# Build the docs from the checked-out commit of a docs production branch into a
# publish-update/* branch that starts from the current origin/publish, and push it.
# The caller opens or updates the pull request to publish.
#
# Run from the repository root. Inputs (environment):
#   SRC   production branch name, for example security/3.2.0. The security build
#         uses the same branch.
# Outputs: KEY=value lines appended to $OUT (defaults to $GITHUB_ENV, else stdout):
#   MODE (release | update | none), PRB, RELEASE, SHORT, TITLE, SWITCHER, INCLUDES (multi-line)
set -euo pipefail
OUT="${OUT:-${GITHUB_ENV:-/dev/stdout}}"
: "${SRC:?SRC must be set}"

HEAD_SHA=$(git rev-parse HEAD)
SHORT=$(git rev-parse --short=8 HEAD)
RELEASE=$(grep '^release:' docs/variables.yml | awk '{print $2}')
if [ "$SRC" != "security/$RELEASE" ]; then
  echo "::error::Branch $SRC has release: $RELEASE in docs/variables.yml. Expected security/$RELEASE." >&2
  exit 1
fi

git fetch -q origin publish
VERSIONS=$(git show origin/publish:versions.json)
LATEST=$(echo "$VERSIONS" | jq -r '.[] | select(.aliases | index("latest")) | .version')
NEWEST=$(printf '%s\n%s\n' "$RELEASE" "$LATEST" | sort -V | tail -1)

INCLUDES=""
if echo "$VERSIONS" | jq -e --arg v "$RELEASE" 'any(.[]; .version == $v)' >/dev/null; then
  MODE=update
  # Last published source commit of this version, from mike's commit messages on publish
  PUB=$(git log origin/publish --format=%B | grep -oE "Deployed [0-9a-f]+ to $RELEASE( |$)" | head -1 | awk '{print $2}' || true)
  if [ -n "$PUB" ] && git cat-file -e "$PUB^{commit}" 2>/dev/null; then
    if git merge-base --is-ancestor "$HEAD_SHA" "$PUB"; then
      echo "Commit $SHORT of $SRC is already published."
      echo "MODE=none" >> "$OUT"
      exit 0
    fi
    # The security build also pushes to this branch. Skip when nothing under docs/ changed.
    if git diff --quiet "$PUB" HEAD -- docs/; then
      echo "No docs changes in $SRC since the published build $PUB."
      echo "MODE=none" >> "$OUT"
      exit 0
    fi
    INCLUDES=$(git log --format='- %s' "$PUB..HEAD" -- docs/)
  else
    INCLUDES="- First build of $RELEASE from this repository"
  fi
  PRB="publish-update/$RELEASE-$SHORT"
  TITLE="[$RELEASE] $(git log -1 --format=%s)"
else
  MODE=release
  PRB="publish-update/$RELEASE"
  TITLE="Publish docs $RELEASE"
fi

# A rebuilt PR starts again from the current publish; the old PR branch is replaced (force push).
git branch -f "$PRB" origin/publish
cd docs
if [ "$NEWEST" = "$RELEASE" ]; then
  mike deploy "$RELEASE" latest --update-aliases --ignore-remote-status -b "$PRB"
  mike set-default latest --ignore-remote-status -b "$PRB"
else
  mike deploy "$RELEASE" --ignore-remote-status -b "$PRB"
fi
cd ..

# Version switcher: removing old versions stays manual (pruned_version in variables.yml,
# then edit versions.json on publish). On a release, check pruned_version and warn.
SWITCHER=""
if [ "$MODE" = release ]; then
  PV=$(grep '^pruned_version:' docs/variables.yml | awk '{print $2}' || true)
  LISTED=$(git show "$PRB:versions.json" | jq -r '.[].version')
  if [ -z "$PV" ]; then
    SWITCHER="pruned_version isn't set in docs/variables.yml. Check which versions the version switcher should still list."
  else
    PVMINOR=$(echo "$PV" | cut -d. -f1,2)
    STILL=$(echo "$LISTED" | grep -E "^${PVMINOR//./\.}(\.|$)" | paste -sd ' ' - || true)
    if [ -n "$STILL" ]; then
      SWITCHER="pruned_version is $PV. The version switcher still lists: $STILL. Remove them from versions.json on publish after you merge this pull request."
    else
      SWITCHER="pruned_version is $PV, which the version switcher doesn't list anymore. If this release should drop another version, update pruned_version."
    fi
  fi
  echo "::warning title=Version switcher::$SWITCHER"
fi

git push -q -f origin "$PRB"

{
  echo "MODE=$MODE"; echo "PRB=$PRB"; echo "RELEASE=$RELEASE"; echo "SHORT=$SHORT"
  echo "TITLE=$TITLE"
  echo "SWITCHER=$SWITCHER"
  echo "INCLUDES<<__EOF__"; echo "$INCLUDES"; echo "__EOF__"
} >> "$OUT"
