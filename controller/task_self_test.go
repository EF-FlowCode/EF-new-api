package controller

import (
	"encoding/json"
	"testing"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
	"github.com/stretchr/testify/require"
)

// eflow: the console's own-task list hides the channel, upstream model and any
// stored provider result URL; results go through /v1/videos/{id}/content.
func TestRedactSelfTaskDto(t *testing.T) {
	provider := "https://supplier.example.com/v1/download/v1?token=secret"
	task := &model.Task{
		TaskID: "task_abc", Platform: "54", ChannelId: 901, Status: model.TaskStatusSuccess,
		Properties:  model.Properties{Input: "a boat", OriginModelName: "seedance-2.5", UpstreamModelName: "upstream-model"},
		PrivateData: model.TaskPrivateData{ResultURL: provider},
		Data:        json.RawMessage(`{"content":{"video_url":"` + provider + `"}}`),
	}
	out := &dto.TaskDto{TaskID: task.TaskID, ChannelId: task.ChannelId, ResultURL: provider, Properties: task.Properties, Data: task.Data}
	redactSelfTaskDto(task, out)
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "supplier.example.com")
	require.NotContains(t, string(raw), "upstream-model")
	require.Zero(t, out.ChannelId)
	require.Equal(t, "seedance-2.5", out.Properties.(model.Properties).OriginModelName)
	require.Equal(t, "a boat", out.Properties.(model.Properties).Input)

	// Legacy rows stored the result URL in fail_reason; failures keep the reason.
	legacy := &model.Task{Platform: "1001", Status: model.TaskStatusSuccess, FailReason: provider}
	out = &dto.TaskDto{FailReason: provider}
	redactSelfTaskDto(legacy, out)
	require.Empty(t, out.FailReason)
	failed := &model.Task{Platform: "54", Status: model.TaskStatusFailure, FailReason: "upstream refused"}
	out = &dto.TaskDto{FailReason: failed.FailReason}
	redactSelfTaskDto(failed, out)
	require.Equal(t, "upstream refused", out.FailReason)

	// Suno keeps its payload: the audio clips are the result.
	suno := &model.Task{Platform: constant.TaskPlatformSuno, Data: json.RawMessage(`[{"audio_url":"https://cdn.example.com/a.mp3"}]`)}
	out = &dto.TaskDto{Data: suno.Data}
	redactSelfTaskDto(suno, out)
	require.JSONEq(t, string(suno.Data), string(out.Data))
}
