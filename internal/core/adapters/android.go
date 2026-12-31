package adapters

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// AndroidApp is an emulator as the player of an Android device knows it
// (story 10.4): the packages it is installed under, the Adapters that read
// its saves, and where the picker of Android opens to authorise its folder.
// Android gives an application no path: these fields replace the roots.
type AndroidApp struct {
	ID string `json:"id"`
	// Name is the name the player knows.
	Name     string   `json:"name"`
	Adapters []string `json:"adapters"`
	// Packages are its Android packages, the preferred one first.
	Packages []string `json:"packages"`
	// Starts are the places where the picker opens: the first one whose
	// Permission is "", or is asked for by the installed package. The last
	// one has none.
	Starts []AndroidStart `json:"starts"`
	// LeftScreens are its activities that a game shows again only by being
	// left, GameScreens those that hold a game (story 10.2). They let the
	// application see, with the usage access of Android, that a game was
	// left; any other activity counts as a game that may be open.
	LeftScreens []string `json:"left_screens,omitempty"`
	GameScreens []string `json:"game_screens,omitempty"`
}

// AndroidStart is a place the picker of Android opens on: a folder of the
// shared storage, or a root of the documents provider of the emulator.
type AndroidStart struct {
	// Storage is a folder of the shared storage, "." for its top.
	Storage string `json:"storage,omitempty"`
	// Authority and Root name a root of a documents provider;
	// AndroidPackage in them stands for the installed package.
	Authority string `json:"authority,omitempty"`
	Root      string `json:"root,omitempty"`
	// Permission limits this place to the builds of the emulator that ask
	// for that permission.
	Permission string `json:"permission,omitempty"`
}

// AndroidPackage is the placeholder of the installed package.
const AndroidPackage = "{package}"

// androidAppsMinDaemon is the version from which a Daemon reads
// android_apps: the published 0.1.0 refuses the field.
const androidAppsMinDaemon = "0.2.0"

var (
	packagePattern    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	authorityPattern  = regexp.MustCompile(`^[A-Za-z{][A-Za-z0-9_.{}]*$`)
	permissionPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]*$`)
	storagePattern    = regexp.MustCompile(`^[^/{}\\:]+(/[^/{}\\:]+)*$`)
)

// AndroidApp returns the Android application of an id.
func (c *Catalog) AndroidApp(id string) (*AndroidApp, bool) {
	for i := range c.AndroidApps {
		if c.AndroidApps[i].ID == id {
			return &c.AndroidApps[i], true
		}
	}
	return nil, false
}

// validateAndroidApps checks the Android applications: ids, packages and
// Adapters used once, Adapters of the catalogue, and at least one place for
// the picker that any build has.
func (c *Catalog) validateAndroidApps() error {
	ids, adapters, packages := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, app := range c.AndroidApps {
		switch {
		case !idPattern.MatchString(app.ID) || len(app.ID) > 64:
			return fmt.Errorf("android_apps: id %q must be lower-case words joined by '-'", app.ID)
		case ids[app.ID]:
			return fmt.Errorf("android_apps: id %q is used twice", app.ID)
		case strings.TrimSpace(app.Name) == "" || len(app.Name) > 64:
			return fmt.Errorf("android_apps[%s]: name must have 1 to 64 characters", app.ID)
		case len(app.Adapters) == 0 || len(app.Packages) == 0 || len(app.Starts) == 0:
			return fmt.Errorf("android_apps[%s]: adapters, packages and starts must not be empty", app.ID)
		}
		ids[app.ID] = true
		for _, id := range app.Adapters {
			if _, ok := c.Lookup(id); !ok {
				return fmt.Errorf("android_apps[%s]: unknown adapter %q", app.ID, id)
			}
			if adapters[id] {
				return fmt.Errorf("android_apps: adapter %q is named twice", id)
			}
			adapters[id] = true
		}
		for _, p := range app.Packages {
			if !packagePattern.MatchString(p) {
				return fmt.Errorf("android_apps[%s]: %q is not a package", app.ID, p)
			}
			if packages[p] {
				return fmt.Errorf("android_apps: package %q is named twice", p)
			}
			packages[p] = true
		}
		for i, s := range app.Starts {
			if err := s.validate(); err != nil {
				return fmt.Errorf("android_apps[%s]: starts[%d]: %w", app.ID, i, err)
			}
		}
		screens := map[string]bool{}
		for _, s := range slices.Concat(app.LeftScreens, app.GameScreens) {
			if !packagePattern.MatchString(s) || screens[s] {
				return fmt.Errorf("android_apps[%s]: %q is not a screen, or is named twice", app.ID, s)
			}
			screens[s] = true
		}
		if (len(app.LeftScreens) == 0) != (len(app.GameScreens) == 0) {
			return fmt.Errorf("android_apps[%s]: left_screens and game_screens go together", app.ID)
		}
		if app.Starts[len(app.Starts)-1].Permission != "" {
			return fmt.Errorf("android_apps[%s]: the last of starts must need no permission", app.ID)
		}
	}
	return nil
}

func (s AndroidStart) validate() error {
	switch {
	case s.Permission != "" && !permissionPattern.MatchString(s.Permission):
		return fmt.Errorf("permission %q is invalid", s.Permission)
	case s.Storage != "":
		if s.Authority != "" || s.Root != "" {
			return fmt.Errorf("storage goes without authority and root")
		}
		if !storagePattern.MatchString(s.Storage) || slices.Contains(strings.Split(s.Storage, "/"), "..") ||
			s.Storage != "." && slices.Contains(strings.Split(s.Storage, "/"), ".") {
			return fmt.Errorf("storage %q is not a folder of the shared storage", s.Storage)
		}
	case s.Authority == "" || s.Root == "":
		return fmt.Errorf("a place is a storage, or an authority and a root")
	case !authorityPattern.MatchString(strings.ReplaceAll(s.Authority, AndroidPackage, "p")) ||
		strings.ContainsAny(strings.ReplaceAll(s.Authority+s.Root, AndroidPackage, ""), "{}"):
		return fmt.Errorf("authority %q or root %q is invalid", s.Authority, s.Root)
	}
	return nil
}
