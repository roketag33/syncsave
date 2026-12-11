package daemon

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/roketag33/syncsave/internal/client/service"
	"github.com/roketag33/syncsave/internal/client/state"
	"github.com/roketag33/syncsave/internal/core/licence"
	"github.com/roketag33/syncsave/internal/protocol"
)

// The licence on the Daemon (story 7.2). The Daemon holds the last licence
// token the Service signed for this Device and checks it offline, with the
// trusted keys of Config.LicenceKeys, at the bounded time: the latest of
// the system time, the build date and the last time of the Service seen
// (INV-16). A token that does not allow the upload suspends the upload
// only: the Versions of this Device stay in their emulator folders and in
// the queue (INV-3), the Saves are local_changes with the licence code as
// their cause, and every other operation goes on (INV-15). A Daemon without
// a trusted key does not check the licence and leaves the decision to the
// Service, whose refusal (403 with a licence code) suspends the upload the
// same way until an upload is accepted.

// LicenceStatus is what this Daemon knows of the licence of its Player
// (E07-REQ-34).
type LicenceStatus struct {
	// Checked is true when this Daemon checks the licence offline: it holds
	// at least one trusted licence key.
	Checked bool `json:"checked"`
	// UploadSuspended is true when Cause is set: the Versions of this
	// Device wait in the queue, and nothing else is suspended.
	UploadSuspended bool `json:"upload_suspended"`
	// Cause is the licence code that suspends the upload: the one the token
	// held gives (licence_expired, licence_invalid...), else the last
	// refusal of the Service; empty when the upload may go on.
	Cause string `json:"cause,omitempty"`
	// LicenceState, ExpiresAt, UploadUntil and HostingUntil come from the
	// token held once verified; empty or null without one.
	LicenceState string  `json:"licence_state,omitempty"`
	ExpiresAt    *string `json:"expires_at"`
	UploadUntil  *string `json:"upload_until"`
	HostingUntil *string `json:"hosting_until"`
	// TrialDaysLeft is the number of days of trial left, rounded up and
	// never negative, counted on the latest time of the Service seen, never
	// on the system time (E05-REQ-68, INV-16); null outside a trial, without
	// an end of the right to upload in the token, or without a token
	// verified.
	TrialDaysLeft *int `json:"trial_days_left"`
	// HostingEnded is true when the hosted option of the token ended at the
	// latest time of the Service seen (INV-16).
	HostingEnded bool `json:"hosting_ended"`
	// HostingKeptUntil is the date until which the Service keeps the saves
	// once the hosted option ended: its end plus hostingKept; null while the
	// option runs or without one.
	HostingKeptUntil *string `json:"hosting_kept_until"`
}

// hostingKept is how long the Service keeps the saves of a Player whose
// hosted option ended (OQ-15, delegated decision).
const hostingKept = 90 * 24 * time.Hour

// licenceChecked reports whether this Daemon checks the licence: it holds
// at least one trusted licence key.
func (o *Ops) licenceChecked() bool { return o.cfg.LicenceKeys.Len() > 0 }

// renewLicence asks the Service for a new licence token when this Daemon
// checks the licence and the Service answered in this run (E07-REQ-29). A
// token verified and signed for this Device of this Player replaces the
// one held; its issued_at moves the last time of the Service seen forward,
// never back; the last refusal of the Service is forgotten (the token says
// what the Service allows now). Any failure keeps the token held. No log
// line holds a token.
func (o *Ops) renewLicence(ctx context.Context, c *service.Client, st *state.State) {
	if !o.licenceChecked() || !o.fresh {
		return
	}
	resp, err := c.Licence(ctx)
	if err != nil {
		cause := CodeServiceUnreachable
		var pe *service.ProblemError
		if errors.As(err, &pe) {
			cause = pe.Problem.Code
			if cause == "" {
				cause = "http_" + strconv.Itoa(pe.Status)
			}
		}
		o.cfg.Logger.Warn("licence token not renewed: the token held stays", "cause", cause)
		return
	}
	claims, err := licence.Verify(resp.Token, o.cfg.LicenceKeys)
	if err != nil || claims.DeviceID != st.DeviceID || claims.PlayerID != st.PlayerID {
		o.cfg.Logger.Warn("licence token received refused: the token held stays", "cause", protocol.CodeLicenceInvalid)
		return
	}
	st.LicenceToken = resp.Token
	// Verify checked that issued_at reads.
	if issued, err := licence.ParseTime(claims.IssuedAt); err == nil {
		if last, err := licence.ParseTime(st.LastServiceTime); err != nil || issued.After(last) {
			st.LastServiceTime = licence.FormatTime(issued)
		}
		o.noteServiceTime(issued)
	}
	st.LicenceRefusal = ""
}

// checkToken judges the token held, without any network call
// (E07-REQ-26): the cause that suspends the upload ("" when it may go on)
// and the claims of the token once verified. A Daemon that does not check
// the licence, or holds no token yet, suspends nothing: the Service
// decides.
func (o *Ops) checkToken(st *state.State) (string, *protocol.LicenceClaims) {
	if !o.licenceChecked() || st.LicenceToken == "" {
		return "", nil
	}
	claims, err := licence.Verify(st.LicenceToken, o.cfg.LicenceKeys)
	if err != nil {
		return protocol.CodeLicenceInvalid, nil
	}
	// A last time of the Service that does not read counts as none: the
	// bounded time is then the latest of the system time and the build date.
	last, _ := licence.ParseTime(st.LastServiceTime)
	if t := o.serviceTime(); t.After(last) {
		// A Date of the Service seen in this process, not saved yet.
		last = t
	}
	now := licence.BoundedNow(o.cfg.WallClock(), o.cfg.BuildTime, last)
	return licence.Decide(claims, st.DeviceID, st.PlayerID, now), &claims
}

// licenceCause is the cause the token held gives, "" when it allows the
// upload or when no token is checked.
func (o *Ops) licenceCause(st *state.State) string {
	cause, _ := o.checkToken(st)
	return cause
}

// uploadCause is the licence cause that suspends the upload: the cause of
// the token held, else the last refusal of the Service.
func (o *Ops) uploadCause(st *state.State) string {
	if cause := o.licenceCause(st); cause != "" {
		return cause
	}
	return st.LicenceRefusal
}

// suspendedExport is the end of the messages that refuse a choice while the
// licence suspends the upload: what the player keeps, and how to get the
// saves of the account meanwhile (follow-up review of story 7.2, PARC-10).
const suspendedExport = "your version stays on this device and in the queue; to get the saves of the account meanwhile, run syncsave export --out DIR"

// unsentLicence refuses a choice of the player while a Version of this
// device for the Save waits in the queue and the licence suspends the
// upload (cause): syncsave sync cannot send it, so the message names the
// cause and the export instead.
func unsentLicence(cause string) *OpError {
	return opErr(CodeUnsentVersion, "a version of this device for this save waits in the queue and the licence suspends the upload (%s): it cannot be sent, nor the conflict decided, until the licence allows the upload again; %s", cause, suspendedExport)
}

// waitsUnsent reports whether a Version of this device for the Save of key
// waits in the queue.
func waitsUnsent(st *state.State, key protocol.SaveKey) bool {
	return slices.ContainsFunc(st.Queue, func(q state.QueueEntry) bool { return q.Key == key })
}

// localVersion reports whether prefix names a Version this device holds in
// a Conflict found here, or one that waits in its queue: the Service does
// not know it yet.
func localVersion(st *state.State, prefix string) bool {
	match := func(id string) bool { return strings.HasPrefix(strings.TrimPrefix(id, "sha256:"), prefix) }
	for _, sv := range st.Saves {
		if sv.LocalConflict == nil {
			continue
		}
		for _, v := range sv.LocalConflict.Versions {
			if match(v.VersionID) {
				return true
			}
		}
	}
	return slices.ContainsFunc(st.Queue, func(q state.QueueEntry) bool { return match(q.VersionID) })
}

// licenceStatus describes the licence for the status.
func (o *Ops) licenceStatus(st *state.State) LicenceStatus {
	cause, claims := o.checkToken(st)
	if cause == "" {
		cause = st.LicenceRefusal
	}
	ls := LicenceStatus{Checked: o.licenceChecked(), UploadSuspended: cause != "", Cause: cause}
	if claims != nil {
		ls.LicenceState = claims.LicenceState
		ls.ExpiresAt = copyID(&claims.ExpiresAt)
		ls.UploadUntil = copyID(claims.Rights.UploadUntil)
		ls.HostingUntil = copyID(claims.Rights.HostingUntil)
		if now, ok := o.lastServiceTime(st, claims); ok {
			ls.TrialDaysLeft = trialDaysLeft(claims, now)
			if end, err := parseOptTime(claims.Rights.HostingUntil); err == nil && !end.After(now) {
				ls.HostingEnded = true
				kept := licence.FormatTime(end.Add(hostingKept))
				ls.HostingKeptUntil = &kept
			}
		}
	}
	return ls
}

// lastServiceTime is the latest time of the Service seen: the one saved,
// the one seen in this process and the issued_at of the token held. Never
// the system time (INV-16); ok is false when none reads.
func (o *Ops) lastServiceTime(st *state.State, claims *protocol.LicenceClaims) (time.Time, bool) {
	var now time.Time
	if t, err := licence.ParseTime(st.LastServiceTime); err == nil {
		now = t
	}
	if t := o.serviceTime(); t.After(now) {
		now = t
	}
	if t, err := licence.ParseTime(claims.IssuedAt); err == nil && t.After(now) {
		now = t
	}
	return now, !now.IsZero()
}

// parseOptTime reads an optional time of a token.
func parseOptTime(s *string) (time.Time, error) {
	if s == nil {
		return time.Time{}, errors.New("no time")
	}
	return licence.ParseTime(*s)
}

// trialDaysLeft is the number of days of trial left at now, rounded up,
// never negative, as the account page of the Service counts them: the end
// of the trial is the end of the right to upload of a trial token. Nil
// outside a trial or without that end.
func trialDaysLeft(claims *protocol.LicenceClaims, now time.Time) *int {
	if claims.LicenceState != protocol.LicenceTrial {
		return nil
	}
	end, err := parseOptTime(claims.Rights.UploadUntil)
	if err != nil {
		return nil
	}
	days := 0
	if left := end.Sub(now); left > 0 {
		days = int((left + 24*time.Hour - 1) / (24 * time.Hour))
	}
	return &days
}

// withLicence gives the state of a Binding the licence cause: content that
// waits in the queue while the upload is suspended is local_changes with
// that cause, never an eighth state (E07-REQ-31); back to upload_pending
// once the licence allows the upload again.
func withLicence(s, cause, licenceCause string) (string, string) {
	switch {
	case s == StateUploadPending && licenceCause != "":
		return StateLocalChanges, licenceCause
	case s == StateLocalChanges && licenceCause == "" && protocol.IsLicenceRefusal(cause):
		return StateUploadPending, ""
	case s == StateLocalChanges && licenceCause != "" && protocol.IsLicenceRefusal(cause):
		// The cause changed since the last synchronisation (a trial that
		// ended, then a token that expired): the current one is shown.
		return StateLocalChanges, licenceCause
	}
	return s, cause
}

// licenceRefusal returns the licence code of a refusal of the Service (403
// with a licence code), "" for any other error.
func licenceRefusal(err error) string {
	var pe *service.ProblemError
	if errors.As(err, &pe) && pe.Status == 403 && protocol.IsLicenceRefusal(pe.Problem.Code) {
		return pe.Problem.Code
	}
	return ""
}
