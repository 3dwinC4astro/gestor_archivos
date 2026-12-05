# --- Etapa 1: compilar ---
FROM golang:1.24-alpine AS build
WORKDIR /src

# Primero las dependencias, para aprovechar la caché de Docker
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# --- Etapa 2: imagen final mínima, sin shell y sin root ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
ENV PORT=8080 DATA_DIR=/data MAX_UPLOAD_MB=200
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
