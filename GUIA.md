# Guía paso a paso: Gestor de documentos con CI/CD, seguridad y monitoreo

Esta guía te lleva de cero a tener el **laboratorio técnico (Actividad 1)** completo:
una API en Go para subir documentos, desplegada en Kubernetes, con un pipeline de CI en
GitHub Actions, un pipeline de CD en Jenkins, análisis con SonarQube y Snyk, y métricas en
Prometheus y Grafana.

Tiempo estimado: 5 a 7 horas, la mayor parte en instalar y configurar herramientas.

---

## 0. Cómo funciona todo junto

```mermaid
flowchart LR
    dev[Tú: git push] --> gh[GitHub]
    gh --> ci[GitHub Actions<br/>ci.yml]
    ci --> t[go test + cobertura]
    ci --> snyk[Snyk<br/>dependencias]
    ci --> img[Imagen Docker<br/>en GHCR]
    gh -. revisa cada 2 min .-> jk[Jenkins<br/>Jenkinsfile]
    jk --> sq[SonarQube<br/>+ Quality Gate]
    jk --> wait[Espera la imagen]
    wait --> k8s[kubectl apply<br/>en kind]
    k8s --> app[Pod gestor-documentos]
    app -- /metrics --> prom[Prometheus]
    prom --> graf[Grafana<br/>dashboard + alertas]
```

| Pieza | Dónde corre | Para qué |
|---|---|---|
| GitHub Actions (`ci.yml`) | Nube de GitHub | Pruebas, Snyk, construir y publicar la imagen |
| Jenkins (`Jenkinsfile`) | Contenedor en tu PC | SonarQube, Quality Gate, despliegue y rollback |
| SonarQube | Contenedor en tu PC | Análisis estático del código |
| Snyk | Nube de Snyk | Vulnerabilidades en dependencias |
| kind | Contenedor en tu PC | Clúster de Kubernetes local |
| Prometheus + Grafana | Dentro del clúster | Métricas, dashboard y alertas |

**¿Por qué SonarQube va en Jenkins y no en GitHub Actions?** Porque SonarQube corre en tu
computador, y los servidores de GitHub no pueden llegar a `localhost`. Jenkins sí, porque
está en la misma máquina. Esto también te sirve para justificar la arquitectura en el
documento técnico.

**¿Qué hace la app?** Es un CRUD de documentos:

| Método | Ruta | Acción |
|---|---|---|
| `POST` | `/api/documents` | Subir archivo (campo `file`, multipart) |
| `GET` | `/api/documents` | Listar |
| `GET` | `/api/documents/{id}` | Ver metadatos |
| `GET` | `/api/documents/{id}/download` | Descargar |
| `PUT` | `/api/documents/{id}` | Reemplazar el archivo |
| `DELETE` | `/api/documents/{id}` | Borrar |
| `GET` | `/` | Interfaz web sencilla |
| `GET` | `/metrics`, `/healthz`, `/readyz` | Métricas y salud |

La app recibe el archivo **en streaming** (no lo carga completo en memoria), calcula su
SHA-256 y lo guarda. La métrica `docs_upload_duration_seconds` mide cuánto tarda cada subida
agrupada por tamaño (`menos_1MB`, `1_10MB`, `10_50MB`, `mas_50MB`). Con eso mides la capacidad.

---

## 1. Instalar lo necesario

Necesitas: **Git, Docker Desktop, Go 1.24, kind, kubectl y Helm**. También cuentas gratuitas en
**GitHub** y **Snyk** (puedes entrar a Snyk con tu cuenta de GitHub).

**Windows:** te recomiendo usar **WSL2 (Ubuntu)** para todos los comandos de esta guía, porque
los scripts son de bash. Docker Desktop se integra con WSL2 en *Settings → Resources → WSL integration*.

```bash
# macOS (Homebrew)
brew install go kind kubectl helm git

# Windows (PowerShell, si no usas WSL)
winget install GoLang.Go Kubernetes.kind Kubernetes.kubectl Helm.Helm Git.Git

# Linux / WSL (Ubuntu): Go desde https://go.dev/dl, luego:
curl -Lo ./kind https://kind.sigs.k8s.io/dl/latest/kind-linux-amd64 && chmod +x kind && sudo mv kind /usr/local/bin/
sudo snap install kubectl --classic && sudo snap install helm --classic
```

> **Memoria:** en Docker Desktop asigna **al menos 8 GB de RAM** (*Settings → Resources*).
> SonarQube y la pila de Prometheus/Grafana son pesados.

Comprueba:

```bash
go version && docker version && kind version && kubectl version --client && helm version
```

---

## 2. Crear el repositorio y probar la app en local

1. Crea un repositorio **público** vacío en GitHub llamado `gestor-documentos`.
2. Copia en él todos los archivos de este proyecto.
3. Reemplaza `3dwinc4astro` por tu usuario de GitHub **en minúsculas** en todo el proyecto:

   ```bash
   # macOS: usa  sed -i ''  en lugar de  sed -i
   grep -rl 3dwinc4astro . | xargs sed -i 's/3dwinc4astro/tu-usuario/g'
   ```

4. Descarga las dependencias (esto crea `go.sum`, que **debes subir** al repositorio):

   ```bash
   go mod tidy
   ```

5. Corre las pruebas y la app:

   ```bash
   go test ./... -cover
   PORT=8090 go run ./cmd/server
   ```

6. Abre <http://localhost:8090>, sube un par de archivos y mira <http://localhost:8090/metrics>.
   Detén la app con `Ctrl+C`.

7. Sube todo:

   ```bash
   git add . && git commit -m "Gestor de documentos inicial" && git branch -M main
   git remote add origin https://github.com/tu-usuario/gestor-documentos.git
   git push -u origin main
   ```

---

## 3. Configurar el CI en GitHub Actions

1. **Token de Snyk:** en <https://app.snyk.io> ve a *Account settings → General → Auth Token*
   y cópialo.
2. En GitHub: *tu repo → Settings → Secrets and variables → Actions → New repository secret*.
   Nombre: `SNYK_TOKEN`. Valor: el token.
3. Haz un push (o *Actions → CI → Re-run*). Deberías ver tres trabajos en verde:
   **Pruebas y cobertura → Seguridad de dependencias (Snyk) → Construir y publicar imagen**.
4. **Haz pública la imagen.** En tu perfil de GitHub → *Packages* → `gestor-documentos` →
   *Package settings* → *Change visibility* → **Public**. Así Kubernetes la descarga sin credenciales.

📸 **Captura para la entrega:** la ejecución del workflow con los tres trabajos en verde.

---

## 4. Crear el clúster de Kubernetes e instalar el monitoreo

```bash
# Clúster local
kind create cluster --name docs --config infra/kind-config.yaml
kubectl get nodes

# Prometheus + Grafana + Alertmanager
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo update
helm install monitoring prometheus-community/kube-prometheus-stack \
  -n monitoring --create-namespace -f infra/monitoring-values.yaml

# Espera a que todo esté en Running (2 a 4 minutos)
kubectl -n monitoring get pods -w
```

Abre Grafana (déjalo corriendo en una terminal):

```bash
kubectl -n monitoring port-forward svc/monitoring-grafana 3000:80
```

Entra a <http://localhost:3000> con usuario `admin` y la clave que está en
`infra/monitoring-values.yaml` (cámbiala antes de instalar si quieres).

---

## 5. Levantar Jenkins y SonarQube

```bash
docker compose -f infra/docker-compose.yml up -d --build
```

La primera vez tarda unos minutos porque construye la imagen de Jenkins con Go, kubectl y sonar-scanner.

### 5.1 SonarQube (<http://localhost:9000>)

1. Entra con `admin` / `admin` y cambia la clave.
2. Crea un token: *My Account → Security → Generate Tokens*. Tipo **Global Analysis Token**. Cópialo.
3. Crea el webhook para que Jenkins sepa el resultado del Quality Gate:
   *Administration → Configuration → Webhooks → Create*
   - Name: `jenkins`
   - URL: `http://jenkins:8080/sonarqube-webhook/`

### 5.2 Jenkins (<http://localhost:8080>)

1. Clave inicial:
   ```bash
   docker exec jenkins cat /var/jenkins_home/secrets/initialAdminPassword
   ```
2. Elige **Install suggested plugins** y crea tu usuario administrador.
3. **Credencial de SonarQube:** *Manage Jenkins → Credentials → System → Global → Add Credentials*
   - Kind: **Secret text**, Secret: el token de SonarQube, ID: `sonarqube-token`
4. **Servidor SonarQube:** *Manage Jenkins → System → SonarQube servers → Add SonarQube*
   - Name: `sonarqube` (exactamente así, el Jenkinsfile lo usa)
   - Server URL: `http://sonarqube:9000`
   - Server authentication token: `sonarqube-token`
5. **Acceso a Kubernetes:** genera un kubeconfig que funcione desde dentro del contenedor:
   ```bash
   kind get kubeconfig --internal --name docs > kubeconfig-interno.yaml
   ```
   Súbelo como credencial: *Add Credentials* → Kind: **Secret file**, File: `kubeconfig-interno.yaml`,
   ID: `kubeconfig-kind`. (Este archivo está en `.gitignore`: **no lo subas a GitHub**.)
6. **Crear el pipeline:** *New Item* → nombre `gestor-documentos` → **Pipeline** → en la sección
   *Pipeline*:
   - Definition: **Pipeline script from SCM**
   - SCM: **Git**, Repository URL: `https://github.com/tu-usuario/gestor-documentos.git`
   - Branch: `*/main`, Script Path: `Jenkinsfile`
7. Pulsa **Build Now**. Desde esa primera ejecución, Jenkins revisa GitHub cada 2 minutos y
   despliega solo cuando hay commits nuevos.

El pipeline hace: **Checkout → Pruebas → SonarQube → Quality Gate → Esperar imagen → Desplegar
→ Smoke test**. Si algo falla después de desplegar, hace `rollout undo` automáticamente.

📸 **Capturas para la entrega:** la vista *Stage View* del pipeline en verde y el proyecto en
SonarQube con sus resultados (*Overview* e *Issues*).

---

## 6. Comprobar el despliegue

```bash
kubectl -n docs get pods,svc,pvc
kubectl -n docs port-forward svc/gestor-documentos 8082:80
```

Abre <http://localhost:8082> y sube algunos archivos.

En Grafana, el dashboard **"Gestor de documentos"** aparece solo
(*Dashboards → Gestor de documentos*). Tiene:

- **Estado del servicio:** pods listos, documentos guardados, almacenamiento usado, reinicios.
- **Recursos del pod:** CPU y memoria contra su límite.
- **Capacidad:** latencia p95 de subida por tamaño, subidas por minuto, throughput y rechazos.
- **Tráfico HTTP:** peticiones por ruta y errores 4xx/5xx.

Comprueba que Prometheus lee la app: *Grafana → Explore* → consulta `up{namespace="docs"}` → debe dar `1`.

---

## 7. Medir la capacidad (prueba de carga)

Con el `port-forward` del paso 6 activo:

```bash
chmod +x scripts/prueba-carga.sh
scripts/prueba-carga.sh http://localhost:8082 5
```

Sube 5 archivos de 1, 10, 50 y 150 MB, guarda los tiempos en `resultados-carga.csv` y borra
lo que subió. Mientras corre, mira el dashboard: verás subir la latencia por tamaño, la CPU y
el throughput.

Ideas para la reflexión del documento técnico:

- Prueba con un archivo mayor que `MAX_UPLOAD_MB` (200 MB) y verás los rechazos `too_large`.
- Baja el límite de CPU del deployment a `200m`, vuelve a probar y compara la latencia p95.
- La memoria casi no crece con archivos grandes porque la app trabaja en streaming. Eso es
  una decisión de diseño que vale la pena explicar.

📸 **Capturas para la entrega:** el dashboard durante la prueba de carga y la sección de alertas
(*Grafana → Alerting → Alert rules*, busca el grupo `gestor-documentos`).

---

## 8. Probar las alertas (opcional, pero suma puntos)

Para disparar `GestorDocumentosCaido`:

```bash
kubectl -n docs scale deployment gestor-documentos --replicas=0
# espera 2-3 minutos y mira Grafana → Alerting, o Prometheus → Alerts
kubectl -n docs scale deployment gestor-documentos --replicas=1
```

Este mismo ejercicio te sirve como el **incidente simulado de la Actividad 2** (postmortem).

---

## 9. Qué entregar y dónde está cada cosa

| Lo que pide la guía | Dónde está / qué capturar |
|---|---|
| Código fuente | `cmd/`, `internal/` |
| Configuración de CI (`ci.yml`) | `.github/workflows/ci.yml` |
| Configuración de CD (`Jenkinsfile`) | `Jenkinsfile` |
| Archivos de Kubernetes | `k8s/` |
| Configuración de seguridad | `sonar-project.properties`, pasos de Snyk en `ci.yml`, `securityContext` del deployment |
| Configuración de monitoreo | `k8s/monitoring/`, `infra/monitoring-values.yaml` |
| Capturas del pipeline CI y CD | GitHub Actions + Jenkins Stage View |
| Capturas del dashboard | Grafana durante la prueba de carga |
| Informe de seguridad | `docs/informe-seguridad.md` (plantilla) |
| Documento técnico | `docs/documento-tecnico.md` (plantilla) |

Guarda tus capturas en `docs/capturas/` y enlázalas desde los documentos.

---

## 10. Solución de problemas

| Síntoma | Causa probable | Solución |
|---|---|---|
| El CI falla en "Revisar formato" | Código sin `gofmt` | `gofmt -w .` y vuelve a subir |
| Docker build: `go.sum not found` | No subiste `go.sum` | `go mod tidy`, commit y push |
| Snyk: `Missing auth token` | Falta el secreto | Crea `SNYK_TOKEN` en GitHub (paso 3) |
| Jenkins se queda en "Esperar imagen" | La imagen es privada o el CI falló | Haz público el paquete en GHCR |
| Jenkins se queda en "Quality Gate" | Falta el webhook | Paso 5.1, punto 3 |
| `kubectl`: `connection refused` en Jenkins | Kubeconfig equivocado | Usa `kind get kubeconfig --internal` |
| Pod en `ImagePullBackOff` | Nombre de imagen con mayúsculas o privada | Usuario en minúsculas en el Jenkinsfile; paquete público |
| No aparece el dashboard en Grafana | Sidecar sin `searchNamespace` | Reinstala con `infra/monitoring-values.yaml` |
| `up{namespace="docs"}` vacío | Prometheus no lee el ServiceMonitor | Revisa `serviceMonitorSelectorNilUsesHelmValues: false` |
| SonarQube no arranca (Linux) | Límite de memoria virtual | `sudo sysctl -w vm.max_map_count=262144` |
| Puerto 8080 ocupado | Jenkins usa ese puerto | Corre la app local con `PORT=8090` |

---

## 11. Apagar y volver a encender

```bash
# Apagar (los datos se conservan)
docker compose -f infra/docker-compose.yml stop
docker stop docs-control-plane

# Encender
docker start docs-control-plane
docker compose -f infra/docker-compose.yml start
```
