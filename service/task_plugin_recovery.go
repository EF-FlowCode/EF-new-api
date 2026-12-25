package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	host "eflow.local/new-api/relay/channel/task/jsplugin"
	management "eflow.local/new-api/service/taskplugin"
)

// RecoverPluginSubmission only interprets already persisted provider evidence.
// It never invokes a submission endpoint, even after a process restart.
func RecoverPluginSubmission(ctx context.Context, m *management.Manager, id int64) (*model.Task, error) {
	return recoverPluginSubmission(ctx, m, id, PluginSubmitCredentials{})
}

// RecoverPluginSubmissionAfterSend is the submit request's own recovery: it
// already holds the credentials it sent with, so parsing needs no channel
// lookup or credential refresh.
func RecoverPluginSubmissionAfterSend(ctx context.Context, m *management.Manager, id int64, credentials PluginSubmitCredentials) (*model.Task, error) {
	return recoverPluginSubmission(ctx, m, id, credentials)
}

func recoverPluginSubmission(ctx context.Context, m *management.Manager, id int64, known PluginSubmitCredentials) (*model.Task, error) {
	sub, err := model.GetPluginSubmission(ctx, id)
	if err != nil {
		return nil, err
	}
	if sub.Phase != "response" {
		return nil, errors.New("submission has no recoverable response")
	}
	var response host.Response
	if json.Unmarshal([]byte(sub.Response), &response) != nil {
		return nil, errors.New("invalid saved submission evidence")
	}
	// HTTP errors can be produced after acceptance by a gateway. Keep the
	// reservation until evidence or a reviewed provider decision resolves it.
	// eflow: an explicit, structured refusal without any task identity is a
	// definite non-acceptance: fail the task and refund it once, without
	// requiring the pinned plugin, so already stuck tasks are released too.
	if response.Status < 200 || response.Status >= 300 {
		if reason, rejected := PluginSubmitRejection(response); rejected {
			return model.RejectProviderPluginSubmission(ctx, id, sub.Response, reason)
		}
		return nil, errors.New("provider acceptance requires reconciliation")
	}
	h, task, err := m.StoredSubmitHandle(ctx, id)
	if err != nil {
		return nil, err
	}
	if task.Status != model.TaskStatusSubmitUnknown {
		return task, nil
	}
	input, err := OpenPluginSubmitInput(ctx, sub.ParseInput, task.ChannelId, known)
	if err != nil {
		return nil, err
	}
	parsed, err := h.ParseSubmit(ctx, input, response)
	if err != nil {
		return nil, err
	}
	upstream, _ := parsed["taskId"].(string)
	data := response.Body
	if value, ok := parsed["taskData"]; ok {
		data = value
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	state, _ := parsed["state"].(map[string]any)
	return model.AcceptPluginSubmission(ctx, id, upstream, raw, state)
}

func recoverPluginSubmissions(ctx context.Context) {
	var rows []model.TaskPluginSubmission
	// Backoff is independent of the original send deadline. A failed parse must
	// not keep extending the lock that prevents a Root review.
	now := time.Now().Unix()
	if err := model.DB.WithContext(ctx).Where("phase IN ? AND deadline <= ? AND retry_after <= ?", []string{"prepared", "response"}, now, now).Order("retry_after, task_id").Limit(constant.TaskQueryLimit).Find(&rows).Error; err != nil {
		return
	}
	for _, sub := range rows {
		if ctx.Err() != nil {
			return
		}
		claimed := model.DB.WithContext(ctx).Model(&model.TaskPluginSubmission{}).Where("task_id = ? AND phase = ? AND retry_after <= ?", sub.TaskID, sub.Phase, now).UpdateColumn("retry_after", time.Now().Add(time.Minute).Unix())
		if claimed.Error != nil || claimed.RowsAffected != 1 {
			continue
		}
		if sub.Phase == "prepared" {
			_ = model.RejectUnsentPluginSubmission(ctx, sub.TaskID)
			continue
		}
		_, err := RecoverPluginSubmission(ctx, management.Default, sub.TaskID)
		if errors.Is(err, ErrPluginSubmitCredentialUnavailable) {
			// eflow: cannot recover without the original key or the credentials
			// derived from it; leave it to a Root review, retry and say so once
			// an hour instead of every pass.
			common.SysLog(fmt.Sprintf("plugin task #%d: %s", sub.TaskID, err.Error()))
			_ = model.DB.WithContext(ctx).Model(&model.TaskPluginSubmission{}).Where("task_id = ? AND phase = ?", sub.TaskID, "response").UpdateColumn("retry_after", time.Now().Add(time.Hour).Unix()).Error
		}
	}
}
