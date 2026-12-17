#!/bin/bash
# usage: release.sh VERSION "subject" "body": test, push to release/VERSION, wait for the GitHub build, move to main
set -eu
# SESSION_LINK: ссылка сессии для подписи коммита. Новые файлы сначала добавить через git add.
: "${SESSION_LINK:?нужна ссылка сессии}"
cd "$(git rev-parse --show-toplevel)"
if [ -n "$(git ls-files --others --exclude-standard)" ]; then
  echo "есть файлы вне Git, добавьте их или удалите:"; git ls-files --others --exclude-standard; exit 1
fi
cd src
test -z "$(gofmt -l .)"
go vet ./...
go test -count=1 -race .
cd ..
git checkout -q -b "release/$1" && git add -u && git -c user.name=Claude -c user.email=noreply@anthropic.com commit -qm "$2

$3

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
Claude-Session: $SESSION_LINK"
git push -q -u origin "release/$1" >/dev/null 2>&1
r=
for i in $(seq 40); do sleep 10; r=$(gh api "repos/maratrubinov-creator/vpnpanel/actions/runs?branch=release/$1" --jq '[.workflow_runs[] | select(.name=="build" and .head_sha=="'$(git rev-parse HEAD)'")][0] | .status+" "+(.conclusion//"-")'); case "$r" in completed*) break;; esac; done
echo "build: $r"; [ "$r" = "completed success" ]
# Собранный GitHub файл берём из ветки pending, подписываем ключом владельца и кладём в builds.
dl="$(mktemp -d)"; trap 'rm -rf "$dl"' EXIT
git fetch -q origin pending && git archive FETCH_HEAD | tar -x -C "$dl"
[ "$(cat "$dl/commit")" = "$(git rev-parse HEAD)" ] || { echo "в pending сборка другого коммита"; exit 1; }
chmod +x "$dl/vpnpanel"; go version -m "$dl/vpnpanel" | head -1
[ "$("$dl/vpnpanel" version)" = "$1" ]
bash tools/sign.sh "$dl/vpnpanel" "$1" "$(git rev-parse HEAD)"
git fetch -q origin "release/$1:refs/remotes/origin/release/$1" && git checkout -q main && git merge -q --ff-only "origin/release/$1"
# Ветку release/$1 на GitHub не удаляем: прокси среды запрещает удаление, она пустая (без сборки).
git push -q origin main && git branch -q -D "release/$1" && git log --oneline -2
