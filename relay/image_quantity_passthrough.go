package relay

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	relaycommon "eflow.local/new-api/relay/common"
	"github.com/gin-gonic/gin"
)

// eflow: a pass-through image request forwards the client's body unchanged,
// while the reservation and settlement use the count request validation
// decoded from it: encoding/json, which keeps the last of repeated keys and
// matches "N" for "n", and for Ali's parameters.n the larger of the two
// (84fad3e53). The upstream reads its own copy of the body. Before it is sent,
// the count it will read must equal the count that is billed; otherwise the
// request is rejected rather than re-priced, since re-pricing would have to
// guess which field an OpenAI-compatible upstream honours.

// checkPassThroughImageQuantity verifies the quantity in a pass-through body.
// Ali channels are skipped: they read parameters.n and settle on the number of
// images the upstream reports.
func checkPassThroughImageQuantity(c *gin.Context, info *relaycommon.RelayInfo, storage common.BodyStorage, billed uint) error {
	if info == nil || info.ChannelType == constant.ChannelTypeAli {
		return nil
	}
	if billed == 0 {
		billed = 1
	}
	if strings.Contains(c.Request.Header.Get("Content-Type"), "multipart/form-data") {
		form, err := common.ParseMultipartFormReusable(c)
		if err != nil {
			return fmt.Errorf("invalid image billing parameters: %w", err)
		}
		defer form.RemoveAll()
		// The billed count is the first value (PostForm.Get); with a single
		// value it is also the one the upstream reads.
		if len(form.Value["n"]) > 1 {
			return fmt.Errorf("invalid image billing parameters: n must be provided once")
		}
		return nil
	}
	reader, err := storage.NewReader()
	if err != nil {
		return err
	}
	defer reader.Close()
	outbound, err := readOutboundImageQuantity(reader)
	if err != nil {
		return fmt.Errorf("invalid image billing parameters: %w", err)
	}
	if outbound != billed {
		return fmt.Errorf("invalid image billing parameters: the upstream would receive n=%d but %d image(s) are billed", outbound, billed)
	}
	return nil
}

// readOutboundImageQuantity returns the top-level n an upstream reads from a
// JSON image body: the exact key "n", with a missing or zero value meaning one
// image as ImageCount treats it. Keys spelled with escapes are decoded. A body
// naming n more than once, in any letter case, is rejected because readers
// disagree on which one applies. Only one token is buffered at a time.
func readOutboundImageQuantity(r io.Reader) (uint, error) {
	decoder := json.NewDecoder(r)
	decoder.UseNumber()
	first, err := decoder.Token()
	if err != nil {
		return 0, err
	}
	if first != json.Delim('{') {
		return 0, fmt.Errorf("request body must be a JSON object")
	}
	var n uint
	seen := 0
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return 0, err
		}
		key, _ := keyToken.(string)
		value, err := decoder.Token()
		if err != nil {
			return 0, err
		}
		if strings.EqualFold(key, "n") {
			seen++
			if seen > 1 {
				return 0, fmt.Errorf("n must be provided once")
			}
			if key == "n" {
				if n, err = imageQuantityValue(value); err != nil {
					return 0, err
				}
			}
		}
		if err := skipImageJSONValue(decoder, value); err != nil {
			return 0, err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return 0, err
	}
	if n == 0 {
		n = 1
	}
	return n, nil
}

func imageQuantityValue(token json.Token) (uint, error) {
	switch value := token.(type) {
	case nil:
		return 0, nil
	case json.Number:
		parsed, err := strconv.ParseUint(value.String(), 10, 32)
		if err != nil || parsed > dto.MaxImageN {
			return 0, fmt.Errorf("n must be an integer between 1 and %d", dto.MaxImageN)
		}
		return uint(parsed), nil
	default:
		return 0, fmt.Errorf("n must be an integer between 1 and %d", dto.MaxImageN)
	}
}

func skipImageJSONValue(decoder *json.Decoder, first json.Token) error {
	delim, ok := first.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' && delim != '[' {
		return fmt.Errorf("invalid JSON")
	}
	for depth := 1; depth > 0; {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		if d, ok := token.(json.Delim); ok {
			if d == '{' || d == '[' {
				depth++
			} else {
				depth--
			}
		}
	}
	return nil
}
