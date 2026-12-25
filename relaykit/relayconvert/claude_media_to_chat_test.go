package relayconvert

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"eflow.local/new-api/relaykit/dto"
	"eflow.local/new-api/relaykit/relayconvert/convmeta"
	"eflow.local/new-api/relaykit/types"
	"github.com/stretchr/testify/require"
)

func convertClaudeContentToChat(t *testing.T, content string, target types.RelayFormat) any {
	t.Helper()
	SetMediaResolver(MediaResolver{GetBase64Data: func(_ context.Context, source types.FileSource, _ ...string) (string, string, error) {
		raw := source.GetRawData()
		switch {
		case strings.HasSuffix(raw, "a.pdf"):
			return "UERG", "application/pdf", nil
		case strings.HasSuffix(raw, "a.txt"):
			return "aGVsbG8=", "text/plain; charset=utf-8", nil
		}
		return "", "", errors.New("blocked")
	}})
	t.Cleanup(func() { SetMediaResolver(fixtureMediaResolver) })
	req := &dto.ClaudeRequest{}
	require.NoError(t, json.Unmarshal([]byte(`{"model":"m","max_tokens":64,"messages":[{"role":"user","content":[`+content+`]}]}`), req))
	result, err := ConvertRequest(context.Background(), &convmeta.Values{}, target, req)
	require.NoError(t, err)
	return result.Value
}

// 图片 URL、PDF、纯文本与 URL 文档都要到达 Chat；无法表达的留下占位文字（参考上游 0a03088e0）。
func TestClaudeMediaReachesChat(t *testing.T) {
	const pdfPart = `{"type":"file","file":{"filename":"document.pdf","file_data":"data:application/pdf;base64,UERG"}}`
	for _, tc := range []struct {
		name, block, part string
		// 同一内容放进 tool_result 时，工具消息的文字与随后的媒体。
		toolText  string
		toolMedia bool
	}{
		{"image base64", `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"UE5H"}}`, `{"type":"image_url","image_url":{"url":"data:image/png;base64,UE5H","MimeType":""}}`, "[image]", true},
		{"image url", `{"type":"image","source":{"type":"url","url":"https://e.com/a.png"}}`, `{"type":"image_url","image_url":{"url":"https://e.com/a.png","MimeType":""}}`, "[image]", true},
		{"image file id", `{"type":"image","source":{"type":"file","file_id":"f"}}`, `{"type":"text","text":"[image]"}`, "[image]", false},
		{"pdf base64", `{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"UERG"}}`, pdfPart, "[document]", true},
		{"plain text", `{"type":"document","source":{"type":"text","media_type":"text/plain","data":"notes"}}`, `{"type":"text","text":"notes"}`, "notes", false},
		{"pdf url", `{"type":"document","source":{"type":"url","url":"https://e.com/a.pdf"}}`, pdfPart, "[document]", true},
		{"text url", `{"type":"document","source":{"type":"url","url":"https://e.com/a.txt"}}`, `{"type":"text","text":"hello"}`, "hello", false},
		{"url not loadable", `{"type":"document","source":{"type":"url","url":"https://e.com/x"}}`, `{"type":"text","text":"[document: https://e.com/x]"}`, "[document: https://e.com/x]", false},
		{"document file id", `{"type":"document","source":{"type":"file","file_id":"f"}}`, `{"type":"text","text":"[document]"}`, "[document]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			chat := convertClaudeContentToChat(t, tc.block, types.RelayFormatOpenAI).(*dto.GeneralOpenAIRequest)
			require.Len(t, chat.Messages, 1)
			got, err := json.Marshal(chat.Messages[0].Content)
			require.NoError(t, err)
			require.JSONEq(t, "["+tc.part+"]", string(got))

			chat = convertClaudeContentToChat(t, `{"type":"tool_result","tool_use_id":"t1","content":[`+tc.block+`]}`, types.RelayFormatOpenAI).(*dto.GeneralOpenAIRequest)
			require.Equal(t, "tool", chat.Messages[0].Role)
			require.Equal(t, tc.toolText, chat.Messages[0].StringContent())
			if !tc.toolMedia {
				require.Len(t, chat.Messages, 1)
				return
			}
			require.Len(t, chat.Messages, 2)
			got, err = json.Marshal(chat.Messages[1].Content)
			require.NoError(t, err)
			require.JSONEq(t, "["+tc.part+"]", string(got))
		})
	}
	t.Run("missing source", func(t *testing.T) {
		chat := convertClaudeContentToChat(t, `{"type":"image"},{"type":"document"}`, types.RelayFormatOpenAI).(*dto.GeneralOpenAIRequest)
		got, err := json.Marshal(chat.Messages[0].Content)
		require.NoError(t, err)
		require.JSONEq(t, `[{"type":"text","text":"[image]"},{"type":"text","text":"[document]"}]`, string(got))
	})
}

// Responses 的 input_file 把文件字段直接放在内容块上，嵌套 file 对象会被上游拒绝。
func TestClaudeDocumentReachesResponsesAsFlatInputFile(t *testing.T) {
	chat := convertClaudeContentToChat(t, `{"type":"document","source":{"type":"base64","media_type":"application/pdf","data":"UERG"}}`, types.RelayFormatOpenAI).(*dto.GeneralOpenAIRequest)
	responses, err := ChatCompletionsRequestToResponsesRequest(chat)
	require.NoError(t, err)
	require.JSONEq(t, `[{"role":"user","content":[{"type":"input_file","filename":"document.pdf","file_data":"data:application/pdf;base64,UERG"}]}]`, string(responses.Input))
}
