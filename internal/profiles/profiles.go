package profiles

import (
	"AndroidSafeLocal/internal/filter"
	"encoding/json"
	"sort"
	"strings"
)

const profilesJSONKey = "profiles.v2.json"

// Preferences abstracts Fyne's app.Preferences() for testability.
type Preferences interface {
	StringWithFallback(key, fallback string) string
	SetString(key, value string)
	IntWithFallback(key string, fallback int) int
	SetInt(key string, value int)
	BoolWithFallback(key string, fallback bool) bool
	SetBool(key string, value bool)
	RemoveValue(key string)
}

// Profile holds a complete saved backup configuration.
type Profile struct {
	Name          string   `json:"name"`
	Src           string   `json:"src"`
	Dst           string   `json:"dst"`
	Workers       int      `json:"workers"`
	Docs          bool     `json:"docs"`
	VerifyFiles   bool     `json:"verify_files,omitempty"`
	OpenInBrowser bool     `json:"open_in_browser,omitempty"`
	DateFilter    string   `json:"date_filter,omitempty"`
	ExclPresets   []string `json:"excl_presets,omitempty"`
	ExclCustom    string   `json:"excl_custom,omitempty"`
}

// legacyExportedProfile matches the v1 JSON export format where excl_presets was a pipe string.
type legacyExportedProfile struct {
	Name        string `json:"name"`
	Src         string `json:"src"`
	Dst         string `json:"dst"`
	Workers     int    `json:"workers"`
	Docs        bool   `json:"docs"`
	ExclPresets string `json:"excl_presets"`
	ExclCustom  string `json:"excl_custom"`
}

// Store manages saved profiles in Preferences.
type Store struct {
	prefs Preferences
}

// NewStore creates a Store and migrates any legacy pipe-delimited profiles.
func NewStore(prefs Preferences) *Store {
	s := &Store{prefs: prefs}
	s.migrateLegacy()
	return s
}

func (s *Store) migrateLegacy() {
	if s.prefs.StringWithFallback(profilesJSONKey, "") != "" {
		return
	}
	rawNames := s.prefs.StringWithFallback("profile.names", "")
	if rawNames == "" {
		return
	}
	names := strings.Split(rawNames, "|")
	var migrated []Profile
	for _, name := range names {
		if name == "" {
			continue
		}
		k := func(field string) string { return "profile." + name + "." + field }
		rawExcl := s.prefs.StringWithFallback(k("excl"), "")
		var presetIDs []string
		if rawExcl != "" {
			presetIDs = filter.NormalizePresetIDs(strings.Split(rawExcl, "|"))
		}
		migrated = append(migrated, Profile{
			Name:        name,
			Src:         s.prefs.StringWithFallback(k("src"), "/sdcard/DCIM"),
			Dst:         s.prefs.StringWithFallback(k("dst"), `C:\Backup\Android`),
			Workers:     s.prefs.IntWithFallback(k("workers"), 5),
			Docs:        s.prefs.BoolWithFallback(k("docs"), false),
			ExclPresets: presetIDs,
			ExclCustom:  s.prefs.StringWithFallback(k("excl_custom"), ""),
		})
	}
	if len(migrated) > 0 {
		_ = s.saveAll(migrated)
	}
}

// List returns all saved profiles sorted by name.
func (s *Store) List() []Profile {
	raw := s.prefs.StringWithFallback(profilesJSONKey, "")
	if raw == "" {
		return nil
	}
	var list []Profile
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

// Names returns the sorted names of all saved profiles.
func (s *Store) Names() []string {
	list := s.List()
	names := make([]string, len(list))
	for i, p := range list {
		names[i] = p.Name
	}
	return names
}

// Get retrieves a profile by name.
func (s *Store) Get(name string) (Profile, bool) {
	for _, p := range s.List() {
		if p.Name == name {
			return p, true
		}
	}
	return Profile{}, false
}

// Save inserts or updates a profile.
func (s *Store) Save(p Profile) error {
	p.ExclPresets = filter.NormalizePresetIDs(p.ExclPresets)
	list := s.List()
	updated := false
	for i := range list {
		if list[i].Name == p.Name {
			list[i] = p
			updated = true
			break
		}
	}
	if !updated {
		list = append(list, p)
	}
	return s.saveAll(list)
}

// Delete removes the named profile.
func (s *Store) Delete(name string) error {
	list := s.List()
	var kept []Profile
	for _, p := range list {
		if p.Name != name {
			kept = append(kept, p)
		}
	}
	return s.saveAll(kept)
}

func (s *Store) saveAll(list []Profile) error {
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	s.prefs.SetString(profilesJSONKey, string(data))
	return nil
}

// ExportJSON serializes all saved profiles to formatted JSON.
func (s *Store) ExportJSON() ([]byte, error) {
	list := s.List()
	if list == nil {
		list = []Profile{}
	}
	return json.MarshalIndent(list, "", "  ")
}

// ImportJSON parses profiles from either v2 JSON or legacy pipe-delimited JSON
// and saves them into the store.
func (s *Store) ImportJSON(data []byte) (int, error) {
	var v2 []Profile
	if err := json.Unmarshal(data, &v2); err == nil {
		count := 0
		for _, p := range v2 {
			if strings.TrimSpace(p.Name) == "" {
				continue
			}
			if err := s.Save(p); err != nil {
				return count, err
			}
			count++
		}
		return count, nil
	}

	// Fallback to legacy format
	var legacy []legacyExportedProfile
	if err := json.Unmarshal(data, &legacy); err != nil {
		return 0, err
	}
	count := 0
	for _, lp := range legacy {
		if strings.TrimSpace(lp.Name) == "" {
			continue
		}
		var presets []string
		if lp.ExclPresets != "" {
			presets = filter.NormalizePresetIDs(strings.Split(lp.ExclPresets, "|"))
		}
		p := Profile{
			Name:        lp.Name,
			Src:         lp.Src,
			Dst:         lp.Dst,
			Workers:     lp.Workers,
			Docs:        lp.Docs,
			ExclPresets: presets,
			ExclCustom:  lp.ExclCustom,
		}
		if err := s.Save(p); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}
