package modelcatalog

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"
	"time"
)

// These cases were moved from the old browser-only provider tests. Keeping
// them at the public resolver seam prevents losing existing family support.
//
//go:embed provider-cases.json
var providerCases []byte

func TestCatalogExistingProviderCases(t *testing.T) {
	var cases []struct {
		Model    string
		Provider string
	}
	if err := json.Unmarshal(providerCases, &cases); err != nil {
		t.Fatal(err)
	}
	resolver := New(Empty(), nil, nil)
	for _, tc := range cases {
		t.Run(tc.Model, func(t *testing.T) {
			p, ok, _ := resolver.provider(tc.Model)
			if !ok || p.Name != tc.Provider {
				t.Fatalf("got %s; want %s", p.Name, tc.Provider)
			}
		})
	}
}

func TestCatalogProviderRecognition(t *testing.T) {
	r := New(Empty(), nil, nil)
	for name, want := range map[string]string{"hy3": "Hunyuan.Color", "HY4": "Hunyuan.Color", "hy4flash": "Hunyuan.Color", "hy4-flash": "Hunyuan.Color", "tencent/hy4": "Hunyuan.Color", "nano-banana-2": "NanoBanana.Color", "kimi-k3": "Kimi.Color", "step-5-preview": "Stepfun", "jev-1.14": "TypeSafe"} {
		if got := r.Resolve(name, time.Now()); got.Icon != want || got.ModelName != name {
			t.Errorf("%s: %#v", name, got)
		}
	}
	for _, name := range []string{"hybrid-4", "hype", "mycustommodel"} {
		if got := r.Resolve(name, time.Now()); got.Brand != "" {
			t.Errorf("false recognition: %s %s", name, got.Brand)
		}
	}
}

func TestCatalogFieldsAndIconFallback(t *testing.T) {
	records := []Record{{ID: 1, Name: "hy", Rule: 1, Description: "family", Icon: "Hunyuan.Color", VendorID: 22, VendorName: "腾讯"}, {ID: 2, Name: "hy4flash", Description: "manual description", Icon: "DoesNotExist.Color"}}
	got := New(Empty(), records, nil).Resolve("hy4flash", time.Now())
	if got.Description != "manual description" || got.Icon != "Hunyuan.Color" || got.VendorID != 22 {
		t.Fatalf("field inheritance: %#v", got)
	}
	if !strings.Contains(strings.Join(got.Issues, ","), "Invalid icon") {
		t.Fatal("invalid icon not reported")
	}
	d := Empty()
	d.Profiles["hy4flash"] = Profile{Description: "fixed", Modes: map[string]string{"description": "locked", "icon": "hidden", "specs": "hidden"}}
	got = New(d, records, map[string]int64{"hy4flash": 1000000}).Resolve("hy4flash", time.Now())
	if got.Description != "fixed" || got.Icon != "" || len(got.IconCandidates) != 0 || got.ContextWindow != 0 {
		t.Fatalf("fixed/hidden: %#v", got)
	}
	got = New(Empty(), []Record{{Name: "hy4", VendorID: 22, VendorName: "Custom vendor", VendorIcon: "OpenAI"}}, nil).Resolve("hy4", time.Now())
	if got.Icon != "OpenAI" || got.Brand != "Custom vendor" {
		t.Fatalf("explicit vendor lost: %#v", got)
	}
}

func TestCatalogAliasDoesNotChangeOriginalAndNoFamilySpecs(t *testing.T) {
	d := Empty()
	d.Profiles["public-alias"] = Profile{Canonical: "hy4-flash"}
	d.Profiles["hy4-flash"] = Profile{Description: "official", Specs: &Specs{Context: 1048576, Input: 983040, Output: 65536, Basis: "1024K", SourceURL: "https://cloud.tencent.com/tokenhub/hy4-flash", CheckedAt: "2026-01-01"}}
	r := New(d, nil, nil)
	got := r.Resolve("public-alias", time.Now())
	if got.ModelName != "public-alias" || got.Canonical != "hy4-flash" || got.ContextWindow != 1048576 || got.Description != "official" {
		t.Fatalf("alias: %#v", got)
	}
	if got := r.Resolve("hy5-flash", time.Now()); got.ContextWindow != 0 || got.Specs != nil || got.Icon != "Hunyuan.Color" {
		t.Fatalf("family leaked specs: %#v", got)
	}
	d.Profiles["hy4-flash"] = Profile{Canonical: "public-alias"}
	if Validate(d) == nil {
		t.Fatal("alias cycle accepted")
	}
}

func TestCatalogSpecificRulesAndConflicts(t *testing.T) {
	records := []Record{{ID: 1, Name: "hy", Rule: 1, Description: "broad"}, {ID: 2, Name: "hy4", Rule: 1, Description: "specific"}}
	got := New(Empty(), records, nil).Resolve("hy4-flash", time.Now())
	if got.Description != "specific" {
		t.Fatal(got.Description)
	}
	d := Empty()
	d.Providers = []Provider{{ID: "one", Name: "A", Label: "A", Pattern: "^test-", Icon: "OpenAI", Priority: 2000}, {ID: "two", Name: "B", Label: "B", Pattern: "^test-", Icon: "Claude.Color", Priority: 2000}}
	got = New(d, nil, nil).Resolve("test-model", time.Now())
	if !strings.Contains(strings.Join(got.Issues, ","), "Ambiguous brand rules") {
		t.Fatal(got)
	}
}

func TestCatalogValidation(t *testing.T) {
	for _, raw := range []string{`{"version":2}`, `{"version":1,"unexpected":1}`, `{"version":1} {}`, `{"version":1,"profiles":{"x":{"modes":{"icon":"bad"}}}}`, `{"version":1,"profiles":{"x":{"icon":"NoSuchIcon"}}}}`} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	d := Empty()
	d.Profiles["x"] = Profile{Specs: &Specs{Context: 100, Input: 101}}
	if Validate(d) == nil {
		t.Fatal("invalid limits accepted")
	}
	if _, _, _, err := DecodeAsset("data:image/svg+xml;base64,PHN2Zz4="); err == nil {
		t.Fatal("active content accepted")
	}
	for _, p := range Providers(Empty()) {
		if !ValidIcon(p.Icon, Empty()) {
			t.Errorf("builtin missing icon: %s %s", p.Name, p.Icon)
		}
	}
}

func TestCatalogSourceRefreshCannotReplaceManualOrHiddenFields(t *testing.T) {
	d := Empty()
	d.Profiles["base"] = Profile{Description: "manual", Modes: map[string]string{"description": "locked", "tags": "hidden", "specs": "hidden"}}
	d.Profiles["alias"] = Profile{Canonical: "base"}
	d.Sources["base"] = SourceRecord{Description: "downloaded", Tags: "downloaded", Specs: &Specs{Context: 999}, URL: "https://example.com/model", CheckedAt: "2026-01-01"}
	for _, name := range []string{"base", "alias"} {
		got := New(d, nil, nil).Resolve(name, time.Now())
		if got.Description != "manual" || got.Tags != "" || got.ContextWindow != 0 {
			t.Fatalf("source overwrote protected values for %s: %#v", name, got)
		}
	}
}

func TestCatalogInheritedHiddenFieldsAndExplicitOverrides(t *testing.T) {
	d := Empty()
	d.Profiles["hy4"] = Profile{Modes: map[string]string{"icon": "hidden", "brand": "hidden", "description": "hidden", "specs": "hidden"}}
	d.Profiles["alias"] = Profile{Canonical: "hy4"}
	d.Sources["hy4"] = SourceRecord{Icon: "Hunyuan.Color", Description: "upstream"}
	got := New(d, nil, map[string]int64{"default": 128000}).Resolve("alias", time.Now())
	if got.Icon != "" || got.Brand != "" || got.Description != "" || got.ContextWindow != 0 || len(got.Issues) > 0 {
		t.Fatalf("hidden fields returned: %#v", got)
	}
	d.Profiles["alias"] = Profile{Canonical: "hy4", Icon: "OpenAI", Brand: "builtin-openai", Description: "override"}
	got = New(d, nil, nil).Resolve("alias", time.Now())
	if got.Icon != "OpenAI" || got.Brand != "OpenAI" || got.Description != "override" {
		t.Fatalf("local override lost: %#v", got)
	}
	d.Profiles["chain"] = Profile{Canonical: "alias"}
	got = New(d, nil, nil).Resolve("chain", time.Now())
	if got.Canonical != "hy4" || got.Icon != "OpenAI" || got.Description != "override" {
		t.Fatalf("intermediate override lost: %#v", got)
	}
}

func TestCatalogLegacyDefaultsAndAutoSpecs(t *testing.T) {
	d := Empty()
	d.Profiles["x"] = Profile{Specs: &Specs{Context: 100}}
	got := New(d, nil, map[string]int64{"x": 200, "default": 300}).Resolve("x", time.Now())
	if got.ContextWindow != 100 {
		t.Fatal(got)
	}
	d.Profiles["x"] = Profile{Specs: &Specs{Context: 100}, Modes: map[string]string{"specs": "auto"}}
	got = New(d, nil, map[string]int64{"x": 200, "default": 300}).Resolve("x", time.Now())
	if got.ContextWindow != 0 {
		t.Fatal("auto mode reused a manual specification", got)
	}
	got = New(Empty(), nil, map[string]int64{"default": 300}).Resolve("new-model", time.Now())
	if got.ContextWindow != 300 || got.Sources["specs"] != "existing-default" {
		t.Fatal(got)
	}
}

func TestCatalogImageContentValidation(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	data := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	_, _, id, err := DecodeAsset(data)
	if err != nil {
		t.Fatal(err)
	}
	d := Empty()
	d.Assets[id] = data
	d.Profiles["x"] = Profile{Icon: AssetPrefix + id}
	if err = Validate(d); err != nil {
		t.Fatal(err)
	}
	broken := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()[:40])
	if _, _, _, err = DecodeAsset(broken); err == nil {
		t.Fatal("truncated image accepted")
	}
}
