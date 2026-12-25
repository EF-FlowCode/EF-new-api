package controller

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
)

// A signed receipt is issued only for a successful test of the exact candidate.
type sub2Request struct {
	Action      string               `json:"action"`
	Version     string               `json:"version"`
	Restore     int                  `json:"restore"`
	Routing     *dto.ChannelRouting  `json:"routing"`
	Path        string               `json:"path"`
	Models      map[string]string    `json:"models"`
	Proofs      map[string]sub2Proof `json:"proofs"`
	Conversions []string             `json:"conversions"`
	Confirm     bool                 `json:"confirm"`
}
type sub2Proof struct {
	Expires   int64  `json:"expires"`
	Signature string `json:"signature"`
}

var sub2Endpoints = map[string]constant.EndpointType{
	dto.SubChat: constant.EndpointTypeOpenAI, dto.SubMessages: constant.EndpointTypeAnthropic,
	dto.SubResponses: constant.EndpointTypeOpenAIResponse, dto.SubCompact: constant.EndpointTypeOpenAIResponseCompact,
	dto.SubGemini: constant.EndpointTypeGemini,
}

func sub2Sign(actor int, version string, r *dto.ChannelRouting, path, name string, expires int64) string {
	raw, _ := common.Marshal([]any{"sub2-test", actor, version, r, path, name, expires})
	return common.GenerateHMAC(string(raw))
}

func sub2Candidate(ch *model.Channel, req sub2Request) (*dto.ChannelRouting, error) {
	if ch.Type != constant.ChannelTypeSub2API {
		return model.Sub2MigrationRoutes(ch)
	}
	current, _ := ch.GetChannelRouting()
	if req.Routing == nil {
		return current, nil
	}
	r := req.Routing
	r.ConfirmedAt, r.ConfirmedBy, r.Probe = 0, 0, nil
	return r, dto.ValidateSub2API(r)
}

func sub2Ready(req sub2Request, actor int, r *dto.ChannelRouting) bool {
	if !req.Confirm {
		return false
	}
	for _, route := range r.Routes {
		p := route.IncomingPath
		if p == dto.AdvancedCustomModelListPath {
			continue
		}
		if !route.SupportsPassThroughBody() && !slices.Contains(req.Conversions, p) {
			return false
		}
		proof := req.Proofs[p]
		if proof.Expires <= time.Now().Unix() || proof.Signature != sub2Sign(actor, req.Version, r, p, req.Models[p], proof.Expires) {
			return false
		}
	}
	return true
}

// The restore preview only needs the paths and conversion choices. Never
// send probe errors, auth values or arbitrary stored settings to the browser.
func sub2RoutePreview(raw string) string {
	var r dto.ChannelRouting
	if raw == "" || common.UnmarshalJsonStr(raw, &r) != nil || !r.Usable() {
		return ""
	}
	for i := range r.Routes {
		r.Routes[i].Auth = nil
	}
	r.Probe = nil
	data, _ := common.Marshal(r)
	return string(data)
}

func Sub2APIChannel(c *gin.Context) {
	if !accessTokenGrants(c, channelSensitiveWriteScope) {
		denyChannelSensitiveWrite(c)
		return
	}
	id, err := strconv.Atoi(c.Param("id"))
	var req sub2Request
	fail := func(code string) { c.JSON(http.StatusOK, gin.H{"success": false, "message": code}) }
	if err != nil || id <= 0 || c.ShouldBindJSON(&req) != nil {
		fail("request")
		return
	}
	ch, err := model.GetChannelById(id, true)
	if err != nil {
		fail("channel")
		return
	}
	actor := c.GetInt("id")
	version := model.Sub2Version(*ch)
	if req.Action != "preview" && req.Version != version {
		fail("stale")
		return
	}
	if req.Action == "restore" {
		if !req.Confirm || req.Restore <= 0 || model.ApplySub2Change(id, actor, version, nil, req.Restore) != nil {
			fail("stale")
			return
		}
	} else {
		r, e := sub2Candidate(ch, req)
		if e != nil {
			fail(e.Error())
			return
		}
		switch req.Action {
		case "preview":
			data := gin.H{"version": version, "routing": r}
			if ch.Type == constant.ChannelTypeSub2API {
				row, err := model.LastSub2Change(id)
				if err != nil {
					fail("snapshot")
					return
				}
				if row.ID > 0 {
					data["snapshot"] = gin.H{"id": row.ID, "type": row.FromType, "actor": row.Actor, "time": row.ChangedAt, "available": row.Version == version, "before": sub2RoutePreview(row.Before)}
				}
			}
			c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
			return
		case "test":
			name := req.Models[req.Path]
			endpoint, ok := sub2Endpoints[req.Path]
			if !ok || !slices.Contains(ch.GetModels(), name) || !slices.ContainsFunc(r.Routes, func(route dto.ChannelRoute) bool { return route.IncomingPath == req.Path }) {
				fail("model")
				return
			}
			user, err := resolveChannelTestUserID(c)
			if err != nil {
				fail("user")
				return
			}
			ch.Type = constant.ChannelTypeSub2API
			ch.OtherSettings, err = dto.SetChannelRoutingJSON(ch.OtherSettings, r)
			if err != nil {
				fail("settings")
				return
			}
			result := testChannel(ch, user, name, string(endpoint), false)
			if result.localErr != nil || result.newAPIError != nil {
				fail("test")
				return
			}
			expires := time.Now().Add(15 * time.Minute).Unix()
			c.JSON(http.StatusOK, gin.H{"success": true, "data": sub2Proof{expires, sub2Sign(actor, version, r, req.Path, name, expires)}})
			return
		case "apply":
			if !sub2Ready(req, actor, r) {
				fail("test")
				return
			}
			if err := model.ApplySub2Change(id, actor, version, r, 0); err != nil {
				fail("stale")
				return
			}
		default:
			fail("action")
			return
		}
	}
	model.InitChannelCache()
	recordManageAudit(c, "channel.sub2api."+req.Action, map[string]any{"id": id, "from_type": ch.Type, "snapshot": req.Restore})
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func validateSub2Save(ch, origin *model.Channel) error {
	if origin != nil && ch.Type != 0 && ch.Type != origin.Type && (origin.Type == constant.ChannelTypeSub2API || ch.Type == constant.ChannelTypeSub2API) {
		return errors.New("Sub2API migration required")
	}
	if origin != nil && origin.Type != constant.ChannelTypeSub2API || origin == nil && ch.Type != constant.ChannelTypeSub2API {
		return nil
	}
	if (origin == nil || ch.BaseURL != nil) && !model.Sub2AddressOK(ch) {
		return errors.New("Sub2API base_url")
	}
	if ch.OtherSettings == "" && origin != nil {
		return nil
	}
	var settings dto.ChannelOtherSettings
	if ch.OtherSettings != "" && common.UnmarshalJsonStr(ch.OtherSettings, &settings) != nil {
		return errors.New("settings")
	}
	if settings.ChannelRouting != nil && !settings.ChannelRouting.Usable() {
		return errors.New("channel_routing")
	}
	next, _ := dto.ResolveChannelRouting(constant.ChannelTypeSub2API, &settings)
	if err := dto.ValidateSub2API(next); err != nil {
		return err
	}
	if origin != nil {
		current, _ := origin.GetChannelRouting()
		if !current.SameRoutes(next) {
			return errors.New("Sub2API protocol test required")
		}
	} else {
		for _, route := range next.Routes {
			if route.IncomingPath == dto.SubGemini || !route.SupportsPassThroughBody() {
				return errors.New("Sub2API protocol test required")
			}
		}
	}
	return nil
}
