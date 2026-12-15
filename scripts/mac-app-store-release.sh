#!/bin/bash
# Only run on an ephemeral protected macOS CI runner. Never enable shell tracing.
set -euo pipefail
set +x
umask 077
: "${RUNNER_TEMP:?}" "${DAEMONITOR_STORE_BUILD:?}" "${STORE_TEAM_ID:?}"
: "${STORE_CERTIFICATES_BASE64:?}" "${STORE_CERTIFICATES_PASSWORD:?}" "${STORE_IDENTITY:?}"
: "${STORE_APP_PROFILE_BASE64:?}" "${STORE_RUNTIME_PROFILE_BASE64:?}"
[[ "$DAEMONITOR_STORE_BUILD" =~ ^[1-9][0-9]{0,3}$ ]] || exit 1
export DAEMONITOR_STORE_FILES="$RUNNER_TEMP/daemonitor-store"
export DAEMONITOR_STORE_KEYCHAIN="$DAEMONITOR_STORE_FILES/signing.keychain-db"
export DAEMONITOR_STORE_IDENTITY="$STORE_IDENTITY"
mkdir -p "$DAEMONITOR_STORE_FILES"
# Keep all raw build/tool output private and delete it even on failure.
exec 3>&1
exec >"$DAEMONITOR_STORE_FILES/private.log" 2>&1
cleanup() {
  security delete-keychain "$DAEMONITOR_STORE_KEYCHAIN" >/dev/null 2>&1 || true
  rm -rf "$DAEMONITOR_STORE_FILES" build/compose
}
trap cleanup EXIT
trap 'exit 130' INT TERM
keychain_password=$(openssl rand -hex 32)
security create-keychain -p "$keychain_password" "$DAEMONITOR_STORE_KEYCHAIN"
security set-keychain-settings -lut 21600 "$DAEMONITOR_STORE_KEYCHAIN"
security unlock-keychain -p "$keychain_password" "$DAEMONITOR_STORE_KEYCHAIN"
printf '%s' "$STORE_CERTIFICATES_BASE64" | base64 --decode > "$DAEMONITOR_STORE_FILES/certificates.p12"
security import "$DAEMONITOR_STORE_FILES/certificates.p12" -k "$DAEMONITOR_STORE_KEYCHAIN" \
  -P "$STORE_CERTIFICATES_PASSWORD" -T /usr/bin/codesign -T /usr/bin/productbuild
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$keychain_password" "$DAEMONITOR_STORE_KEYCHAIN"
printf '%s' "$STORE_APP_PROFILE_BASE64" | base64 --decode > "$DAEMONITOR_STORE_FILES/app.provisionprofile"
printf '%s' "$STORE_RUNTIME_PROFILE_BASE64" | base64 --decode > "$DAEMONITOR_STORE_FILES/runtime.provisionprofile"
python3 scripts/mac-app-store-verify.py prepare "$DAEMONITOR_STORE_FILES" "$STORE_TEAM_ID"
version=$(./gradlew -q printNativePackageVersion --no-daemon --no-configuration-cache)
(umask 022; ./gradlew packagePkg -Pdaemonitor.distribution=APP_STORE --no-daemon --no-configuration-cache --no-build-cache)
shopt -s nullglob
packages=(build/compose/binaries/main/pkg/*.pkg)
[[ ${#packages[@]} == 1 ]]
pkg="${packages[0]}"
python3 scripts/mac-app-store-verify.py verify "$DAEMONITOR_STORE_FILES" "$STORE_TEAM_ID" "$pkg" "$version" "$DAEMONITOR_STORE_BUILD"
# altool's auth material is provided only to this step, never in Gradle arguments.
: "${STORE_API_KEY_ID:?}" "${STORE_API_ISSUER:?}" "${STORE_API_PRIVATE_KEY_BASE64:?}"
[[ "$STORE_API_KEY_ID" =~ ^[A-Z0-9]+$ ]]
export API_PRIVATE_KEYS_DIR="$DAEMONITOR_STORE_FILES/api"
mkdir -p "$API_PRIVATE_KEYS_DIR"
printf '%s' "$STORE_API_PRIVATE_KEY_BASE64" | base64 --decode > "$API_PRIVATE_KEYS_DIR/AuthKey_${STORE_API_KEY_ID}.p8"
xcrun altool --validate-app -f "$pkg" -t macos --apiKey "$STORE_API_KEY_ID" --apiIssuer "$STORE_API_ISSUER"
echo 'Store package signatures, entitlements, profiles and Apple validation: PASS' >&3
shasum -a 256 "$pkg" >&3
if [[ "${STORE_AUTHORIZE_UPLOAD:-false}" == true ]]; then
  xcrun altool --upload-app -f "$pkg" -t macos --apiKey "$STORE_API_KEY_ID" --apiIssuer "$STORE_API_ISSUER"
  echo 'Apple upload accepted; processing and TestFlight smoke tests remain pending.' >&3
fi
