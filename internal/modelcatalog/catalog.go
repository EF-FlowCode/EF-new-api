// Package modelcatalog resolves display metadata only. It never rewrites a
// request model, endpoint, access rule, or price.
package modelcatalog

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

//go:embed providers.json icon-manifest.txt
var files embed.FS

const AssetPrefix = "/api/model-catalog/assets/"
const MaxDocumentBytes = 4 << 20

type Provider struct {
	ID               string   `json:"id"`
	Name             string   `json:"name"`
	Vendor           string   `json:"vendor_name,omitempty"`
	Label            string   `json:"label"`
	Icon             string   `json:"icon"`
	Priority         int      `json:"priority"`
	Keywords         []string `json:"keywords,omitempty"`
	Pattern          string   `json:"pattern,omitempty"`
	FallbackKeywords []string `json:"fallbackKeywords,omitempty"`
	FallbackPattern  string   `json:"fallbackPattern,omitempty"`
}

type Specs struct {
	Context   int64  `json:"context,omitempty"`
	Input     int64  `json:"input,omitempty"`
	Output    int64  `json:"output,omitempty"`
	Basis     string `json:"basis,omitempty"`
	SourceURL string `json:"source_url,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
}

type Profile struct {
	Canonical   string            `json:"canonical,omitempty"`
	Brand       string            `json:"brand,omitempty"`
	Description string            `json:"description,omitempty"`
	Tags        string            `json:"tags,omitempty"`
	Icon        string            `json:"icon,omitempty"`
	Specs       *Specs            `json:"specs,omitempty"`
	Modes       map[string]string `json:"modes,omitempty"`
}

type Document struct {
	Version   int                     `json:"version"`
	Profiles  map[string]Profile      `json:"profiles"`
	Providers []Provider              `json:"providers"`
	Assets    map[string]string       `json:"assets"`
	Sources   map[string]SourceRecord `json:"sources"`
}

type SourceRecord struct {
	Description string `json:"description,omitempty"`
	Tags        string `json:"tags,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Specs       *Specs `json:"specs,omitempty"`
	URL         string `json:"url"`
	CheckedAt   string `json:"checked_at"`
}

// Record is a read-only adapter for existing model/vendor metadata.
type Record struct {
	ID                                                    int
	Name, Description, Tags, Icon, VendorName, VendorIcon string
	Rule, VendorID                                        int
}

type Result struct {
	ModelName      string            `json:"model_name"`
	Canonical      string            `json:"canonical,omitempty"`
	Brand          string            `json:"brand,omitempty"`
	VendorID       int               `json:"vendor_id,omitempty"`
	VendorName     string            `json:"vendor_name,omitempty"`
	Description    string            `json:"description,omitempty"`
	Tags           string            `json:"tags,omitempty"`
	Icon           string            `json:"icon,omitempty"`
	IconCandidates []string          `json:"icon_candidates"`
	Specs          *Specs            `json:"specs,omitempty"`
	ContextWindow  int64             `json:"context_window,omitempty"`
	Issues         []string          `json:"issues"`
	Sources        map[string]string `json:"sources"`
}

var builtinProviders = func() []Provider {
	b, _ := files.ReadFile("providers.json")
	var p []Provider
	if err := json.Unmarshal(b, &p); err != nil {
		panic(err)
	}
	return p
}()
var icons = func() map[string]bool {
	b, _ := files.ReadFile("icon-manifest.txt")
	m := map[string]bool{}
	for _, s := range strings.Fields(string(b)) {
		m[s] = true
	}
	return m
}()

func Empty() Document {
	return Document{Version: 1, Profiles: map[string]Profile{}, Providers: []Provider{}, Assets: map[string]string{}, Sources: map[string]SourceRecord{}}
}
func Parse(raw string) (Document, error) {
	d := Empty()
	if strings.TrimSpace(raw) == "" {
		return d, nil
	}
	if len(raw) > MaxDocumentBytes {
		return d, fmt.Errorf("catalog exceeds 4 MiB")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return d, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return d, fmt.Errorf("catalog contains trailing data")
	}
	if d.Profiles == nil {
		d.Profiles = map[string]Profile{}
	}
	if d.Assets == nil {
		d.Assets = map[string]string{}
	}
	if d.Providers == nil {
		d.Providers = []Provider{}
	}
	if d.Sources == nil {
		d.Sources = map[string]SourceRecord{}
	}
	return d, Validate(d)
}

func Validate(d Document) error {
	if d.Version != 1 {
		return fmt.Errorf("unsupported catalog version")
	}
	if len(d.Profiles) > 10000 || len(d.Providers) > 200 || len(d.Assets) > 100 {
		return fmt.Errorf("catalog entry limit exceeded")
	}
	ids := map[string]bool{}
	for _, p := range builtinProviders {
		ids[p.ID] = true
	}
	for _, p := range d.Providers {
		if p.ID == "" || p.Name == "" || ids[p.ID] {
			return fmt.Errorf("invalid or duplicate provider: %s", p.ID)
		}
		ids[p.ID] = true
		if len(p.Pattern) > 512 || len(p.FallbackPattern) > 512 {
			return fmt.Errorf("provider pattern too long")
		}
		for _, s := range []string{p.Pattern, p.FallbackPattern} {
			if _, err := regexp.Compile(s); err != nil {
				return fmt.Errorf("provider %s: %w", p.ID, err)
			}
		}
		if !ValidIcon(p.Icon, d) {
			return fmt.Errorf("invalid provider icon: %s", p.Icon)
		}
	}
	for key, data := range d.Assets {
		_, _, hash, err := DecodeAsset(data)
		if err != nil || hash != key {
			return fmt.Errorf("invalid image asset: %s", key)
		}
	}
	for name, s := range d.Sources {
		if name == "" || len(name) > 256 {
			return fmt.Errorf("invalid source model")
		}
		u, e := url.Parse(s.URL)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" {
			return fmt.Errorf("source URL required")
		}
		if _, e := time.Parse("2006-01-02", s.CheckedAt); e != nil {
			return e
		}
		if s.Specs != nil {
			if e := ValidateSpecs(*s.Specs); e != nil {
				return e
			}
		}
	}
	for name, p := range d.Profiles {
		if name == "" || name != strings.TrimSpace(name) || len(name) > 256 {
			return fmt.Errorf("invalid catalog model name")
		}
		if p.Canonical != strings.TrimSpace(p.Canonical) || len(p.Canonical) > 256 {
			return fmt.Errorf("invalid canonical model name for %s", name)
		}
		if p.Brand != "" && !ids[p.Brand] {
			return fmt.Errorf("unknown brand for %s", name)
		}
		for f, m := range p.Modes {
			if !map[string]bool{"brand": true, "description": true, "tags": true, "icon": true, "specs": true}[f] || !map[string]bool{"auto": true, "locked": true, "hidden": true}[m] {
				return fmt.Errorf("invalid field mode for %s", name)
			}
		}
		if p.Icon != "" && !ValidIcon(p.Icon, d) {
			return fmt.Errorf("invalid model icon for %s", name)
		}
		if p.Specs != nil {
			if err := ValidateSpecs(*p.Specs); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		seen := map[string]bool{name: true}
		next := p.Canonical
		for next != "" {
			if len(seen) > 16 {
				return fmt.Errorf("catalog alias chain exceeds 16 models")
			}
			if seen[next] {
				return fmt.Errorf("catalog alias cycle for %s", name)
			}
			seen[next] = true
			next = d.Profiles[next].Canonical
		}
	}
	return nil
}

func ValidateSpecs(s Specs) error {
	if s.Context < 0 || s.Input < 0 || s.Output < 0 || s.Context > 1000000000 || s.Input > 1000000000 || s.Output > 1000000000 {
		return fmt.Errorf("invalid token limit")
	}
	if s.Context > 0 && (s.Input > s.Context || s.Output > s.Context) {
		return fmt.Errorf("input or output exceeds context")
	}
	u, e := url.Parse(s.SourceURL)
	if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("HTTPS source URL required")
	}
	if strings.TrimSpace(s.Basis) == "" {
		return fmt.Errorf("specification basis required")
	}
	date, e := time.Parse("2006-01-02", s.CheckedAt)
	if e != nil || date.After(time.Now().UTC().Add(24*time.Hour)) {
		return fmt.Errorf("invalid verification date")
	}
	return nil
}

func DecodeAsset(data string) ([]byte, string, string, error) {
	prefix, encoded, ok := strings.Cut(data, ",")
	if !ok || (prefix != "data:image/png;base64" && prefix != "data:image/jpeg;base64") {
		return nil, "", "", fmt.Errorf("PNG or JPEG image required")
	}
	if len(encoded) > 350000 {
		return nil, "", "", fmt.Errorf("image exceeds 256 KiB")
	}
	b, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil || len(b) > 256<<10 {
		return nil, "", "", fmt.Errorf("invalid image encoding")
	}
	config, format, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil || config.Width < 1 || config.Height < 1 || config.Width > 2048 || config.Height > 2048 {
		return nil, "", "", fmt.Errorf("invalid image dimensions")
	}
	mime := "image/" + format
	if prefix != "data:"+mime+";base64" {
		return nil, "", "", fmt.Errorf("image type mismatch")
	}
	if _, _, e = image.Decode(bytes.NewReader(b)); e != nil {
		return nil, "", "", fmt.Errorf("invalid image content")
	}
	h := sha256.Sum256(b)
	return b, mime, hex.EncodeToString(h[:]), nil
}

func ValidIcon(icon string, d Document) bool {
	if strings.HasPrefix(icon, AssetPrefix) {
		_, ok := d.Assets[strings.TrimPrefix(icon, AssetPrefix)]
		return ok
	}
	if icon == "TypeSafe" || icon == "Wan" {
		return true
	}
	parts := strings.Split(icon, ".")
	variant := "Mono"
	if len(parts) > 1 {
		variant = parts[1]
	}
	return icons[parts[0]+"."+variant]
}

func Providers(d Document) []Provider {
	p := append([]Provider{}, d.Providers...)
	p = append(p, builtinProviders...)
	sort.SliceStable(p, func(i, j int) bool {
		if p[i].Priority != p[j].Priority {
			return p[i].Priority > p[j].Priority
		}
		return p[i].ID < p[j].ID
	})
	return p
}

type Resolver struct {
	doc       Document
	records   []Record
	providers []Provider
	patterns  map[string]*regexp.Regexp
	contexts  map[string]int64
}

func (r *Resolver) WithDocument(d Document) *Resolver { return New(d, r.records, r.contexts) }
func New(d Document, records []Record, contexts map[string]int64) *Resolver {
	r := &Resolver{d, append([]Record{}, records...), Providers(d), map[string]*regexp.Regexp{}, contexts}
	for _, p := range r.providers {
		for _, s := range []string{p.Pattern, p.FallbackPattern} {
			if s != "" {
				r.patterns[s] = regexp.MustCompile(s)
			}
		}
	}
	sort.SliceStable(r.records, func(i, j int) bool {
		a, b := r.records[i], r.records[j]
		if a.Rule != b.Rule {
			return rank(a.Rule) < rank(b.Rule)
		}
		if len(a.Name) != len(b.Name) {
			return len(a.Name) > len(b.Name)
		}
		return a.ID < b.ID
	})
	return r
}
func rank(rule int) int {
	switch rule {
	case 0:
		return 0
	case 1:
		return 1
	case 3:
		return 2
	default:
		return 3
	}
}
func Matches(name string, rec Record) bool {
	switch rec.Rule {
	case 0:
		return name == rec.Name
	case 1:
		return strings.HasPrefix(name, rec.Name)
	case 2:
		return strings.Contains(name, rec.Name)
	case 3:
		return strings.HasSuffix(name, rec.Name)
	}
	return false
}

func (r *Resolver) provider(name string) (Provider, bool, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	matches := func(p Provider, fallback bool) bool {
		ks, pattern := p.Keywords, p.Pattern
		if fallback {
			ks, pattern = p.FallbackKeywords, p.FallbackPattern
		}
		for _, k := range ks {
			if k != "" && strings.Contains(name, strings.ToLower(k)) {
				return true
			}
		}
		return pattern != "" && r.patterns[pattern].MatchString(name)
	}
	for _, fallback := range []bool{false, true} {
		var candidates []Provider
		for _, p := range r.providers {
			if matches(p, fallback) {
				candidates = append(candidates, p)
			}
		}
		if len(candidates) > 0 {
			conflict := false
			for _, p := range candidates[1:] {
				if p.Priority == candidates[0].Priority && p.Name != candidates[0].Name {
					conflict = true
				}
			}
			return candidates[0], true, conflict
		}
	}
	return Provider{}, false, false
}

func (r *Resolver) Resolve(name string, now time.Time) Result {
	result := Result{ModelName: name, IconCandidates: []string{}, Issues: []string{}, Sources: map[string]string{}}
	profile := r.doc.Profiles[name]
	canonical := name
	seen := map[string]bool{}
	for r.doc.Profiles[canonical].Canonical != "" && !seen[canonical] {
		seen[canonical] = true
		canonical = r.doc.Profiles[canonical].Canonical
	}
	if canonical != name {
		result.Canonical = canonical
	}
	var canonicalResult *Result
	if canonical != name {
		resolved := r.Resolve(profile.Canonical, now)
		canonicalResult = &resolved
	}
	matches := []Record{}
	for _, rec := range r.records {
		if Matches(name, rec) {
			matches = append(matches, rec)
		}
	}
	var exact *Record
	for i := range matches {
		if matches[i].Rule == 0 {
			exact = &matches[i]
			break
		}
	}
	inherited := []Record{}
	if canonical != name {
		for _, rec := range r.records {
			if rec.Rule == 0 && rec.Name == canonical {
				inherited = append(inherited, rec)
			}
		}
	}
	inherited = append(inherited, matches...)
	provider, known, conflict := r.provider(canonical)
	if profile.Brand != "" && profile.Modes["brand"] != "auto" {
		for _, p := range r.providers {
			if p.ID == profile.Brand {
				provider = p
				known = true
			}
		}
	}
	if conflict {
		result.Issues = append(result.Issues, "Ambiguous brand rules")
	}
	if known {
		result.Brand = provider.Label
		result.VendorName = provider.Name
		if provider.Vendor != "" {
			result.VendorName = provider.Vendor
		}
	}
	if canonicalResult != nil {
		result.Brand, result.VendorName, result.VendorID = canonicalResult.Brand, canonicalResult.VendorName, canonicalResult.VendorID
	}
	// The entry's explicit vendor wins over a canonical entry's vendor.
	if exact != nil && exact.VendorID != 0 && profile.Modes["brand"] == "" {
		result.VendorID, result.VendorName = exact.VendorID, exact.VendorName
		if result.VendorName != provider.Vendor && result.VendorName != provider.Name {
			result.Brand = exact.VendorName
		}
		result.Sources["brand"] = "existing"
	}
	for _, rec := range inherited {
		if result.VendorID == 0 && rec.VendorID != 0 && profile.Modes["brand"] != "auto" {
			result.VendorID = rec.VendorID
			result.VendorName = rec.VendorName
			break
		}
	}
	if profile.Brand != "" && profile.Modes["brand"] != "auto" {
		result.Brand = provider.Label
		result.VendorName = provider.Name
		if provider.Vendor != "" {
			result.VendorName = provider.Vendor
		}
		result.VendorID = 0
		result.Sources["brand"] = "manual"
	}
	localBrand := profile.Modes["brand"] != "auto" && (profile.Brand != "" || (exact != nil && exact.VendorID != 0))
	if profile.Modes["brand"] == "hidden" || (canonicalResult != nil && canonicalResult.Sources["brand"] == "hidden" && !localBrand) {
		result.Brand = ""
		result.VendorName = ""
		result.VendorID = 0
		known = false
		result.Sources["brand"] = "hidden"
	}
	field := func(key, value string, get func(Record) string) string {
		mode := profile.Modes[key]
		if mode == "hidden" {
			result.Sources[key] = "hidden"
			return ""
		}
		if mode == "locked" {
			result.Sources[key] = "manual"
			return value
		}
		if mode == "" && value != "" {
			result.Sources[key] = "manual"
			return value
		}
		if mode == "" && exact != nil && get(*exact) != "" {
			result.Sources[key] = "existing"
			return get(*exact)
		}
		if canonicalResult != nil {
			v := canonicalResult.Description
			if key == "tags" {
				v = canonicalResult.Tags
			}
			if canonicalResult.Sources[key] == "hidden" {
				result.Sources[key] = "hidden"
				return ""
			}
			if v != "" {
				result.Sources[key] = "canonical"
				return v
			}
		}
		source := r.doc.Sources[canonical]
		sv := ""
		if key == "description" {
			sv = source.Description
		}
		if key == "tags" {
			sv = source.Tags
		}
		if sv != "" {
			result.Sources[key] = source.URL
			return sv
		}
		for _, rec := range inherited {
			if mode == "auto" && rec.Name == name && rec.Rule == 0 {
				continue
			}
			if key == "tags" && rec.Rule != 0 {
				continue
			}
			if v := get(rec); v != "" {
				result.Sources[key] = rec.Name
				return v
			}
		}
		return ""
	}
	result.Description = field("description", profile.Description, func(rec Record) string { return rec.Description })
	result.Tags = field("tags", profile.Tags, func(rec Record) string { return rec.Tags })
	addIcon := func(icon string) {
		icon = strings.TrimSpace(icon)
		if icon == "" {
			return
		}
		if !ValidIcon(icon, r.doc) {
			result.Issues = appendUnique(result.Issues, "Invalid icon")
			return
		}
		result.IconCandidates = appendUnique(result.IconCandidates, icon)
	}
	localIcon := profile.Modes["icon"] != "auto" && (profile.Icon != "" || (exact != nil && exact.Icon != ""))
	iconHidden := profile.Modes["icon"] == "hidden" || (canonicalResult != nil && canonicalResult.Sources["icon"] == "hidden" && !localIcon)
	if iconHidden {
		result.Sources["icon"] = "hidden"
	}
	if !iconHidden {
		if profile.Modes["icon"] == "locked" || (profile.Modes["icon"] == "" && profile.Icon != "") {
			addIcon(profile.Icon)
			result.Sources["icon"] = "manual"
		} else if profile.Modes["icon"] != "auto" && exact != nil {
			addIcon(exact.Icon)
			if exact.Icon != "" {
				result.Sources["icon"] = "existing"
			}
		}
		if profile.Modes["brand"] == "locked" {
			addIcon(provider.Icon)
		}
		if exact != nil && exact.VendorID != 0 && profile.Modes["brand"] == "" {
			addIcon(exact.VendorIcon)
		}
		if canonicalResult != nil {
			for _, icon := range canonicalResult.IconCandidates {
				addIcon(icon)
			}
		}
		addIcon(r.doc.Sources[canonical].Icon)
		for _, rec := range inherited {
			if rec.Rule == 0 && rec.Name == name {
				continue
			}
			addIcon(rec.Icon)
		}
		if known {
			addIcon(provider.Icon)
		}
		for _, rec := range inherited {
			addIcon(rec.VendorIcon)
		}
	}
	if len(result.IconCandidates) > 0 {
		result.Icon = result.IconCandidates[0]
	}
	if profile.Modes["specs"] != "hidden" {
		if profile.Modes["specs"] == "locked" || (profile.Modes["specs"] == "" && profile.Specs != nil) {
			result.Specs = profile.Specs
			result.Sources["specs"] = "manual"
		} else if old := r.contexts[name]; old > 0 && profile.Modes["specs"] == "" {
			result.ContextWindow = old
			result.Sources["specs"] = "existing"
		} else if canonicalResult != nil {
			result.Specs, result.ContextWindow = canonicalResult.Specs, canonicalResult.ContextWindow
			result.Sources["specs"] = "canonical"
			if canonicalResult.Sources["specs"] == "hidden" {
				result.Sources["specs"] = "hidden"
			}
		} else if r.doc.Profiles[canonical].Modes["specs"] != "hidden" {
			result.Specs = r.doc.Sources[canonical].Specs
			if result.Specs != nil {
				result.Sources["specs"] = r.doc.Sources[canonical].URL
			}
		}
		if result.Specs == nil && result.ContextWindow == 0 && result.Sources["specs"] != "hidden" && profile.Modes["specs"] == "" && r.contexts["default"] > 0 {
			result.ContextWindow = r.contexts["default"]
			result.Sources["specs"] = "existing-default"
		}
		if result.Specs != nil {
			result.ContextWindow = result.Specs.Context
			if d, e := time.Parse("2006-01-02", result.Specs.CheckedAt); e == nil && now.Sub(d) > 180*24*time.Hour {
				result.Issues = append(result.Issues, "Specifications need review")
			}
		}
	} else {
		result.Sources["specs"] = "hidden"
	}
	if result.Brand == "" && result.VendorName == "" && result.Sources["brand"] != "hidden" {
		result.Issues = append(result.Issues, "Unknown brand")
	}
	if result.Description == "" && result.Sources["description"] != "hidden" {
		result.Issues = append(result.Issues, "Missing description")
	}
	if len(result.IconCandidates) == 0 && !iconHidden {
		result.Issues = append(result.Issues, "Missing icon")
	}
	if result.Specs == nil && result.Sources["specs"] != "hidden" {
		result.Issues = append(result.Issues, "Specifications need review")
	}
	return result
}
func appendUnique(values []string, s string) []string {
	for _, v := range values {
		if v == s {
			return values
		}
	}
	return append(values, s)
}
