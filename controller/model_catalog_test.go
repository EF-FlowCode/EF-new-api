package controller

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/internal/modelcatalog"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
)

func TestCatalogAssetHTTPAndInvalidWrites(t *testing.T) {
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewNRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	data := "data:image/png;base64," + base64.StdEncoding.EncodeToString(imageBytes.Bytes())
	_, _, id, err := modelcatalog.DecodeAsset(data)
	if err != nil {
		t.Fatal(err)
	}
	document := modelcatalog.Empty()
	document.Assets[id] = data
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	common.OptionMapRWMutex.Lock()
	old, existed := common.OptionMap[model.ModelCatalogOption]
	if common.OptionMap == nil {
		common.OptionMap = map[string]string{}
	}
	common.OptionMap[model.ModelCatalogOption] = string(raw)
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if existed {
			common.OptionMap[model.ModelCatalogOption] = old
		} else {
			delete(common.OptionMap, model.ModelCatalogOption)
		}
	})
	router := gin.New()
	router.GET("/assets/:id", GetModelCatalogAsset)
	router.PUT("/catalog", UpdateModelCatalog)
	router.POST("/preview", PreviewModelCatalogDocument)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/assets/"+id, nil))
	if response.Code != 200 || response.Header().Get("Content-Type") != "image/png" || response.Header().Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(response.Body.Bytes(), imageBytes.Bytes()) {
		t.Fatalf("asset response: %d %v", response.Code, response.Header())
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/assets/unknown", nil))
	if response.Code != 404 {
		t.Fatal(response.Code)
	}
	for _, path := range []string{"/catalog", "/preview"} {
		method := http.MethodPut
		if path == "/preview" {
			method = http.MethodPost
		}
		response = httptest.NewRecorder()
		request := httptest.NewRequest(method, path, strings.NewReader(`{"document":{"version":2}}`))
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(response, request)
		var envelope struct {
			Success bool
			Message string
		}
		if err = json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		if envelope.Success || !strings.Contains(envelope.Message, "unsupported catalog version") {
			t.Fatal(response.Body.String())
		}
	}
	if model.ModelCatalogRaw() != string(raw) {
		t.Fatal("invalid request changed saved catalog")
	}
}
