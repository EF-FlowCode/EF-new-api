package claude

import (
	"encoding/json"
	"fmt"

	"eflow.local/new-api/relaykit/dto"
)

// SetAdaptiveThinking 给新一代 Claude 设置 adaptive 思考；effort 为空时不写
// output_config，由上游按默认强度。这些模型拒绝非默认采样参数，一并清掉。
// Chat→Claude 与 Responses→Claude 共用。
func SetAdaptiveThinking(claudeRequest *dto.ClaudeRequest, effort string) {
	claudeRequest.Thinking = &dto.Thinking{Type: "adaptive", Display: "summarized"}
	if effort != "" {
		claudeRequest.OutputConfig = json.RawMessage(fmt.Sprintf(`{"effort":%q}`, effort))
	}
	claudeRequest.Temperature = nil
	claudeRequest.TopP = nil
	claudeRequest.TopK = nil
}
