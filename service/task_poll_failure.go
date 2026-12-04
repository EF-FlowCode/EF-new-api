package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"eflow.local/new-api/constant"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	"eflow.local/new-api/relay/channel/task/taskcommon"
	management "eflow.local/new-api/service/taskplugin"
)

// 轮询结果分类（移植上游 9df450fe5 的 host HTTP classification）。
const (
	pollClassOK           = "ok"
	pollClassOtherClient  = "other_client"
	pollClassNotFound     = "not_found"
	pollClassAuth         = "auth"
	pollClassTransient    = "transient"
	pollClassUnrecognized = "unrecognized"
	pollClassHookError    = "hook_error"
	pollClassTransport    = "transport_error"
)

// taskPollError 是一次计入（或直接终结）任务轮询结果的上游交换失败。
// 非此类型的错误（插件被禁用、身份校验、数据库不可用、ctx 取消）不计次数。
type taskPollError struct {
	class  string
	status int
	detail string
}

func (e *taskPollError) Error() string {
	reason := "poll failed: " + e.class
	if e.status > 0 {
		reason = fmt.Sprintf("poll failed: %s (HTTP %d)", e.class, e.status)
	}
	if e.detail != "" {
		reason += ": " + e.detail
	}
	return reason
}

// classifyPollHTTP 在插件看到响应体之前按 HTTP 状态分类：
// 2xx -> 交给插件；404/410 -> 立即失败并退款；401/403 -> 计次 + 渠道告警；
// 429/5xx -> 计次；其它 4xx -> 交给插件（插件仍报非终态时按无法识别计次）。
func classifyPollHTTP(statusCode int) string {
	switch {
	case statusCode >= 200 && statusCode < 300:
		return pollClassOK
	case statusCode == http.StatusNotFound || statusCode == http.StatusGone:
		return pollClassNotFound
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return pollClassAuth
	case statusCode == http.StatusTooManyRequests || statusCode >= 500:
		return pollClassTransient
	case statusCode >= 400 && statusCode < 500:
		return pollClassOtherClient
	default:
		return pollClassTransient
	}
}

func knownPollStatus(status model.TaskStatus) bool {
	switch status {
	case model.TaskStatusNotStart, model.TaskStatusSubmitted, model.TaskStatusQueued, model.TaskStatusInProgress, model.TaskStatusSuccess, model.TaskStatusFailure:
		return true
	default:
		return false
	}
}

func isNonTerminalPollStatus(status model.TaskStatus) bool {
	switch status {
	case model.TaskStatusNotStart, model.TaskStatusSubmitted, model.TaskStatusQueued, model.TaskStatusInProgress:
		return true
	default:
		return false
	}
}

// isLocalPollError 识别本地控制面错误：这些不是上游的回答，不能拿来判任务失败。
// 执行器自身的 10 秒请求超时属于上游传输失败，只有调用方 ctx 结束才算本地。
func isLocalPollError(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return true
	}
	for _, local := range []error{model.ErrTaskPluginIdentity, model.ErrTaskPluginMissing, model.ErrTaskPluginDisabled, model.ErrTaskPluginReferenced, management.ErrUnavailable, management.ErrNotFound, management.ErrTaskQueryHook} {
		if errors.Is(err, local) {
			return true
		}
	}
	return false
}

// classifyPollExecuteError 把一次上游查询的执行错误归类。返回原错误表示不计次数。
// 执行器在响应体不是 JSON / 超限时仍带回 HTTP 状态，此时先按状态分类。
func classifyPollExecuteError(ctx context.Context, status int, err error) error {
	if isLocalPollError(ctx, err) {
		return err
	}
	if status == 0 {
		return &taskPollError{class: pollClassTransport, detail: err.Error()}
	}
	switch class := classifyPollHTTP(status); class {
	case pollClassOK, pollClassOtherClient:
		return &taskPollError{class: pollClassUnrecognized, status: status, detail: err.Error()}
	default:
		return &taskPollError{class: class, status: status}
	}
}

// classifyPollStatus 对已解码的响应按 HTTP 状态先行分类；nil 表示交给插件解析。
func classifyPollStatus(status int) error {
	switch class := classifyPollHTTP(status); class {
	case pollClassOK, pollClassOtherClient:
		return nil
	default:
		return &taskPollError{class: class, status: status}
	}
}

// unrecognizedPollDetail 带上插件给的原因和一段脱敏后的响应体，便于排查插件解析缺口；
// 只进日志，不进用户可见的 fail_reason。
func unrecognizedPollDetail(reason string, body []byte) string {
	const maxBodyChars = 512
	redacted := string(redactVideoResponseBody(body))
	if len(redacted) > maxBodyChars {
		redacted = redacted[:maxBodyChars] + "…"
	}
	if strings.TrimSpace(reason) == "" {
		return "body=" + redacted
	}
	return reason + "; body=" + redacted
}

// pollFailureUserReason 是写入 fail_reason 的文案。只含分类和 HTTP 状态：
// 传输错误里可能有渠道内网地址，响应体可能有上游内部信息，这些只记日志。
func pollFailureUserReason(failures int, pe *taskPollError) string {
	reason := fmt.Sprintf("任务轮询连续失败 %d 次（%s", failures, pe.class)
	if pe.status > 0 {
		reason += fmt.Sprintf(", HTTP %d", pe.status)
	}
	return reason + "）"
}

// handleTaskPollError 处理一次可分类的轮询失败：404/410 立即失败并退款，
// 其它类别计入 PollFailures，达到 TASK_POLL_MAX_FAILURES 后失败并退款。
// 已终态与 BILLING_PENDING（上游已报成功、等待结算）的任务不受影响。
// 计次落库后返回非 nil 错误，让调用方照常记录这次失败；任务被判失败时返回 nil。
func handleTaskPollError(ctx context.Context, task *model.Task, channelID int, pe *taskPollError) error {
	switch task.Status {
	case model.TaskStatusSuccess, model.TaskStatusFailure, model.TaskStatusBillingPending:
		return pe
	}
	fromStatus := task.Status
	switch pe.class {
	case pollClassNotFound:
		logger.LogWarn(ctx, fmt.Sprintf("task %s upstream task not found (channel_id=%d, http=%d), failing and refunding", task.TaskID, channelID, pe.status))
		return failTaskFromPoll(ctx, task, fromStatus, fmt.Sprintf("上游任务不存在（HTTP %d）", pe.status))
	case pollClassAuth:
		logger.LogWarn(ctx, fmt.Sprintf("task poll auth failure channel_id=%d task=%s http=%d", channelID, task.TaskID, pe.status))
	}
	task.PrivateData.PollFailures++
	failures := task.PrivateData.PollFailures
	logger.LogWarn(ctx, fmt.Sprintf("task %s poll failure %d (channel_id=%d): %s", task.TaskID, failures, channelID, pe.Error()))
	if constant.TaskPollMaxFailures > 0 && failures >= constant.TaskPollMaxFailures {
		return failTaskFromPoll(ctx, task, fromStatus, pollFailureUserReason(failures, pe))
	}
	won, err := task.UpdateWithStatus(fromStatus)
	if err != nil {
		return fmt.Errorf("persist poll failure count for task %s: %w", task.TaskID, err)
	}
	if !won {
		// 另一处已推进了任务，本轮计数作废（不重试，下一轮按最新状态再判）。
		task.PrivateData.PollFailures--
		return fmt.Errorf("task %s poll failure not recorded, task changed concurrently: %w", task.TaskID, pe)
	}
	return fmt.Errorf("task %s poll failure %d/%d: %w", task.TaskID, failures, constant.TaskPollMaxFailures, pe)
}

// failTaskFromPoll 经现有的失败结算链（FinalizeTaskWithBilling，finalQuota=0）
// 把任务置为失败并退还预扣额度；CAS 保证同一任务只会退款一次。
func failTaskFromPoll(ctx context.Context, task *model.Task, fromStatus model.TaskStatus, reason string) error {
	task.Status = model.TaskStatusFailure
	task.Progress = taskcommon.ProgressComplete
	if task.FinishTime == 0 {
		task.FinishTime = time.Now().Unix()
	}
	task.FailReason = reason
	won, err := FinalizeTaskWithBilling(ctx, task, fromStatus, 0, reason)
	if err != nil {
		return fmt.Errorf("finalize polled failure for task %s: %w", task.TaskID, err)
	}
	if !won {
		logger.LogWarn(ctx, fmt.Sprintf("Task %s already transitioned by another process, skip poll failure billing", task.TaskID))
		return nil
	}
	logger.LogInfo(ctx, fmt.Sprintf("Task %s failed by polling: %s", task.TaskID, reason))
	return nil
}
