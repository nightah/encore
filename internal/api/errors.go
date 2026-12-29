package api

import (
	"errors"

	"github.com/danielgtaylor/huma/v2"
)

var errNotOverridable = errors.New("this setting cannot be changed in the web interface")

type managedKeyError struct{ key string }

type invalidSettingsError struct{ err error }

// errNotConnected is returned by Amazon-backed tools until Encore is connected to Amazon.
var errNotConnected = huma.Error409Conflict("connect Encore to Amazon on the Alexa skill page first")

// errNotDeployed is returned by tools that read the deployed skill until there is one.
var errNotDeployed = huma.Error409Conflict("deploy the skill first: Amazon reads phrases with the skill's built model")

// errNoLWACredentials is returned until the Login with Amazon client ID and secret are saved.
var errNoLWACredentials = huma.Error409Conflict("save the Login with Amazon client ID and secret first")

// ErrNoSkillAccess is returned by ReadSkillAccess when Encore isn't connected to Amazon or hasn't deployed its skill.
var ErrNoSkillAccess = errors.New("no skill to reach through SMAPI")
