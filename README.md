# Gestor de documentos

API en Go para subir, listar, descargar, reemplazar y borrar archivos, con pipeline CI/CD
(GitHub Actions + Jenkins), análisis de seguridad (SonarQube + Snyk) y monitoreo
(Prometheus + Grafana) sobre Kubernetes.

👉 **Empieza por [GUIA.md](GUIA.md)**: tiene todos los pasos de instalación y configuración.

## Estructura

```
cmd/server/              Punto de entrada de la API
internal/api/            Rutas HTTP, middleware de métricas e interfaz web
internal/storage/        Guardado de archivos e índice de metadatos
internal/metrics/        Métricas de Prometheus
.github/workflows/ci.yml CI: pruebas, Snyk, imagen Docker en GHCR
Jenkinsfile              CD: SonarQube, Quality Gate, despliegue y rollback
k8s/                     Namespace, volumen, Deployment y Service
k8s/monitoring/          ServiceMonitor, alertas y dashboard de Grafana
infra/                   kind, Helm (monitoreo), Jenkins y SonarQube con Docker Compose
scripts/                 Prueba de carga y espera de la imagen
docs/                    Plantillas del informe de seguridad y del documento técnico
```

## Ejecutar en local

```bash
go mod tidy
go test ./... -cover
PORT=8090 go run ./cmd/server   # http://localhost:8090
```

| Variable | Por defecto | Descripción |
|---|---|---|
| `PORT` | `8080` | Puerto HTTP |
| `DATA_DIR` | `./data` | Carpeta donde se guardan los archivos |
| `MAX_UPLOAD_MB` | `100` | Tamaño máximo por archivo (en Kubernetes: 200) |
# gestor_archivos
