package config

import (
	"log"
	"time"
)

// Accepted App.Env values. Only EnvDevelopment enables development-only
// behaviour: the loopback rate-limit exemption and session cookies without
// Secure. The default is EnvProduction, so forgetting ENV fails safe.
const (
	EnvDevelopment = "development"
	EnvStaging     = "staging"
	EnvProduction  = "production"
)

// Edition is the build's edition: EditionCloud (open sign-up) or
// EditionCommunity (one self-hosted user, no sign-up). The Docker build sets
// it with -ldflags; the web app inside the image is built for the same one.
var Edition = EditionCloud

const (
	EditionCloud     = "cloud"
	EditionCommunity = "community"
)

// A mistyped -ldflags value stops every binary, cmd/migrate included, before
// it acts as the wrong edition.
func init() {
	if Edition != EditionCloud && Edition != EditionCommunity {
		log.Fatalf("edition must be %s or %s, got %q", EditionCloud, EditionCommunity, Edition)
	}
}

// Community reports whether this is the Community Edition.
func Community() bool {
	return Edition == EditionCommunity
}

// SessionCookieName is the cookie Authula issues on sign-in; the API's
// authorization middleware reads the same cookie.
const SessionCookieName = "authula.session_token"

type Config struct {
	App       ConfigApp
	DB        ConfigDB
	Auth      ConfigAuth
	Sentry    ConfigSentry
	AI        ConfigAI
	MailOAuth ConfigMailOAuth
	BorderPay ConfigBorderPay
}

// ConfigBorderPay configures the pay-as-you-go top-ups; an empty API key
// keeps the top-up endpoints answering that they are unavailable.
type ConfigBorderPay struct {
	APIKey       string
	WebhookToken string
	BaseURL      string
	ReturnURL    string
}

// ConfigAI configures the Claude-backed AI features; an empty key disables them.
type ConfigAI struct {
	AnthropicAPIKey string
}

// ConfigMailOAuth configures the OAuth clients that connect mailboxes for
// the providers that offer it (Google, Microsoft, Yahoo, Zoho); a provider
// with no client id answers its OAuth button with a clear error, and its
// app password way in keeps working. iCloud and Lark offer no public IMAP
// OAuth at all, so they take no entry.
type ConfigMailOAuth struct {
	GoogleClientID        string
	GoogleClientSecret    string
	MicrosoftClientID     string
	MicrosoftClientSecret string
	YahooClientID         string
	YahooClientSecret     string
	ZohoClientID          string
	ZohoClientSecret      string
}

// ConfigAuth configures the embedded Authula server.
type ConfigAuth struct {
	BaseURL               string
	EmailFrom             string
	ResendAPIKey          string
	GoogleClientID        string
	GoogleClientSecret    string
	MicrosoftClientID     string
	MicrosoftClientSecret string
	OIDC                  ConfigOIDC
}

// ConfigOIDC configures generic OpenID Connect single sign-on (Pocket ID by
// default; any OIDC issuer with discovery works). An empty Issuer disables it.
type ConfigOIDC struct {
	Issuer       string // issuer URL; endpoints come from its discovery document
	ClientID     string
	ClientSecret string
	ProviderName string // login button label, default "Pocket ID"
	RedirectURL  string // callback registered at the provider; derived from AUTH_BASE_URL when empty
	// RequireEmailVerified admits only sign-ins whose email the provider marked verified.
	RequireEmailVerified bool
	// DisablePasswordLogin refuses email and password sign-in while OIDC is
	// configured (makes SSO the only passwordless/provider way in).
	DisablePasswordLogin bool
	// LinkExistingAccounts lets an OIDC sign-in attach to an existing user with
	// the same verified email. Authula always links, so false is refused at boot
	// rather than silently ignored.
	LinkExistingAccounts bool
	// AutoProvision creates a user for an OIDC sign-in whose verified email
	// matches no existing user. Off, such a sign-in is refused and nothing is created.
	AutoProvision bool

	// Resolved at boot from the issuer's discovery document (not flags).
	AuthURL         string
	TokenURL        string
	UserInfoURL     string
	DiscoveryFailed bool
}

// Configured reports whether OIDC was configured (even if boot discovery failed).
func (o ConfigOIDC) Configured() bool { return o.Issuer != "" }

// Enabled reports whether OIDC sign-in is active (configured and discovery succeeded).
func (o ConfigOIDC) Enabled() bool { return o.Issuer != "" && !o.DiscoveryFailed }

// PasswordLogin reports whether email and password sign-in is accepted.
// It is enabled by default and is turned off only when
// OIDC_DISABLE_PASSWORD_LOGIN is set while OIDC is configured, even if boot
// OIDC discovery fails (fail-closed).
func (c Config) PasswordLogin() bool {
	return !(c.Auth.OIDC.DisablePasswordLogin && c.Auth.OIDC.Configured())
}

type ConfigApp struct {
	Env                string
	Debug              bool
	Port               int
	Name               string
	Secret             string
	MigrateOnBoot      bool
	SeedOnBoot         bool
	SuperUserEmail     string
	SuperUserPassword  string
	CORSAllowedOrigins string
	RateLimitExemptIPs string
	TrustedProxies     string
	// AllowPrivateHosts lets user-supplied hosts (IMAP servers, LLM base
	// URLs) resolve to loopback or private addresses, e.g. a local Ollama.
	AllowPrivateHosts bool
	// MarkitdownURL is the address of the markitdown container, which
	// converts uploaded CVs to Markdown; empty turns CV upload off.
	MarkitdownURL string
	// MailSyncInterval is how often every account is synced; 0 disables
	// the background sync.
	MailSyncInterval time.Duration
	// ActivityLogRetention is how long activity log entries are kept before
	// a daily sweep deletes them; the entries carry IPs and mail subjects,
	// so forever is rarely wanted. 0 keeps the log forever.
	ActivityLogRetention time.Duration
	// AgentAutoDraftInterval is how often the agent's background automation
	// drafts replies for important mail; 0 disables the automation.
	AgentAutoDraftInterval time.Duration
	// AgentAutoDraftDailyCap bounds how many drafts the automation may queue
	// per organization per day, so a chatty inbox cannot run up the bill.
	AgentAutoDraftDailyCap int
	// TokenUsageRetention is how long token usage rows are kept before the
	// daily sweep folds their overflow into pay-as-you-go balances and
	// deletes them. 0 keeps the usage forever.
	TokenUsageRetention time.Duration
}

type ConfigDB struct {
	DSN          string
	MaxOpenConns int
	MaxIdleConns int
	MaxIdleTime  time.Duration
}

type ConfigSentry struct {
	Dsn string
}
