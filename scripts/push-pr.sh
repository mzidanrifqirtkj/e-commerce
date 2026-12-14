#!/usr/bin/env bash
# push-pr: push current branch and make sure a pull request exists for it.
# Re-running on a branch that already has a PR just pushes more commits.
set -euo pipefail

branch=$(git symbolic-ref --short HEAD)
if [ "$branch" = "main" ]; then
    echo "push-pr: on main. Create a branch first: git switch -c feat/my-change" >&2
    exit 1
fi

git push -u origin "$branch"

if gh pr view "$branch" --json number >/dev/null 2>&1; then
    gh pr view "$branch" --web
else
    gh pr create --fill --web
fi
