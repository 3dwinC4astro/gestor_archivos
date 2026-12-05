// CD: análisis de calidad con SonarQube y despliegue en Kubernetes (kind).
// Se dispara solo revisando GitHub cada 2 minutos (pollSCM).
pipeline {
    agent any

    options {
        timestamps()
        disableConcurrentBuilds()
        buildDiscarder(logRotator(numToKeepStr: '20'))
    }

    triggers {
        pollSCM('H/2 * * * *')
    }

    environment {
        // CAMBIA 3dwinc4astro por tu usuario de GitHub, en minúsculas
        IMAGE_REPO = 'ghcr.io/3dwinc4astro/gestor_archivos'
        NAMESPACE  = 'docs'
        APP        = 'gestor-documentos'
    }

    stages {
        stage('Checkout') {
            steps {
                checkout scm
                script {
                    env.GIT_SHA = sh(script: 'git rev-parse HEAD', returnStdout: true).trim()
                    env.IMAGE = "${env.IMAGE_REPO}:${env.GIT_SHA}"
                }
                echo "Desplegando ${env.IMAGE}"
            }
        }

        stage('Pruebas y cobertura') {
            steps {
                sh 'go test ./... -coverprofile=coverage.out'
            }
        }

        stage('SonarQube') {
            steps {
                withSonarQubeEnv('sonarqube') {
                    sh 'sonar-scanner -Dsonar.projectVersion=${GIT_SHA}'
                }
            }
        }

        stage('Quality Gate') {
            steps {
                timeout(time: 5, unit: 'MINUTES') {
                    waitForQualityGate abortPipeline: true
                }
            }
        }

        stage('Esperar imagen del CI') {
            steps {
                // GitHub Actions construye la imagen; aquí esperamos a que exista en GHCR.
                sh 'chmod +x scripts/esperar-imagen.sh && scripts/esperar-imagen.sh "${IMAGE_REPO}" "${GIT_SHA}"'
            }
        }

        stage('Desplegar en Kubernetes') {
            steps {
                script { env.DEPLOY_STARTED = 'true' }
                withCredentials([file(credentialsId: 'kubeconfig-kind', variable: 'KUBECONFIG')]) {
                    sh '''
                        kubectl apply -f k8s/namespace.yaml
                        kubectl apply -f k8s/pvc.yaml -f k8s/service.yaml
                        sed "s|IMAGE_PLACEHOLDER|${IMAGE}|" k8s/deployment.yaml | kubectl apply -f -
                        kubectl apply -f k8s/monitoring/
                        kubectl -n ${NAMESPACE} rollout status deployment/${APP} --timeout=180s
                    '''
                }
            }
        }

        stage('Smoke test') {
            steps {
                withCredentials([file(credentialsId: 'kubeconfig-kind', variable: 'KUBECONFIG')]) {
                    sh '''
                        kubectl -n ${NAMESPACE} delete pod smoke-test --ignore-not-found
                        kubectl -n ${NAMESPACE} run smoke-test --rm -i --restart=Never \
                          --image=curlimages/curl:8.10.1 -- \
                          curl -fsS --retry 5 --retry-delay 3 http://${APP}/healthz
                    '''
                }
            }
        }
    }

    post {
        failure {
            script {
                // Solo hace rollback si el fallo ocurrió durante o después del despliegue
                if (env.DEPLOY_STARTED == 'true') {
                    withCredentials([file(credentialsId: 'kubeconfig-kind', variable: 'KUBECONFIG')]) {
                        sh 'kubectl -n ${NAMESPACE} rollout undo deployment/${APP} || true'
                    }
                    echo 'El despliegue falló: se hizo rollback a la versión anterior.'
                } else {
                    echo 'El pipeline falló antes de desplegar: la versión en Kubernetes no cambió.'
                }
            }
        }
        success {
            echo "Desplegado ${env.IMAGE}"
        }
    }
}
