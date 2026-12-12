# syntax=docker/dockerfile:1
# Image of syncsave-backup (AD-20, story 2.4): every night, a pg_dump of the
# Service database, then the blobs volume, in one encrypted restic snapshot
# pushed to Google Drive through the rclone backend of restic. Google only
# ever receives data encrypted by restic (INV-10).
# Build from this folder:
#   docker build -t syncsave-backup deploy/roketlab/backup
#
# The base is the image of syncsave-postgres: pg_dump and pg_restore have
# the version of the server. restic and rclone are the signed packages of
# the pinned Alpine release.
FROM postgres:19.0-alpine3.24

RUN apk add --no-cache restic rclone ca-certificates tzdata

COPY --chmod=0755 entrypoint.sh backup.sh healthcheck.sh restore.sh restore-check.sh /usr/local/bin/

# The blobs are files 0600 owned by 65532, the user of syncsave-server: the
# copy runs under the same uid to read them through the read-only mount.
# /state holds the time of the last success, the restic cache and the dump
# being made; a named volume mounted on it starts owned by 65532.
RUN mkdir -p /state && chown 65532:65532 /state && chmod 0700 /state

ENV HOME=/tmp \
    XDG_CACHE_HOME=/state/cache \
    RESTIC_CACHE_DIR=/state/cache \
    RCLONE_CONFIG=/tmp/rclone.conf \
    TZ=Europe/Paris

USER 65532:65532
WORKDIR /state

STOPSIGNAL SIGTERM
HEALTHCHECK --interval=5m --timeout=10s --start-period=2h CMD ["/usr/local/bin/healthcheck.sh"]
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
CMD []
