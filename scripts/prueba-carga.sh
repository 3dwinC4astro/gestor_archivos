#!/usr/bin/env bash
# Prueba de capacidad: sube archivos de distintos tamaños y mide cuánto tarda cada uno.
# Uso:
#   kubectl -n docs port-forward svc/gestor-documentos 8082:80     (en otra terminal)
#   scripts/prueba-carga.sh http://localhost:8082 5
# El segundo parámetro es cuántas subidas por tamaño (por defecto 5).
set -euo pipefail

URL="${1:-http://localhost:8082}"
REPETICIONES="${2:-5}"
TAMANOS_MB="${TAMANOS_MB:-1 10 50 150}"
TMP="$(mktemp -d)"
RESULTADOS="resultados-carga.csv"
trap 'rm -rf "$TMP"' EXIT

echo "tamano_mb,intento,codigo_http,segundos,mb_por_segundo" > "$RESULTADOS"

for MB in $TAMANOS_MB; do
  ARCHIVO="$TMP/prueba-${MB}MB.bin"
  head -c "$((MB * 1024 * 1024))" /dev/urandom > "$ARCHIVO"
  for i in $(seq 1 "$REPETICIONES"); do
    SALIDA=$(curl -s -o "$TMP/resp.json" -w '%{http_code} %{time_total}' -F "file=@${ARCHIVO}" "$URL/api/documents")
    CODIGO=${SALIDA% *}; SEG=${SALIDA#* }
    VEL=$(awk -v mb="$MB" -v s="$SEG" -v c="$CODIGO" 'BEGIN { if (c == 201 && s > 0) printf "%.1f", mb / s; else print 0 }')
    echo "$MB,$i,$CODIGO,$SEG,$VEL" | tee -a "$RESULTADOS"

    # Borra el documento para no llenar el disco
    ID=$(grep -o '"id":"[a-f0-9]*"' "$TMP/resp.json" | cut -d'"' -f4 || true)
    [ -n "${ID:-}" ] && curl -s -o /dev/null -X DELETE "$URL/api/documents/$ID"
  done
done

echo
echo "Resultados guardados en $RESULTADOS"
echo "Mira el dashboard 'Gestor de documentos' en Grafana: panel 'Latencia p95 de subida por tamaño'."
