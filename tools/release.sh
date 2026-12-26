#!/bin/bash
# usage: release.sh VERSION "subject" "body": test, build locally, commit to main, sign, put into builds
set -eu
cd "$(git rev-parse --show-toplevel)"
# Используем настройки текущего репозитория или стандартные переменные Git.
git -c user.useConfigOnly=true var GIT_AUTHOR_IDENT >/dev/null
git -c user.useConfigOnly=true var GIT_COMMITTER_IDENT >/dev/null
# Для воспроизводимости берём ту же версию Go, что и при проверке сборки.
toolchain="$(awk '$1 == "GO:" {print $2; exit}' .github/workflows/build.yml)"
[[ "$toolchain" =~ ^go[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "Проверьте GO в build.yml" >&2; exit 1; }
export GOTOOLCHAIN="$toolchain"
export AIRGATE_SIGN_KEY="${AIRGATE_SIGN_KEY:-$HOME/.airgate/release.key}"
[ -r "$AIRGATE_SIGN_KEY" ] || { echo "Недоступен ключ подписи AirGate" >&2; exit 1; }
if [ -n "$(git ls-files --others --exclude-standard)" ]; then
  echo "есть файлы вне Git, добавьте их или удалите:"; git ls-files --others --exclude-standard; exit 1
fi
cd src
test -z "$(gofmt -l .)"
go vet ./...
go test -count=1 -race .
cd ..
git add -u
git commit -qm "$2" -m "$3"
dl="$(mktemp -d)"; trap 'rm -rf "$dl"' EXIT
(cd src && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags='-s -w' -o "$dl/vpnpanel")
go version -m "$dl/vpnpanel" | head -1
[ "$("$dl/vpnpanel" version)" = "$1" ]
bash tools/sign.sh "$dl/vpnpanel" "$1" "$(git rev-parse HEAD)"
git push -q origin HEAD:main && git log --oneline -2
