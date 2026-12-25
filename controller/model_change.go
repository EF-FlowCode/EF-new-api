package controller

import (
	"net/http"
	"strconv"
	"strings"

	"eflow.local/new-api/common"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
)

// Kind is bound by the route, so metadata readers cannot request price history.
func ModelChanges(kind string) gin.HandlerFunc {
	return func(c *gin.Context) {
		before, err := strconv.ParseInt(c.DefaultQuery("before", "0"), 10, 64)
		name := strings.TrimSpace(c.Query("name"))
		if err != nil || before < 0 || len(name) > 1024 {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
			return
		}
		rows, err := model.ListModelChanges(kind, before, name)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		common.ApiSuccess(c, rows)
	}
}

func RestoreModelChanges(kind string, apply bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var request struct {
			IDs       []int64 `json:"ids"`
			Confirmed bool    `json:"confirmed"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
		if err := c.ShouldBindJSON(&request); err != nil || len(request.IDs) == 0 || len(request.IDs) > 50 || (apply && !request.Confirmed) {
			common.ApiErrorStatus(c, http.StatusBadRequest, common.NewMessage("Invalid parameters"))
			return
		}
		plan, err := model.RestoreModelChanges(kind, c.GetInt("id"), request.IDs, apply)
		if err != nil {
			writeOptionSaveError(c, err)
			return
		}
		common.ApiSuccess(c, plan)
	}
}
