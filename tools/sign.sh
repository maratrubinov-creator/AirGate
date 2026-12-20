#!/bin/bash
# usage: sign.sh ФАЙЛ ВЕРСИЯ КОММИТ [REMOTE]
# Подписывает выпуск закрытым ключом владельца (вне репозитория) и кладёт в ветку builds
# один коммит: файл vpnpanel, release.manifest и release.manifest.sig.
# Ключ: $AIRGATE_SIGN_KEY или ~/.airgate/release.key (дефолт /home/claude/.airgate/release.key).
set -eu
bin="$1" ver="$2" commit="$3" remote="${4:-origin}"
key="${AIRGATE_SIGN_KEY:-/home/claude/.airgate/release.key}"
[ -f "$key" ] || { echo "нет закрытого ключа подписи: $key" >&2; exit 1; }
root="$(git rev-parse --show-toplevel)"
w="$(mktemp -d)"; trap 'rm -rf "$w"' EXIT
cp "$bin" "$w/vpnpanel"
printf 'airgate-release 1\nversion %s\ncommit %s\nsha256 %s\n' "$ver" "$commit" "$(sha256sum "$w/vpnpanel" | cut -d' ' -f1)" >"$w/release.manifest"
openssl pkeyutl -sign -inkey "$key" -rawin -in "$w/release.manifest" -out "$w/release.manifest.sig"
# Самопроверка открытым ключом из репозитория.
openssl pkeyutl -verify -pubin -inkey "$root/release.pub" -rawin -in "$w/release.manifest" -sigfile "$w/release.manifest.sig" >/dev/null
cd "$w"
git init -q -b builds .
git add vpnpanel release.manifest release.manifest.sig
git -c user.name=Claude -c user.email=noreply@anthropic.com commit -qm "Выпуск $ver / Release $ver"
git push -q --force "$(git -C "$root" remote get-url "$remote")" builds:refs/heads/builds
echo "builds: $ver подписан"
