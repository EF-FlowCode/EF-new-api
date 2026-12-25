package controller

import (
	"strconv"

	"eflow.local/new-api/common"
	"eflow.local/new-api/dto"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"

	"github.com/gin-gonic/gin"
)

// eflow: protocol probing.

type probeChannelProtocolsRequest struct {
	Model string `json:"model"`
}

// ProbeChannelProtocols runs the protocol probe and stores the result for the
// routing editor, which recommends a preset from it. It never changes routing.
func ProbeChannelProtocols(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var req probeChannelProtocolsRequest
	if c.Request.ContentLength > 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	channel, err := model.GetChannelById(id, true)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := service.ProbeChannelProtocols(c.Request.Context(), channel, req.Model)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateChannelOtherSettings(id, func(settings *dto.ChannelOtherSettings) {
		settings.UpstreamProtocolProbe = result
		// eflow: a stored routing table keeps the probe at its top level,
		// where the routing editor reads it to recommend a preset.
		if settings.ChannelRouting.Usable() {
			settings.ChannelRouting.Probe = result
		}
	}); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, result)
}
