#!/usr/bin/env bash
# Espera a que GitHub Actions publique la imagen <repo>:<tag> en GHCR.
# Uso: scripts/esperar-imagen.sh ghcr.io/usuario/gestor-documentos <commit>
# Requiere que el paquete en GHCR sea público.
set -euo pipefail

REPO="${1:?falta el repositorio de la imagen}"
TAG="${2:?falta la etiqueta}"
NAME="${REPO#ghcr.io/}"
INTENTOS="${INTENTOS:-30}"   # 30 x 20 s = 10 minutos
ACCEPT="application/vnd.oci.image.index.v1+json,application/vnd.docker.distribution.manifest.list.v2+json,application/vnd.oci.image.manifest.v1+json,application/vnd.docker.distribution.manifest.v2+json"

for i in $(seq 1 "$INTENTOS"); do
  TOKEN=$(curl -fsS "https://ghcr.io/token?scope=repository:${NAME}:pull" | sed -E 's/.*"token":"([^"]+)".*/\1/' || true)
  CODE=$(curl -s -o /dev/null -w '%{http_code}' -I \
    -H "Authorization: Bearer ${TOKEN}" -H "Accept: ${ACCEPT}" \
    "https://ghcr.io/v2/${NAME}/manifests/${TAG}" || true)
  if [ "$CODE" = "200" ]; then
    echo "Imagen ${REPO}:${TAG} disponible."
    exit 0
  fi
  echo "[$i/$INTENTOS] La imagen aún no está (HTTP $CODE). Esperando 20 s…"
  sleep 20
done

echo "La imagen ${REPO}:${TAG} no apareció. ¿Terminó bien el CI en GitHub Actions? ¿El paquete es público?" >&2
exit 1
