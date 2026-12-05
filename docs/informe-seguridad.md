# Informe de seguridad: Gestor de documentos

> Plantilla. Reemplaza lo que está entre `[corchetes]` con tus resultados reales y pega tus capturas.
> No inventes hallazgos: si una herramienta no encuentra nada, eso también es un resultado y se reporta.

**Fecha del análisis:** [fecha]
**Commit analizado:** [hash corto del commit]
**Herramientas:** SonarQube Community Build [versión] (análisis estático) · Snyk Open Source (dependencias)

---

## 1. Resumen

| Herramienta | Bugs | Vulnerabilidades | Security Hotspots | Code smells | Cobertura | Quality Gate |
|---|---|---|---|---|---|---|
| SonarQube | [n] | [n] | [n] | [n] | [x %] | [Passed/Failed] |

| Herramienta | Críticas | Altas | Medias | Bajas | Dependencias analizadas |
|---|---|---|---|---|---|
| Snyk | [n] | [n] | [n] | [n] | [n] |

**Conclusión en una frase:** [ej. "El código no presenta vulnerabilidades altas; los hallazgos son de mantenibilidad y una dependencia transitiva con severidad media."]

---

## 2. Resultados de SonarQube

📸 *Captura: Overview del proyecto en SonarQube.*

### Hallazgos relevantes

| # | Tipo | Severidad | Archivo:línea | Descripción | Acción |
|---|---|---|---|---|---|
| 1 | [Bug/Vulnerability/Hotspot/Code smell] | [ ] | [ ] | [ ] | [Corregido / Aceptado con justificación / Pendiente] |

### Security Hotspots revisados

[Explica cada hotspot y si lo marcaste como "Safe" o lo corregiste, y por qué.]

---

## 3. Resultados de Snyk

📸 *Captura: proyecto en app.snyk.io o salida del paso "Snyk test" en GitHub Actions.*

| # | Paquete | Versión | Vulnerabilidad (ID) | Severidad | ¿Directa o transitiva? | Versión con el arreglo |
|---|---|---|---|---|---|---|
| 1 | [ ] | [ ] | [SNYK-GOLANG-...] | [ ] | [ ] | [ ] |

[Si no hubo hallazgos: "Snyk analizó [n] dependencias y no encontró vulnerabilidades conocidas a la fecha del análisis."]

---

## 4. Controles de seguridad ya implementados

| Control | Dónde | Riesgo que mitiga |
|---|---|---|
| Límite de tamaño por subida (`MaxBytesReader`, 413) | `internal/api/server.go` | Agotar disco o memoria con archivos enormes |
| Lectura en streaming, sin cargar el archivo en memoria | `internal/storage/store.go` | Caída del pod por falta de memoria (OOMKilled) |
| Nombres de archivo saneados y IDs aleatorios validados | `internal/storage/store.go` | *Path traversal* (`../../etc/passwd`) |
| `Content-Disposition: attachment` + `nosniff` | descarga | Que el navegador ejecute un HTML/JS subido |
| `ReadHeaderTimeout` en el servidor | `cmd/server/main.go` | Ataques *Slowloris* |
| Imagen *distroless*, sin shell, usuario no root | `Dockerfile` | Superficie de ataque dentro del contenedor |
| `readOnlyRootFilesystem`, `drop: ALL`, sin escalada de privilegios | `k8s/deployment.yaml` | Escalada si alguien compromete el proceso |
| Quality Gate bloqueante antes de desplegar | `Jenkinsfile` | Llevar a producción código que no pasa el análisis |
| Rollback automático si falla el despliegue | `Jenkinsfile` | Dejar el servicio caído tras un despliegue malo |

---

## 5. Recomendaciones de mejora

Ordénalas por prioridad. Algunas que aplican a este proyecto:

1. **Autenticación:** hoy cualquiera con acceso a la URL puede subir y borrar. Añadir tokens (JWT u OAuth2) antes de exponerlo fuera del clúster.
2. **Escaneo de malware:** analizar los archivos subidos con ClamAV antes de aceptarlos.
3. **Escaneo de la imagen:** añadir `snyk container test` (o Trivy) en el CI para revisar la imagen, no solo las dependencias de Go.
4. **Snyk bloqueante:** quitar `continue-on-error` para que una vulnerabilidad alta detenga el pipeline.
5. **Cifrado en reposo** del volumen y **TLS** con un Ingress y cert-manager.
6. **NetworkPolicy** para que solo Prometheus y el Ingress puedan hablar con el pod.
7. [Tus recomendaciones según los hallazgos reales.]
