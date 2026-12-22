# syntax=docker/dockerfile:1
# Image of the throwaway container that puts a signed release in the volume
# syncsave-releases (story 4.8, release.yml). It holds the release tool, with
# the public distribution keys of the commit, the scripts, and the signed
# files of one release: everything in it is public.
# Build from the repository root, FILES being the signed folder:
#   docker build -f deploy/roketlab/release/Dockerfile --build-context signed=FILES -t syncsave-release .
#
# Files copied below keep the mode 0644 of the artifacts.
FROM golang:1.27.4-alpine3.24 AS build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/release-tool ./cmd/release-tool

FROM alpine:3.24 AS tools
RUN apk add --no-cache jq
COPY --from=build /out/release-tool /usr/local/bin/release-tool
COPY --chmod=0755 deploy/roketlab/release/sign.sh deploy/roketlab/release/place.sh /usr/local/bin/

FROM tools
COPY --from=signed . /incoming/
CMD ["place.sh"]
