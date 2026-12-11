#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
cd "${REPO_ROOT}"

DIST_DIR="${REPO_ROOT}/dist"
STAGE_NAME="ScreenTimePortal-Windows"
STAGE_DIR="${DIST_DIR}/${STAGE_NAME}"
EXE_OUT="${DIST_DIR}/ScreenTimePortal.exe"
STALE_EXE="${DIST_DIR}/screentime-portal.exe"
ZIP_OUT="${DIST_DIR}/${STAGE_NAME}.zip"

echo "Packaging ScreenTime Portal for Windows (amd64 GUI)..."
mkdir -p "${DIST_DIR}"

# Remove stale v1 binary if present.
rm -f "${STALE_EXE}"

CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui" -o "${EXE_OUT}" ./cmd/screentime-portal

rm -rf "${STAGE_DIR}" "${ZIP_OUT}"
mkdir -p "${STAGE_DIR}/browser-extension"

cp "${EXE_OUT}" "${STAGE_DIR}/ScreenTimePortal.exe"
cp "${REPO_ROOT}/scripts/Start-ScreenTime.bat" "${STAGE_DIR}/Start-ScreenTime.bat"
cp "${REPO_ROOT}/scripts/Install-AutoStart.ps1" "${STAGE_DIR}/Install-AutoStart.ps1"
cp "${REPO_ROOT}/scripts/Uninstall-AutoStart.ps1" "${STAGE_DIR}/Uninstall-AutoStart.ps1"
if [[ -f "${REPO_ROOT}/scripts/Allow-TailscaleFirewall.ps1" ]]; then
  cp "${REPO_ROOT}/scripts/Allow-TailscaleFirewall.ps1" "${STAGE_DIR}/Allow-TailscaleFirewall.ps1"
fi
cp "${REPO_ROOT}/README.md" "${STAGE_DIR}/README.md"

for ext_file in manifest.json background.js content.js blocked.html blocked.css blocked.js popup.html popup.css popup.js; do
  cp "${REPO_ROOT}/browser-extension/${ext_file}" "${STAGE_DIR}/browser-extension/${ext_file}"
done

python3 - "${DIST_DIR}" "${STAGE_NAME}" "${ZIP_OUT}" <<'PY'
import os
import sys
import zipfile

dist_dir, stage_name, zip_out = sys.argv[1], sys.argv[2], sys.argv[3]
stage_root = os.path.join(dist_dir, stage_name)

with zipfile.ZipFile(zip_out, "w", compression=zipfile.ZIP_DEFLATED) as zf:
    for root, dirs, files in os.walk(stage_root):
        dirs.sort()
        files.sort()
        for filename in files:
            if filename == ".DS_Store":
                continue
            full_path = os.path.join(root, filename)
            rel_path = os.path.relpath(full_path, dist_dir)
            zf.write(full_path, arcname=rel_path)
PY

echo "Created:"
echo "  Binary: ${EXE_OUT}"
echo "  Folder: ${STAGE_DIR}"
echo "  Zip:    ${ZIP_OUT}"
