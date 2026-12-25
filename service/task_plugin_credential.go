package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	management "eflow.local/new-api/service/taskplugin"
)

// eflow: task_plugin_submissions.parse_input is the evidence recovery feeds to
// the pinned parseSubmitResponse hook. It used to carry the plaintext channel
// key and the request-scoped credentials derived from it (authHeader, e.g. the
// Vertex "Bearer <OAuth access token>", and auth) until the submission was
// accepted, rejected or reviewed. New rows keep references instead: the channel
// and a one-way fingerprint of the key that was used, and a marker that the
// derived credentials existed. Recovery re-reads the key from the channel's
// current configuration and regenerates the derived credentials from it (an
// access token expires anyway, so a fresh one is the correct input).
//
// The other fields are not credentials: requestBody / files / protocolBody are
// the caller's own request, model / upstreamModel / action / publicTaskId /
// originTaskId / originUsage / public* / native* are task facts, baseUrl is the
// channel address, and userSetting only holds the API version / region.

const (
	pluginSubmitKeyField     = "apiKey"
	pluginSubmitKeyRefField  = "apiKeyRef"
	pluginSubmitAuthField    = "auth"
	pluginSubmitHeaderField  = "authHeader"
	pluginSubmitAuthRefField = "authRef"
)

// ErrPluginSubmitCredentialUnavailable means the credentials used for the
// submission cannot be restored from the channel (key rotated or removed,
// channel deleted or retyped, derived credentials cannot be regenerated). The
// submission cannot be recovered automatically now; it is retried later and
// stays available for a Root review.
var ErrPluginSubmitCredentialUnavailable = errors.New("submission credential is no longer configured on the channel; Root review required")

type pluginSubmitKeyRef struct {
	Channel     int    `json:"channel"`
	Fingerprint string `json:"fingerprint"`
}

// pluginSubmitAuthRef records that the submission carried credentials derived
// from the key, so recovery regenerates them for the same channel and type.
type pluginSubmitAuthRef struct {
	Channel int `json:"channel"`
	Type    int `json:"type"`
}

// PluginSubmitCredentials are the credentials a live submit request already
// holds; its own recovery uses them instead of resolving the references.
type PluginSubmitCredentials struct {
	APIKey     string
	AuthHeader string
	Auth       any
}

// PluginSubmitCredentialsFromInput takes the credentials from an unsealed
// submit context.
func PluginSubmitCredentialsFromInput(input map[string]any) PluginSubmitCredentials {
	credentials := PluginSubmitCredentials{Auth: input[pluginSubmitAuthField]}
	credentials.APIKey, _ = input[pluginSubmitKeyField].(string)
	credentials.AuthHeader, _ = input[pluginSubmitHeaderField].(string)
	return credentials
}

// pluginSubmitAuthRefresh regenerates the derived credentials for key on the
// channel's current configuration. Tests replace it.
var pluginSubmitAuthRefresh = func(ctx context.Context, channel *model.Channel, key string) (management.TaskQueryEnvironment, error) {
	executor, err := NewTaskPluginHTTPExecutorForChannel(channel.GetSetting().Proxy, channel.GetBaseURL())
	if err != nil {
		return management.TaskQueryEnvironment{}, err
	}
	if channel.GetSetting().Proxy != "" {
		defer executor.Client.CloseIdleConnections()
	}
	base := channel.GetBaseURL()
	if base == "" {
		base = constant.GetChannelBaseURL(channel.Type)
	}
	return PrepareTaskPluginAuth(ctx, channel.Type, base, key, channel.Other, executor)
}

func pluginSubmitKeyFingerprint(key string) string {
	sum := sha256.Sum256([]byte("eflow-task-plugin-submit-key\x00" + key))
	return hex.EncodeToString(sum[:16])
}

func hasPluginSubmitAuth(header any, auth any) bool {
	if value, _ := header.(string); value != "" {
		return true
	}
	switch value := auth.(type) {
	case nil:
		return false
	case map[string]any:
		return len(value) > 0
	default:
		return true
	}
}

// SealPluginSubmitInput serializes the submit context for durable evidence
// without the plaintext key or the credentials derived from it. The caller's
// map is not modified.
func SealPluginSubmitInput(input map[string]any, channelID int, channelType int) ([]byte, error) {
	sealed := make(map[string]any, len(input)+1)
	for k, v := range input {
		sealed[k] = v
	}
	delete(sealed, pluginSubmitKeyRefField)
	delete(sealed, pluginSubmitAuthRefField)
	if key, _ := sealed[pluginSubmitKeyField].(string); key != "" {
		sealed[pluginSubmitKeyRefField] = pluginSubmitKeyRef{Channel: channelID, Fingerprint: pluginSubmitKeyFingerprint(key)}
	}
	if hasPluginSubmitAuth(sealed[pluginSubmitHeaderField], sealed[pluginSubmitAuthField]) {
		sealed[pluginSubmitAuthRefField] = pluginSubmitAuthRef{Channel: channelID, Type: channelType}
	}
	delete(sealed, pluginSubmitKeyField)
	delete(sealed, pluginSubmitHeaderField)
	delete(sealed, pluginSubmitAuthField)
	return json.Marshal(sealed)
}

// OpenPluginSubmitInput restores the submit context for parsing. Legacy rows
// that still carry plaintext credentials are used as they are; references are
// resolved from `known` (the credentials the same request just used) or the
// channel's current configuration, and fail closed with
// ErrPluginSubmitCredentialUnavailable when that is not possible.
func OpenPluginSubmitInput(ctx context.Context, raw string, channelID int, known PluginSubmitCredentials) (map[string]any, error) {
	var input map[string]any
	if json.Unmarshal([]byte(raw), &input) != nil || input == nil {
		return nil, errors.New("invalid saved submission evidence")
	}
	var channel *model.Channel
	loadChannel := func() (*model.Channel, error) {
		if channel != nil {
			return channel, nil
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		loaded, err := model.GetChannelById(channelID, true)
		if err != nil || loaded == nil {
			return nil, ErrPluginSubmitCredentialUnavailable
		}
		channel = loaded
		return channel, nil
	}

	knownKey := false
	if value, referenced := input[pluginSubmitKeyRefField]; referenced {
		delete(input, pluginSubmitKeyRefField)
		var ref pluginSubmitKeyRef
		encoded, _ := json.Marshal(value)
		if json.Unmarshal(encoded, &ref) != nil || ref.Fingerprint == "" || ref.Channel != channelID {
			return nil, errors.New("invalid saved submission credential reference")
		}
		if known.APIKey != "" && pluginSubmitKeyFingerprint(known.APIKey) == ref.Fingerprint {
			input[pluginSubmitKeyField] = known.APIKey
			knownKey = true
		} else {
			ch, err := loadChannel()
			if err != nil {
				return nil, err
			}
			resolved := ""
			for _, key := range append([]string{ch.Key, strings.TrimSpace(ch.Key)}, ch.GetKeys()...) {
				if key != "" && pluginSubmitKeyFingerprint(key) == ref.Fingerprint {
					resolved = key
					break
				}
			}
			if resolved == "" {
				return nil, ErrPluginSubmitCredentialUnavailable
			}
			input[pluginSubmitKeyField] = resolved
		}
	}

	value, derived := input[pluginSubmitAuthRefField]
	if !derived {
		return input, nil
	}
	delete(input, pluginSubmitAuthRefField)
	delete(input, pluginSubmitHeaderField)
	delete(input, pluginSubmitAuthField)
	var ref pluginSubmitAuthRef
	encoded, _ := json.Marshal(value)
	if json.Unmarshal(encoded, &ref) != nil || ref.Channel != channelID || ref.Type == 0 {
		return nil, errors.New("invalid saved submission credential reference")
	}
	if knownKey && hasPluginSubmitAuth(known.AuthHeader, known.Auth) {
		input[pluginSubmitHeaderField], input[pluginSubmitAuthField] = known.AuthHeader, known.Auth
		return input, nil
	}
	key, _ := input[pluginSubmitKeyField].(string)
	if key == "" {
		return nil, ErrPluginSubmitCredentialUnavailable
	}
	ch, err := loadChannel()
	if err != nil {
		return nil, err
	}
	if ch.Type != ref.Type {
		return nil, ErrPluginSubmitCredentialUnavailable
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	env, err := pluginSubmitAuthRefresh(ctx, ch, key)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("%w (%s)", ErrPluginSubmitCredentialUnavailable, err.Error())
	}
	if !hasPluginSubmitAuth(env.AuthHeader, env.Auth) {
		return nil, ErrPluginSubmitCredentialUnavailable
	}
	input[pluginSubmitHeaderField], input[pluginSubmitAuthField] = env.AuthHeader, env.Auth
	return input, nil
}
