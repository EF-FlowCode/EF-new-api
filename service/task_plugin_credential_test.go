package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	management "eflow.local/new-api/service/taskplugin"
	"github.com/stretchr/testify/require"
)

func TestSealPluginSubmitInputDropsKey(t *testing.T) {
	input := map[string]any{"apiKey": "sk-secret-key", "baseUrl": "https://example.invalid", "model": "m"}
	raw, err := SealPluginSubmitInput(input, 7, constant.ChannelTypeAli)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "sk-secret-key")
	require.Contains(t, string(raw), `"apiKeyRef":{"channel":7,"fingerprint":"`)
	require.NotContains(t, string(raw), "authRef", "no derived credentials, nothing to regenerate")
	require.Equal(t, "sk-secret-key", input["apiKey"], "the live request context is not modified")

	raw, err = SealPluginSubmitInput(map[string]any{"model": "m", "apiKeyRef": "forged", "authRef": "forged"}, 7, constant.ChannelTypeAli)
	require.NoError(t, err)
	require.Equal(t, `{"model":"m"}`, string(raw))
}

// eflow: the Vertex OAuth access token (authHeader) and auth never reach the
// durable evidence; other channel types only lose the empty fields.
func TestSealPluginSubmitInputDropsDerivedCredentials(t *testing.T) {
	input := map[string]any{"apiKey": `{"project_id":"p","private_key":"pk"}`, "authHeader": "Bearer ya29.secret-token", "auth": map[string]any{"projectId": "test-project"}, "userSetting": map[string]any{"vertexRegion": "us-central1"}, "baseUrl": "https://aiplatform.googleapis.com", "model": "veo"}
	raw, err := SealPluginSubmitInput(input, 7, constant.ChannelTypeVertexAi)
	require.NoError(t, err)
	for _, secret := range []string{"ya29.secret-token", "Bearer", "private_key", "test-project", `"authHeader"`, `"auth":`, `"apiKey":`} {
		require.NotContains(t, string(raw), secret)
	}
	require.Contains(t, string(raw), `"authRef":{"channel":7,"type":41}`)
	require.Contains(t, string(raw), `"vertexRegion":"us-central1"`)
	require.Equal(t, "Bearer ya29.secret-token", input["authHeader"], "the live request context is not modified")

	// Other channel types carry an empty authHeader and nil auth.
	raw, err = SealPluginSubmitInput(map[string]any{"apiKey": "sk", "authHeader": "", "auth": nil, "model": "m"}, 8, constant.ChannelTypeAli)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "authRef")
	require.NotContains(t, string(raw), "authHeader")
	require.Contains(t, string(raw), `"model":"m"`)
}

func stubPluginSubmitAuthRefresh(t *testing.T, refresh func(context.Context, *model.Channel, string) (management.TaskQueryEnvironment, error)) *int {
	t.Helper()
	calls := 0
	old := pluginSubmitAuthRefresh
	pluginSubmitAuthRefresh = func(ctx context.Context, ch *model.Channel, key string) (management.TaskQueryEnvironment, error) {
		calls++
		return refresh(ctx, ch, key)
	}
	t.Cleanup(func() { pluginSubmitAuthRefresh = old })
	return &calls
}

func TestPluginRecoveryRegeneratesDerivedCredentialsMySQL(t *testing.T) {
	accepted := `{"output":{"task_id":"accepted-1"},"request_id":"r1"}`
	for _, mode := range []string{"refreshed", "known", "refresh_failure", "retyped", "legacy_plaintext_header"} {
		t.Run(mode, func(t *testing.T) {
			task := recoveryTask(t, "response")
			var ch model.Channel
			require.NoError(t, model.DB.First(&ch, task.ChannelId).Error)
			setChannelKey(t, task.ChannelId, "account-one\naccount-two")
			sealed, err := SealPluginSubmitInput(map[string]any{"apiKey": "account-two", "authHeader": "Bearer expired-token", "auth": map[string]any{"projectId": "test-project"}, "model": task.Properties.OriginModelName}, task.ChannelId, ch.Type)
			require.NoError(t, err)
			require.NotContains(t, string(sealed), "expired-token")
			before := getUserQuota(t, task.UserId)
			calls := stubPluginSubmitAuthRefresh(t, func(_ context.Context, got *model.Channel, key string) (management.TaskQueryEnvironment, error) {
				require.Equal(t, task.ChannelId, got.Id)
				require.Equal(t, "account-two", key, "regenerated from the key the submission used")
				if mode == "refresh_failure" {
					return management.TaskQueryEnvironment{}, errors.New("Vertex token exchange failed")
				}
				return management.TaskQueryEnvironment{AuthHeader: "Bearer fresh-token", Auth: map[string]any{"projectId": "test-project"}}, nil
			})

			switch mode {
			case "refreshed":
				input, err := OpenPluginSubmitInput(t.Context(), string(sealed), task.ChannelId, PluginSubmitCredentials{})
				require.NoError(t, err)
				require.Equal(t, "account-two", input["apiKey"])
				require.Equal(t, "Bearer fresh-token", input["authHeader"])
				require.Equal(t, map[string]any{"projectId": "test-project"}, input["auth"])
				require.NotContains(t, input, "authRef")
				setSubmissionEvidence(t, task.ID, string(sealed), savedSubmitResponse(t, 200, accepted))
				recovered, err := RecoverPluginSubmission(t.Context(), management.Default, task.ID)
				require.NoError(t, err)
				require.EqualValues(t, model.TaskStatusSubmitted, recovered.Status)
				require.Equal(t, 2, *calls)
			case "known":
				// The submit request's own recovery reuses what it sent with.
				input, err := OpenPluginSubmitInput(t.Context(), string(sealed), task.ChannelId, PluginSubmitCredentials{APIKey: "account-two", AuthHeader: "Bearer sent-token", Auth: map[string]any{"projectId": "test-project"}})
				require.NoError(t, err)
				require.Equal(t, "Bearer sent-token", input["authHeader"])
				require.Zero(t, *calls)
				// A known key that does not match the reference is not trusted.
				input, err = OpenPluginSubmitInput(t.Context(), string(sealed), task.ChannelId, PluginSubmitCredentials{APIKey: "other", AuthHeader: "Bearer sent-token"})
				require.NoError(t, err)
				require.Equal(t, "Bearer fresh-token", input["authHeader"])
				require.Equal(t, 1, *calls)
			case "refresh_failure", "retyped":
				if mode == "retyped" {
					require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", task.ChannelId).Update("type", constant.ChannelTypeVertexAi).Error)
				}
				setSubmissionEvidence(t, task.ID, string(sealed), savedSubmitResponse(t, 200, accepted))
				_, err := OpenPluginSubmitInput(t.Context(), string(sealed), task.ChannelId, PluginSubmitCredentials{})
				require.ErrorIs(t, err, ErrPluginSubmitCredentialUnavailable)
				if mode == "retyped" {
					require.Zero(t, *calls, "never regenerated for another channel type")
					require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", task.ChannelId).Update("type", ch.Type).Error)
					return
				}
				recoverPluginSubmissions(t.Context())
				got := reloadCompletion(t, task.ID)
				require.EqualValues(t, model.TaskStatusSubmitUnknown, got.Status, "left for a Root review")
				require.Equal(t, before, getUserQuota(t, task.UserId))
				sub, err := model.GetPluginSubmission(t.Context(), task.ID)
				require.NoError(t, err)
				require.Equal(t, "response", sub.Phase)
				require.Greater(t, sub.RetryAfter, time.Now().Add(30*time.Minute).Unix(), "retried later, not every pass")
			case "legacy_plaintext_header":
				// Rows written before this change (key reference, plaintext
				// header) keep their stored header.
				var row map[string]any
				require.NoError(t, json.Unmarshal(sealed, &row))
				delete(row, "authRef")
				row["authHeader"], row["auth"] = "Bearer stored-token", map[string]any{"projectId": "test-project"}
				encoded, err := json.Marshal(row)
				require.NoError(t, err)
				legacy := string(encoded)
				input, err := OpenPluginSubmitInput(t.Context(), legacy, task.ChannelId, PluginSubmitCredentials{})
				require.NoError(t, err)
				require.Equal(t, "account-two", input["apiKey"])
				require.Equal(t, "Bearer stored-token", input["authHeader"])
				require.Zero(t, *calls)
				setSubmissionEvidence(t, task.ID, legacy, savedSubmitResponse(t, 200, accepted))
				recovered, err := RecoverPluginSubmission(t.Context(), management.Default, task.ID)
				require.NoError(t, err)
				require.EqualValues(t, model.TaskStatusSubmitted, recovered.Status)
			}
		})
	}
}

func setChannelKey(t *testing.T, id int, key string) {
	t.Helper()
	require.NoError(t, model.DB.Model(&model.Channel{}).Where("id = ?", id).Update("key", key).Error)
}

func setSubmissionEvidence(t *testing.T, id int64, parseInput, response string) {
	t.Helper()
	require.NoError(t, model.DB.Model(&model.TaskPluginSubmission{}).Where("task_id = ?", id).Updates(map[string]any{"parse_input": parseInput, "response": response}).Error)
}

func TestPluginRecoveryResolvesKeyReferenceMySQL(t *testing.T) {
	accepted := `{"output":{"task_id":"accepted-1"},"request_id":"r1"}`
	for _, mode := range []string{"multi_key", "rotated", "legacy_plaintext", "rejection_after_rotation"} {
		t.Run(mode, func(t *testing.T) {
			task := recoveryTask(t, "response")
			setChannelKey(t, task.ChannelId, "key-one\nkey-two\nkey-three")
			sealed, err := SealPluginSubmitInput(map[string]any{"apiKey": "key-two", "model": task.Properties.OriginModelName}, task.ChannelId, constant.ChannelTypeAli)
			require.NoError(t, err)
			require.NotContains(t, string(sealed), "key-two")
			before := getUserQuota(t, task.UserId)

			switch mode {
			case "multi_key":
				input, err := OpenPluginSubmitInput(t.Context(), string(sealed), task.ChannelId, PluginSubmitCredentials{})
				require.NoError(t, err)
				require.Equal(t, "key-two", input["apiKey"])
				require.NotContains(t, input, "apiKeyRef")
				_, err = OpenPluginSubmitInput(t.Context(), string(sealed), task.ChannelId+1, PluginSubmitCredentials{})
				require.Error(t, err, "a reference is bound to its channel")
				setSubmissionEvidence(t, task.ID, string(sealed), savedSubmitResponse(t, 200, accepted))
				recovered, err := RecoverPluginSubmission(t.Context(), management.Default, task.ID)
				require.NoError(t, err)
				require.EqualValues(t, model.TaskStatusSubmitted, recovered.Status)
				require.Equal(t, "accepted-1", recovered.PrivateData.UpstreamTaskID)
				sub, err := model.GetPluginSubmission(t.Context(), task.ID)
				require.NoError(t, err)
				require.Empty(t, sub.ParseInput)
			case "rotated":
				setChannelKey(t, task.ChannelId, "key-one\nkey-four")
				setSubmissionEvidence(t, task.ID, string(sealed), savedSubmitResponse(t, 200, accepted))
				_, err := RecoverPluginSubmission(t.Context(), management.Default, task.ID)
				require.ErrorIs(t, err, ErrPluginSubmitCredentialUnavailable)
				recoverPluginSubmissions(t.Context())
				got := reloadCompletion(t, task.ID)
				require.EqualValues(t, model.TaskStatusSubmitUnknown, got.Status, "left for a Root review")
				require.Equal(t, before, getUserQuota(t, task.UserId))
				sub, err := model.GetPluginSubmission(t.Context(), task.ID)
				require.NoError(t, err)
				require.Equal(t, "response", sub.Phase)
				require.Greater(t, sub.RetryAfter, time.Now().Add(30*time.Minute).Unix(), "not retried every pass")
				// The Root review path still works without the key.
				review, err := PreviewPluginTaskReview(t.Context(), management.Default, task.UserId, task.ID, PluginReviewRequest{Revision: got.Revision, Action: "refund", Reason: "provider console", Evidence: "no such task", Confirmed: true})
				require.NoError(t, err)
				_, err = ConfirmPluginTaskReview(t.Context(), task.UserId, review.OperationID)
				require.NoError(t, err)
				require.EqualValues(t, model.TaskStatusFailure, reloadCompletion(t, task.ID).Status)
				require.Equal(t, before+task.Quota, getUserQuota(t, task.UserId))
			case "legacy_plaintext":
				// Rows written before this change still carry the key and recover as before.
				setChannelKey(t, task.ChannelId, "something-else")
				setSubmissionEvidence(t, task.ID, `{"apiKey":"old-plain-key","model":"`+task.Properties.OriginModelName+`"}`, savedSubmitResponse(t, 200, accepted))
				input, err := OpenPluginSubmitInput(t.Context(), `{"apiKey":"old-plain-key"}`, task.ChannelId, PluginSubmitCredentials{})
				require.NoError(t, err)
				require.Equal(t, "old-plain-key", input["apiKey"])
				recovered, err := RecoverPluginSubmission(t.Context(), management.Default, task.ID)
				require.NoError(t, err)
				require.EqualValues(t, model.TaskStatusSubmitted, recovered.Status)
				sub, err := model.GetPluginSubmission(t.Context(), task.ID)
				require.NoError(t, err)
				require.False(t, strings.Contains(sub.ParseInput, "old-plain-key"), "cleared once accepted")
			case "rejection_after_rotation":
				// An explicit refusal needs no key: it is refunded even after rotation.
				setChannelKey(t, task.ChannelId, "key-four")
				setSubmissionEvidence(t, task.ID, string(sealed), savedSubmitResponse(t, 503, pricingRejection))
				got, err := RecoverPluginSubmission(t.Context(), management.Default, task.ID)
				require.NoError(t, err)
				require.EqualValues(t, model.TaskStatusFailure, got.Status)
				require.Equal(t, before+task.Quota, getUserQuota(t, task.UserId))
			}
		})
	}
}
