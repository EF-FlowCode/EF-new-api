package common

import (
	"bufio"
	"errors"
	"io"

	"eflow.local/new-api/common"
)

// UpstreamCacheTTL records whether the request body sent upstream asked for a
// 1-hour prompt cache (cache_control.ttl = "1h").
//
// eflow: a 1h cache write only exists when the request asks for one; the
// default TTL is 5 minutes. Settlement bills 1h writes an upstream reports
// for a request that never asked for them at the 5m price (see
// service.normalizeCacheCreationUsage). Only a body that was actually scanned
// gives a verdict; anything else stays Unknown and keeps the reported split.
type UpstreamCacheTTL int8

const (
	UpstreamCacheTTLUnknown UpstreamCacheTTL = iota
	UpstreamCacheTTLNo1h
	UpstreamCacheTTLHas1h
)

// ScanUpstreamCacheTTL inspects a replayable outbound body through an
// independent reader, so the body sent upstream is not consumed. Bodies that
// cannot be replayed, or fail to read, stay Unknown.
func ScanUpstreamCacheTTL(body io.Reader) UpstreamCacheTTL {
	replayable, ok := body.(common.ReplayableBody)
	if !ok {
		return UpstreamCacheTTLUnknown
	}
	reader, err := replayable.NewReader()
	if err != nil {
		return UpstreamCacheTTLUnknown
	}
	defer reader.Close()
	has1h, err := jsonRequestsCacheTTL1h(reader)
	if err != nil {
		return UpstreamCacheTTLUnknown
	}
	if has1h {
		return UpstreamCacheTTLHas1h
	}
	return UpstreamCacheTTLNo1h
}

// jsonRequestsCacheTTL1h reports whether a JSON document has a "ttl" key whose
// value is "1h". It streams the body instead of decoding it: request bodies can
// be many megabytes of base64. A key needs unescaped quotes, so text that
// merely mentions "ttl" inside a JSON string (\"ttl\") never matches.
func jsonRequestsCacheTTL1h(r io.Reader) (bool, error) {
	br := bufio.NewReaderSize(r, 32<<10)
	for {
		if err := skipPastQuote(br); err != nil {
			if errors.Is(err, io.EOF) {
				return false, nil
			}
			return false, err
		}
		if !consumeIfNext(br, `ttl"`) {
			continue
		}
		if err := skipJSONSpace(br); err != nil {
			return false, ignoreEOF(err)
		}
		c, err := br.ReadByte()
		if err != nil {
			return false, ignoreEOF(err)
		}
		if c != ':' {
			// Not a key; the byte may open the next string.
			_ = br.UnreadByte()
			continue
		}
		if err := skipJSONSpace(br); err != nil {
			return false, ignoreEOF(err)
		}
		if consumeIfNext(br, `"1h"`) {
			return true, nil
		}
	}
}

func skipPastQuote(br *bufio.Reader) error {
	for {
		_, err := br.ReadSlice('"')
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		return err
	}
}

func consumeIfNext(br *bufio.Reader, s string) bool {
	next, err := br.Peek(len(s))
	if err != nil || string(next) != s {
		return false
	}
	_, _ = br.Discard(len(s))
	return true
}

func skipJSONSpace(br *bufio.Reader) error {
	for {
		c, err := br.ReadByte()
		if err != nil {
			return err
		}
		switch c {
		case ' ', '\t', '\n', '\r':
			continue
		}
		return br.UnreadByte()
	}
}

func ignoreEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
