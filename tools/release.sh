#!/bin/bash
# usage: release.sh VERSION "subject" "body": test, push to release/VERSION, wait for the GitHub build, move to main
set -eu
cd "$(git rev-parse --show-toplevel)/src"
test -z "$(gofmt -l .)"
go vet ./...
go test -count=1 .
cd ..
git checkout -q -b "release/$1" && git add -A && git -c user.name=Claude -c user.email=noreply@anthropic.com commit -qm "$2

$3

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_01QW45Ys4Q4woa8b52ivi1Hr"
git push -q -u origin "release/$1" >/dev/null 2>&1
r=
for i in $(seq 40); do sleep 10; r=$(gh api "repos/maratrubinov-creator/vpnpanel/actions/runs?branch=release/$1" --jq '[.workflow_runs[] | select(.name=="build")][0] | .status+" "+(.conclusion//"-")'); case "$r" in completed*) break;; esac; done
echo "build: $r"; [ "$r" = "completed success" ]
git fetch -q origin "release/$1:refs/remotes/origin/release/$1" && git checkout -q main && git merge -q --ff-only "origin/release/$1"
go version -m vpnpanel | head -1; [ "$(./vpnpanel version)" = "$1" ]
git push -q origin main && git branch -q -D "release/$1" && git log --oneline -2
