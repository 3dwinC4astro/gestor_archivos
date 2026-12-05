# Jenkins con Go, kubectl y sonar-scanner ya instalados (funciona en Intel/AMD y en Apple Silicon).
FROM jenkins/jenkins:lts-jdk17

USER root
ARG TARGETARCH
ARG GO_VERSION=1.24.7
ARG KUBECTL_VERSION=v1.31.0
ARG SONAR_SCANNER_VERSION=6.2.1.4610

RUN apt-get update \
 && apt-get install -y --no-install-recommends curl unzip ca-certificates \
 && rm -rf /var/lib/apt/lists/*

RUN ARCH="${TARGETARCH:-amd64}" \
 && curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${ARCH}.tar.gz" | tar -C /usr/local -xz \
 && curl -fsSLo /usr/local/bin/kubectl "https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/${ARCH}/kubectl" \
 && chmod +x /usr/local/bin/kubectl \
 && if [ "$ARCH" = "arm64" ]; then SS_ARCH=aarch64; else SS_ARCH=x64; fi \
 && curl -fsSLo /tmp/ss.zip "https://binaries.sonarsource.com/Distribution/sonar-scanner-cli/sonar-scanner-cli-${SONAR_SCANNER_VERSION}-linux-${SS_ARCH}.zip" \
 && unzip -q /tmp/ss.zip -d /opt \
 && ln -s "/opt/sonar-scanner-${SONAR_SCANNER_VERSION}-linux-${SS_ARCH}/bin/sonar-scanner" /usr/local/bin/sonar-scanner \
 && rm /tmp/ss.zip

ENV PATH="${PATH}:/usr/local/go/bin"

USER jenkins
RUN jenkins-plugin-cli --plugins \
    git workflow-aggregator credentials-binding sonar timestamper pipeline-stage-view
