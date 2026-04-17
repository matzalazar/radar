package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Config is the top-level configuration for radar.
type Config struct {
	General GeneralConfig  `toml:"general"`
	Sources []SourceConfig `toml:"sources"`
}

// GeneralConfig holds application-wide settings.
type GeneralConfig struct {
	PollOnStartup bool   `toml:"poll_on_startup"`
	DBPath        string `toml:"db_path"`
}

// SourceConfig is the raw TOML representation of a source entry.
// The Type field determines which connector is instantiated.
type SourceConfig struct {
	Type         string       `toml:"type"`
	Name         string       `toml:"name"`
	PollInterval TomlDuration `toml:"poll_interval"`
	Tags         []string     `toml:"tags,omitempty"`

	// Reddit
	Subreddit string `toml:"subreddit,omitempty"`

	// GitHub Issues
	Owner  string   `toml:"owner,omitempty"`
	Repo   string   `toml:"repo,omitempty"`
	Labels []string `toml:"labels,omitempty"`
	Token  string   `toml:"token,omitempty"`

	// Kaggle API
	Search   string `toml:"search,omitempty"`
	Username string `toml:"username,omitempty"`
	Key      string `toml:"key,omitempty"`

	// Generic RSS
	URL string `toml:"url,omitempty"`
}

// TomlDuration wraps time.Duration to allow parsing from a TOML string (e.g. "1h30m").
type TomlDuration struct {
	time.Duration
}

func (d *TomlDuration) UnmarshalText(text []byte) error {
	dur, err := time.ParseDuration(string(text))
	if err != nil {
		return fmt.Errorf("config: invalid duration %q: %w", text, err)
	}
	d.Duration = dur
	return nil
}

func (d TomlDuration) MarshalText() ([]byte, error) {
	return []byte(d.Duration.String()), nil
}

// Load reads and validates the TOML configuration file at path.
// If the file does not exist, a default config with no sources is returned
// so the TUI can still launch and the user can explore the interface.
func Load(path string) (*Config, error) {
	path = expandHome(path)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		cfg := defaultConfig()
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: read file: %w", err)
	}

	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: parse toml: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// defaultConfig returns a minimal config used when no config file is found.
func defaultConfig() *Config {
	return &Config{
		General: GeneralConfig{
			PollOnStartup: false,
			DBPath:        "~/.local/share/radar/radar.db",
		},
	}
}

func (c *Config) validate() error {
	if c.General.DBPath == "" {
		c.General.DBPath = "~/.local/share/radar/radar.db"
	}
	for i, src := range c.Sources {
		if src.Type == "" {
			return fmt.Errorf("config: source[%d]: missing type", i)
		}
		if src.Name == "" {
			return fmt.Errorf("config: source[%d]: missing name", i)
		}
		if src.PollInterval.Duration <= 0 {
			return fmt.Errorf("config: source[%d] (%s): poll_interval must be positive", i, src.Name)
		}
		switch src.Type {
		case "reddit":
			if src.Subreddit == "" {
				return fmt.Errorf("config: source[%d] (%s): reddit source requires subreddit", i, src.Name)
			}
		case "github_issues":
			if src.Owner == "" || src.Repo == "" {
				return fmt.Errorf("config: source[%d] (%s): github_issues source requires owner and repo", i, src.Name)
			}
		case "kaggle":
			// search is optional
		case "rss":
			if src.URL == "" {
				return fmt.Errorf("config: source[%d] (%s): rss source requires url", i, src.Name)
			}
		case "thn":
			// no extra fields required
		default:
			return fmt.Errorf("config: source[%d]: unknown type %q", i, src.Type)
		}
	}
	return nil
}

// defaultConfigTOML is written to a new radar.toml when AppendSource is called
// and no config file exists yet.
const defaultConfigTOML = `[general]
poll_on_startup = true
db_path = "~/.local/share/radar/radar.db"
`

// RemoveSource removes the first source with the given name from the config
// file, then rewrites the file. Returns an error if the source is not found.
func RemoveSource(path string, sourceName string) error {
	path = expandHome(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("config: read file: %w", err)
	}
	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("config: parse toml: %w", err)
	}

	found := false
	filtered := cfg.Sources[:0]
	for _, src := range cfg.Sources {
		if src.Name == sourceName && !found {
			found = true
			continue
		}
		filtered = append(filtered, src)
	}
	if !found {
		return fmt.Errorf("config: source %q not found", sourceName)
	}
	cfg.Sources = filtered

	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("config: rewrite file: %w", err)
	}
	defer f.Close()
	if err := toml.NewEncoder(f).Encode(cfg); err != nil {
		return fmt.Errorf("config: encode toml: %w", err)
	}
	return nil
}

// AppendSource writes a new [[sources]] block to the config file at path.
// If the file does not exist it is created with a default [general] section first.
// If the parent directory does not exist it is created.
func AppendSource(path string, src SourceConfig) error {
	path = expandHome(path)

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("config: create config dir: %w", err)
	}

	if _, err := os.Stat(path); os.IsNotExist(err) {
		if werr := os.WriteFile(path, []byte(defaultConfigTOML), 0o644); werr != nil {
			return fmt.Errorf("config: create config file: %w", werr)
		}
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("config: open for append: %w", err)
	}
	defer f.Close()

	if _, err := f.WriteString(formatSourceBlock(src)); err != nil {
		return fmt.Errorf("config: write source block: %w", err)
	}
	return nil
}

func formatSourceBlock(src SourceConfig) string {
	var sb strings.Builder
	sb.WriteString("\n[[sources]]\n")
	sb.WriteString(fmt.Sprintf("type          = %q\n", src.Type))
	sb.WriteString(fmt.Sprintf("name          = %q\n", src.Name))
	sb.WriteString(fmt.Sprintf("poll_interval = %q\n", src.PollInterval.Duration.String()))
	if len(src.Tags) > 0 {
		quoted := make([]string, len(src.Tags))
		for i, t := range src.Tags {
			quoted[i] = fmt.Sprintf("%q", t)
		}
		sb.WriteString(fmt.Sprintf("tags          = [%s]\n", strings.Join(quoted, ", ")))
	}
	switch src.Type {
	case "reddit":
		sb.WriteString(fmt.Sprintf("subreddit     = %q\n", src.Subreddit))
	case "github_issues":
		sb.WriteString(fmt.Sprintf("owner         = %q\n", src.Owner))
		sb.WriteString(fmt.Sprintf("repo          = %q\n", src.Repo))
		if len(src.Labels) > 0 {
			quoted := make([]string, len(src.Labels))
			for i, l := range src.Labels {
				quoted[i] = fmt.Sprintf("%q", l)
			}
			sb.WriteString(fmt.Sprintf("labels        = [%s]\n", strings.Join(quoted, ", ")))
		}
		if src.Token != "" {
			sb.WriteString(fmt.Sprintf("token         = %q\n", src.Token))
		}
	case "kaggle":
		if src.Search != "" {
			sb.WriteString(fmt.Sprintf("search        = %q\n", src.Search))
		}
		if src.Username != "" {
			sb.WriteString(fmt.Sprintf("username      = %q\n", src.Username))
		}
		if src.Key != "" {
			sb.WriteString(fmt.Sprintf("key           = %q\n", src.Key))
		}
	case "rss":
		sb.WriteString(fmt.Sprintf("url           = %q\n", src.URL))
	case "thn":
		// no extra fields for thn
	}
	return sb.String()
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err == nil {
			return home + path[1:]
		}
	}
	return path
}
