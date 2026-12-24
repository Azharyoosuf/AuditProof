FROM golang:1.26.12-bookworm@sha256:3b99e9aac875be108f84977411858dff8155b1ee26f154a4c025139f7b3353ff AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /auditproof ./cmd/auditproof
RUN mkdir -p /runtime/config /runtime/keys /runtime/checkpoints /runtime/operator

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /auditproof /auditproof
COPY --from=build --chown=65532:65532 /runtime /state
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/auditproof"]
