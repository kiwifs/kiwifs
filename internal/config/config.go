package config

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/refactor"
)

type Config struct {
	Server     ServerConfig     `toml:"server"`
	Storage    StorageConfig    `toml:"storage"`
	Search     SearchConfig     `toml:"search"`
	Versioning VersioningConfig `toml:"versioning"`
	Auth       AuthConfig       `toml:"auth"`
	Assets     AssetsConfig     `toml:"assets"`
	UI         UIConfig         `toml:"ui"`
	Backup     BackupConfig     `toml:"backup"`
	Janitor    JanitorConfig    `toml:"janitor"`
	Dataview   DataviewConfig   `toml:"dataview"`
	Memory     MemoryConfig     `toml:"memory"`
	Tracing    TracingConfig    `toml:"tracing"`
	Webhooks   WebhooksConfig   `toml:"webhooks"`
	Schema     SchemaConfig     `toml:"schema"`
	Lint       LintConfig       `toml:"lint"`
	Workflow   WorkflowConfig   `toml:"workflow"`
	Sequences  SequencesConfig  `toml:"sequences"`
	Drafts     DraftsConfig     `toml:"drafts"`
	Audit      AuditConfig      `toml:"audit"`
	Import     ImportConfig     `toml:"import"`
	Links      LinksConfig      `toml:"links"`
	Refactor   RefactorConfig   `toml:"refactor"`
	Trash      TrashConfig      `toml:"trash"`
	// Space holds per-space settings (visibility, etc.) loaded from
	// the space's own .kiwi/config.toml [space] section.
	Space SpaceSettingsConfig `toml:"space"`
	// Spaces enables multi-tenant mode: each entry becomes an
	// independent knowledge base mapped under /api/kiwi/{name}/...
	// When empty, the server runs single-space against Storage.Root.
	Spaces []SpaceConfig `toml:"spaces"`
	// WebhookEntries from [[webhooks_entries]] — config-driven
	// webhooks that are auto-registered on startup (B.5).
	WebhookEntries []WebhookEntryConfig `toml:"webhook_entries"`
	// ValidateWriteRules from [[validate_write]] — config-driven write
	// guards keyed on existing file frontmatter (append-only, immutable ADRs).
	ValidateWriteRules []ValidateWriteRuleConfig `toml:"validate_write"`
	// FormatHooks from [format_hooks.*] — pipeline FormatWrite extensions.
	FormatHooks FormatHooksConfig `toml:"format_hooks"`
	// SimilarityProfiles from [[similarity.profiles]] — named
	// nearest-neighbour spaces over frontmatter, served by
	// GET /api/kiwi/similar and the kiwi_similar tool.
	Similarity SimilarityConfig `toml:"similarity"`
}

// SimilarityConfig groups the [[similarity.profiles]] stanzas.
type SimilarityConfig struct {
	Profiles []SimilarityProfileConfig `toml:"profiles"`
}

// SimilarityProfileConfig is one [[similarity.profiles]] stanza: which pages
// are candidates and which of their frontmatter fields form the vector.
//
//	[[similarity.profiles]]
//	name = "dataset"
//	match = { kind = "dataset" }
//	numeric = ["stats.rows", "stats.columns"]
//	categorical = ["format", "license", "stats.ordered"]
//	weights = { "stats.ordered" = 3.0 }
type SimilarityProfileConfig struct {
	Name string `toml:"name"`
	// Match keeps only pages whose frontmatter field equals the value.
	Match map[string]string `toml:"match"`
	// PathPrefix further restricts candidates to a subtree.
	PathPrefix string `toml:"path_prefix"`
	// Numeric fields are compared by range-scaled difference; Categorical
	// fields by equality. Names may be dotted paths into nested
	// frontmatter, e.g. "stats.rows".
	Numeric     []string `toml:"numeric"`
	Categorical []string `toml:"categorical"`
	// Weights scales a field's contribution; unlisted fields weigh 1.
	Weights map[string]float64 `toml:"weights"`
}

// FormatHooksConfig groups optional FormatWrite hooks declared in config.toml.
type FormatHooksConfig struct {
	AutoSequence AutoSequenceConfig `toml:"auto_sequence"`
}

// AutoSequenceConfig auto-assigns the next numeric frontmatter field value
// for files written under directory when the field is absent.
type AutoSequenceConfig struct {
	Directory string `toml:"directory"`
	Field     string `toml:"field"`
}

// B.3 — Audit log config.
type AuditConfig struct {
	Enabled bool `toml:"enabled"` // default false
}

// LinksConfig controls typed frontmatter fields indexed as wiki links.
type LinksConfig struct {
	TypedFields []string `toml:"typed_fields"`
}

// TypedLinkFields returns configured typed-link frontmatter fields.
// When unset, defaults to contradicts plus ADR supersession fields.
func (l LinksConfig) TypedLinkFields() []string {
	if len(l.TypedFields) > 0 {
		return links.SanitizeTypedLinkFields(l.TypedFields)
	}
	return links.DefaultTypedLinkFields()
}

// DefaultTrashRetentionDays is how long trashed files are kept when
// [trash] retention_days is unset.
const DefaultTrashRetentionDays = 30

// TrashConfig controls soft deletes. With the trash enabled (the default),
// DELETE /api/kiwi/file and kiwi_delete move files into .kiwi/trash/ where
// they can be listed and restored; ?permanent=true still hard-deletes. The
// scheduled janitor purges items older than retention_days.
//
//	[trash]
//	enabled        = true   # default
//	retention_days = 30     # default; a negative value keeps items until purged by hand
type TrashConfig struct {
	Enabled       *bool `toml:"enabled"`
	RetentionDays int   `toml:"retention_days"`
}

// IsEnabled returns true unless explicitly set to false.
func (t TrashConfig) IsEnabled() bool {
	return t.Enabled == nil || *t.Enabled
}

// Retention is how long trashed files are kept before the janitor purges
// them. Zero means they are never purged automatically.
func (t TrashConfig) Retention() time.Duration {
	days := t.RetentionDays
	if days == 0 {
		days = DefaultTrashRetentionDays
	}
	if days < 0 {
		return 0
	}
	return time.Duration(days) * 24 * time.Hour
}

// RefactorConfig holds the standing rules for restructuring
// (kiwi_refactor_*, /api/kiwi/refactor/*, kiwifs refactor).
type RefactorConfig struct {
	// ApprovalFiles and ApprovalLinks: a plan that writes or deletes more
	// files, or rewrites more links, needs a human's approval before an
	// agent may apply it. 0 means the default (50 files, 200 links); -1
	// turns the check off.
	ApprovalFiles int `toml:"approval_files"`
	ApprovalLinks int `toml:"approval_links"`
	// Protect lists globs of paths no plan may write, delete or move.
	Protect []string `toml:"protect"`
	// Scope, when set, is the only folder plans may touch.
	Scope string `toml:"scope"`
	// FolderMap names the page that lists where pages belong (frontmatter
	// folders: or "- folder" bullets); moving into an unlisted folder is
	// a warning.
	FolderMap string `toml:"folder_map"`
}

// Policy turns the config into the planner's rules, defaults applied.
func (r RefactorConfig) Policy() refactor.Policy {
	limit := func(v, def int) int {
		switch {
		case v < 0:
			return 0
		case v == 0:
			return def
		}
		return v
	}
	return refactor.Policy{
		ApprovalFiles: limit(r.ApprovalFiles, 50),
		ApprovalLinks: limit(r.ApprovalLinks, 200),
		Protect:       r.Protect,
		Scope:         r.Scope,
		FolderMap:     r.FolderMap,
	}
}

// ImportConfig controls the data import subsystem — Airbyte integration,
// connector preferences, and API key configuration.
type ImportConfig struct {
	// AirbyteAPIKey is an Airbyte Cloud API key for users without Docker.
	// Supports ${ENV} expansion: api_key = "${AIRBYTE_API_KEY}"
	AirbyteAPIKey string `toml:"airbyte_api_key"`

	// AirbyteWorkspaceID is the Airbyte Cloud workspace to use.
	AirbyteWorkspaceID string `toml:"airbyte_workspace_id"`

	// DockerHost overrides DOCKER_HOST for connector execution.
	DockerHost string `toml:"docker_host"`

	// PreferAirbyte routes network sources through Airbyte even when
	// legacy built-in connectors are available. Default: true when Docker
	// is available or airbyte_api_key is set.
	PreferAirbyte *bool `toml:"prefer_airbyte"`

	// ImagePrefix overrides the default "airbyte/" prefix for connector images.
	// Useful for private registries: e.g. "registry.example.com/airbyte/"
	ImagePrefix string `toml:"image_prefix"`

	// PullPolicy controls when Docker images are pulled.
	// "always" | "if-not-present" | "never". Default: "if-not-present"
	PullPolicy string `toml:"pull_policy"`
}

// IsPreferAirbyte returns true unless explicitly set to false.
func (c ImportConfig) IsPreferAirbyte() bool {
	return c.PreferAirbyte == nil || *c.PreferAirbyte
}

// ValidateWriteMatchConfig selects files by a frontmatter field value.
type ValidateWriteMatchConfig struct {
	Frontmatter string   `toml:"frontmatter"`
	Value       string   `toml:"value"`
	Values      []string `toml:"values"`
}

// ValidateWriteRuleConfig is one [[validate_write]] stanza. Rules apply only
// when the existing file's frontmatter matches; new files are unaffected.
type ValidateWriteRuleConfig struct {
	Name    string                   `toml:"name"`
	Match   ValidateWriteMatchConfig `toml:"match"`
	Reject  string                   `toml:"reject"` // overwrite | body_change
	Message string                   `toml:"message"`
}

// B.5 — Config-driven webhook entry (statically declared in config.toml).
type WebhookEntryConfig struct {
	URL      string   `toml:"url"`
	Events   []string `toml:"events"`    // file.created, file.updated, file.deleted
	Secret   string   `toml:"secret"`    // HMAC signing secret
	PathGlob string   `toml:"path_glob"` // optional glob filter
}

type WebhooksConfig struct {
	Enabled    bool `toml:"enabled"`
	MaxWorkers int  `toml:"max_workers"`
	MaxRetries int  `toml:"max_retries"`
	// AllowPrivate lets webhooks target loopback and private-network
	// addresses, e.g. a receiver on the same host.
	AllowPrivate bool `toml:"allow_private"`
}

type SchemaConfig struct {
	Enforce bool `toml:"enforce"`
	// Discriminator names the frontmatter field whose value selects the schema
	// in .kiwi/schemas/{value}.json. Workspace templates disagree on this —
	// some use "type", others "kind" — so it has to be configurable.
	// Default: "type".
	Discriminator string `toml:"discriminator"`
	// EnforceLevel is "reject" (default) or "warn". Warn logs the violation and
	// lets the write through, which is what makes adopting schemas on an
	// existing workspace practical.
	EnforceLevel string `toml:"enforce_level"`
}

// DiscriminatorField returns the configured discriminator, defaulting to "type".
func (c SchemaConfig) DiscriminatorField() string {
	if c.Discriminator == "" {
		return "type"
	}
	return c.Discriminator
}

// IsWarnOnly reports whether validation failures should be logged rather than
// rejecting the write.
func (c SchemaConfig) IsWarnOnly() bool {
	return strings.EqualFold(strings.TrimSpace(c.EnforceLevel), "warn")
}

// LintConfig controls markdown lint and auto-format behaviour.
type LintConfig struct {
	// AutoFormat normalizes markdown on write (table alignment, trailing
	// whitespace, unclosed fences, etc.). Default: true.
	AutoFormat *bool `toml:"auto_format"`
	// RejectErrors rejects writes that contain error-severity lint issues
	// after auto-format has run. Default: true.
	RejectErrors *bool `toml:"reject_errors"`
}

// IsAutoFormat returns true unless explicitly set to false.
func (l LintConfig) IsAutoFormat() bool {
	return l.AutoFormat == nil || *l.AutoFormat
}

// IsRejectErrors returns true unless explicitly set to false.
func (l LintConfig) IsRejectErrors() bool {
	return l.RejectErrors == nil || *l.RejectErrors
}

type WorkflowConfig struct {
	Transitions        map[string][]string `toml:"transitions"`
	EnforceTransitions bool                `toml:"enforce_transitions"`
}

type SequencesConfig struct {
	Directories []string `toml:"directories"`
}

type DraftsConfig struct {
	Enabled     bool   `toml:"enabled"`
	MaxActive   int    `toml:"max_active"`
	AutoDiscard string `toml:"auto_discard"`
}

type JanitorConfig struct {
	Interval           string                   `toml:"interval"`
	StaleDays          int                      `toml:"stale_days"`
	StartupScan        bool                     `toml:"startup_scan"`
	ExecutionStaleness ExecutionStalenessConfig `toml:"execution_staleness"`

	// External link rot detection. Opt-in: when ExternalLinkCheck is true the
	// janitor sends HEAD requests (falling back to a ranged GET) to every
	// http(s) URL in page bodies and flags 4xx/5xx and unreachable ones as
	// external-link-rot. Results are cached in .kiwi/state/link-check.json.
	// Loopback, private, link-local and CGNAT addresses are never probed
	// unless ExternalLinkAllowPrivate is set (for intranet wikis whose links
	// point at internal hosts).
	//
	//	[janitor]
	//	external_link_check         = true
	//	external_link_timeout       = "5s"            # per request
	//	external_link_ignore        = ["localhost", "example.com"]  # hosts and subdomains
	//	external_link_cache_ttl     = "24h"
	//	external_link_allow_private = false
	ExternalLinkCheck        bool     `toml:"external_link_check"`
	ExternalLinkTimeout      string   `toml:"external_link_timeout"`
	ExternalLinkIgnore       []string `toml:"external_link_ignore"`
	ExternalLinkCacheTTL     string   `toml:"external_link_cache_ttl"`
	ExternalLinkAllowPrivate bool     `toml:"external_link_allow_private"`
}

// ExecutionStalenessConfig flags runbooks (or other directory-scoped pages) when
// execution metadata goes stale. Opt-in: leave directory empty to disable.
//
// Example (.kiwi/config.toml):
//
//	[janitor.execution_staleness]
//	directory = "runbooks/"
//	date_field = "last_executed"   # default when omitted
//	max_age_days = 90              # defaults to [janitor].stale_days when 0
//
//	[janitor.execution_staleness.flag_values]
//	last_outcome = "failure"       # flag regardless of age when field matches
//
// Surfaces as execution-stale warnings in kiwifs check, kiwifs janitor, the
// scheduled background janitor, and GET /api/kiwi/janitor. Works alongside
// generic review staleness (reviewed / next-review) without replacing it.
type ExecutionStalenessConfig struct {
	Directory  string            `toml:"directory"`
	DateField  string            `toml:"date_field"`
	MaxAgeDays int               `toml:"max_age_days"`
	FlagValues map[string]string `toml:"flag_values"`
}

// Enabled reports whether the execution staleness rule is configured.
func (c ExecutionStalenessConfig) Enabled() bool {
	return strings.TrimSpace(c.Directory) != ""
}

type DataviewConfig struct {
	MaxScanRows    int               `toml:"max_scan_rows"`
	QueryTimeout   string            `toml:"query_timeout"`
	MaxAutoIndexes int               `toml:"max_auto_indexes"`
	ComputedFields bool              `toml:"computed_fields"`
	CustomFields   map[string]string `toml:"custom_fields"`
}

// TracingConfig controls query tracing — structured JSON records of what
// KiwiFS did during each MCP or HTTP request (files read, searches run,
// links resolved, etc.). Enabled by default (stderr). Set enabled=false
// to suppress trace output entirely.
type TracingConfig struct {
	Enabled *bool  `toml:"enabled"` // nil (unset) treated as true
	Output  string `toml:"output"`  // "stderr" (default) or "file"
	File    string `toml:"file"`    // path when output="file"
}

// IsEnabled returns true unless explicitly set to false.
func (t TracingConfig) IsEnabled() bool {
	return t.Enabled == nil || *t.Enabled
}

// MemoryConfig controls episodic/semantic heuristics and consolidation tooling.
// Files under episodes_path_prefix are treated as episodic when frontmatter
// is ambiguous. Empty prefix defaults to the path used by `kiwifs init --template knowledge`.
type MemoryConfig struct {
	EpisodesPathPrefix string `toml:"episodes_path_prefix"`
}

// BackupConfig controls automatic git push to a remote repository.
// When Remote is non-empty, the server pushes on a ticker so the
// knowledge base has an off-host copy. Env vars KIWI_BACKUP_REMOTE,
// KIWI_BACKUP_INTERVAL, and KIWI_BACKUP_REBASE_BEFORE_PUSH override TOML
// values for Docker-native config.
type BackupConfig struct {
	Remote           string `toml:"remote"`             // e.g. "git@github.com:user/kb.git"
	Interval         string `toml:"interval"`           // duration string, default "5m"
	Branch           string `toml:"branch"`             // default: current branch
	RebaseBeforePush *bool  `toml:"rebase_before_push"` // default: true
}

func (b BackupConfig) IsRebaseBeforePush() bool {
	return b.RebaseBeforePush == nil || *b.RebaseBeforePush
}

// ToolbarConfig controls which built-in header view buttons appear and in what order.
// Example:
//
//	[ui.toolbar]
//	views = ["graph", "kanban", "bases"]
type ToolbarConfig struct {
	Views []string `toml:"views"`
}

// UIConfig controls frontend behaviour. Toggled via [ui] in config.toml.
type UIConfig struct {
	ThemeLocked     bool              `toml:"theme_locked"`
	CustomCSS       string            `toml:"custom_css"`       // relative path, default .kiwi/custom.css
	KeybindingsFile string            `toml:"keybindings_file"` // relative path, default .kiwi/keybindings.json
	Keybindings     map[string]string `toml:"keybindings"`      // inline [ui.keybindings] overrides
	// StartPage controls the first-load landing view when no deep link is present.
	// "welcome" (default) | "recent" | "dashboard" | a file path such as "index.md".
	StartPage string           `toml:"start_page"`
	Sidebar   UISidebarConfig  `toml:"sidebar"`
	Branding  BrandingConfig   `toml:"branding"`
	Features  UIFeaturesConfig `toml:"features"`
	Toolbar   ToolbarConfig    `toml:"toolbar"`
	Editor    UIEditorConfig   `toml:"editor"`
	Tags      UITagsConfig     `toml:"tags"`
	Theme     UIThemeConfig    `toml:"theme"`
	// TypedFences controls whether bare widget tags (```array, ```tree, …)
	// render as widgets. A workspace importing a vault that already uses
	// ```tree for directory listings can set it to false, or list only the
	// tags it wants, and keep the explicit `kiwi-…` spellings either way.
	TypedFences *bool    `toml:"typed_fences"`
	FenceAllow  []string `toml:"typed_fence_tags"`
}

// TypedFencesEnabled reports whether bare widget tags should render.
// Unset means on: the feature only ever upgrades a block that would otherwise
// be an unreadable wall of YAML.
func (u UIConfig) TypedFencesEnabled() bool {
	return u.TypedFences == nil || *u.TypedFences
}

// UIThemeConfig controls workspace-defined theme presets and preset filtering
// via [ui.theme] in config.toml.
type UIThemeConfig struct {
	// PresetsDir is the workspace-relative directory containing theme preset
	// JSON files. Defaults to ".kiwi/themes".
	PresetsDir string `toml:"presets_dir"`
	// AllowedPresets restricts the presets available in the UI theme selector.
	// Nil means all built-in and workspace presets are allowed.
	AllowedPresets []string `toml:"allowed_presets"`
}

// ResolvedPresetsDir returns the cleaned workspace-relative presets directory,
// falling back to ".kiwi/themes" when empty or unsafe.
func (t UIThemeConfig) ResolvedPresetsDir() string {
	raw := strings.TrimSpace(t.PresetsDir)
	if raw == "" {
		return ".kiwi/themes"
	}
	if filepath.IsAbs(raw) || strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "\\") {
		return ".kiwi/themes"
	}
	rel := filepath.ToSlash(filepath.Clean(raw))
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || strings.Contains(rel, "..") {
		return ".kiwi/themes"
	}
	return rel
}

// UITagsConfig controls which frontmatter keys render as header chips and
// how named values are coloured. Example:
//
//	[ui.tags]
//	banner = ["status", "difficulty", "tags", "companies"]
//	hide = ["internal_id"]
//
//	[ui.tags.colors]
//	easy = "emerald"
//	google = "#4285F4"
type UITagsConfig struct {
	// Banner is the ordered list of frontmatter keys shown as chips under the
	// title. nil means default (["tags"]); an explicit empty list hides chips.
	Banner []string          `toml:"banner"`
	Hide   []string          `toml:"hide"`
	Colors map[string]string `toml:"colors"`
}

// ResolvedBanner returns the chip fields. Unset banner keeps the historical
// default of just `tags`.
func (t UITagsConfig) ResolvedBanner() []string {
	if t.Banner == nil {
		return []string{"tags"}
	}
	return t.Banner
}

// UIEditorConfig holds editor customization (slash commands, etc.).
type UIEditorConfig struct {
	SlashCommands []SlashCommandConfig `toml:"slash_commands"`
	// SlashCommandsFile is the space-relative per-space commands file,
	// default .kiwi/slash-commands.toml.
	SlashCommandsFile string `toml:"slash_commands_file"`
}

// SlashCommandConfig is one [[ui.editor.slash_commands]] entry, or one
// [[commands]] entry in .kiwi/slash-commands.toml. Exactly one of Insert and
// Template must be set.
type SlashCommandConfig struct {
	ID          string   `toml:"id"`
	Label       string   `toml:"label"`
	Icon        string   `toml:"icon"`
	Description string   `toml:"description"`
	Aliases     []string `toml:"aliases"`
	Insert      string   `toml:"insert"`   // inline text; {{cursor}} marks the caret
	Template    string   `toml:"template"` // workspace-relative markdown path
}

// BrandingConfig controls white-label app name, logo, favicon, and welcome copy.
type BrandingConfig struct {
	Name           string `toml:"name"`
	LogoURL        string `toml:"logo_url"`
	FaviconURL     string `toml:"favicon_url"`
	WelcomeTitle   string `toml:"welcome_title"`
	WelcomeMessage string `toml:"welcome_message"`
}

const (
	DefaultBrandingName           = "KiwiFS"
	DefaultBrandingLogoURL        = "/kiwifs.png"
	DefaultBrandingFaviconURL     = "/favicon.svg"
	DefaultBrandingWelcomeTitle   = "Welcome to KiwiFS"
	DefaultBrandingWelcomeMessage = "Your knowledge base is ready. Get started by creating a page or exploring existing content."
)

func (b BrandingConfig) ResolvedName() string {
	if b.Name != "" {
		return b.Name
	}
	return DefaultBrandingName
}

func (b BrandingConfig) ResolvedLogoURL() string {
	if b.LogoURL != "" {
		return ResolveBrandingAssetURL(b.LogoURL)
	}
	return DefaultBrandingLogoURL
}

func (b BrandingConfig) ResolvedFaviconURL() string {
	if b.FaviconURL != "" {
		return ResolveBrandingAssetURL(b.FaviconURL)
	}
	return DefaultBrandingFaviconURL
}

func (b BrandingConfig) ResolvedWelcomeTitle() string {
	if b.WelcomeTitle != "" {
		return b.WelcomeTitle
	}
	return DefaultBrandingWelcomeTitle
}

func (b BrandingConfig) ResolvedWelcomeMessage() string {
	if b.WelcomeMessage != "" {
		return b.WelcomeMessage
	}
	return DefaultBrandingWelcomeMessage
}

func (b BrandingConfig) HasCustomLogo() bool {
	return b.LogoURL != ""
}

// ResolveBrandingAssetURL maps workspace-relative paths to /raw/ URLs.
func ResolveBrandingAssetURL(u string) string {
	if u == "" {
		return ""
	}
	if strings.HasPrefix(u, "/") || strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") {
		return u
	}
	return "/raw/" + strings.TrimPrefix(u, "./")
}

// UISidebarConfig controls workspace sidebar layout: pinned pages, hidden
// paths, and custom section groupings declared in [ui.sidebar].
type UISidebarConfig struct {
	Pinned   []string                 `toml:"pinned"`
	Hidden   []string                 `toml:"hidden"`
	Sections []UISidebarSectionConfig `toml:"sections"`
}

// UISidebarSectionConfig is one [[ui.sidebar.sections]] entry grouping tree
// paths under a labeled sidebar section.
type UISidebarSectionConfig struct {
	Label string   `toml:"label"`
	Paths []string `toml:"paths"`
}

// ResolvedSections returns sidebar sections with non-empty labels.
func (s UISidebarConfig) ResolvedSections() []UISidebarSectionConfig {
	out := make([]UISidebarSectionConfig, 0, len(s.Sections))
	for _, sec := range s.Sections {
		if strings.TrimSpace(sec.Label) == "" {
			continue
		}
		out = append(out, sec)
	}
	return out
}

// ResolvedStartPage returns the normalized start page mode. Empty config defaults to "welcome".
func (u UIConfig) ResolvedStartPage() string {
	if s := strings.TrimSpace(u.StartPage); s != "" {
		return s
	}
	return "welcome"
}

// AssetsConfig controls binary upload limits and MIME allowlist. Zero values
// trigger the defaults enforced by handlers (10 MB, the common image + PDF
// types) so a missing [assets] section still produces a sane policy.
type AssetsConfig struct {
	MaxFileSize  string   `toml:"max_file_size"` // humanized, e.g. "10MB"
	AllowedTypes []string `toml:"allowed_types"` // MIME allowlist
}

// SpaceConfig is one entry in the multi-space roster.
type SpaceConfig struct {
	Name       string `toml:"name"`
	Root       string `toml:"root"`
	Visibility string `toml:"visibility"` // private | unlisted | public (default: private)
	// Backup, from [spaces.backup], takes precedence over the [backup]
	// section in the space's own .kiwi/config.toml. Spaces never inherit
	// the primary [backup]: pushing unrelated repos to one remote would
	// clobber each other.
	Backup *BackupConfig `toml:"backup"`
}

// SpaceSettingsConfig holds per-space settings loaded from the space's
// own .kiwi/config.toml [space] section.
type SpaceSettingsConfig struct {
	// Name is the primary space's label in the space selector and
	// /api/kiwi/{name}/... routes. Unset, the serve root is "default".
	Name       string `toml:"name"`
	Visibility string `toml:"visibility"` // private | unlisted | public (default: private)
}

// PrimarySpaceName returns the registered name for the serve-root space.
func (c *Config) PrimarySpaceName() string {
	if c != nil && strings.TrimSpace(c.Space.Name) != "" {
		return strings.TrimSpace(c.Space.Name)
	}
	return "default"
}

type ServerConfig struct {
	Host        string          `toml:"host"`
	Port        int             `toml:"port"`
	CORSOrigins []string        `toml:"cors_origins"`
	PublicURL   string          `toml:"public_url"`
	RateLimit   RateLimitConfig `toml:"rate_limit"`
	CORS        CORSConfig      `toml:"cors"`
}

// B.4 — Per-token rate limiting config.
type RateLimitConfig struct {
	RequestsPerMinute int `toml:"requests_per_minute"` // default 300
	BurstSize         int `toml:"burst_size"`          // default 50
}

// B.6 — CORS hardening config.
type CORSConfig struct {
	AllowedOrigins   []string `toml:"allowed_origins"`
	AllowedMethods   []string `toml:"allowed_methods"`
	AllowCredentials *bool    `toml:"allow_credentials"`
	MaxAge           int      `toml:"max_age"` // seconds
}

type StorageConfig struct {
	Root string `toml:"root"`
}

type SearchConfig struct {
	Engine        string       `toml:"engine"`          // grep | sqlite
	AsyncIndex    *bool        `toml:"async_index"`     // default true for sqlite
	IndexWindowMs int          `toml:"index_window_ms"` // default 200
	IndexBatchMax int          `toml:"index_batch_max"` // default 100
	Vector        VectorConfig `toml:"vector"`
}

// VectorConfig turns on semantic search and wires an embedder to a store.
// Both [search.vector.embedder] and [search.vector.store] are required when
// enabled = true.
type VectorConfig struct {
	Enabled     bool              `toml:"enabled"`
	Embedder    EmbedderConfig    `toml:"embedder"`
	Store       VectorStoreConfig `toml:"store"`
	Chunk       VectorChunkConfig `toml:"chunk"`
	WorkerCount int               `toml:"worker_count"`
}

type EmbedderConfig struct {
	Provider   string            `toml:"provider"` // openai | ollama | http | cohere | voyage | bedrock | vertex | onnx
	Type       string            `toml:"type"`     // alias for provider (issue #102 used type = "onnx")
	Model      string            `toml:"model"`
	APIKey     string            `toml:"api_key"` // ${ENV} expansion supported
	BaseURL    string            `toml:"base_url"`
	URL        string            `toml:"url"` // provider=http
	Dimensions int               `toml:"dimensions"`
	Headers    map[string]string `toml:"headers"` // provider=http
	Timeout    string            `toml:"timeout"` // duration string, e.g. "120s"

	// provider=onnx
	ModelPath     string `toml:"model_path"`
	TokenizerPath string `toml:"tokenizer_path"`
	RuntimePath   string `toml:"runtime_path"` // optional path to libonnxruntime shared library
	MaxTokens     int    `toml:"max_tokens"`
	Pooling       string `toml:"pooling"`   // mean | cls
	Normalize     *bool  `toml:"normalize"` // default true
	QueryPrefix   string `toml:"query_prefix"`
	PassagePrefix string `toml:"passage_prefix"`
	InputIDsName  string `toml:"input_ids_name"`
	AttentionName string `toml:"attention_name"`
	TokenTypeName string `toml:"token_type_name"`
	OutputName    string `toml:"output_name"`

	// provider=bedrock
	Region string `toml:"region"`

	// provider=vertex
	Project         string `toml:"project"`          // GCP project id
	Location        string `toml:"location"`         // e.g. "us-central1"
	CredentialsFile string `toml:"credentials_file"` // path to service account JSON (optional; falls back to ADC)
}

// ResolvedProvider returns the embedder backend name, using Type as an alias
// when Provider is unset (issue #102: type = "onnx").
func (c EmbedderConfig) ResolvedProvider() string {
	if c.Provider != "" {
		return c.Provider
	}
	return c.Type
}

type VectorStoreConfig struct {
	Provider string `toml:"provider"` // sqlite | qdrant | pinecone | weaviate | pgvector

	// HTTP-based stores (qdrant, pinecone, weaviate) share these.
	URL        string `toml:"url"`
	APIKey     string `toml:"api_key"`
	Collection string `toml:"collection"` // qdrant collection / weaviate class / pinecone index
	Namespace  string `toml:"namespace"`  // pinecone namespace (optional)

	// pgvector — DSN is a standard postgres connection string.
	DSN   string `toml:"dsn"`
	Table string `toml:"table"`
}

type VectorChunkConfig struct {
	Size    int `toml:"size"`
	Overlap int `toml:"overlap"`
	// ContextTemplate is a text/template rendered per chunk and prepended to
	// the chunk text before embedding, so a chunk carries the page it came
	// from instead of being a naked paragraph. Fields: .Title, .Path,
	// .Headings, .HeadingPath, .Frontmatter. Empty means the built-in default
	// ("{{ .Headings }}"), which matches pre-existing indexes byte for byte.
	// Changing this requires a reindex — stored chunk text is not rewritten.
	ContextTemplate string `toml:"context_template"`
	// ContextHookURL, when set, is POSTed per chunk and its {"context": "..."}
	// response replaces the rendered template. Any failure (timeout, non-2xx,
	// bad JSON, empty string) falls back to the template rather than dropping
	// the chunk. This is deliberately a plain HTTP hook: the server does no
	// LLM inference of its own.
	ContextHookURL string `toml:"context_hook_url"`
}

type VersioningConfig struct {
	Strategy      string `toml:"strategy"`        // git | cow | none
	AsyncCommit   *bool  `toml:"async_commit"`    // default true for git
	BatchWindowMs int    `toml:"batch_window_ms"` // default 200
	BatchMaxSize  int    `toml:"batch_max_size"`  // default 50
	// MaxVersions caps the number of snapshots kept per file when strategy =
	// "cow". Zero means "unbounded" (not recommended — .versions/ grows
	// forever). The spec default is 100; callers that want explicit opt-in
	// can leave it zero and set it in config.toml.
	MaxVersions int `toml:"max_versions"`
}

type AuthConfig struct {
	Type    string        `toml:"type"`     // none | apikey | perspace | oidc
	APIKey  string        `toml:"api_key"`  // single global key for type=apikey
	APIKeys []APIKeyEntry `toml:"api_keys"` // per-space keys for type=perspace
	OIDC    OIDCConfig    `toml:"oidc"`
}

type APIKeyEntry struct {
	Key    string `toml:"key"`
	Space  string `toml:"space"`
	Actor  string `toml:"actor"`
	Scope  string `toml:"scope"`  // read | write | admin (default: admin)
	Prefix string `toml:"prefix"` // optional path prefix restriction
}

type OIDCConfig struct {
	Issuer   string `toml:"issuer"`
	ClientID string `toml:"client_id"`
}

// Load reads .kiwi/config.toml from root. Missing file returns an empty Config.
// String fields of the form ${ENV_VAR} are expanded from the process
// environment — useful for keeping secrets (api_key) out of the repo. The
// expansion walks every exported string field via reflect so adding a new
// secret-bearing field to Config doesn't require remembering to list it
// here; this caught a real bug where Auth.APIKey ignored ${…}.
func Load(root string) (*Config, error) {
	var cfg Config
	path := filepath.Join(root, ".kiwi", "config.toml")
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return nil, err
	}
	expandAllEnv(&cfg)
	applyBackupEnv(&cfg)
	normalizeConfig(&cfg)
	return &cfg, nil
}

// LoadBackup reads only the [backup] section of root's .kiwi/config.toml,
// for spaces other than the primary. ${VAR} references are expanded, but the
// KIWI_BACKUP_* overrides are not applied: they configure the primary space,
// and applying them here would point every space at the same remote. A
// missing file yields an empty BackupConfig.
func LoadBackup(root string) (BackupConfig, error) {
	var file struct {
		Backup BackupConfig `toml:"backup"`
	}
	path := filepath.Join(root, ".kiwi", "config.toml")
	if _, err := toml.DecodeFile(path, &file); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return BackupConfig{}, nil
		}
		return BackupConfig{}, err
	}
	expandAllEnv(&file.Backup)
	return file.Backup, nil
}

func normalizeConfig(cfg *Config) {
	if resolved := cfg.Search.Vector.Embedder.ResolvedProvider(); resolved != "" {
		cfg.Search.Vector.Embedder.Provider = resolved
	}
}

// ResolvedPublicURL returns the public URL for building permalinks.
// Priority: explicit public_url > KIWI_PUBLIC_URL env var.
// Returns "" when neither is configured — the localhost fallback is only
// useful for the UI's own routing, not for shareable permalinks.
func (c *Config) ResolvedPublicURL() string {
	if c.Server.PublicURL != "" {
		return strings.TrimRight(c.Server.PublicURL, "/")
	}
	return ""
}

// Permalink returns the full permalink URL for a given file path.
// Each path segment is individually URL-encoded per RFC 3986.
// Returns "" when publicURL is empty.
func Permalink(publicURL, path string) string {
	if publicURL == "" {
		return ""
	}
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	for i, s := range segments {
		segments[i] = url.PathEscape(s)
	}
	return publicURL + "/page/" + strings.Join(segments, "/")
}

func applyBackupEnv(cfg *Config) {
	if v := os.Getenv("KIWI_BACKUP_REMOTE"); v != "" {
		cfg.Backup.Remote = v
	}
	if v := os.Getenv("KIWI_BACKUP_INTERVAL"); v != "" {
		cfg.Backup.Interval = v
	}
	if v := os.Getenv("KIWI_BACKUP_REBASE_BEFORE_PUSH"); v != "" {
		cfg.Backup.RebaseBeforePush = parseBoolPtr(v)
	}
	if v := os.Getenv("KIWI_PUBLIC_URL"); v != "" {
		cfg.Server.PublicURL = v
	}
}

func parseBoolPtr(v string) *bool {
	b := strings.EqualFold(v, "1") || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes") || strings.EqualFold(v, "on")
	return &b
}

// expandAllEnv walks every exported string field (at any nesting depth)
// reachable from v and replaces ${VAR} with the environment value. Also
// covers []string, map[string]string, and string slices of structs.
//
// We stop at unexported fields (`reflect` can't set them) and at types
// we don't recognise — there's no reason for a hidden env reference in
// an int, bool, or time.Time. Keeping the set conservative means a
// malformed config can't accidentally rewrite a numeric field.
func expandAllEnv(v interface{}) {
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Ptr {
		rv = rv.Elem()
	}
	walkForEnv(rv)
}

func walkForEnv(rv reflect.Value) {
	if !rv.IsValid() {
		return
	}
	switch rv.Kind() {
	case reflect.Struct:
		for i := 0; i < rv.NumField(); i++ {
			// PkgPath != "" → unexported; reflect.Set would panic, and
			// there's no legitimate reason to put a secret in a private
			// field anyway.
			if rv.Type().Field(i).PkgPath != "" {
				continue
			}
			walkForEnv(rv.Field(i))
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			walkForEnv(rv.Index(i))
		}
	case reflect.Map:
		if rv.Type().Elem().Kind() != reflect.String {
			return
		}
		for _, k := range rv.MapKeys() {
			rv.SetMapIndex(k, reflect.ValueOf(expandEnv(rv.MapIndex(k).String())))
		}
	case reflect.Ptr:
		if !rv.IsNil() {
			walkForEnv(rv.Elem())
		}
	case reflect.String:
		if rv.CanSet() {
			rv.SetString(expandEnv(rv.String()))
		}
	}
}

// envRe matches ${VAR} — used for inline substitution of config strings.
var envRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expandEnv replaces ${VAR} occurrences with os.Getenv("VAR"). Unset variables
// expand to empty string (same as shell behaviour). Values without any ${...}
// pass through untouched.
func expandEnv(s string) string {
	if s == "" || !containsEnvRef(s) {
		return s
	}
	return envRe.ReplaceAllStringFunc(s, func(m string) string {
		name := m[2 : len(m)-1]
		return os.Getenv(name)
	})
}

func containsEnvRef(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] == '$' && s[i+1] == '{' {
			return true
		}
	}
	return false
}
