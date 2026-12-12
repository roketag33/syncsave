-- Anonymous aggregates of the telemetry relay (story 2.4, AD-21, INV-19):
-- the events the clients send after the explicit agreement of the player.
-- No column names a Device, a Player, an address or a message: only the
-- day of reception on the Service clock (INV-16), the kind of client and
-- what the event measures. Durations are measured by the client on its
-- monotonic clock (AD-16). Additive only: an older image of the Service
-- ignores both tables.
CREATE TABLE telemetry_first_sync (
    received_on date   NOT NULL,
    client      text   NOT NULL CHECK (client IN ('desktop', 'console', 'daemon')),
    outcome     text   NOT NULL CHECK (outcome IN ('measured', 'interrupted')),
    duration_ms bigint NULL CHECK (duration_ms >= 0),
    CHECK ((outcome = 'measured') = (duration_ms IS NOT NULL))
);

CREATE INDEX telemetry_first_sync_received_on ON telemetry_first_sync (received_on);

-- Errors of the clients, counted by day, kind of client and code; their
-- messages go to GlitchTip only, rid of personal paths.
CREATE TABLE telemetry_client_errors (
    received_on date   NOT NULL,
    client      text   NOT NULL CHECK (client IN ('desktop', 'console', 'daemon')),
    code        text   NOT NULL CHECK (code ~ '^[a-z0-9_.]{1,64}$'),
    count       bigint NOT NULL CHECK (count > 0),
    PRIMARY KEY (received_on, client, code)
);
