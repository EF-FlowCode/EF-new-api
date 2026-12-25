package controller

import (
	"errors"
	"strings"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/constant"
	"eflow.local/new-api/model"
	"github.com/gin-gonic/gin"
)

type Setup struct {
	Status   bool `json:"status"`
	RootInit bool `json:"root_init"`
}

type SetupRequest struct {
	Username           string `json:"username"`
	Password           string `json:"password"`
	ConfirmPassword    string `json:"confirmPassword"`
	SelfUseModeEnabled bool   `json:"SelfUseModeEnabled"`
	DemoSiteEnabled    bool   `json:"DemoSiteEnabled"`
}

func GetSetup(c *gin.Context) {
	setupComplete := constant.IsSetupComplete()
	setup := Setup{
		Status: setupComplete,
	}
	if setupComplete {
		c.JSON(200, gin.H{
			"success": true,
			"data":    setup,
		})
		return
	}
	setup.RootInit = model.RootUserExists()
	c.JSON(200, gin.H{
		"success": true,
		"data":    setup,
	})
}

func PostSetup(c *gin.Context) {
	// Check if root user already exists
	rootExists := model.RootUserExists()
	var rootUser *model.User

	var req SetupRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	// If root doesn't exist, validate and create admin account
	if !rootExists {
		req.Username = strings.TrimSpace(req.Username)
		if req.Username == "" {
			common.ApiErrorT(c, "Username cannot be empty")
			return
		}
		if req.Password != req.ConfirmPassword {
			common.ApiErrorT(c, "Passwords do not match")
			return
		}
		rootCandidate := model.User{
			Username: req.Username,
			Password: req.Password,
		}
		if err := common.Validate.Struct(&rootCandidate); err != nil {
			common.ApiErrorT(c, "The administrator account does not meet the requirements: {{error}}", map[string]any{"error": err.Error()})
			return
		}

		// Prepare the root user; persistence happens with all setup state below.
		hashedPassword, err := common.Password2Hash(req.Password)
		if err != nil {
			common.ApiErrorT(c, "System error: {{error}}", map[string]any{"error": err.Error()})
			return
		}
		rootUser = &model.User{
			Username:    req.Username,
			Password:    hashedPassword,
			Role:        common.RoleRootUser,
			Status:      common.UserStatusEnabled,
			DisplayName: "Root User",
			AccessToken: nil,
			Quota:       100000000,
		}
	}

	setup := model.Setup{
		ID:            1,
		Version:       common.Version,
		InitializedAt: time.Now().Unix(),
	}
	err = model.InitializeSystem(rootUser, req.SelfUseModeEnabled, req.DemoSiteEnabled, setup)
	if err != nil {
		if errors.Is(err, model.ErrSetupAlreadyCompleted) {
			common.ApiErrorT(c, "The system is already initialized")
			return
		}
		common.ApiErrorT(c, "Failed to initialize the system: {{error}}", map[string]any{"error": err.Error()})
		return
	}

	common.ApiSuccessT(c, "System initialized successfully", nil)
}
