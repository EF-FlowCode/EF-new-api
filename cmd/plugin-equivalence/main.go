// Command plugin-equivalence replays recorded upstream samples through the
// bound and the candidate version of each changed task plugin and prices the
// results with a pricing snapshot (eflow). Input JSON on stdin (see
// internal/pluginreplay.Input, fixtures may be omitted: they are read from
// plugins/testdata/replay/<key>.json), report JSON on stdout. No network or
// database access.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"eflow.local/new-api/internal/pluginreplay"
)

func main() {
	if err := run(os.Stdin, os.Stdout, "plugins/testdata/replay"); err != nil {
		fmt.Fprintln(os.Stderr, "plugin equivalence failed:", err)
		os.Exit(1)
	}
}

func run(stdin io.Reader, stdout io.Writer, fixtures string) error {
	var in pluginreplay.Input
	decoder := json.NewDecoder(io.LimitReader(stdin, 64<<20))
	if err := decoder.Decode(&in); err != nil {
		return fmt.Errorf("decode input: %w", err)
	}
	if in.Fixtures == nil {
		in.Fixtures = map[string]pluginreplay.Fixture{}
	}
	for _, p := range in.Plugins {
		if _, ok := in.Fixtures[p.Key]; ok {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(fixtures, p.Key+".json"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		var fixture pluginreplay.Fixture
		if err := json.Unmarshal(raw, &fixture); err != nil {
			return fmt.Errorf("decode fixture %s: %w", p.Key, err)
		}
		in.Fixtures[p.Key] = fixture
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	report, err := pluginreplay.Run(ctx, in)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}
