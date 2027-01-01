// Package adapters parses and validates the catalogue of Adapters (AD-09).
// An Adapter is data: root folders by OS, the layout of save folders, the
// patterns of save files, the key family and the translation strategy. A new
// strategy needs a new Daemon; a new path or emulator does not.
//
// The JSON format, version 0, is described by
// contracts/catalog/adapter.schema.json. Parse also checks what a schema
// cannot express: regular expressions compile, the layout holds {profile}
// and {title_id} once each (none for retroarch_rom, {save_data_id} alone for
// ryujinx_imkvdb, {title_id} alone for title_folder, none for
// memory_card_file, dolphin_gci and port_folder, disc.go and port.go; "."
// for melonds_sav, melonds.go;
// alt_save_layout follows the rules of save_layout and is for
// eden_profile_uuid only; game_id and game_name are for port_folder only, the
// one Game of a port), and no root, layout or
// save pattern, nor a root joined to the layout, reaches a folder or a file
// of the deny list of the Core (keys, firmware, installed content,
// nand/system, ROMs: INV-2); every ROM extension a retroarch_rom Adapter
// declares is on that deny list. A received catalogue goes through the same
// Parse as the embedded one.
package adapters

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/roketag33/syncsave/catalog"
	"github.com/roketag33/syncsave/internal/core/imkvdb"
	"github.com/roketag33/syncsave/internal/core/romhash"
	"github.com/roketag33/syncsave/internal/core/scope"
	"github.com/roketag33/syncsave/internal/protocol"
)

// FormatVersion is the only catalogue format this Core reads.
const FormatVersion = 0

// Layout placeholders.
const (
	ProfileSegment = "{profile}"
	TitleSegment   = "{title_id}"
)

// Key families and translation strategies compiled into the Core.
const (
	KeyFamilySwitchTitleID  = "switch-title-id"
	StrategyEdenProfileUUID = "eden_profile_uuid"
	// KeyFamilyROMHash names a Game by the rcheevos hash of its ROM (story
	// 3.5, package romhash): 32 lower-case hex digits.
	KeyFamilyROMHash = "rom-hash"
	// StrategyRetroArchROM finds one save file per ROM in a shared folder,
	// as RetroArch keeps its .srm files, and identifies it by the hash of its
	// ROM (package detect).
	StrategyRetroArchROM = "retroarch_rom"
	// StrategyRyujinxIMKVDB finds the save folders of a Ryujinx fork by its
	// imkvdb index, which ties a TitleID and a profile to a SaveDataId of the
	// device (story 3.2, package imkvdb); the layout names the folder of a
	// SaveDataId by SaveDataSegment.
	StrategyRyujinxIMKVDB = "ryujinx_imkvdb"
)

// SaveDataSegment is the placeholder of the SaveDataId in the layout of a
// ryujinx_imkvdb Adapter: 16 lower-case hex digits read from the index.
const SaveDataSegment = "{save_data_id}"

// saveDataProbe fills SaveDataSegment when the deny list judges a layout.
const saveDataProbe = "0000000000000001"

// RetroArchProfile is the only profile of a retroarch_rom Adapter: RetroArch
// has no profile folder, its profile_pattern must accept this name.
const RetroArchProfile = "retroarch"

// RetroArchTitlePattern is the title_pattern of a retroarch_rom Adapter: a
// ROM hash, or the reference read from the name of a ROM-less save.
const RetroArchTitlePattern = `^[0-9A-Za-z._-]{1,64}$`

// RetroArchSavePattern is the save pattern of a retroarch_rom Adapter:
// one .srm file per ROM, written by RetroArch itself.
const RetroArchSavePattern = "*.srm"

// RetroArchSavPattern is the save pattern of the cores that write their save
// themselves, next to the .srm files of the others (melonDS, story 3.7).
const RetroArchSavPattern = "*.sav"

var (
	knownKeyFamilies = map[string]bool{
		KeyFamilySwitchTitleID: true, KeyFamilyROMHash: true,
		KeyFamilyDiscSerial: true, KeyFamilyMemoryCard: true,
		KeyFamilyPort: true,
	}
	knownStrategies = map[string]bool{
		StrategyEdenProfileUUID: true, StrategyRetroArchROM: true, StrategyRyujinxIMKVDB: true,
		StrategyTitleFolder: true, StrategyMemoryCardFile: true, StrategyDolphinGCI: true,
		StrategyPortFolder: true, StrategyMelonDS: true, StrategyROMSave: true,
	}

	romExtensionPattern = regexp.MustCompile(`^\.[a-z0-9]{1,8}$`)

	idPattern       = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	systemPattern   = regexp.MustCompile(`^[a-z0-9]{1,32}$`)
	familyPattern   = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)+$`)
	slotPattern     = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	goosPattern     = regexp.MustCompile(`^[a-z0-9]+$`)
	versionPattern  = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	rootPattern     = regexp.MustCompile(`^\{[A-Z_][A-Z0-9_]*\}(/[^/{}]+)+$`)
	variablePattern = regexp.MustCompile(`\{([A-Z_][A-Z0-9_]*)\}`)
)

// Catalog is a parsed and validated catalogue.
type Catalog struct {
	FormatVersion    int       `json:"format_version"`
	CatalogVersion   int       `json:"catalog_version"`
	MinDaemonVersion string    `json:"min_daemon_version"`
	Adapters         []Adapter `json:"adapters"`
	// CompatibleFormatFamilies groups format families whose saves are the
	// same Save (E02-REQ-32); each family is in one group at most. Empty in
	// the embedded catalogue.
	CompatibleFormatFamilies [][]string `json:"compatible_format_families,omitempty"`
	// GameNames gives the name of a Game: key family, then canonical id,
	// then name (story 3.3, AD-09). Empty in the embedded catalogue; names
	// arrive by a signed catalogue.
	GameNames map[string]map[string]string `json:"game_names,omitempty"`
	// Firmwares are the alternative firmwares the Daemon recognises by
	// markers of the file system (story 6.1, E06-REQ-07): the first whose
	// marker exists on a device of its OS is the firmware of that device.
	Firmwares []Firmware `json:"firmwares,omitempty"`
	// AndroidApps are the emulators of Android devices (story 10.4).
	AndroidApps []AndroidApp `json:"android_apps,omitempty"`
	// CoverSources are the sites a Daemon may ask for the covers of the games
	// (AD-27), by the ids of package covers, which holds their addresses. One
	// that is not here is not called; a Daemon leaves out an id it does not know.
	CoverSources []string `json:"cover_sources,omitempty"`
}

// Firmware is an alternative firmware of a handheld (muOS...).
type Firmware struct {
	ID string `json:"id"`
	// OS is the GOOS of the devices that run it.
	OS string `json:"os"`
	// Markers are root templates ({VAR}/folder...) of files or folders
	// that only this firmware holds; one is enough.
	Markers []string `json:"markers"`
}

// FirmwareRoot is a root of an Adapter proper to a firmware (E06-REQ-08):
// the folder, the folder of the save files under it, and the folders of
// the ROMs, read only for their hash (INV-2).
type FirmwareRoot struct {
	Root       string   `json:"root"`
	SaveLayout string   `json:"save_layout"`
	Content    []string `json:"content,omitempty"`
}

// RetroArchGroup names every Adapter of RetroArch at once in prepare and
// finish (story 6.1): the hook of a firmware launches RetroArch without
// knowing which core runs.
const RetroArchGroup = "retroarch"

// InRetroArch reports whether the emulator is a core of RetroArch: a
// retroarch_rom Adapter, or one of a core that keeps folders of its own, whose
// id starts with "retroarch-".
func (a *Adapter) InRetroArch() bool {
	return a.TranslationStrategy == StrategyRetroArchROM || strings.HasPrefix(a.ID, RetroArchGroup+"-")
}

// Program is the name of the emulator as the player knows it: "Dolphin" for
// "Dolphin (Wii)". The Adapters of one program read one folder.
func (a *Adapter) Program() string {
	name, _, _ := strings.Cut(a.DisplayName, " (")
	return name
}

// Group returns the Adapters that name resolves to for prepare and finish:
// RetroArchGroup gives every Adapter of RetroArch (a superset of the
// Adapter of that id, the generic one), any other name the Adapter of that
// id; nil when none.
func (c *Catalog) Group(name string) []*Adapter {
	if name == RetroArchGroup {
		var out []*Adapter
		for i := range c.Adapters {
			if c.Adapters[i].InRetroArch() {
				out = append(out, &c.Adapters[i])
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if a, ok := c.Lookup(name); ok {
		return []*Adapter{a}
	}
	return nil
}

// Adapter describes one emulator.
type Adapter struct {
	ID                  string              `json:"id"`
	DisplayName         string              `json:"display_name"`
	System              string              `json:"system"`
	FormatFamily        string              `json:"format_family"`
	KeyFamily           string              `json:"key_family"`
	TranslationStrategy string              `json:"translation_strategy"`
	Slot                string              `json:"slot"`
	Roots               map[string][]string `json:"roots"`
	SaveLayout          string              `json:"save_layout"`
	// AltSaveLayout is, for eden_profile_uuid only, a second layout of the
	// same rules as SaveLayout whose profile folder holds the raw form of the
	// profile (its 16 bytes in memory order, lower case: the main layout
	// writes them in reverse order). Each save folder is read and written
	// where it exists; when both layouts hold a game of a profile, the second
	// one is used, as Eden does (story 3.2, E03-REQ-27).
	AltSaveLayout string `json:"alt_save_layout,omitempty"`
	// GameID and GameName are for port_folder only (story 3.4, port.go): the
	// canonical id of the one Game of the port, upper case, and its name.
	GameID           string              `json:"game_id,omitempty"`
	GameName         string              `json:"game_name,omitempty"`
	ProfilePattern   string              `json:"profile_pattern"`
	TitlePattern     string              `json:"title_pattern"`
	SavePatterns     []string            `json:"save_patterns"`
	Processes        map[string][]string `json:"processes,omitempty"`
	StabilitySeconds int                 `json:"stability_seconds"`
	// CoreNames, ROMExtensions and ROMHash are for retroarch_rom only.
	// CoreNames are the names RetroArch gives the cores of this Adapter: the
	// folder of its saves when they are sorted by core, and the core file of
	// the core_path of a playlist entry (else its core_name), compared in the
	// form of NormalizeCore. Empty: the generic Adapter of the cores no
	// Adapter names, whose saves stay held (story 3.5).
	CoreNames []string `json:"core_names,omitempty"`
	// ROMExtensions are the extensions of the ROMs of these cores, searched
	// in the content folder; each one is on the deny list of the Core.
	ROMExtensions []string `json:"rom_extensions,omitempty"`
	// ROMHash is the rule of package romhash for these ROMs.
	ROMHash string `json:"rom_hash,omitempty"`
	// SaveFolderSettings and ROMFolderSettings are for rom_sav only (romsav.go):
	// where the settings of the emulator name the folder of its saves and the
	// folders, or the files, of its ROMs, as "<file under the root>:<section>/<key>"
	// of an INI file, in lower case.
	SaveFolderSettings []string `json:"save_folder_settings,omitempty"`
	ROMFolderSettings  []string `json:"rom_folder_settings,omitempty"`
	// Portable are the folders where the emulator keeps its data beside its own
	// executable, "." for the one of the executable: tried, in this order, once
	// the device saw from where the emulator starts (detect.Env.Programs).
	Portable []string `json:"portable,omitempty"`
	// Retired: the emulator is no longer made, and others took its players
	// with a copy of its saves. The save of a game that one of them, of the same
	// system and Save family, has on the device is left out: it is what the
	// player left behind, not another progress to decide on, as long as nothing
	// shows that the emulator is still in use (detect.Emulator.LeftOut).
	Retired bool `json:"retired,omitempty"`
	// FirmwareRoots are, by firmware id, roots tried before the roots of
	// the OS of that firmware (story 6.1, E06-REQ-08); retroarch_rom only.
	FirmwareRoots map[string][]FirmwareRoot `json:"firmware_roots,omitempty"`

	profileRE *regexp.Regexp
	titleRE   *regexp.Regexp
}

// Parse decodes and validates a catalogue. Unknown fields are errors: a
// catalogue the Core does not fully understand is not used.
func Parse(data []byte) (*Catalog, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var c Catalog
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("catalogue: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("catalogue: unexpected data after the JSON object")
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("catalogue: %w", err)
	}
	return &c, nil
}

// Embedded returns the base catalogue embedded in the binary.
func Embedded() (*Catalog, error) { return Parse(catalog.V0()) }

// SaveFamily returns the format family that names the Save of a family in
// a Save key: the first family of its group of compatible families, or the
// family itself when no group holds it. A group only grows at its end, so
// that adding a family never renames the Saves that exist.
func (c *Catalog) SaveFamily(f string) string {
	for _, group := range c.CompatibleFormatFamilies {
		if slices.Contains(group, f) {
			return group[0]
		}
	}
	return f
}

// Lookup returns the Adapter with the given id.
func (c *Catalog) Lookup(id string) (*Adapter, bool) {
	for i := range c.Adapters {
		if c.Adapters[i].ID == id {
			return &c.Adapters[i], true
		}
	}
	return nil, false
}

func (c *Catalog) validate() error {
	if c.FormatVersion != FormatVersion {
		return fmt.Errorf("format_version %d is not supported (want %d)", c.FormatVersion, FormatVersion)
	}
	if c.CatalogVersion < 1 {
		return errors.New("catalog_version must be at least 1")
	}
	if !versionPattern.MatchString(c.MinDaemonVersion) {
		return fmt.Errorf("min_daemon_version %q is not MAJOR.MINOR.PATCH", c.MinDaemonVersion)
	}
	if len(c.Adapters) == 0 {
		return errors.New("no adapter")
	}
	if err := validateFamilies(c.CompatibleFormatFamilies); err != nil {
		return err
	}
	if err := validateGameNames(c.GameNames); err != nil {
		return err
	}
	for i, id := range c.CoverSources {
		if !idPattern.MatchString(id) || len(id) > 32 || slices.Contains(c.CoverSources[:i], id) {
			return fmt.Errorf("cover_sources: %q is not an id, or is there twice", id)
		}
	}
	seen := map[string]bool{}
	for i := range c.Adapters {
		a := &c.Adapters[i]
		if err := a.validate(); err != nil {
			return fmt.Errorf("adapter %d (%q): %w", i, a.ID, err)
		}
		if seen[a.ID] {
			return fmt.Errorf("adapter id %q is used twice", a.ID)
		}
		seen[a.ID] = true
	}
	if err := c.validateGroupStrategies(); err != nil {
		return err
	}
	if err := c.validatePortGames(); err != nil {
		return err
	}
	if err := c.validateFirmwares(); err != nil {
		return err
	}
	if err := c.validateAndroidApps(); err != nil {
		return err
	}
	return c.validateCores()
}

// validateFirmwares checks the firmwares and the firmware roots of the
// Adapters: ids known and unique, markers and roots as root templates, a
// root off the deny list with its save layout (and every core folder under
// it), the layout as the save_layout of retroarch_rom, the content folders
// as root templates. The content folders hold ROMs on purpose: the Daemon
// reads them for their hash only, never into a Version (INV-2), so the
// deny list does not judge them.
func (c *Catalog) validateFirmwares() error {
	known := map[string]string{}
	for i, f := range c.Firmwares {
		switch {
		case !idPattern.MatchString(f.ID) || len(f.ID) > 64:
			return fmt.Errorf("firmwares[%d]: id %q must be lower-case words joined by '-'", i, f.ID)
		case known[f.ID] != "":
			return fmt.Errorf("firmwares: id %q is used twice", f.ID)
		case !goosPattern.MatchString(f.OS):
			return fmt.Errorf("firmwares[%d]: os %q is not a GOOS", i, f.OS)
		case len(f.Markers) == 0:
			return fmt.Errorf("firmwares[%d]: no marker", i)
		}
		for _, m := range f.Markers {
			if err := validateTemplate(m); err != nil {
				return fmt.Errorf("firmwares[%d]: marker %w", i, err)
			}
		}
		known[f.ID] = f.OS
	}
	for i := range c.Adapters {
		a := &c.Adapters[i]
		if len(a.FirmwareRoots) > 0 && a.TranslationStrategy != StrategyRetroArchROM {
			return fmt.Errorf("adapter %q: firmware_roots need translation_strategy %q", a.ID, StrategyRetroArchROM)
		}
		for fw, roots := range a.FirmwareRoots {
			if known[fw] == "" {
				return fmt.Errorf("adapter %q: firmware_roots names the unknown firmware %q", a.ID, fw)
			}
			if len(roots) == 0 {
				return fmt.Errorf("adapter %q: firmware_roots[%s] is empty", a.ID, fw)
			}
			for _, r := range roots {
				if err := validateTemplate(r.Root); err != nil {
					return fmt.Errorf("adapter %q: firmware_roots[%s]: root %w", a.ID, fw, err)
				}
				if err := validateFolder(r.SaveLayout); err != nil {
					return fmt.Errorf("adapter %q: firmware_roots[%s]: %w", a.ID, fw, err)
				}
				_, rest, _ := strings.Cut(r.Root, "}/")
				if scope.Denied(rest) || scope.Denied(rest+"/"+r.SaveLayout) {
					return fmt.Errorf("adapter %q: firmware_roots[%s]: %q reaches a folder of the deny list", a.ID, fw, r.Root)
				}
				for _, core := range a.CoreNames {
					if scope.Denied(rest + "/" + r.SaveLayout + "/" + core) {
						return fmt.Errorf("adapter %q: firmware_roots[%s]: %q reaches a folder of the deny list (core %q)", a.ID, fw, r.Root, core)
					}
				}
				for _, ct := range r.Content {
					if err := validateTemplate(ct); err != nil {
						return fmt.Errorf("adapter %q: firmware_roots[%s]: content %w", a.ID, fw, err)
					}
				}
			}
		}
	}
	return nil
}

// validateTemplate checks a template of a folder: {VARIABLE}/folder[/...]
// without "." nor "..".
func validateTemplate(tpl string) error {
	if !rootPattern.MatchString(tpl) {
		return fmt.Errorf("%q must be {VARIABLE}/folder[/folder...]", tpl)
	}
	for _, seg := range strings.Split(tpl, "/")[1:] {
		if seg == "." || seg == ".." {
			return fmt.Errorf("%q must not contain %q", tpl, seg)
		}
	}
	return nil
}

// FirmwareRootsOf returns the roots of a for a firmware; none for "".
func (a *Adapter) FirmwareRootsOf(firmware string) []FirmwareRoot {
	if firmware == "" {
		return nil
	}
	return a.FirmwareRoots[firmware]
}

// validateGroupStrategies refuses a group of compatible families whose
// Adapters do not all give their Versions the same shape (VersionFile): a
// Version of one file (save.srm, card.ps2, save.gci) and a Version of a
// folder, or of another file, never name the same Save.
func (c *Catalog) validateGroupStrategies() error {
	for i, group := range c.CompatibleFormatFamilies {
		files := map[string]bool{}
		for j := range c.Adapters {
			a := &c.Adapters[j]
			if slices.Contains(group, a.FormatFamily) {
				files[a.VersionFile()] = true
			}
		}
		if len(files) > 1 {
			return fmt.Errorf("compatible_format_families[%d]: a group mixes families whose Versions differ (a file of another name, or a folder)", i)
		}
	}
	return nil
}

// validateCores checks that a save file of RetroArch belongs to one Adapter
// at most: a core is named by one retroarch_rom Adapter, and one generic
// Adapter at most takes the cores no Adapter names.
func (c *Catalog) validateCores() error {
	owner := map[string]string{}
	generic := ""
	for i := range c.Adapters {
		a := &c.Adapters[i]
		if a.TranslationStrategy != StrategyRetroArchROM {
			continue
		}
		if len(a.CoreNames) == 0 {
			if generic != "" {
				return fmt.Errorf("adapters %q and %q both take the unknown cores of RetroArch", generic, a.ID)
			}
			generic = a.ID
		}
		for _, core := range a.CoreNames {
			k := NormalizeCore(core)
			if other, ok := owner[k]; ok {
				return fmt.Errorf("core %q is named by adapters %q and %q", core, other, a.ID)
			}
			owner[k] = a.ID
		}
	}
	return nil
}

// UnknownCores reports whether a is the generic Adapter of RetroArch, which
// takes the saves of the cores no Adapter names (story 3.5).
func (a *Adapter) UnknownCores() bool {
	return a.TranslationStrategy == StrategyRetroArchROM && len(a.CoreNames) == 0
}

// HasCore reports whether a names the RetroArch core name, compared in
// the form of NormalizeCore.
func (a *Adapter) HasCore(name string) bool {
	n := NormalizeCore(name)
	return slices.ContainsFunc(a.CoreNames, func(c string) bool { return NormalizeCore(c) == n })
}

// NormalizeCore is the form in which core names are compared: lower case,
// spaces and "-" turned into "_". The sort folder of RetroArch holds the
// library name ("Genesis Plus GX") and a playlist the core file
// ("genesis_plus_gx_libretro.so"): both give "genesis_plus_gx".
func NormalizeCore(name string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return '_'
		}
		return r
	}, strings.ToLower(name))
}

func (a *Adapter) validate() error {
	switch {
	case !idPattern.MatchString(a.ID) || len(a.ID) > 64:
		return errors.New("id must be lower-case words joined by '-'")
	case strings.TrimSpace(a.DisplayName) == "" || len(a.DisplayName) > 64:
		return errors.New("display_name must have 1 to 64 characters")
	case !systemPattern.MatchString(a.System):
		return fmt.Errorf("system %q is not a short lower-case code", a.System)
	case !familyPattern.MatchString(a.FormatFamily) || len(a.FormatFamily) > 64:
		return fmt.Errorf("format_family %q is not <system>-<format>", a.FormatFamily)
	case !knownKeyFamilies[a.KeyFamily]:
		return fmt.Errorf("key_family %q is unknown to this Daemon", a.KeyFamily)
	case !knownStrategies[a.TranslationStrategy]:
		return fmt.Errorf("translation_strategy %q is unknown to this Daemon", a.TranslationStrategy)
	case !slotPattern.MatchString(a.Slot), !protocol.ValidBaseSlot(a.Slot):
		return fmt.Errorf("slot %q is invalid", a.Slot)
	case a.StabilitySeconds < 0 || a.StabilitySeconds > 3600:
		return errors.New("stability_seconds must be between 0 and 3600")
	}
	if err := validateRoots(a.Roots); err != nil {
		return err
	}
	var err error
	switch a.TranslationStrategy {
	case StrategyRetroArchROM:
		err = validateFolder(a.SaveLayout)
	case StrategyRyujinxIMKVDB:
		err = a.validateIndexFields()
	case StrategyTitleFolder, StrategyMemoryCardFile, StrategyDolphinGCI:
		err = a.validateDiscLayout()
	case StrategyPortFolder:
		err = validatePortLayout(a.SaveLayout)
	case StrategyMelonDS:
		err = validateMelonDSLayout(a.SaveLayout)
	case StrategyROMSave:
		err = validateROMSaveLayout(a.SaveLayout)
	default:
		err = validateLayout(a.SaveLayout)
	}
	if err != nil {
		return err
	}
	for _, dir := range a.Portable {
		if dir == "." {
			continue
		}
		if err := validateFolder(dir); err != nil {
			return fmt.Errorf("portable: %w", err)
		}
	}
	if a.AltSaveLayout != "" {
		if a.TranslationStrategy != StrategyEdenProfileUUID {
			return fmt.Errorf("alt_save_layout needs translation_strategy %q", StrategyEdenProfileUUID)
		}
		if err := validateLayout(a.AltSaveLayout); err != nil {
			return fmt.Errorf("alt_save_layout: %w", err)
		}
	}
	if a.profileRE, err = compileAnchored("profile_pattern", a.ProfilePattern); err != nil {
		return err
	}
	if a.titleRE, err = compileAnchored("title_pattern", a.TitlePattern); err != nil {
		return err
	}
	if a.TranslationStrategy == StrategyRyujinxIMKVDB {
		// The forms the index gives: a pattern that refuses them would find
		// nothing.
		if p := imkvdb.Profile(0x0123456789abcdef, 0xfedcba9876543210); !a.MatchProfile(p) {
			return fmt.Errorf("profile_pattern %q must accept %q", a.ProfilePattern, p)
		}
		if title := imkvdb.Title(0x0100ABCDEF012000); !a.MatchTitle(title) {
			return fmt.Errorf("title_pattern %q must accept %q", a.TitlePattern, title)
		}
	}
	if err := a.validateROMFields(); err != nil {
		return err
	}
	if err := a.validateMelonDSFields(); err != nil {
		return err
	}
	if err := a.validateROMSaveFields(); err != nil {
		return err
	}
	if err := a.validateDiscFields(); err != nil {
		return err
	}
	if err := a.validatePortFields(); err != nil {
		return err
	}
	if err := a.validateReach(); err != nil {
		return err
	}
	if len(a.SavePatterns) == 0 {
		return errors.New("save_patterns must not be empty")
	}
	for _, p := range a.SavePatterns {
		if err := scope.ValidPattern(p); err != nil {
			return fmt.Errorf("save_patterns: %w", err)
		}
		// INV-2: a pattern that names a denied folder or file (keys/**,
		// **/*.nsp) is refused, although the deny list would filter its files.
		if scope.Denied(p) {
			return fmt.Errorf("save_patterns: %q targets a folder or file of the deny list", p)
		}
	}
	for goos, names := range a.Processes {
		if !goosPattern.MatchString(goos) {
			return fmt.Errorf("processes: %q is not a GOOS", goos)
		}
		for _, n := range names {
			if strings.TrimSpace(n) == "" {
				return fmt.Errorf("processes[%s]: empty process name", goos)
			}
		}
	}
	return nil
}

// validateFamilies checks the groups of compatible format families: at
// least two valid families each, and no family in two groups.
func validateFamilies(groups [][]string) error {
	seen := map[string]bool{}
	for i, group := range groups {
		if len(group) < 2 {
			return fmt.Errorf("compatible_format_families[%d]: a group holds at least two families", i)
		}
		for _, f := range group {
			if !familyPattern.MatchString(f) || len(f) > 64 {
				return fmt.Errorf("compatible_format_families[%d]: %q is not <system>-<format>", i, f)
			}
			if seen[f] {
				return fmt.Errorf("compatible_format_families: %q is in two groups or twice in one", f)
			}
			seen[f] = true
		}
	}
	return nil
}

func validateRoots(roots map[string][]string) error {
	if len(roots) == 0 {
		return errors.New("roots must name at least one GOOS")
	}
	for goos, templates := range roots {
		if !goosPattern.MatchString(goos) {
			return fmt.Errorf("roots: %q is not a GOOS", goos)
		}
		if len(templates) == 0 {
			return fmt.Errorf("roots[%s]: no template", goos)
		}
		for _, tpl := range templates {
			if !rootPattern.MatchString(tpl) {
				return fmt.Errorf("roots[%s]: %q must be {VARIABLE}/folder[/folder...]", goos, tpl)
			}
			for _, seg := range strings.Split(tpl, "/")[1:] {
				if seg == "." || seg == ".." {
					return fmt.Errorf("roots[%s]: %q must not contain %q", goos, tpl, seg)
				}
			}
			// INV-2, AD-11: the folders after {VAR} never name a key, firmware
			// or system folder, nor a ROM.
			_, rest, _ := strings.Cut(tpl, "}/")
			if scope.Denied(rest) {
				return fmt.Errorf("roots[%s]: %q reaches a folder or file of the deny list", goos, tpl)
			}
		}
	}
	return nil
}

// validateLayout checks the save layout: relative, '/'-separated, {profile}
// then {title_id} as whole segments, once each, and no system or key folder
// on the way (AD-11: the root of an Adapter never holds such a folder).
func validateLayout(layout string) error {
	if layout == "" || strings.HasPrefix(layout, "/") || strings.Contains(layout, "\\") {
		return fmt.Errorf("save_layout %q must be a relative '/' path", layout)
	}
	lower := strings.ToLower(layout)
	if lower == "nand/system" || strings.HasPrefix(lower, "nand/system/") {
		return fmt.Errorf("save_layout %q must not start with nand/system", layout)
	}
	profiles, titles := 0, 0
	for _, seg := range strings.Split(layout, "/") {
		switch {
		case seg == "" || seg == "." || seg == "..":
			return fmt.Errorf("save_layout %q has an invalid segment %q", layout, seg)
		case strings.EqualFold(seg, "keys"):
			return fmt.Errorf("save_layout %q must not contain a keys folder", layout)
		case seg == ProfileSegment:
			profiles++
		case seg == TitleSegment:
			if profiles == 0 {
				return fmt.Errorf("save_layout %q: %s must come after %s", layout, TitleSegment, ProfileSegment)
			}
			titles++
		case strings.ContainsAny(seg, "{}"):
			return fmt.Errorf("save_layout %q: unknown placeholder in %q", layout, seg)
		}
	}
	if profiles != 1 || titles != 1 {
		return fmt.Errorf("save_layout %q must hold %s and %s once each", layout, ProfileSegment, TitleSegment)
	}
	// INV-2: with the placeholders filled, the layout is not on the deny list
	// (nand/system anywhere, keys, firmware, registered...).
	if scope.Denied(layoutProbe.Replace(layout)) {
		return fmt.Errorf("save_layout %q reaches a folder of the deny list", layout)
	}
	return nil
}

// validateFolder checks the save layout of a retroarch_rom Adapter: the
// relative '/' path of the folder that holds the save files, without a
// placeholder, without a system or key folder and off the deny list.
func validateFolder(layout string) error {
	if layout == "" || strings.HasPrefix(layout, "/") || strings.Contains(layout, "\\") {
		return fmt.Errorf("save_layout %q must be a relative '/' path", layout)
	}
	if strings.ContainsAny(layout, "{}") {
		return fmt.Errorf("save_layout %q takes no placeholder", layout)
	}
	for _, seg := range strings.Split(layout, "/") {
		switch {
		case seg == "" || seg == "." || seg == "..":
			return fmt.Errorf("save_layout %q has an invalid segment %q", layout, seg)
		case strings.EqualFold(seg, "keys"):
			return fmt.Errorf("save_layout %q must not contain a keys folder", layout)
		}
	}
	if scope.Denied(layout) {
		return fmt.Errorf("save_layout %q reaches a folder of the deny list", layout)
	}
	return nil
}

// validateIndexFields checks an Adapter of the ryujinx_imkvdb strategy: its
// key family is switch-title-id (the index names a game by its TitleID) and
// its layout is a relative '/' path that holds SaveDataSegment once, as a
// whole segment, and no other placeholder ({profile} and {title_id} come from
// the index), without a system or key folder and off the deny list once the
// SaveDataId is filled.
func (a *Adapter) validateIndexFields() error {
	if a.KeyFamily != KeyFamilySwitchTitleID {
		return fmt.Errorf("translation_strategy %q needs key_family %q", StrategyRyujinxIMKVDB, KeyFamilySwitchTitleID)
	}
	layout := a.SaveLayout
	if layout == "" || strings.HasPrefix(layout, "/") || strings.Contains(layout, "\\") {
		return fmt.Errorf("save_layout %q must be a relative '/' path", layout)
	}
	ids := 0
	for _, seg := range strings.Split(layout, "/") {
		switch {
		case seg == "" || seg == "." || seg == "..":
			return fmt.Errorf("save_layout %q has an invalid segment %q", layout, seg)
		case strings.EqualFold(seg, "keys"):
			return fmt.Errorf("save_layout %q must not contain a keys folder", layout)
		case seg == SaveDataSegment:
			ids++
		case strings.ContainsAny(seg, "{}"):
			return fmt.Errorf("save_layout %q of %s: only %s is a placeholder, in %q", layout, StrategyRyujinxIMKVDB, SaveDataSegment, seg)
		}
	}
	if ids != 1 {
		return fmt.Errorf("save_layout %q of %s must hold %s once", layout, StrategyRyujinxIMKVDB, SaveDataSegment)
	}
	if scope.Denied(strings.ReplaceAll(layout, SaveDataSegment, saveDataProbe)) {
		return fmt.Errorf("save_layout %q reaches a folder of the deny list", layout)
	}
	return nil
}

// validateROMFields checks the fields of the retroarch_rom strategy: they
// appear with it only; with it, the key family is rom-hash, the profile
// pattern accepts RetroArchProfile, the title pattern and the save patterns
// are those of the strategy, the hash rule is known, every core name is a
// folder name and every ROM extension is on the deny list of the Core
// (INV-2: a ROM never enters a Version).
func (a *Adapter) validateROMFields() error {
	if a.TranslationStrategy == StrategyMelonDS || a.TranslationStrategy == StrategyROMSave {
		return nil // validateMelonDSFields, validateROMSaveFields
	}
	if a.TranslationStrategy != StrategyRetroArchROM {
		switch {
		case a.KeyFamily == KeyFamilyROMHash:
			return fmt.Errorf("key_family %q needs translation_strategy %q, %q or %q", KeyFamilyROMHash, StrategyRetroArchROM, StrategyMelonDS, StrategyROMSave)
		case len(a.CoreNames) > 0 || len(a.ROMExtensions) > 0 || a.ROMHash != "":
			return fmt.Errorf("core_names, rom_extensions and rom_hash need translation_strategy %q", StrategyRetroArchROM)
		case len(a.SaveFolderSettings) > 0 || len(a.ROMFolderSettings) > 0:
			return fmt.Errorf("save_folder_settings and rom_folder_settings need translation_strategy %q", StrategyROMSave)
		}
		return nil
	}
	switch {
	case a.KeyFamily != KeyFamilyROMHash:
		return fmt.Errorf("translation_strategy %q needs key_family %q", StrategyRetroArchROM, KeyFamilyROMHash)
	case !romhash.Valid(a.ROMHash):
		return fmt.Errorf("rom_hash %q is unknown to this Daemon", a.ROMHash)
	case !a.MatchProfile(RetroArchProfile):
		return fmt.Errorf("profile_pattern %q must accept %q", a.ProfilePattern, RetroArchProfile)
	case a.TitlePattern != RetroArchTitlePattern:
		return fmt.Errorf("title_pattern of %s must be %q", StrategyRetroArchROM, RetroArchTitlePattern)
	case len(a.SavePatterns) != 1 || (a.SavePatterns[0] != RetroArchSavePattern && a.SavePatterns[0] != RetroArchSavPattern):
		return fmt.Errorf("save_patterns of %s must be [%q] or [%q]", StrategyRetroArchROM, RetroArchSavePattern, RetroArchSavPattern)
	case len(a.CoreNames) == 0 && a.SavePatterns[0] != RetroArchSavePattern:
		return fmt.Errorf("save_patterns of %s without core_names must be [%q]", StrategyRetroArchROM, RetroArchSavePattern)
	}
	cores := map[string]bool{}
	for _, core := range a.CoreNames {
		k := NormalizeCore(core)
		switch {
		case strings.TrimSpace(core) != core || core == "" || len(core) > 64:
			return fmt.Errorf("core_names: %q must have 1 to 64 characters without a space at either end", core)
		case core == "." || core == ".." || strings.ContainsAny(core, "/\\{}") || strings.ContainsFunc(core, unicode.IsControl):
			return fmt.Errorf("core_names: %q is not a folder name", core)
		case cores[k]:
			return fmt.Errorf("core_names: %q is named twice", core)
		}
		cores[k] = true
	}
	return validateROMExtensions(a.ROMExtensions)
}

// validateROMExtensions checks rom_extensions: lower-case extensions, once
// each, every one on the deny list of the Core.
func validateROMExtensions(list []string) error {
	exts := map[string]bool{}
	for _, ext := range list {
		switch {
		case !romExtensionPattern.MatchString(ext):
			return fmt.Errorf("rom_extensions: %q is not a lower-case extension", ext)
		case exts[ext]:
			return fmt.Errorf("rom_extensions: %q is named twice", ext)
		case !scope.Denied("rom" + ext):
			// INV-2: a ROM the Daemon reads for its hash must never be able to
			// enter a Version.
			return fmt.Errorf("rom_extensions: %q is not on the deny list of the Core", ext)
		}
		exts[ext] = true
	}
	return nil
}

// layoutProbe fills the placeholders of a layout with plain names, so that
// the deny list judges the folders around them.
var layoutProbe = strings.NewReplacer(ProfileSegment, "p", TitleSegment, "t")

// denyProbes are the folder names that put a path on the deny list
// (scope.Denied): a profile or game id that takes one of them reaches
// protected content, as "nand" then "system" do together.
var denyProbes = []string{
	"keys", "firmware", "registered", "nand", "system",
	// Story 3.6: BIOS, PSP flash, save state folders, Wii system folders and
	// system titles.
	"bios", "flash0", "statesaves", "sstates", "ppsspp_state",
	"sys", "ticket", "shared1", "shared2", "import", "meta",
	"00000001", "00010002", "00010008",
}

// validateReach judges the whole path of the save folders, root and layout
// joined, since they reach the deny list together: a root that ends in
// "nand" and a layout that starts with "system" reach nand/system (INV-2).
// The placeholders take the plain names of layoutProbe, then every name of
// denyProbes that their pattern accepts in some letter case. The Daemon
// judges again the real names it finds (package detect).
func (a *Adapter) validateReach() error {
	profiles, err := reachProbes("profile_pattern", a.ProfilePattern, "p")
	if err != nil {
		return err
	}
	titles, err := reachProbes("title_pattern", a.TitlePattern, "t")
	if err != nil {
		return err
	}
	goos := make([]string, 0, len(a.Roots))
	for g := range a.Roots {
		goos = append(goos, g)
	}
	slices.Sort(goos)
	for _, g := range goos {
		for _, tpl := range a.Roots[g] {
			_, rest, _ := strings.Cut(tpl, "}/")
			// The saves of RetroArch sorted by core sit in a folder per core.
			for _, core := range a.CoreNames {
				if scope.Denied(rest + "/" + a.SaveLayout + "/" + core) {
					return fmt.Errorf("roots[%s] %q with save_layout %q reaches a folder of the deny list (core %q)",
						g, tpl, a.SaveLayout, core)
				}
			}
			for _, field := range a.layouts() {
				for _, p := range profiles {
					for _, t := range titles {
						layout := strings.NewReplacer(ProfileSegment, p, TitleSegment, t, SaveDataSegment, saveDataProbe).Replace(field.layout)
						if scope.Denied(rest + "/" + layout) {
							return fmt.Errorf("roots[%s] %q with %s %q reaches a folder of the deny list (%s %q, %s %q)",
								g, tpl, field.name, field.layout, ProfileSegment, p, TitleSegment, t)
						}
					}
				}
			}
		}
	}
	return nil
}

// namedLayout is a layout of an Adapter with the name of its field.
type namedLayout struct{ name, layout string }

// layouts returns save_layout, then alt_save_layout when set.
func (a *Adapter) layouts() []namedLayout {
	out := []namedLayout{{"save_layout", a.SaveLayout}}
	if a.AltSaveLayout != "" {
		out = append(out, namedLayout{"alt_save_layout", a.AltSaveLayout})
	}
	return out
}

// reachProbes returns plain, then the names of denyProbes that pattern
// accepts when letter case is ignored: the deny list ignores it too.
func reachProbes(field, pattern, plain string) ([]string, error) {
	folded, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	out := []string{plain}
	for _, name := range denyProbes {
		if folded.MatchString(name) {
			out = append(out, name)
		}
	}
	return out, nil
}

// Header is the part of a catalogue read before it is parsed: a Daemon
// refuses a format it does not know, or a catalogue that needs a newer
// Daemon, before it judges the rest (E03-REQ-10, E03-REQ-11).
type Header struct {
	FormatVersion    int    `json:"format_version"`
	CatalogVersion   int    `json:"catalog_version"`
	MinDaemonVersion string `json:"min_daemon_version"`
}

// ReadHeader reads format_version, catalog_version and min_daemon_version
// of a catalogue without judging the rest: unknown fields are ignored, a
// missing field reads as its zero value. It fails when data is not one JSON
// object or a field has the wrong type.
func ReadHeader(data []byte) (Header, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var h Header
	if err := dec.Decode(&h); err != nil {
		return Header{}, fmt.Errorf("catalogue header: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Header{}, errors.New("catalogue header: unexpected data after the JSON object")
	}
	return h, nil
}

// SupportsDaemon reports whether a Daemon of version daemon may use a
// catalogue that needs min_daemon_version min. Both are MAJOR.MINOR.PATCH,
// compared number by number; a pre-release or build suffix of the Daemon
// ("-dev", "+abc") is ignored, so 0.1.0-dev reads a catalogue that needs
// 0.1.0. An unreadable version gives false.
// Assumption, to be confirmed by the user: the suffix of the Daemon is ignored.
func SupportsDaemon(min, daemon string) bool {
	want, ok := parseVersion(min)
	if !ok {
		return false
	}
	if i := strings.IndexAny(daemon, "-+"); i >= 0 {
		daemon = daemon[:i]
	}
	have, ok := parseVersion(daemon)
	if !ok {
		return false
	}
	for i := range have {
		if have[i] != want[i] {
			return have[i] > want[i]
		}
	}
	return true
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	if !versionPattern.MatchString(v) {
		return out, false
	}
	for i, part := range strings.Split(v, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// KeepsKeysOf checks that c names the Saves as prev does (AD-09): every
// Adapter of prev still in c keeps its system, format family, key family,
// slot and translation strategy, and every format family of prev keeps the
// family that names its Save (SaveFamily). Otherwise a received catalogue
// would move the Bindings to other Saves. It also keeps what chooses the
// Bindings that synchronise: the Adapters of prev keep their relative
// order and the new ones come after them, since the first Binding of a game
// in catalogue order gives its reference family (E02-REQ-32); and every
// Adapter of prev keeps its profile_pattern, which chooses the profile. An
// Adapter that c no longer holds is allowed: its Bindings stay, reported
// with an unknown Adapter. The family of Save of a port of prev keeps its
// game_id, whatever the Adapter that declares it (keepsPortGamesOf).
// Assumption, to be confirmed by the user: removing an Adapter is allowed.
func (c *Catalog) KeepsKeysOf(prev *Catalog) error {
	index := map[string]int{}
	for i := range c.Adapters {
		index[c.Adapters[i].ID] = i
	}
	families := map[string]bool{}
	last, lastID := -1, ""
	for i := range prev.Adapters {
		p := &prev.Adapters[i]
		families[p.FormatFamily] = true
		a, ok := c.Lookup(p.ID)
		if !ok {
			continue
		}
		if index[p.ID] < last {
			return fmt.Errorf("adapter %q moves before adapter %q", p.ID, lastID)
		}
		last, lastID = index[p.ID], p.ID
		switch {
		case a.System != p.System:
			return fmt.Errorf("adapter %q changes its system from %q to %q", p.ID, p.System, a.System)
		case a.FormatFamily != p.FormatFamily:
			return fmt.Errorf("adapter %q changes its format_family from %q to %q", p.ID, p.FormatFamily, a.FormatFamily)
		case a.KeyFamily != p.KeyFamily:
			return fmt.Errorf("adapter %q changes its key_family from %q to %q", p.ID, p.KeyFamily, a.KeyFamily)
		case a.Slot != p.Slot:
			return fmt.Errorf("adapter %q changes its slot from %q to %q", p.ID, p.Slot, a.Slot)
		case a.TranslationStrategy != p.TranslationStrategy:
			return fmt.Errorf("adapter %q changes its translation_strategy from %q to %q", p.ID, p.TranslationStrategy, a.TranslationStrategy)
		case a.ProfilePattern != p.ProfilePattern:
			return fmt.Errorf("adapter %q changes its profile_pattern from %q to %q", p.ID, p.ProfilePattern, a.ProfilePattern)
		case a.ROMHash != p.ROMHash:
			// The hash of a ROM is the game id in the key of its Save.
			return fmt.Errorf("adapter %q changes its rom_hash from %q to %q", p.ID, p.ROMHash, a.ROMHash)
		case a.GameID != p.GameID:
			// The game_id of a port is the game id in the key of its Save
			// (story 3.4).
			return fmt.Errorf("adapter %q changes its game_id from %q to %q", p.ID, p.GameID, a.GameID)
		}
		for _, core := range p.CoreNames {
			// The saves of a core its Adapter drops would go to another
			// format family or to the generic Adapter (AD-09); adding a
			// core name stays allowed.
			if !a.HasCore(core) {
				return fmt.Errorf("adapter %q drops the core %q", p.ID, core)
			}
		}
		for _, ext := range p.ROMExtensions {
			// A ROM of a dropped extension is no longer found: its saves
			// would leave the key of its hash for a reference (AD-09).
			if !slices.Contains(a.ROMExtensions, ext) {
				return fmt.Errorf("adapter %q drops the ROM extension %q", p.ID, ext)
			}
		}
	}
	for i := 0; i < last; i++ {
		if id := c.Adapters[i].ID; !slices.ContainsFunc(prev.Adapters, func(p Adapter) bool { return p.ID == id }) {
			return fmt.Errorf("new adapter %q comes before adapter %q of the catalogue in use", id, lastID)
		}
	}
	for _, group := range prev.CompatibleFormatFamilies {
		for _, f := range group {
			families[f] = true
		}
	}
	names := make([]string, 0, len(families))
	for f := range families {
		names = append(names, f)
	}
	slices.Sort(names)
	for _, f := range names {
		if got, want := c.SaveFamily(f), prev.SaveFamily(f); got != want {
			return fmt.Errorf("format family %q would name its Saves %q instead of %q", f, got, want)
		}
	}
	return c.keepsPortGamesOf(prev)
}

func compileAnchored(field, pattern string) (*regexp.Regexp, error) {
	if !strings.HasPrefix(pattern, "^") || !strings.HasSuffix(pattern, "$") {
		return nil, fmt.Errorf("%s %q must be anchored with ^ and $", field, pattern)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", field, err)
	}
	return re, nil
}

// MatchProfile reports whether a folder name is a profile of this Adapter.
func (a *Adapter) MatchProfile(name string) bool { return a.profileRE.MatchString(name) }

// MatchTitle reports whether a folder name is a game id of this Adapter.
func (a *Adapter) MatchTitle(name string) bool { return a.titleRE.MatchString(name) }

// CanonicalTitle returns the canonical game id of a folder name, as the
// key family requires: TitleIDs and disc serials in upper case, ROM hashes
// (and the references of ROM-less saves) in lower case, memory cards as
// they are named; the game id of a port in upper case.
func (a *Adapter) CanonicalTitle(name string) string {
	switch a.KeyFamily {
	case KeyFamilySwitchTitleID, KeyFamilyDiscSerial, KeyFamilyPort:
		return strings.ToUpper(name)
	case KeyFamilyROMHash:
		return strings.ToLower(name)
	default:
		return name
	}
}

// RootTemplates returns the root templates of the Adapter for an OS.
func (a *Adapter) RootTemplates(goos string) []string { return a.Roots[goos] }

// ExpandRoot replaces each {VAR} of a root template with getenv(VAR). It
// returns false when a variable is empty: that root does not apply. The
// result still uses '/' separators.
func ExpandRoot(template string, getenv func(string) string) (string, bool) {
	ok := true
	out := variablePattern.ReplaceAllStringFunc(template, func(m string) string {
		v := getenv(m[1 : len(m)-1])
		if v == "" {
			ok = false
		}
		return v
	})
	return out, ok
}
