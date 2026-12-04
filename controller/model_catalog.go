package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/modelcatalog"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
)

// Fetch only the existing configured metadata feed, never an arbitrary URL
// submitted by a browser. Source candidates are stored separately from edits.
func PreviewModelCatalogSource(c *gin.Context) {
	resolver, d, err := model.LoadCatalogResolver()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	sourceURL, _ := getUpstreamURLs(c.Query("locale"))
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	var upstream upstreamEnvelope[upstreamModel]
	if err = fetchJSON(ctx, sourceURL, &upstream); err != nil {
		common.ApiError(c, err)
		return
	}
	names := model.GetEnabledModels()
	wanted := map[string]bool{}
	for _, name := range names {
		r := resolver.Resolve(name, time.Now())
		wanted[name] = true
		if r.Canonical != "" {
			wanted[r.Canonical] = true
		}
	}
	date := time.Now().UTC().Format("2006-01-02")
	for _, m := range upstream.Data {
		if !wanted[m.ModelName] || m.NameRule != 0 {
			continue
		}
		d.Sources[m.ModelName] = modelcatalog.SourceRecord{Description: m.Description, Tags: m.Tags, Icon: m.Icon, Specs: d.Sources[m.ModelName].Specs, URL: sourceURL, CheckedAt: date}
	}
	common.ApiSuccess(c, gin.H{"document": d, "source_url": sourceURL})
}

func GetModelCatalog(c *gin.Context) {
	raw := model.ModelCatalogRaw()
	d, err := modelcatalog.Parse(raw)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"document": d, "revision": model.CatalogRevision(raw), "providers": modelcatalog.Providers(d)})
}

func UpdateModelCatalog(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, modelcatalog.MaxDocumentBytes+4096)
	var req struct {
		Document modelcatalog.Document `json:"document"`
		Revision string                `json:"revision"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := modelcatalog.Validate(req.Document); err != nil {
		common.ApiError(c, err)
		return
	}
	b, err := json.Marshal(req.Document)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	err = model.UpdateOptionValidated(model.ModelCatalogOption, string(b), func(current map[string]string) error {
		if model.CatalogRevision(current[model.ModelCatalogOption]) != req.Revision {
			return fmt.Errorf("Catalog changed; reload before saving")
		}
		return nil
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"revision": model.CatalogRevision(string(b))})
}

func resolveCatalog(c *gin.Context, full bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
	var req struct {
		Models []string `json:"models"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if len(req.Models) > 500 {
		common.ApiErrorMsg(c, "At most 500 models per request")
		return
	}
	resolver, _, err := model.LoadCatalogResolver()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result := map[string]any{}
	now := time.Now()
	for _, name := range req.Models {
		if len(name) > 256 {
			common.ApiErrorMsg(c, "Model name is too long")
			return
		}
		r := resolver.Resolve(name, now)
		if full {
			result[name] = r
		} else {
			result[name] = gin.H{"model_name": name, "brand": r.Brand, "vendor_name": r.VendorName, "icon": r.Icon, "icon_candidates": r.IconCandidates}
		}
	}
	common.ApiSuccess(c, result)
}
func ResolveModelCatalog(c *gin.Context) { resolveCatalog(c, false) }
func PreviewModelCatalog(c *gin.Context) { resolveCatalog(c, true) }

func AuditModelCatalog(c *gin.Context) {
	resolver, d, err := model.LoadCatalogResolver()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	names := model.GetEnabledModels()
	sort.Strings(names)
	rows := make([]modelcatalog.Result, 0, len(names))
	now := time.Now()
	for _, name := range names {
		rows = append(rows, resolver.Resolve(name, now))
	}
	common.ApiSuccess(c, gin.H{"models": rows, "providers": modelcatalog.Providers(d), "checked_at": now.UTC().Format(time.RFC3339)})
}

func GetModelCatalogAsset(c *gin.Context) {
	d, err := model.GetModelCatalog()
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	data, ok := d.Assets[c.Param("id")]
	if !ok {
		c.Status(http.StatusNotFound)
		return
	}
	b, mime, hash, err := modelcatalog.DecodeAsset(data)
	if err != nil || hash != c.Param("id") {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, mime, b)
}

// Proposed source metadata is resolved in memory; it never changes live values.
func PreviewModelCatalogDocument(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, modelcatalog.MaxDocumentBytes+4096)
	var req struct {
		Document modelcatalog.Document `json:"document"`
		Models   []string              `json:"models"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiError(c, err)
		return
	}
	if err := modelcatalog.Validate(req.Document); err != nil {
		common.ApiError(c, err)
		return
	}
	if len(req.Models) > 500 {
		common.ApiErrorMsg(c, "At most 500 models per request")
		return
	}
	current, _, err := model.LoadCatalogResolver()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	candidate := current.WithDocument(req.Document)
	rows := map[string]any{}
	now := time.Now()
	for _, name := range req.Models {
		if len(name) > 256 {
			common.ApiErrorMsg(c, "Model name is too long")
			return
		}
		rows[name] = gin.H{"before": current.Resolve(name, now), "after": candidate.Resolve(name, now)}
	}
	common.ApiSuccess(c, rows)
}
