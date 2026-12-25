package service

import (
	"sync"
	"unicode"

	"eflow.local/new-api/common"
	"github.com/tiktoken-go/tokenizer"
	"github.com/tiktoken-go/tokenizer/codec"
)

// tokenEncoderMap won't grow after initialization
var defaultTokenEncoder tokenizer.Codec

// tokenEncoderMap is used to store token encoders for different models
var tokenEncoderMap = make(map[string]tokenizer.Codec)

// tokenEncoderMutex protects tokenEncoderMap for concurrent access
var tokenEncoderMutex sync.RWMutex

func InitTokenEncoders() {
	common.SysLog("initializing token encoders")
	defaultTokenEncoder = codec.NewCl100kBase()
	common.SysLog("token encoders initialized")
}

func getTokenEncoder(model string) tokenizer.Codec {
	// First, try to get the encoder from cache with read lock
	tokenEncoderMutex.RLock()
	if encoder, exists := tokenEncoderMap[model]; exists {
		tokenEncoderMutex.RUnlock()
		return encoder
	}
	tokenEncoderMutex.RUnlock()

	// If not in cache, create new encoder with write lock
	tokenEncoderMutex.Lock()
	defer tokenEncoderMutex.Unlock()

	// Double-check if another goroutine already created the encoder
	if encoder, exists := tokenEncoderMap[model]; exists {
		return encoder
	}

	// Create new encoder
	modelCodec, err := tokenizer.ForModel(tokenizer.Model(model))
	if err != nil {
		// Cache the default encoder for this model to avoid repeated failures
		tokenEncoderMap[model] = defaultTokenEncoder
		return defaultTokenEncoder
	}

	// Cache the new encoder
	tokenEncoderMap[model] = modelCodec
	return modelCodec
}

func getTokenNum(tokenEncoder tokenizer.Codec, text string) int {
	if text == "" {
		return 0
	}
	total, start := 0, 0
	runClass, runStart := runNone, 0
	for i, r := range text {
		class := tokenRunClass(r)
		if class != runClass {
			runClass, runStart = class, i
			continue
		}
		if class != runNumber && i-runStart >= tokenRunLimit {
			n, _ := tokenEncoder.Count(text[start:i])
			total += n
			start, runStart = i, i
		}
	}
	n, _ := tokenEncoder.Count(text[start:])
	return total + n
}

// tokenRunLimit 是同类字符连续段送进 BPE 的最大字节数。BPE 耗时随单段长度平方增长，
// 10 万个无标点汉字整段要算几十秒；普通文本没有这么长的段，计数不变（参考上游 bb28f2cca）。
const tokenRunLimit = 1024

const (
	runNone = iota
	runLetter
	runNumber
	runSpace
	runSymbol
)

// tokenRunClass 按 tiktoken 预切分的方式给字符分类；数字由编码器自己每三位一切，不用再切。
func tokenRunClass(r rune) int {
	switch {
	case unicode.IsLetter(r) || unicode.IsMark(r):
		return runLetter
	case unicode.IsNumber(r):
		return runNumber
	case unicode.IsSpace(r):
		return runSpace
	default:
		return runSymbol
	}
}
