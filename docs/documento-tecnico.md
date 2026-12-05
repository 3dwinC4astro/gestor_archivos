# Documento técnico: Pipeline CI/CD con seguridad y monitoreo

> Plantilla con la estructura que pide la guía de actividades. Completa las partes entre `[corchetes]`
> con tus datos, tus capturas y tus propias conclusiones.

**Estudiante:** [nombre]
**Repositorio:** [enlace a GitHub]
**Fecha:** [fecha]

---

## 1. Descripción de la aplicación

El *Gestor de documentos* es una API REST en Go que permite subir, listar, descargar, reemplazar y
borrar archivos. Se eligió porque el tiempo de procesamiento depende directamente del tamaño del
archivo, lo que permite medir la capacidad del servicio con métricas reales.

[Agrega una captura de la interfaz web.]

## 2. Descripción del flujo CI/CD

[Pega aquí el diagrama de la sección 0 de GUIA.md o una versión propia.]

**Integración continua (GitHub Actions, `.github/workflows/ci.yml`)**, en cada push o pull request a `main`:

1. Revisa formato (`gofmt`) y ejecuta `go vet`.
2. Ejecuta las pruebas con detección de condiciones de carrera y genera la cobertura.
3. Analiza las dependencias con Snyk y guarda el reporte.
4. Construye la imagen Docker y la publica en GHCR etiquetada con el hash del commit.

**Entrega continua (Jenkins, `Jenkinsfile`)**, que revisa el repositorio cada 2 minutos:

1. Vuelve a correr las pruebas para generar la cobertura que lee SonarQube.
2. Analiza el código con SonarQube y espera el Quality Gate; si falla, se detiene.
3. Espera a que la imagen del commit exista en GHCR.
4. Aplica los manifiestos en Kubernetes con la imagen exacta del commit y espera el *rollout*.
5. Hace una prueba de humo contra `/healthz`.
6. Si algo falla después de desplegar, ejecuta `kubectl rollout undo`.

[Capturas del pipeline de CI y de CD en ejecución.]

## 3. Herramientas utilizadas y justificación

| Herramienta | Rol | Por qué se eligió |
|---|---|---|
| Go | Lenguaje de la API | Binario único, imagen pequeña, buen soporte en SonarQube y Snyk, cliente oficial de Prometheus |
| GitHub Actions | CI | Está integrado al repositorio y no requiere servidor propio |
| Jenkins | CD | Corre junto al clúster local y a SonarQube, a los que GitHub no puede llegar |
| SonarQube | Análisis estático | Detecta bugs, vulnerabilidades y deuda técnica; el Quality Gate bloquea despliegues |
| Snyk | Dependencias | Base de datos de vulnerabilidades de paquetes de Go |
| Docker (distroless) | Empaquetado | Imagen mínima, sin shell y sin root |
| Kubernetes (kind) | Ejecución | Probes, límites de recursos, rollback y volúmenes persistentes |
| Prometheus | Métricas | Estándar de facto; *pull* de `/metrics` vía ServiceMonitor |
| Grafana | Visualización y alertas | Dashboard versionado como código (ConfigMap) |

[Amplía con tu propia justificación.]

## 4. Evidencia de seguridad

Resumen del `docs/informe-seguridad.md`: [resumen de hallazgos y su tratamiento, con capturas].

## 5. Evidencia de monitoreo

**Métricas expuestas por la app:**

| Métrica | Tipo | Qué mide |
|---|---|---|
| `docs_upload_duration_seconds{size_class}` | Histograma | Tiempo de subida según el tamaño del archivo |
| `docs_upload_size_bytes` | Histograma | Distribución de tamaños |
| `docs_upload_errors_total{reason}` | Contador | Subidas rechazadas (muy grandes, sin archivo, error interno) |
| `docs_http_requests_total{method,route,code}` | Contador | Tráfico por ruta y código |
| `docs_http_request_duration_seconds` | Histograma | Latencia HTTP |
| `docs_documents_stored`, `docs_storage_bytes` | Gauge | Documentos y espacio usado |

Además, kube-prometheus-stack aporta CPU, memoria, estado y reinicios de los pods.

**Alertas configuradas** (`k8s/monitoring/alertas.yaml`): servicio caído, subidas lentas (p95 > 5 s),
errores 5xx > 5 %, memoria > 80 % del límite y reinicios frecuentes.

**Resultados de la prueba de carga** (`scripts/prueba-carga.sh`):

| Tamaño | Tiempo promedio | MB/s | Observación |
|---|---|---|---|
| 1 MB | [ ] s | [ ] | |
| 10 MB | [ ] s | [ ] | |
| 50 MB | [ ] s | [ ] | |
| 150 MB | [ ] s | [ ] | |

[Capturas del dashboard durante la prueba.]

## 6. Reflexión sobre eficiencia operativa

Responde con tus palabras y tus datos. Preguntas guía:

- ¿Cuánto tarda un cambio desde el `git push` hasta estar desplegado? ¿Qué etapa es la más lenta y cómo la acelerarías?
- ¿Qué errores detectó el pipeline antes de llegar al clúster? ¿Qué habría pasado sin él?
- ¿Cómo se comporta el servicio con archivos grandes? ¿Qué limita la capacidad: CPU, disco o red?
- Limitación de diseño: el volumen es `ReadWriteOnce` y el índice es un archivo JSON, por eso hay una sola réplica.
  ¿Qué cambiarías para escalar horizontalmente? (ej. almacenamiento de objetos tipo S3/MinIO y una base de datos para los metadatos).
- ¿Qué automatizarías después? (ej. webhooks en lugar de *polling*, despliegues por entorno, GitOps con Argo CD).

## 7. Referencias

[Formato APA. Incluye al menos la documentación oficial de las herramientas y las lecturas del curso.]
