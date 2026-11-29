#!/usr/bin/env bash
set -euo pipefail
mkdir -p "${RUNNER_TEMP}/liberty-security-tools" "${HOME}/.local/bin"
curl --location --fail --silent --show-error \
  --output "${RUNNER_TEMP}/liberty-security-tools/osv-scanner" \
  "https://github.com/google/osv-scanner/releases/download/v2.5.0/osv-scanner_linux_amd64"
printf '%s  %s\n' \
  'edcfc41d257db36148f065055655fe3fcfc434b0b423ea67468a84c207524e0c' \
  "${RUNNER_TEMP}/liberty-security-tools/osv-scanner" | sha256sum --check
install -m 0755 "${RUNNER_TEMP}/liberty-security-tools/osv-scanner" "${HOME}/.local/bin/osv-scanner"
echo "${HOME}/.local/bin" >> "${GITHUB_PATH}"
