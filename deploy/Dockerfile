# Build context is the repo root: docker build -f deploy/Dockerfile .

FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.26-alpine AS api
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -o /out/sredash ./cmd/sredash

FROM alpine:3.20
WORKDIR /app
COPY --from=api /out/sredash /app/sredash
COPY --from=web /src/web/dist /app/web
COPY configs/demo.yaml /app/configs/demo.yaml
EXPOSE 8080
ENTRYPOINT ["/app/sredash", "-config", "/app/configs/demo.yaml", "-static", "/app/web"]
