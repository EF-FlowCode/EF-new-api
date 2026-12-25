package model

import (
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func truncateTables(t *testing.T) {
	t.Helper()
	useFullModelIntegrationTestDB(t)
}

func insertTask(t *testing.T, task *Task) {
	t.Helper()
	task.CreatedAt = time.Now().Unix()
	task.UpdatedAt = time.Now().Unix()
	require.NoError(t, DB.Create(task).Error)
}

// 非终态任务即使进度已经是 100%，也要继续轮询并参与超时清理；
// eflow 自有的排除条件（提交中、待结算、知识库批任务）保持不变。
func TestUnfinishedTaskQueriesKeepFullProgressTasksMySQL(t *testing.T) {
	truncateTables(t)
	const cutoff int64 = 1_800_000_000
	statuses := []TaskStatus{"", TaskStatusNotStart, TaskStatusSubmitted, TaskStatusQueued, TaskStatusInProgress, TaskStatusUnknown,
		TaskStatusBillingPending, TaskStatusSubmitting, TaskStatusSubmitUnknown, TaskStatusSuccess, TaskStatusFailure}
	for _, status := range statuses {
		for _, progress := range []string{"99%", "100%"} {
			t.Run(string(status)+"/"+progress, func(t *testing.T) {
				require.NoError(t, DB.Where("1 = 1").Delete(&Task{}).Error)
				task := &Task{TaskID: "query_candidate", Status: status, Progress: progress, SubmitTime: cutoff - 1}
				insertTask(t, task)

				unfinished := status != TaskStatusSuccess && status != TaskStatusFailure
				submitting := status == TaskStatusSubmitting || status == TaskStatusSubmitUnknown
				wantPolled := unfinished && !submitting
				wantTimedOut := wantPolled && status != TaskStatusBillingPending

				polled := GetAllUnFinishSyncTasks(10)
				if wantPolled {
					require.Len(t, polled, 1)
					assert.Equal(t, task.ID, polled[0].ID)
				} else {
					assert.Empty(t, polled)
				}
				timedOut := GetTimedOutUnfinishedTasks(cutoff, 10)
				if wantTimedOut {
					require.Len(t, timedOut, 1)
					assert.Equal(t, task.ID, timedOut[0].ID)
				} else {
					assert.Empty(t, timedOut)
				}
				require.NoError(t, DB.Model(task).Update("submit_time", cutoff).Error)
				assert.Empty(t, GetTimedOutUnfinishedTasks(cutoff, 10), "the timeout cutoff is exclusive")
			})
		}
	}

	t.Run("knowledge batch stays excluded", func(t *testing.T) {
		require.NoError(t, DB.Where("1 = 1").Delete(&Task{}).Error)
		insertTask(t, &Task{TaskID: "kb", Platform: KnowledgeBatchPlatform, Status: TaskStatusInProgress, Progress: "100%", SubmitTime: cutoff - 1})
		assert.Empty(t, GetAllUnFinishSyncTasks(10))
		assert.Empty(t, GetTimedOutUnfinishedTasks(cutoff, 10))
	})

	t.Run("billing pending waits for retry time", func(t *testing.T) {
		require.NoError(t, DB.Where("1 = 1").Delete(&Task{}).Error)
		task := &Task{TaskID: "pending", Status: TaskStatusBillingPending, Progress: "100%", SubmitTime: cutoff - 1,
			PrivateData: TaskPrivateData{PluginContext: &TaskPluginContext{BillingRetryAfter: time.Now().Add(time.Hour).Unix()}}}
		insertTask(t, task)
		assert.Empty(t, GetAllUnFinishSyncTasks(10))
		require.NoError(t, DB.Model(task).Update("private_data", TaskPrivateData{PluginContext: &TaskPluginContext{BillingRetryAfter: time.Now().Add(-time.Minute).Unix()}}).Error)
		polled := GetAllUnFinishSyncTasks(10)
		require.Len(t, polled, 1)
		assert.Equal(t, task.ID, polled[0].ID)
		assert.Empty(t, GetTimedOutUnfinishedTasks(cutoff, 10))
	})
}

// ---------------------------------------------------------------------------
// Snapshot / Equal — pure logic tests (no DB)
// ---------------------------------------------------------------------------

func TestSnapshotEqual_Same(t *testing.T) {
	s := taskSnapshot{
		Status:     TaskStatusInProgress,
		Progress:   "50%",
		StartTime:  1000,
		FinishTime: 0,
		FailReason: "",
		ResultURL:  "",
		Data:       json.RawMessage(`{"key":"value"}`),
	}
	assert.True(t, s.Equal(s))
}

func TestSnapshotEqual_DifferentStatus(t *testing.T) {
	a := taskSnapshot{Status: TaskStatusInProgress, Data: json.RawMessage(`{}`)}
	b := taskSnapshot{Status: TaskStatusSuccess, Data: json.RawMessage(`{}`)}
	assert.False(t, a.Equal(b))
}

func TestSnapshotEqual_DifferentProgress(t *testing.T) {
	a := taskSnapshot{Status: TaskStatusInProgress, Progress: "30%", Data: json.RawMessage(`{}`)}
	b := taskSnapshot{Status: TaskStatusInProgress, Progress: "60%", Data: json.RawMessage(`{}`)}
	assert.False(t, a.Equal(b))
}

func TestSnapshotEqual_DifferentData(t *testing.T) {
	a := taskSnapshot{Status: TaskStatusInProgress, Data: json.RawMessage(`{"a":1}`)}
	b := taskSnapshot{Status: TaskStatusInProgress, Data: json.RawMessage(`{"a":2}`)}
	assert.False(t, a.Equal(b))
}

func TestSnapshotEqual_NilVsEmpty(t *testing.T) {
	a := taskSnapshot{Status: TaskStatusInProgress, Data: nil}
	b := taskSnapshot{Status: TaskStatusInProgress, Data: json.RawMessage{}}
	// bytes.Equal(nil, []byte{}) == true
	assert.True(t, a.Equal(b))
}

func TestSnapshot_Roundtrip(t *testing.T) {
	task := &Task{
		Status:     TaskStatusInProgress,
		Progress:   "42%",
		StartTime:  1234,
		FinishTime: 5678,
		FailReason: "timeout",
		PrivateData: TaskPrivateData{
			ResultURL: "https://example.com/result.mp4",
		},
		Data: json.RawMessage(`{"model":"test-model"}`),
	}
	snap := task.Snapshot()
	assert.Equal(t, task.Status, snap.Status)
	assert.Equal(t, task.Progress, snap.Progress)
	assert.Equal(t, task.StartTime, snap.StartTime)
	assert.Equal(t, task.FinishTime, snap.FinishTime)
	assert.Equal(t, task.FailReason, snap.FailReason)
	assert.Equal(t, task.PrivateData.ResultURL, snap.ResultURL)
	assert.JSONEq(t, string(task.Data), string(snap.Data))
}

// ---------------------------------------------------------------------------
// UpdateWithStatus CAS — DB integration tests
// ---------------------------------------------------------------------------

func TestUpdateWithStatus_Win(t *testing.T) {
	truncateTables(t)

	task := &Task{
		TaskID:   "task_cas_win",
		Status:   TaskStatusInProgress,
		Progress: "50%",
		Data:     json.RawMessage(`{}`),
	}
	insertTask(t, task)

	task.Status = TaskStatusSuccess
	task.Progress = "100%"
	won, err := task.UpdateWithStatus(TaskStatusInProgress)
	require.NoError(t, err)
	assert.True(t, won)

	var reloaded Task
	require.NoError(t, DB.First(&reloaded, task.ID).Error)
	assert.EqualValues(t, TaskStatusSuccess, reloaded.Status)
	assert.Equal(t, "100%", reloaded.Progress)
}

func TestUpdateWithStatus_Lose(t *testing.T) {
	truncateTables(t)

	task := &Task{
		TaskID: "task_cas_lose",
		Status: TaskStatusFailure,
		Data:   json.RawMessage(`{}`),
	}
	insertTask(t, task)

	task.Status = TaskStatusSuccess
	won, err := task.UpdateWithStatus(TaskStatusInProgress) // wrong fromStatus
	require.NoError(t, err)
	assert.False(t, won)

	var reloaded Task
	require.NoError(t, DB.First(&reloaded, task.ID).Error)
	assert.EqualValues(t, TaskStatusFailure, reloaded.Status) // unchanged
}

func TestUpdateWithStatus_ConcurrentWinner(t *testing.T) {
	truncateTables(t)

	task := &Task{
		TaskID: "task_cas_race",
		Status: TaskStatusInProgress,
		Quota:  1000,
		Data:   json.RawMessage(`{}`),
	}
	insertTask(t, task)

	const goroutines = 5
	wins := make([]bool, goroutines)
	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := range goroutines {
		go func(idx int) {
			defer wg.Done()
			t := &Task{}
			*t = Task{
				ID:       task.ID,
				TaskID:   task.TaskID,
				Status:   TaskStatusSuccess,
				Progress: "100%",
				Quota:    task.Quota,
				Data:     json.RawMessage(`{}`),
			}
			t.CreatedAt = task.CreatedAt
			t.UpdatedAt = time.Now().Unix()
			won, err := t.UpdateWithStatus(TaskStatusInProgress)
			if err == nil {
				wins[idx] = won
			}
		}(i)
	}
	wg.Wait()

	winCount := 0
	for _, w := range wins {
		if w {
			winCount++
		}
	}
	assert.Equal(t, 1, winCount, "exactly one goroutine should win the CAS")
}
