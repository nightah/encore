package api

import (
	"slices"
	"time"
)

// Prefix is where the API is mounted, relative to the base path.
const Prefix = "/api/v1"

// artCacheSeconds lets the browser keep artwork for a day; Kodi's references change when the image does.
const artCacheSeconds = "86400"

// artCSP sandboxes artwork opened on its own, since an SVG from Kodi could otherwise run script on Encore's origin.
const artCSP = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

// clientErrorsPerMinute caps how many browser error reports are logged; a page stuck in an error loop can't flood the log.
const clientErrorsPerMinute = 20

// freshAuth is how recent a sign-in must be to export secrets.
const freshAuth = 15 * time.Minute

const maxImportBytes = 1 << 20

// tryInterval spaces out phrases tried on the Alexa skill page: profileNlu's limit of about two a second is for the whole developer account.
const tryInterval = time.Second

// keepDeploys is how many deploys are kept in memory for GET /skill/deploy/{id}; the last one is also persisted.
const keepDeploys = 10

// keepBuilt is how many packages' hashes and sizes skillService keeps; the skill page asks for three (sized, as deployed, without library titles).
const keepBuilt = 8

// Event stream tuning.
const (
	// ringSize events are kept for clients resuming with Last-Event-ID.
	ringSize = 256
	// clientBuffer events may queue for one client; a client that falls further behind is dropped and reconnects.
	clientBuffer = 64
)

const wakeTimeout = 2 * time.Minute

// probeTimeout bounds asking one discovered Kodi for its version, so a host that doesn't answer can't hold up discovery.
const probeTimeout = time.Second

const (
	metaPublic = "public"
)

// endpointCheckEvery is how long an endpoint reachability check is reused.
const endpointCheckEvery = 5 * time.Minute

// recentRequests is how many requests the overview lists; the web interface keeps the same number (RECENT_REQUESTS) as live ones arrive.
const recentRequests = 10

// overridesSetting holds the settings changed in the web interface, as a flat map keyed by config key (storage.s3.bucket), so they mean exactly what the same key means in encore.yml. Secret values are kept in internal/secrets instead, under "config/<key>".
const overridesSetting = "config.overrides"

const certWarnWithin = 14 * 24 * time.Hour

// requestScan caps how many log entries a filtered listing reads. The log keeps 500 by default.
const requestScan = 5000

// Settings keys outside the config overrides.
const (
	localeSetting     = "locale"
	lastBackupSetting = "backups.last_at"
	rotatedAtSetting  = "secrets.rotated_at"
)

// Paths outside the admin session, relative to the base path.
const (
	lwaCallbackPath = Prefix + "/oauth/lwa/callback"
	alexaPath       = Prefix + "/alexa"
	// localReturnURL is the paste fallback's return URL: nothing listens there, the user copies the address the browser ends up at.
	localReturnURL = "http://127.0.0.1:9090/cb"
	lwaPendingTTL  = 15 * time.Minute
)

// The invocation names users can choose. "encore" is each locale's own name for it ("kodi" in French, where "encore" means "again"); "kodi" is the same everywhere.
const (
	invocationEncore = "encore"
	invocationKodi   = "kodi"
)

// autoDeployTick is the longest the auto-deploy loop waits before reading alexa.auto_deploy_minutes again, so a changed interval applies within a tick.
const autoDeployTick = time.Minute

// autoDeployRetries is how many times an automatic deploy that failed for a reason that may pass (deploy.Transient) is tried again before automatic deploys pause.
const autoDeployRetries = 3

// autoDeployRetryDelay is how long the first retry of a failed automatic deploy waits; each further retry waits twice as long as the one before. A retry runs at the first automatic check after its wait.
const autoDeployRetryDelay = 5 * time.Minute

// simulateGrace keeps the window open briefly after the smoke test, for the session-ended request that follows its launch.
const simulateGrace = 15 * time.Second

// Settings keys and secret IDs for the Alexa skill.
const (
	skillSettingsKey = "skill.settings"
	lwaSettingsKey   = "skill.lwa"
	deployStateKey   = "skill.deploy_state"
	lastDeployKey    = "skill.last_deploy"
	skillIDKey       = "alexa.skill_id"
	reauthKey        = "skill.lwa.needs_reauthorise"
	// autoDeployPausedKey holds why automatic deploys are paused, or nothing when they aren't.
	autoDeployPausedKey = "skill.auto_deploy_paused"
	// autoDeployRetryKey holds the automatic deploy failure waiting to be tried again, or nothing when there is none.
	autoDeployRetryKey = "skill.auto_deploy_retry"
	// deployEndpointKey holds the endpoint the skill was last deployed with, for deploys that start without a browser request to derive it from.
	deployEndpointKey = "skill.deploy_endpoint"

	lwaSecretRef = "skill/lwa/client_secret" //nolint:gosec // a secret's ID in internal/secrets, not a credential
	lwaTokenRef  = "skill/lwa/token"         //nolint:gosec // as above
)

// infoEvery is how often the Kodi version and episode total are asked for again; they rarely change.
const infoEvery = 10 * time.Minute

// playerSettle lets Kodi finish a change (and a burst, such as a seek) before its status is read.
const playerSettle = 250 * time.Millisecond

// portRangeMessage is the 422's message for a Kodi URL whose port is outside 1 to 65535, which is refused before anything is saved.
const portRangeMessage = "the port must be between 1 and 65535"

// The values of Instance.Shutdown.
const (
	shutdownInherit  = "inherit"
	shutdownQuit     = "quit"
	shutdownPowerOff = "power_off"
)

// qualityInherit is the value of Instance.PreferredQuality for an instance that follows Settings › Features.
const qualityInherit = "inherit"

// searchModeInherit is the value of Instance.SearchMode for an instance that follows Settings › Features.
const searchModeInherit = "inherit"

// skinTimeout caps how long the instance page waits for Kodi to say which skin it runs.
const skinTimeout = 5 * time.Second

// statsHours is how many hours a day of usage stats has, and how many the last-24-hours view counts.
const statsHours = 24

// statsTitleSlots are the slots the usage stats look for a title in: titleSlots and live TV's channel.
var statsTitleSlots = append(slices.Clone(titleSlots), "Channel")

// Layouts of a usage stats bucket's wall-clock start, and of the server's unnamed time zone.
const (
	statsLocalLayout  = "2006-01-02T15:04"
	statsOffsetLayout = "UTC-07:00"
)

// Usage stats buckets.
const (
	bucketHour = "hour"
	bucketDay  = "day"
)
