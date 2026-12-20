#!/bin/bash
# usage: release.sh VERSION "subject" "body": test, build locally, commit to main, sign, put into builds
set -eu
# Go 1.27.5 из /home/claude/gotool (если распакован), иначе системный.
[ -x /home/claude/gotool/go/bin/go ] && export PATH="/home/claude/gotool/go/bin:$PATH" GOTOOLCHAIN=local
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
git add -u && git -c user.name=Claude -c user.email=noreply@anthropic.com commit -qm "$2

$3

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
Claude-Session: $SESSION_LINK"
# С 0.99 сборка локальная (по решению владельца: GitHub Actions недоступны из-за оплаты).
dl="$(mktemp -d)"; trap 'rm -rf "$dl"' EXIT
(cd src && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$dl/vpnpanel")
go version -m "$dl/vpnpanel" | head -1
[ "$("$dl/vpnpanel" version)" = "$1" ]
bash tools/sign.sh "$dl/vpnpanel" "$1" "$(git rev-parse HEAD)"
git push -q origin HEAD:main && git log --oneline -2
