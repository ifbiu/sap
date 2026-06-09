#!/usr/bin/env bash
# Mirror Tekton build images to Harbor (clusters without docker.io/gcr.io egress).
set -euo pipefail

HARBOR_REGISTRY="${HARBOR_REGISTRY:-harbor.candide.local}"
HARBOR_PROJECT="${HARBOR_PROJECT:-library}"
HARBOR_USER="${HARBOR_USER:-admin}"
HARBOR_PASSWORD="${HARBOR_PASSWORD:?set HARBOR_PASSWORD}"

GIT_SRC="${SAP_TEKTON_GIT_IMAGE_SRC:-alpine/git:2.45.2}"
KANIKO_SRC="${SAP_TEKTON_KANIKO_IMAGE_SRC:-gcr.io/kaniko-project/executor:v1.23.2-debug}"

GIT_DST="${HARBOR_REGISTRY}/${HARBOR_PROJECT}/alpine-git:2.45.2"
KANIKO_DST="${HARBOR_REGISTRY}/${HARBOR_PROJECT}/kaniko-executor:v1.23.2-debug"

echo "==> login ${HARBOR_REGISTRY}"
echo "${HARBOR_PASSWORD}" | docker login "${HARBOR_REGISTRY}" -u "${HARBOR_USER}" --password-stdin

mirror() {
  local src="$1" dst="$2"
  echo "==> mirror ${src} -> ${dst}"
  if command -v crane >/dev/null 2>&1; then
    crane copy "${src}" "${dst}" --insecure
  else
    docker pull "${src}"
    docker tag "${src}" "${dst}"
    docker push "${dst}"
  fi
}

mirror "${GIT_SRC}" "${GIT_DST}"
mirror "${KANIKO_SRC}" "${KANIKO_DST}"

echo "OK: mirrored Tekton images"
echo "  GIT_IMAGE=${GIT_DST}"
echo "  KANIKO_IMAGE=${KANIKO_DST}"
