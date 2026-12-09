package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/server/store"
)

// handleRoot redirects / to the language that the browser prefers (English
// by default), keeping the query string (E01-REQ-01).
func (s *server) handleRoot(w http.ResponseWriter, r *http.Request) {
	lang := negotiateLanguage(r.Header.Get("Accept-Language"))
	h := w.Header()
	h.Add("Vary", "Accept-Language")
	h.Set("Cache-Control", "no-store")
	h.Set("Location", withQuery("/"+lang, r.URL.RawQuery))
	w.WriteHeader(http.StatusFound)
}

func (s *server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte("ok\n"))
}

// handleLanguageSlash redirects /fr/ to /fr.
func (s *server) handleLanguageSlash(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	w.Header().Set("Location", withQuery("/"+lang, r.URL.RawQuery))
	w.WriteHeader(http.StatusMovedPermanently)
}

// handleFormAddress answers a GET on a form address. The address bar shows
// it after a form post, so a reload, a restored tab or a shared address must
// lead back to the page rather than to a 404.
func (s *server) handleFormAddress(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	w.Header().Set("Location", withQuery("/"+lang, r.URL.RawQuery))
	w.WriteHeader(http.StatusSeeOther)
}

// handleLanding renders the page (E01-REQ-01 to E01-REQ-05).
func (s *server) handleLanding(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	v := s.newView(lang, "", normalizeCommunity(r.URL.Query().Get("c")))
	v.Variant = s.titleVariant(w, r)
	s.render(w, r, http.StatusOK, pageLanding, v)
}

// handleSignup records a waitlist signup and shows the survey
// (E01-REQ-06 to E01-REQ-11). In order: invalid entries get the form back
// (422); a filled honeypot gets the survey screen but nothing is recorded
// (E01-REQ-52, E01-REQ-53); a client address over the limit gets the form
// back (429, E01-REQ-54, E01-REQ-55); otherwise the signup is recorded with
// the version of the consent text (E01-REQ-49). Neither invalid entries nor
// honeypots count towards the limit; duplicates do.
func (s *server) handleSignup(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.formError(w, r, err)
		return
	}

	rawEmail := r.PostForm.Get("email")
	email, emailOK := validEmail(rawEmail)
	consent := r.PostForm.Get("consent") == "yes"
	community := normalizeCommunity(r.PostForm.Get("c"))
	variant := r.PostForm.Get("variant")
	if !validVariant(variant) {
		variant = s.titleVariant(w, r)
	}

	if !emailOK || !consent {
		v := s.newView(lang, "", community)
		v.Variant = variant
		v.Form = formState{
			Email:        truncateForDisplay(strings.TrimSpace(rawEmail), maxEmailLength),
			Consent:      consent,
			EmailError:   !emailOK,
			ConsentError: !consent,
		}
		s.render(w, r, http.StatusUnprocessableEntity, pageLanding, v)
		return
	}

	if honeypotFilled(r.PostForm[honeypotField]) {
		s.log.LogAttrs(r.Context(), slog.LevelInfo, "waitlist honeypot filled, signup ignored",
			slog.String("request_id", RequestID(r.Context())),
		)
		v := s.newView(lang, "", community)
		v.Token = decoyToken()
		s.render(w, r, http.StatusOK, pageSurvey, v)
		return
	}

	s.forwardWarning.Check(r, s.trustedProxies, s.log)
	if ok, retryAfter, full := s.limiter.allow(clientKey(clientIP(r, s.trustedProxies))); !ok {
		msg := "waitlist signup limit reached"
		if full {
			msg = "waitlist signup limiter full, new client refused"
		}
		s.log.LogAttrs(r.Context(), slog.LevelWarn, msg,
			slog.String("request_id", RequestID(r.Context())),
		)
		w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds(retryAfter)))
		v := s.newView(lang, "", community)
		v.Variant = variant
		v.Form = formState{Email: email, Consent: true, LimitError: true, LimitFull: full}
		s.render(w, r, http.StatusTooManyRequests, pageLanding, v)
		return
	}

	token, _, err := s.store.CreateSignup(r.Context(), store.NewSignup{
		Email:          email,
		Language:       lang,
		TitleVariant:   variant,
		Community:      community,
		ConsentVersion: s.consentVersion,
	})
	if err != nil {
		s.logError(r, "create waitlist signup", err)
		s.renderError(w, r, http.StatusInternalServerError, errGeneric)
		return
	}

	// A new and an existing address get the same survey screen.
	v := s.newView(lang, "", community)
	v.Token = token
	s.render(w, r, http.StatusOK, pageSurvey, v)
}

// handleSurvey stores the survey answers, unless the visitor skipped it, and
// shows the confirmation (E01-REQ-11 to E01-REQ-13).
func (s *server) handleSurvey(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	if err := r.ParseForm(); err != nil {
		s.formError(w, r, err)
		return
	}

	if !r.PostForm.Has("skip") {
		token := r.PostForm.Get("token")
		answers := store.SurveyAnswers{
			Devices:   filterCodes(r.PostForm["devices"], deviceCodes),
			Emulators: filterCodes(r.PostForm["emulators"], emulatorCodes),
			Source:    cleanSource(r.PostForm.Get("source")),
		}
		empty := len(answers.Devices) == 0 && len(answers.Emulators) == 0 && answers.Source == ""
		// An unknown token, or an empty form, writes nothing.
		if validSurveyToken(token) && !empty {
			if _, err := s.store.SaveSurvey(r.Context(), token, answers); err != nil {
				s.logError(r, "save survey answers", err)
				s.renderError(w, r, http.StatusInternalServerError, errGeneric)
				return
			}
		}
	}

	v := s.newView(lang, "", normalizeCommunity(r.PostForm.Get("c")))
	v.ShareURL = s.publicURL + "/" + lang
	s.render(w, r, http.StatusOK, pageConfirmation, v)
}

// handleInfo renders the legal, privacy or contact page (E01-REQ-32).
func (s *server) handleInfo(path string, page *infoPage) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		lang := r.PathValue("lang")
		if !i18n.Supported(lang) {
			s.renderError(w, r, http.StatusNotFound, errNotFound)
			return
		}
		v := s.newView(lang, path, normalizeCommunity(r.URL.Query().Get("c")))
		v.Info = page
		s.render(w, r, http.StatusOK, pageInfo, v)
	}
}

// formError answers a form that could not be parsed: too large or malformed.
func (s *server) formError(w http.ResponseWriter, r *http.Request, err error) {
	status := http.StatusBadRequest
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		status = http.StatusRequestEntityTooLarge
	}
	s.renderError(w, r, status, errBadRequest)
}

func withQuery(path, rawQuery string) string {
	if rawQuery == "" {
		return path
	}
	return path + "?" + rawQuery
}
