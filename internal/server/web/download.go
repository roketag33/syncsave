package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/roketag33/syncsave/i18n"
	"github.com/roketag33/syncsave/internal/core/releasesign"
	"github.com/roketag33/syncsave/internal/server/releases"
)

// PublishedReleases reads the published release, its signature checked with
// keys. internal/server/releases implements it on the releases folder.
type PublishedReleases interface {
	Published(ctx context.Context, keys *releasesign.KeySet) (releases.Published, error)
}

// Download configures the download page (story 4.7).
type Download struct {
	// Releases is the published release. Nil: the page says that no version
	// is available.
	Releases PublishedReleases
	// Keys are the distribution keys the page trusts. Empty or nil: no
	// version is available (E04-REQ-114).
	Keys *releasesign.KeySet
	// Public announces the page: the home page links to it and search
	// engines may index it. False: the page exists at its address only
	// (E04-REQ-117 to E04-REQ-120).
	Public bool
}

// downloadPage is the state of the download page.
type downloadPage struct {
	// Version is the version of the verified manifest; empty when none is
	// available.
	Version string
	// Platforms are the platforms offered, in the order of the page.
	Platforms []platformFile
}

// platformFile is one platform of the page and its published file.
type platformFile struct {
	platform
	// Href is the public address of the file, /v1/releases/files/{name}.
	Href   string
	Size   string
	SHA256 string
}

// platform is a platform of the page, the file that installs it and its
// steps.
type platform struct {
	ID       string
	Kind     string
	Target   string
	StepKeys []string
	// SmartScreen explains the alert of Windows about an installer that no
	// certificate signs (E04-REQ-116). The Service does not look into the
	// installer: remove the text once it is signed (OQ-24).
	SmartScreen bool
	// Gatekeeper explains that a Mac refuses the first opening of an
	// application without an account of Apple: remove the text once it has one.
	Gatekeeper bool
}

// platforms are the platforms a player installs by hand. The Daemon alone
// (kind daemon) is left out: it serves the updates.
var platforms = []platform{
	{ID: "windows", Kind: releasesign.KindDesktop, Target: releasesign.TargetWindowsAMD64, StepKeys: stepKeys("windows", 3), SmartScreen: true},
	{ID: "mac", Kind: releasesign.KindDesktop, Target: releasesign.TargetDarwinUniversal, StepKeys: stepKeys("mac", 4), Gatekeeper: true},
	{ID: "linux", Kind: releasesign.KindDesktop, Target: releasesign.TargetLinuxAMD64, StepKeys: stepKeys("linux", 4)},
	{ID: "steamdeck", Kind: releasesign.KindDecky, Target: releasesign.TargetLinuxAMD64, StepKeys: stepKeys("steamdeck", 5)},
	{ID: "muos", Kind: releasesign.KindMuOS, Target: releasesign.TargetLinuxARM64, StepKeys: stepKeys("muos", 3)},
	{ID: "android", Kind: releasesign.KindAndroid, Target: releasesign.TargetAndroidARM64, StepKeys: stepKeys("android", 3)},
}

// stepKeys returns the message keys of the n steps of a platform.
func stepKeys(id string, n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = "download." + id + "_step_" + strconv.Itoa(i+1)
	}
	return keys
}

func (s *server) registerDownload(mux *http.ServeMux) {
	mux.HandleFunc("GET /download", s.handleDownloadRoot)
	mux.HandleFunc("GET /{lang}/download", s.handleDownload)
}

// handleDownloadRoot redirects /download to the page in the language the
// browser prefers, as /buy.
func (s *server) handleDownloadRoot(w http.ResponseWriter, r *http.Request) {
	lang := negotiateLanguage(r.Header.Get("Accept-Language"))
	h := w.Header()
	h.Add("Vary", "Accept-Language")
	h.Set("Cache-Control", "no-store")
	h.Set("Location", withQuery("/"+lang+"/download", r.URL.RawQuery))
	w.WriteHeader(http.StatusFound)
}

// handleDownload renders the download page (E04-REQ-108 to E04-REQ-120).
// Whatever is published, the page answers 200: without a version it leads
// to the waitlist.
func (s *server) handleDownload(w http.ResponseWriter, r *http.Request) {
	lang := r.PathValue("lang")
	if !i18n.Supported(lang) {
		s.renderError(w, r, http.StatusNotFound, errNotFound)
		return
	}
	v := s.newView(lang, "/download", normalizeCommunity(r.URL.Query().Get("c")))
	v.NoIndex = !s.download.Public
	v.Download = s.publishedDownload(r, lang)
	s.render(w, r, http.StatusOK, pageDownload, v)
}

// publishedDownload returns what the page offers: the platforms whose file
// is named by a manifest signed by a trusted key and is in the folder with
// the size it gives. Nothing of a manifest is shown before its signature is
// checked. The operator reads in the log why a version is not shown.
func (s *server) publishedDownload(r *http.Request, lang string) *downloadPage {
	page := &downloadPage{}
	if s.download.Releases == nil {
		return page
	}
	published, err := s.download.Releases.Published(r.Context(), s.download.Keys)
	var refused *releasesign.Error
	switch {
	case errors.Is(err, releases.ErrNotFound), errors.Is(err, context.Canceled):
		return page
	case errors.As(err, &refused):
		s.log.LogAttrs(r.Context(), slog.LevelWarn, "published release not offered for download",
			slog.String("request_id", RequestID(r.Context())),
			slog.String("code", refused.Code),
		)
		return page
	case err != nil:
		s.logError(r, "read published release", err)
		return page
	}
	if len(published.Missing) > 0 {
		s.log.LogAttrs(r.Context(), slog.LevelWarn, "release files missing or of another size",
			slog.String("request_id", RequestID(r.Context())),
			slog.String("files", strings.Join(published.Missing, " ")),
		)
	}
	page.Version = published.Version
	for _, p := range platforms {
		for _, f := range published.Files {
			if f.Kind != p.Kind || f.Target != p.Target {
				continue
			}
			page.Platforms = append(page.Platforms, platformFile{
				platform: p,
				Href:     "/v1/releases/files/" + f.Name,
				Size:     readableSize(s.cat, lang, f.Size),
				SHA256:   f.SHA256,
			})
		}
	}
	return page
}

// sizeUnits are the units of readableSize, from the smallest.
var sizeUnits = []string{"download.size_kb", "download.size_mb", "download.size_gb"}

// readableSize writes a size in kB, MB or GB (powers of 1000, as browsers
// and file managers of most systems do), with one decimal and the decimal
// mark of the language. Anything under 100 bytes counts as 0.1 kB.
func readableSize(cat *i18n.Catalog, lang string, size int64) string {
	// Tenths of the unit, rounded to the nearest.
	tenths, unit := (size+50)/100, 0
	for tenths >= 10000 && unit < len(sizeUnits)-1 {
		unit++
		tenths = (tenths + 500) / 1000
	}
	tenths = max(tenths, 1)
	mark := ","
	if lang == "en" {
		mark = "."
	}
	n := strconv.FormatInt(tenths/10, 10)
	if d := tenths % 10; d != 0 {
		n += mark + strconv.FormatInt(d, 10)
	}
	return cat.T(lang, sizeUnits[unit], "size", n)
}
