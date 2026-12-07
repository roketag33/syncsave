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

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/syncsave-server /syncsave-server
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/syncsave-server"]
CMD ["serve"]
