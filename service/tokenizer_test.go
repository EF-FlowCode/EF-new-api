package service

import (
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/require"
	"github.com/tiktoken-go/tokenizer"
	"github.com/tiktoken-go/tokenizer/codec"
)

type recordingCodec struct {
	tokenizer.Codec
	pieces []string
}

func (r *recordingCodec) Count(text string) (int, error) {
	r.pieces = append(r.pieces, text)
	return 1, nil
}

func randomHan(n int) string {
	rng := rand.New(rand.NewSource(1))
	var b strings.Builder
	for range n {
		b.WriteRune(rune(0x4E00 + rng.Intn(0x9FA5-0x4E00)))
	}
	return b.String()
}

// 无分隔的同类长串必须分段送进 BPE（耗时随单段长度平方增长），切点落在字符边界上。
// 只看切分结果，不依赖耗时。
func TestGetTokenNumCutsLongRuns(t *testing.T) {
	for name, text := range map[string]string{
		"han":        randomHan(100_000),
		"latin":      strings.Repeat("a", 100_000),
		"whitespace": "a" + strings.Repeat(" ", 100_000) + "b",
		"symbols":    strings.Repeat("=", 100_000),
		"emoji":      strings.Repeat("🙂", 30_000),
	} {
		t.Run(name, func(t *testing.T) {
			recorder := &recordingCodec{}
			require.Equal(t, getTokenNum(recorder, text), len(recorder.pieces))
			require.Equal(t, text, strings.Join(recorder.pieces, ""))
			for _, piece := range recorder.pieces {
				require.LessOrEqual(t, len(piece), tokenRunLimit+2*utf8.UTFMax)
				require.True(t, utf8.ValidString(piece))
			}
		})
	}
}

func TestGetTokenNumKeepsOrdinaryTextExact(t *testing.T) {
	ordinary := strings.Repeat("func main() {\n\tfmt.Println(\"统计 token，按模型计费。\", 42)\n}\n| a | b |\n|---|---|\n", 200) + "\xff\xfe" + strings.Repeat("1234567890", 400)
	for _, encoder := range []tokenizer.Codec{codec.NewCl100kBase(), codec.NewO200kBase()} {
		want, err := encoder.Count(ordinary)
		require.NoError(t, err)
		require.Equal(t, want, getTokenNum(encoder, ordinary))
		for _, text := range []string{randomHan(2000), strings.Repeat("token", 1000), "a" + strings.Repeat(" ", 5000) + "b", strings.Repeat("=", 5000)} {
			exact, err := encoder.Count(text)
			require.NoError(t, err)
			require.InDelta(t, exact, getTokenNum(encoder, text), float64(exact)*0.01+4)
		}
	}
}
