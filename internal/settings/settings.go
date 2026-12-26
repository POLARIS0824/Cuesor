// Package settings loads and saves Cuesor's JSON configuration with atomic
// replacement, keeping the format shared with earlier releases.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/POLARIS0824/Cuesor/internal/ime"
)

type Appearance string

const (
	AppearanceSystem Appearance = "system"
	AppearanceLight  Appearance = "light"
	AppearanceDark   Appearance = "dark"
)

func (a Appearance) valid() bool {
	return a == AppearanceSystem || a == AppearanceLight || a == AppearanceDark
}

type ColorScheme struct {
	ChineseColor string `json:"chinese_color"`
	EnglishColor string `json:"english_color"`
}

var defaultSchemePairs = [6][2]string{
	{"#F76B15", "#0090FF"},
	{"#E54D2E", "#12A594"},
	{"#6E56CF", "#FFC53D"},
	{"#30A46C", "#00A2C7"},
	{"#D6409F", "#86EAD4"},
	{"#A18072", "#3E63DD"},
}

// DefaultSchemes returns the six factory color pairs.
func DefaultSchemes() [6]ColorScheme {
	var schemes [6]ColorScheme
	for i, pair := range defaultSchemePairs {
		schemes[i] = ColorScheme{ChineseColor: pair[0], EnglishColor: pair[1]}
	}
	return schemes
}

type WindowSize struct {
	Width  uint32 `json:"width"`
	Height uint32 `json:"height"`
}

func DefaultWindowSize() WindowSize {
	return WindowSize{Width: 880, Height: 600}
}

var MinWindowSize = WindowSize{Width: 320, Height: 256}

// LoadWindowSize reads the legacy window.json used for the initial window size.
// MyGo's StateKey persists later sizes in window-state.json.
func LoadWindowSize(directory string) WindowSize {
	bytes, err := os.ReadFile(filepath.Join(directory, "window.json"))
	if err == nil {
		var size WindowSize
		if json.Unmarshal(bytes, &size) == nil && size.Width >= MinWindowSize.Width && size.Height >= MinWindowSize.Height {
			return size
		}
	}
	return DefaultWindowSize()
}

func (s WindowSize) Constrained(availableWidth, availableHeight uint32) WindowSize {
	if availableWidth < MinWindowSize.Width {
		availableWidth = MinWindowSize.Width
	}
	if availableHeight < MinWindowSize.Height {
		availableHeight = MinWindowSize.Height
	}
	return WindowSize{
		Width:  clamp(s.Width, MinWindowSize.Width, availableWidth),
		Height: clamp(s.Height, MinWindowSize.Height, availableHeight),
	}
}

func clamp(v, lo, hi uint32) uint32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type Settings struct {
	Enabled      bool           `json:"enabled"`
	AutoStart    bool           `json:"auto_start"`
	RunAsAdmin   bool           `json:"run_as_admin"`
	Appearance   Appearance     `json:"appearance"`
	ColorSchemes [6]ColorScheme `json:"color_schemes"`
	ActiveScheme int            `json:"active_scheme"`
}

func Default() Settings {
	return Settings{
		Enabled:      true,
		Appearance:   AppearanceSystem,
		ColorSchemes: DefaultSchemes(),
	}
}

func (s *Settings) SelectScheme(index int) {
	if index >= 0 && index < len(s.ColorSchemes) {
		s.ActiveScheme = index
	}
}

func (s Settings) ActiveColors() ColorScheme {
	return s.ColorSchemes[s.ActiveScheme]
}

func (s *Settings) CustomizeColor(chinese bool, color uint32) {
	formatted := fmt.Sprintf("#%06X", color)
	if chinese {
		s.ColorSchemes[s.ActiveScheme].ChineseColor = formatted
	} else {
		s.ColorSchemes[s.ActiveScheme].EnglishColor = formatted
	}
}

func (s *Settings) ResetActiveScheme() {
	s.ColorSchemes[s.ActiveScheme] = DefaultSchemes()[s.ActiveScheme]
}

func (s Settings) Colors() (ime.Colors, error) {
	active := s.ActiveColors()
	chinese, err := ime.ParseColor(active.ChineseColor)
	if err != nil {
		return ime.Colors{}, err
	}
	latin, err := ime.ParseColor(active.EnglishColor)
	if err != nil {
		return ime.Colors{}, err
	}
	return ime.Colors{Chinese: chinese, Latin: latin}, nil
}

// wire mirrors the JSON fields while keeping pointers so missing fields fall
// back to defaults, as serde's #[serde(default)] did.
type wire struct {
	Enabled      *bool           `json:"enabled"`
	AutoStart    *bool           `json:"auto_start"`
	RunAsAdmin   *bool           `json:"run_as_admin"`
	Appearance   *string         `json:"appearance"`
	ColorSchemes json.RawMessage `json:"color_schemes"`
	ActiveScheme *int            `json:"active_scheme"`
}

func parseStringField(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", errors.New("expected string")
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	return value, nil
}

// Parse decodes settings.json bytes, including the legacy top-level color
// fields, without silently repairing invalid data.
func Parse(data []byte) (Settings, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return Settings{}, err
	}
	if fields == nil {
		return Settings{}, errors.New("settings must be a JSON object")
	}
	var w wire
	if err := json.Unmarshal(data, &w); err != nil {
		return Settings{}, err
	}
	legacy := false
	if _, ok := fields["color_schemes"]; !ok {
		legacy = true
	}

	value := Default()
	if w.Enabled != nil {
		value.Enabled = *w.Enabled
	}
	if w.AutoStart != nil {
		value.AutoStart = *w.AutoStart
	}
	if w.RunAsAdmin != nil {
		value.RunAsAdmin = *w.RunAsAdmin
	}
	if w.Appearance != nil {
		appearance := Appearance(*w.Appearance)
		if !appearance.valid() {
			return Settings{}, fmt.Errorf("invalid appearance %q", *w.Appearance)
		}
		value.Appearance = appearance
	}
	if !legacy {
		var schemes []ColorScheme
		if err := json.Unmarshal(w.ColorSchemes, &schemes); err != nil {
			return Settings{}, err
		}
		if len(schemes) != len(value.ColorSchemes) {
			return Settings{}, errors.New("invalid color schemes")
		}
		copy(value.ColorSchemes[:], schemes)
	}
	if w.ActiveScheme != nil {
		value.ActiveScheme = *w.ActiveScheme
	}
	if legacy {
		value.ActiveScheme = 0
	}
	if raw, ok := fields["chinese_color"]; ok {
		color, err := parseStringField(raw)
		if err != nil {
			return Settings{}, err
		}
		if value.ActiveScheme >= 0 && value.ActiveScheme < len(value.ColorSchemes) {
			value.ColorSchemes[value.ActiveScheme].ChineseColor = color
		}
	}
	if raw, ok := fields["english_color"]; ok {
		color, err := parseStringField(raw)
		if err != nil {
			return Settings{}, err
		}
		if value.ActiveScheme >= 0 && value.ActiveScheme < len(value.ColorSchemes) {
			value.ColorSchemes[value.ActiveScheme].EnglishColor = color
		}
	}
	if err := value.Validate(); err != nil {
		return Settings{}, err
	}
	return value, nil
}

var (
	readSettingsFile = os.ReadFile
	parseSettings    = Parse
)

type fileStamp struct {
	exists  bool
	modTime time.Time
	size    int64
}

func (a fileStamp) equal(b fileStamp) bool {
	if a.exists != b.exists {
		return false
	}
	if !a.exists {
		return true
	}
	return a.size == b.size && a.modTime.Equal(b.modTime)
}

// Loader caches parsed settings.json data across repeated polls and only
// re-reads and re-parses the file when its metadata changes.
type Loader struct {
	directory string
	path      string
	loaded    bool
	cached    Settings
	stamp     fileStamp
}

// NewLoader returns a cached settings loader for directory.
func NewLoader(directory string) *Loader {
	return &Loader{
		directory: directory,
		path:      filepath.Join(directory, "settings.json"),
	}
}

// Load returns the current settings for the loader's directory, reusing the
// cached Settings when settings.json metadata is unchanged.
func (l *Loader) Load() (Settings, error) {
	path := l.path
	if path == "" {
		path = filepath.Join(l.directory, "settings.json")
	}

	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		nextStamp := fileStamp{exists: false}
		if l.loaded && l.stamp.equal(nextStamp) {
			return l.cached, nil
		}
		value := Default()
		l.cached = value
		l.stamp = nextStamp
		l.loaded = true
		return value, nil
	}
	if err != nil {
		return Settings{}, err
	}

	nextStamp := fileStamp{
		exists:  true,
		modTime: info.ModTime(),
		size:    info.Size(),
	}
	if l.loaded && l.stamp.equal(nextStamp) {
		return l.cached, nil
	}

	bytes, err := readSettingsFile(path)
	if errors.Is(err, os.ErrNotExist) {
		value := Default()
		l.cached = value
		l.stamp = fileStamp{exists: false}
		l.loaded = true
		return value, nil
	}
	if err != nil {
		return Settings{}, err
	}

	value, err := parseSettings(bytes)
	if err != nil {
		return Settings{}, err
	}
	l.cached = value
	l.stamp = nextStamp
	l.loaded = true
	return value, nil
}

func Load(directory string) (Settings, error) {
	bytes, err := os.ReadFile(filepath.Join(directory, "settings.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Settings{}, err
	}
	return Parse(bytes)
}

func (s Settings) Validate() error {
	if s.ActiveScheme < 0 || s.ActiveScheme >= len(s.ColorSchemes) {
		return errors.New("invalid active color scheme")
	}
	if !s.Appearance.valid() {
		return errors.New("invalid appearance")
	}
	for _, scheme := range s.ColorSchemes {
		if _, err := ime.ParseColor(scheme.ChineseColor); err != nil {
			return err
		}
		if _, err := ime.ParseColor(scheme.EnglishColor); err != nil {
			return err
		}
	}
	return nil
}

func (s Settings) Save(directory string) error {
	if err := s.Validate(); err != nil {
		return err
	}
	return WriteJSON(filepath.Join(directory, "settings.json"), s)
}

func DataDirectory() (string, error) {
	elevated, err := currentProcessElevated()
	if err != nil || elevated {
		local, knownErr := knownLocalAppData()
		if knownErr != nil {
			return "", fmt.Errorf("resolve LocalAppData known folder: %w", knownErr)
		}
		local = strings.TrimSpace(local)
		if local == "" {
			return "", errors.New("LocalAppData known folder is unavailable")
		}
		return filepath.Join(filepath.Clean(local), "Cuesor"), nil
	}
	if value, ok := os.LookupEnv("CUESOR_DATA_DIR"); ok {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			return "", errors.New("CUESOR_DATA_DIR must not be empty")
		}
		cleaned := filepath.Clean(filepath.FromSlash(trimmed))
		if !filepath.IsAbs(cleaned) {
			return "", fmt.Errorf("CUESOR_DATA_DIR must be an absolute path: %q", value)
		}
		return cleaned, nil
	}
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		return "", errors.New("LOCALAPPDATA is unavailable")
	}
	return filepath.Join(local, "Cuesor"), nil
}
