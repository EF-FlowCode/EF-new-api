package middleware

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode/utf8"

	"eflow.local/new-api/common"
	"github.com/gin-gonic/gin"
)

// errModelProvidedTwice rejects a body that names its model more than once.
// The distributor reads the first top-level model key (gjson), while request
// validation and conversion decode the last one, matched case-insensitively
// (encoding/json), and pass-through channels forward the raw body to an
// upstream that may pick either. A repeated key could therefore bill and
// route one model while another is served.
var errModelProvidedTwice = errors.New("model must be provided once")

var errInvalidJSONBody = errors.New("invalid JSON request body")

// jsonModelKeyCounter counts top-level object keys that decode to "model",
// ignoring case as encoding/json does, while the body streams through Write.
// It expects valid JSON; callers validate the same bytes. Keys spelled with
// escapes are decoded before the comparison. Any key equal to "model" under
// case folding is at most 32 bytes with quotes, even fully escaped, so longer
// keys are skipped without being buffered.
type jsonModelKeyCounter struct {
	depth        int
	rootObject   bool
	inString     bool
	escaped      bool
	expectingKey bool
	isKey        bool
	key          [32]byte
	keyLen       int
	count        int
}

func (c *jsonModelKeyCounter) Write(data []byte) (int, error) {
	for _, current := range data {
		if c.inString {
			if c.isKey {
				if c.keyLen < len(c.key) {
					c.key[c.keyLen] = current
				}
				c.keyLen++
			}
			if c.escaped {
				c.escaped = false
				continue
			}
			if current == '\\' {
				c.escaped = true
				continue
			}
			if current != '"' {
				continue
			}
			c.inString = false
			if c.isKey {
				if c.keyLen <= len(c.key) && isModelKey(c.key[:c.keyLen]) {
					c.count++
				}
				c.expectingKey = false
				c.isKey = false
			}
			continue
		}
		switch current {
		case '"':
			c.inString = true
			c.isKey = c.rootObject && c.depth == 1 && c.expectingKey
			if c.isKey {
				c.key[0], c.keyLen = '"', 1
			}
		case '{':
			c.depth++
			if c.depth == 1 {
				c.rootObject, c.expectingKey = true, true
			}
		case '[':
			c.depth++
		case '}', ']':
			c.depth--
		case ',':
			if c.depth == 1 {
				c.expectingKey = true
			}
		}
	}
	return len(data), nil
}

// isModelKey reports whether a quoted JSON key decodes to "model" under the
// case folding encoding/json applies to struct field names.
func isModelKey(quoted []byte) bool {
	var key string
	if common.Unmarshal(quoted, &key) != nil || !utf8.ValidString(key) {
		return false
	}
	return strings.EqualFold(key, "model")
}

// jsonStringField is a top-level field read the way gjson reports it: the
// first occurrence wins.
type jsonStringField struct {
	value   string
	typeErr error
	seen    bool
}

// scanJSONBodyModelFields validates a JSON body read from r and returns its
// top-level model and group fields without holding the whole body: only one
// token is buffered at a time. Top-level model keys are counted into keys.
func scanJSONBodyModelFields(r io.Reader, keys *jsonModelKeyCounter) (model, group jsonStringField, err error) {
	decoder := json.NewDecoder(io.TeeReader(r, keys))
	decoder.UseNumber()
	first, err := decoder.Token()
	if err != nil {
		return model, group, errInvalidJSONBody
	}
	if delim, ok := first.(json.Delim); ok && delim == '{' {
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return model, group, errInvalidJSONBody
			}
			key, ok := keyToken.(string)
			if !ok {
				return model, group, errInvalidJSONBody
			}
			valueToken, err := decoder.Token()
			if err != nil {
				return model, group, errInvalidJSONBody
			}
			var field *jsonStringField
			switch key {
			case "model":
				field = &model
			case "group":
				field = &group
			}
			if field != nil && !field.seen {
				field.seen = true
				switch value := valueToken.(type) {
				case string:
					field.value = value
				case nil:
				default:
					field.typeErr = fmt.Errorf("field %s must be a string", key)
				}
			}
			if err := skipJSONTokenValue(decoder, valueToken); err != nil {
				return model, group, errInvalidJSONBody
			}
		}
		if end, err := decoder.Token(); err != nil || end != json.Delim('}') {
			return model, group, errInvalidJSONBody
		}
	} else if err := skipJSONTokenValue(decoder, first); err != nil {
		return model, group, errInvalidJSONBody
	}
	// Only whitespace may follow the value, as gjson.Valid requires.
	if _, err := decoder.Token(); err != io.EOF {
		return model, group, errInvalidJSONBody
	}
	return model, group, nil
}

// formModelValueCount counts the values of the form field "model". Form
// readers only take the exact lower-case name (common.FormModelField), but
// the distributor decodes form fields through encoding/json, where repeated
// values become an array, image edits read the first value with PostForm.Get,
// and pass-through forwards every part, so more than one is rejected like a
// repeated JSON key.
func formModelValueCount(c *gin.Context) (int, error) {
	contentType := c.Request.Header.Get("Content-Type")
	var values map[string][]string
	switch {
	case strings.Contains(contentType, gin.MIMEMultipartPOSTForm):
		form, err := common.ParseMultipartFormReusable(c)
		if err != nil {
			return 0, err
		}
		defer form.RemoveAll()
		values = form.Value
	case strings.Contains(contentType, gin.MIMEPOSTForm):
		storage, err := common.GetBodyStorage(c)
		if err != nil {
			return 0, err
		}
		data, err := storage.Bytes()
		if err != nil {
			return 0, err
		}
		parsed, err := url.ParseQuery(string(data))
		if err != nil {
			return 0, err
		}
		values = parsed
	default:
		return 0, nil
	}
	return len(values[common.FormModelField]), nil
}

// skipJSONTokenValue consumes the rest of a value whose first token has been
// read; scalars are complete already.
func skipJSONTokenValue(decoder *json.Decoder, first json.Token) error {
	delim, ok := first.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' && delim != '[' {
		return errInvalidJSONBody
	}
	depth := 1
	for depth > 0 {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		if d, ok := token.(json.Delim); ok {
			switch d {
			case '{', '[':
				depth++
			default:
				depth--
			}
		}
	}
	return nil
}
