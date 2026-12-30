package app

import (
	"time"

	"github.com/nightah/encore/internal/backend/kodi"
)

// probeTimeout bounds each question InstanceStatus asks Kodi, so a sleeping host cannot stall the admin API.
const probeTimeout = 2 * time.Second

const testTimeout = 4 * time.Second

const (
	inconclusive verdict = iota
	mirrored
	missed
)

// Library group detection thresholds.
const (
	fingerprintSample       = kodi.DefaultFingerprintSample
	minFingerprintItems     = 20
	minFingerprintAgreement = 0.95
)

const (
	originConfig   = "config"
	originUser     = "user"
	originDetected = "detected"
)

// Ranking hints for the title index.
const (
	inProgressBoost    = 0.03
	recentlyAddedBoost = 0.02
	recentlyAddedFor   = 14 * 24 * time.Hour
)

// wakeBudget is how long a voice request waits for a woken Kodi. It must stay under alexa.RequestDeadline, which answers for a request that runs longer, so this leaves room for the action itself.
const wakeBudget = 5 * time.Second

// recorderBuffer is how many entries may wait for the database before new ones are dropped. Recording must never slow down a voice response.
const recorderBuffer = 64

const maxLoggedCandidates = 5

// RoomSlot is the custom slot type of room names. A deploy never thins it out, as a room left out can't be asked for.
const RoomSlot = "KODI_ROOM"

// playlistSlot is the custom slot type of playlist names.
const playlistSlot = "KODI_PLAYLIST"

// channelSlot is the custom slot type of live TV channel names, with the most names the model takes from every Kodi instance together, channelWait how long an instance has to list its channels, and channelRefresh how soon it is asked again.
const (
	channelSlot    = "KODI_CHANNEL"
	channelLimit   = 1000
	channelWait    = 5 * time.Second
	channelRefresh = time.Minute
)

// snapshotTimeout bounds one snapshot read or write, so a slow blob store can't hold up start-up or shutdown for long.
const snapshotTimeout = 30 * time.Second
