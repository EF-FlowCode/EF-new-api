package controller

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/middleware"
	"eflow.local/new-api/model"
	"eflow.local/new-api/service"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
)

// eflow: 登录待 2FA 状态 5 分钟过期，过期需重新登录。连续输错由 TwoFA 自身的失败计数锁定。
const (
	pending2FAUsernameSessionKey  = "pending_username"
	pending2FAUserIDSessionKey    = "pending_user_id"
	pending2FAStartedAtSessionKey = "pending_2fa_at"
	// pending2FALoginMethodSessionKey 记住进入待验证前的登录方式，完成后写入登录审计。
	pending2FALoginMethodSessionKey = "pending_login_method"
	pending2FAMaxAge                = 5 * time.Minute
)

func clearPending2FA(session sessions.Session) {
	session.Delete(pending2FAUsernameSessionKey)
	session.Delete(pending2FAUserIDSessionKey)
	session.Delete(pending2FAStartedAtSessionKey)
	session.Delete(pending2FALoginMethodSessionKey)
	session.Delete(pendingLoginFlowTokenSessionKey)
	session.Delete(loginPasskeyFlowKey)
}

// Setup2FARequest 设置2FA请求结构
type Setup2FARequest struct {
	Code string `json:"code" binding:"required"`
}

// Verify2FARequest 验证2FA请求结构
type Verify2FARequest struct {
	Code string `json:"code" binding:"required"`
}

// Setup2FAResponse 设置2FA响应结构
type Setup2FAResponse struct {
	Secret      string   `json:"secret"`
	QRCodeData  string   `json:"qr_code_data"`
	BackupCodes []string `json:"backup_codes"`
}

// twoFASetupAuthorizationKey keeps the consumed 2fa.setup proof between
// setup and enable, so enabling belongs to the same verified flow.
const twoFASetupAuthorizationKey = "twofa_setup_authorization"

// Setup2FA 初始化2FA设置。需要 2fa.setup 一次性验证凭证。
func Setup2FA(c *gin.Context) {
	userId := c.GetInt("id")
	authorization := middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: service.VerificationScopeTwoFASetup})
	if authorization == nil {
		return
	}

	// 检查用户是否已经启用2FA
	existing, err := model.GetTwoFAByUserId(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if existing != nil && existing.IsEnabled {
		common.ApiErrorT(c, "Two-factor authentication is already enabled. Disable it before setting it up again")
		return
	}

	// 如果存在已禁用的2FA记录，先删除它
	if existing != nil && !existing.IsEnabled {
		if err := existing.Delete(); err != nil {
			common.ApiError(c, err)
			return
		}
	}

	// 获取用户信息
	user, err := model.GetUserById(userId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	// 生成TOTP密钥
	key, err := common.GenerateTOTPSecret(user.Username)
	if err != nil {
		common.ApiErrorT(c, "Failed to generate the two-factor secret")
		common.SysLog(common.LogText("failed to generate the TOTP secret: %s", err.Error()))
		return
	}

	// 生成备用码
	backupCodes, err := common.GenerateBackupCodes()
	if err != nil {
		common.ApiErrorT(c, "Failed to regenerate backup codes")
		common.SysLog(common.LogText("failed to generate backup codes: %s", err.Error()))
		return
	}

	// 生成二维码数据
	qrCodeData := common.GenerateQRCodeData(key.Secret(), user.Username)

	// 创建2FA记录（暂未启用）
	twoFA := &model.TwoFA{
		UserId:    userId,
		Secret:    key.Secret(),
		IsEnabled: false,
	}

	if err := twoFA.Create(); err != nil {
		common.ApiError(c, err)
		return
	}

	// 创建备用码记录
	if err := model.CreateBackupCodes(userId, backupCodes); err != nil {
		common.ApiErrorT(c, "Failed to save backup codes")
		common.SysLog(common.LogText("failed to save backup codes: %s", err.Error()))
		return
	}

	encodedAuthorization, err := common.Marshal(authorization)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	session := sessions.Default(c)
	session.Set(twoFASetupAuthorizationKey, string(encodedAuthorization))
	if err := session.Save(); err != nil {
		common.ApiError(c, err)
		return
	}

	// 记录操作日志
	model.RecordLog(userId, model.LogTypeSystem, "开始设置两步验证", common.NewMessage("Started two-factor authentication setup"))
	recordUserSecurityAudit(c, userId, "user.2fa_setup", nil)

	common.ApiSuccessT(c, "Two-factor setup started. Scan the QR code with your authenticator app and enter the code to finish", Setup2FAResponse{
		Secret:      key.Secret(),
		QRCodeData:  qrCodeData,
		BackupCodes: backupCodes,
	})
}

// Enable2FA 启用2FA
func Enable2FA(c *gin.Context) {
	var req Setup2FARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}

	userId := c.GetInt("id")

	// 获取2FA记录
	twoFA, err := model.GetTwoFAByUserId(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if twoFA == nil {
		common.ApiErrorT(c, "Complete the two-factor setup first")
		return
	}
	if twoFA.IsEnabled {
		common.ApiErrorT(c, "Two-factor authentication is already enabled.")
		return
	}
	if !validateTwoFASetupAuthorization(c) {
		return
	}

	cleanCode, err := common.ValidateNumericCode(req.Code)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	// 启用2FA，同时消费该验证码
	enabled, err := twoFA.EnableWithTOTP(cleanCode)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !enabled {
		common.ApiErrorT(c, "Verification code or backup code is incorrect, please try again")
		return
	}

	clearTwoFASetupAuthorization(c)
	// 记录操作日志
	model.RecordLog(userId, model.LogTypeSystem, "成功启用两步验证", common.NewMessage("Two-factor authentication enabled"))
	// A new sign-in factor signs out the account's other browser sessions.
	revokeUserSessions(c, userId, true)
	recordUserSecurityAudit(c, userId, "user.2fa_enable", nil)
	notifySecurityChange(c, userId, securityEvent{key: i18n.MsgEmailSecurityTwoFactorEnabled})

	common.ApiSuccessT(c, "Two-factor authentication enabled", nil)
}

// Disable2FA 禁用2FA。需要 2fa.disable 一次性验证凭证。
func Disable2FA(c *gin.Context) {
	userId := c.GetInt("id")

	// 获取2FA记录
	twoFA, err := model.GetTwoFAByUserId(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if twoFA == nil || !twoFA.IsEnabled {
		common.ApiErrorT(c, "Two-factor authentication is not enabled.")
		return
	}
	if middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: service.VerificationScopeTwoFADisable}) == nil {
		return
	}

	// 禁用2FA
	if err := model.DisableTwoFA(userId); err != nil {
		common.ApiError(c, err)
		return
	}

	// 记录操作日志
	model.RecordLog(userId, model.LogTypeSystem, "禁用两步验证", common.NewMessage("Two-factor authentication disabled"))
	revokeUserSessions(c, userId, true)
	recordUserSecurityAudit(c, userId, "user.2fa_disable_self", nil)
	notifySecurityChange(c, userId, securityEvent{key: i18n.MsgEmailSecurityTwoFactorDisabled})

	common.ApiSuccessT(c, "Two-factor authentication disabled", nil)
}

// Get2FAStatus 获取用户2FA状态
func Get2FAStatus(c *gin.Context) {
	userId := c.GetInt("id")

	twoFA, err := model.GetTwoFAByUserId(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	status := map[string]any{
		"enabled": false,
		"locked":  false,
	}

	if twoFA != nil {
		status["enabled"] = twoFA.IsEnabled
		status["locked"] = twoFA.IsLocked()
		if twoFA.IsEnabled {
			// 获取剩余备用码数量
			backupCount, err := model.GetUnusedBackupCodeCount(userId)
			if err != nil {
				common.SysLog(common.LogText("failed to count backup codes: %s", err.Error()))
			} else {
				status["backup_codes_remaining"] = backupCount
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    status,
	})
}

// RegenerateBackupCodes 重新生成备用码。需要 2fa.backup_codes.regenerate 一次性验证凭证
// （两步验证码方式只接受 TOTP，不接受即将作废的备用码）。
func RegenerateBackupCodes(c *gin.Context) {
	userId := c.GetInt("id")

	// 获取2FA记录
	twoFA, err := model.GetTwoFAByUserId(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if twoFA == nil || !twoFA.IsEnabled {
		common.ApiErrorT(c, "Two-factor authentication is not enabled.")
		return
	}
	if middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: service.VerificationScopeTwoFABackupCodes}) == nil {
		return
	}

	// 生成新的备用码
	backupCodes, err := common.GenerateBackupCodes()
	if err != nil {
		common.ApiErrorT(c, "Failed to regenerate backup codes")
		common.SysLog(common.LogText("failed to generate backup codes: %s", err.Error()))
		return
	}

	// 保存新的备用码
	if err := model.CreateBackupCodes(userId, backupCodes); err != nil {
		common.ApiErrorT(c, "Failed to save backup codes")
		common.SysLog(common.LogText("failed to save backup codes: %s", err.Error()))
		return
	}

	// 记录操作日志
	model.RecordLog(userId, model.LogTypeSystem, "重新生成两步验证备用码", common.NewMessage("Regenerated two-factor backup codes"))
	recordUserSecurityAudit(c, userId, "user.2fa_backup_codes", nil)

	common.ApiSuccessT(c, "Backup codes regenerated successfully", map[string]any{
		"backup_codes": backupCodes,
	})
}

// Verify2FALogin 登录时验证2FA。eflow: 保留为 /api/user/login/verify 的 TOTP 别名，
// 只校验本会话中的待验证登录（不需要 flow_token），供旧前端标签页使用。
func Verify2FALogin(c *gin.Context) {
	var req Verify2FARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	verifyLoginTwoFactor(c, "", req.Code)
}

// Admin2FAStats 管理员获取2FA统计信息
func Admin2FAStats(c *gin.Context) {
	stats, err := model.GetTwoFAStats()
	if err != nil {
		common.ApiError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    stats,
	})
}

// AdminDisable2FA 管理员强制禁用用户2FA
func AdminDisable2FA(c *gin.Context) {
	userIdStr := c.Param("id")
	userId, err := strconv.Atoi(userIdStr)
	if err != nil {
		common.ApiErrorT(c, "Invalid user ID")
		return
	}

	// 检查目标用户权限
	targetUser, err := model.GetUserById(userId, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	myRole := c.GetInt("role")
	if !canManageTargetRole(myRole, targetUser.Role) {
		common.ApiErrorT(c, "No permission to change the 2FA settings of users at the same or higher level")
		return
	}

	if requireAdminUserProof(c, service.VerificationScopeAdminUserTwoFADisable, service.AdminUserContext{UserID: userId}) == nil {
		return
	}
	wasEnabled, _ := model.IsTwoFAEnabled(userId)

	// 禁用2FA
	if err := model.DisableTwoFA(userId); err != nil {
		if errors.Is(err, model.ErrTwoFANotEnabled) {
			common.ApiErrorT(c, "Two-factor authentication is not enabled.")
			return
		}
		common.ApiError(c, err)
		return
	}

	// 记录操作日志：管理员身份通过 admin_info 传递，避免在非管理员可见的日志内容中泄露。
	adminId := c.GetInt("id")
	adminName := c.GetString("username")
	adminInfo := map[string]any{
		"admin_id":       adminId,
		"admin_username": adminName,
	}
	model.RecordLogWithAdminInfo(userId, model.LogTypeManage,
		"管理员强制禁用了用户的两步验证", adminInfo,
		common.NewMessage("Administrator force-disabled the user's two-factor authentication"))

	if wasEnabled {
		sendSecurityNotice(c, targetUser, targetUser.Email, securityEvent{key: i18n.MsgEmailSecurityTwoFactorDisabled})
	}
	common.ApiSuccessT(c, "Two-factor authentication reset", nil)
}

// validateTwoFASetupAuthorization checks that enabling 2FA continues the setup
// flow whose 2fa.setup proof was consumed by Setup2FA in this session.
func validateTwoFASetupAuthorization(c *gin.Context) bool {
	identity, ok := middleware.GetStepUpIdentity(c)
	raw, _ := sessions.Default(c).Get(twoFASetupAuthorizationKey).(string)
	var authorization service.StepUpAuthorization
	if !ok || raw == "" || common.Unmarshal([]byte(raw), &authorization) != nil {
		writeSecurityStatusError(c, http.StatusOK, "TWOFA_SETUP_INVALID", "Two-factor setup has expired. Start the setup again.")
		return false
	}
	if err := service.ValidateFlowAuthorization(identity, middleware.GetStepUpContext(c), service.VerificationOperation{Scope: service.VerificationScopeTwoFASetup}, &authorization); err != nil {
		writeSecurityOperationError(c, err)
		return false
	}
	return true
}

func clearTwoFASetupAuthorization(c *gin.Context) {
	session := sessions.Default(c)
	session.Delete(twoFASetupAuthorizationKey)
	_ = session.Save()
}
