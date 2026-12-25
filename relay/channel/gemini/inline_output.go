package gemini

import (
	"mime"
	"strconv"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
)

// 移植上游 3333fc676：Gemini 流完全没有 usageMetadata 时，按内联媒体估算输出 token。
// 原来任何带 mimeType 的 inlineData 都按图片计 1400，TTS 返回成千上万个音频块时会估出
// 百万级输出 token。现在：
//   - image/* 且数据非空：每张 1400；
//   - PCM 音频（audio/l16 或 audio/pcm，带 rate）：按 16 位采样数算时长，25 token/秒，记为音频输出（ao）；
//   - 测不出时长的音频与其它媒体：不计。

const (
	// geminiInlineImageCompletionTokens is the completion estimate for one
	// inline image when upstream reports no usage.
	geminiInlineImageCompletionTokens = 1400
	// geminiAudioTokensPerSecond is Gemini's audio token rate: "Audio tokens
	// correspond to 25 tokens per second of audio"
	// (ai.google.dev/gemini-api/docs/pricing).
	geminiAudioTokensPerSecond = 25
)

type geminiInlineOutput struct {
	images int
	audio  time.Duration
}

func (o *geminiInlineOutput) observe(response *dto.GeminiChatResponse) {
	if response == nil {
		return
	}
	for _, candidate := range response.Candidates {
		for _, part := range candidate.Content.Parts {
			if part.InlineData == nil {
				continue
			}
			mediaType, params, err := mime.ParseMediaType(part.InlineData.MimeType)
			if err != nil {
				continue
			}
			if strings.HasPrefix(mediaType, "image/") {
				if strings.TrimSpace(part.InlineData.Data) != "" {
					o.images++
				}
				continue
			}
			o.audio += geminiPCMDuration(mediaType, params, part.InlineData.Data)
		}
	}
}

func (o geminiInlineOutput) audioTokens() int {
	if o.audio <= 0 {
		return 0
	}
	secs := int64(o.audio / time.Second)
	rem := int64(o.audio % time.Second)
	remTokens := (rem*geminiAudioTokensPerSecond + int64(time.Second) - 1) / int64(time.Second)
	return common.QuotaFromFloat(float64(secs)*geminiAudioTokensPerSecond + float64(remTokens))
}

func (o geminiInlineOutput) estimate() (completionTokens int, audioTokens int) {
	audioTokens = o.audioTokens()
	completionTokens = common.QuotaFromFloat(float64(o.images)*geminiInlineImageCompletionTokens + float64(audioTokens))
	audioTokens = min(audioTokens, completionTokens)
	return completionTokens, audioTokens
}

// fillZeroCompletion uses the inline estimate when usage has no completion
// tokens, recording the audio part as audio output so tiered expressions price
// it with ao. It reports whether the estimate was applied.
func (o geminiInlineOutput) fillZeroCompletion(usage *dto.Usage) bool {
	if usage == nil {
		return false
	}
	completionTokens, audioTokens := o.estimate()
	if completionTokens == 0 || usage.CompletionTokens != 0 {
		return false
	}
	usage.CompletionTokens = completionTokens
	usage.CompletionTokenDetails.AudioTokens = audioTokens
	usage.TotalTokens = usage.PromptTokens + usage.CompletionTokens
	return true
}

// geminiPCMDuration returns the length of base64 16-bit PCM audio, or 0 when
// the mediaType is not PCM, its rate or channel count is implausible, or the
// data is not valid base64 holding whole 16-bit samples.
func geminiPCMDuration(mediaType string, params map[string]string, data string) time.Duration {
	if mediaType != "audio/l16" && mediaType != "audio/pcm" {
		return 0
	}
	rate, err := strconv.Atoi(params["rate"])
	if err != nil || rate < 8000 || rate > 192000 {
		return 0
	}
	channels := 1
	if value, ok := params["channels"]; ok {
		channels, err = strconv.Atoi(value)
		if err != nil || channels < 1 || channels > 8 {
			return 0
		}
	}
	decodedLen, ok := stdBase64DecodedLen(data)
	if !ok || decodedLen == 0 {
		return 0
	}
	pcmBytes := int64(decodedLen)
	bytesPerSecond := int64(rate * channels * 2)
	if pcmBytes%int64(channels*2) != 0 {
		return 0
	}
	return time.Duration(pcmBytes/bytesPerSecond)*time.Second +
		time.Duration(pcmBytes%bytesPerSecond)*time.Second/time.Duration(bytesPerSecond)
}

// stdBase64DecodedLen validates padded standard base64 without decoding it
// (TTS chunks can be large) and returns the decoded byte count. eflow does not
// pull in moego's validator; this checks the alphabet, length and padding.
func stdBase64DecodedLen(s string) (int, bool) {
	n := len(s)
	if n == 0 || n%4 != 0 {
		return 0, false
	}
	padding := 0
	if s[n-1] == '=' {
		padding++
		if s[n-2] == '=' {
			padding++
		}
	}
	for i := 0; i < n-padding; i++ {
		ch := s[i]
		switch {
		case ch >= 'A' && ch <= 'Z', ch >= 'a' && ch <= 'z', ch >= '0' && ch <= '9', ch == '+', ch == '/':
		default:
			return 0, false
		}
	}
	return n/4*3 - padding, true
}
