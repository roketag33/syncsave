# syntax=docker/dockerfile:1
# Image of the Service: static binary (CGO_ENABLED=0, AD-02) on distroless.
# Build from the repository root:
#   docker build -f deploy/roketlab/Dockerfile -t syncsave-server .

FROM golang:1.27.4-alpine3.24 AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/syncsave-server ./cmd/syncsave-server
# Folder of the Version archives (SYNCSAVE_BLOB_DIR). distroless has no shell:
# the empty folder is made here and copied owned by nonroot, so a named volume
# mounted on it starts writable by the Service.
RUN mkdir -p /out/blobs

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/syncsave-server /syncsave-server
COPY --from=build --chown=65532:65532 /out/blobs /var/lib/syncsave/blobs
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/syncsave-server"]
CMD ["serve"]
