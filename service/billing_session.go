package service

import (
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"eflow.local/new-api/common"
	"eflow.local/new-api/i18n"
	"eflow.local/new-api/logger"
	"eflow.local/new-api/model"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
)

// BillingSession 封装单次请求的钱包预扣费、结算和退款生命周期。
type BillingSession struct {
	relayInfo        *relaycommon.RelayInfo
	preConsumedQuota int
	walletConsumed   int
	tokenConsumed    int
	trusted          bool
	settled          bool
	settledQuota     int
	refunded         bool
	// bestEffortTarget is the highest reservation target already attempted
	// above the required amount, so that a retry does not attempt it again.
	bestEffortTarget int
	// lang is the language the request stated ("" when none), for errors
	// built outside the request handler such as Reserve.
	lang string
	mu   sync.Mutex
}

func (s *BillingSession) Settle(actualQuota int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settled {
		return nil
	}
	delta := actualQuota - s.preConsumedQuota
	if delta != 0 {
		tokenID := s.relayInfo.TokenId
		if s.relayInfo.IsPlayground {
			tokenID = 0
		}
		if err := model.AdjustBillingQuotaAtomic(model.BillingQuotaAdjustment{
			UserID:   s.relayInfo.UserId,
			TokenID:  tokenID,
			TokenKey: s.relayInfo.TokenKey,
			Delta:    delta,
		}); err != nil {
			return err
		}
	}
	s.settledQuota = actualQuota
	s.settled = true
	return nil
}

func (s *BillingSession) Compensate(c *gin.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refunded {
		return nil
	}
	if !s.settled {
		return fmt.Errorf("billing session is not settled")
	}
	tokenID := s.relayInfo.TokenId
	tokenAmount := s.settledQuota
	if s.relayInfo.IsPlayground {
		tokenID = 0
		tokenAmount = 0
	}
	if err := refundWithRetry(model.BillingQuotaRefund{
		UserID:        s.relayInfo.UserId,
		TokenID:       tokenID,
		TokenKey:      s.relayInfo.TokenKey,
		FundingAmount: s.settledQuota,
		TokenAmount:   tokenAmount,
	}, "task insert compensation"); err != nil {
		return err
	}
	s.refunded = true
	logger.LogInfo(c, fmt.Sprintf("用户 %d 的任务记录落库失败，已冲正结算额度 %s", s.relayInfo.UserId, logger.FormatQuota(s.settledQuota)))
	return nil
}

func (s *BillingSession) Refund(c *gin.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settled || s.refunded || !s.needsRefundLocked() {
		return
	}
	logger.LogInfo(c, fmt.Sprintf("用户 %d 请求失败, 返还预扣费（token_quota=%s）",
		s.relayInfo.UserId, logger.FormatQuota(s.tokenConsumed)))
	tokenID := s.relayInfo.TokenId
	tokenAmount := s.tokenConsumed
	if s.relayInfo.IsPlayground {
		tokenID = 0
		tokenAmount = 0
	}
	if err := refundWithRetry(model.BillingQuotaRefund{
		UserID:        s.relayInfo.UserId,
		TokenID:       tokenID,
		TokenKey:      s.relayInfo.TokenKey,
		FundingAmount: s.walletConsumed,
		TokenAmount:   tokenAmount,
	}, "pre-consume refund"); err != nil {
		return
	}
	s.refunded = true
}

func (s *BillingSession) NeedsRefund() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.needsRefundLocked()
}

func (s *BillingSession) needsRefundLocked() bool {
	return !s.settled && !s.refunded && (s.walletConsumed > 0 || s.tokenConsumed > 0)
}

func (s *BillingSession) GetPreConsumedQuota() int {
	return s.preConsumedQuota
}

func (s *BillingSession) Reserve(targetQuota int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settled || s.refunded || s.trusted || targetQuota <= s.preConsumedQuota {
		return nil
	}
	delta := targetQuota - s.preConsumedQuota
	// Same floor-checked primitives as preConsume: an extra reservation must
	// never push the wallet or token below zero.
	if err := s.reserveToken(delta); err != nil {
		return err
	}
	reserved, err := model.TryReserveUserQuota(s.relayInfo.UserId, delta)
	if err != nil || !reserved {
		if !s.relayInfo.IsPlayground {
			if rollbackErr := model.IncreaseTokenQuota(s.relayInfo.TokenId, s.relayInfo.TokenKey, delta); rollbackErr != nil {
				common.SysLog("error rolling back token quota reserve: " + rollbackErr.Error())
			}
		}
		if err == nil {
			return types.NewErrorWithStatusCode(
				errors.New(i18n.Translate(s.lang, i18n.MsgQuotaReserveInsufficient, map[string]any{"Required": logger.FormatQuota(delta)})),
				types.ErrorCodeInsufficientUserQuota, http.StatusForbidden,
				types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
		}
		return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
	}
	s.walletConsumed += delta
	s.preConsumedQuota += delta
	s.tokenConsumed += delta
	s.syncRelayInfo()
	return nil
}

// preConsume reserves quota. floor is the part of quota the request needs to
// be accepted; the rest is an estimate (the default output tokens of a request
// without max_tokens). A wallet or token that cannot cover quota reserves what
// is available down to floor, and only an amount below floor is rejected, so a
// request accepted without the estimate is still accepted with it.
func (s *BillingSession) preConsume(c *gin.Context, quota int, floor int) *types.NewAPIError {
	effectiveQuota := quota
	if s.shouldTrust(c) {
		s.trusted = true
		effectiveQuota = 0
		logger.LogInfo(c, fmt.Sprintf("用户 %d 额度充足, 信任且不需要预扣费", s.relayInfo.UserId))
	} else if effectiveQuota > 0 {
		logger.LogInfo(c, fmt.Sprintf("用户 %d 需要预扣费 %s", s.relayInfo.UserId, logger.FormatQuota(effectiveQuota)))
	}
	reserved := 0
	if effectiveQuota > 0 && floor < effectiveQuota {
		s.bestEffortTarget = effectiveQuota
		// relayInfo.UserQuota is the wallet balance read just before this call.
		reserved = s.reserveUpTo(effectiveQuota, floor, s.relayInfo.UserQuota >= effectiveQuota)
		if reserved > 0 {
			s.tokenConsumed = reserved
			s.walletConsumed = reserved
		}
		if reserved < effectiveQuota {
			if reserved > 0 {
				effectiveQuota = reserved
			} else {
				// Nothing above floor is available: floor goes through the
				// same all-or-nothing reservation as a request without estimate.
				effectiveQuota = floor
			}
			logger.LogInfo(c, fmt.Sprintf("用户 %d 可用额度不足以预扣 %s, 改为预扣 %s", s.relayInfo.UserId, logger.FormatQuota(quota), logger.FormatQuota(effectiveQuota)))
		}
	}
	if effectiveQuota > 0 && reserved == 0 {
		if err := PreConsumeTokenQuota(s.relayInfo, effectiveQuota); err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodePreConsumeTokenQuotaFailed, http.StatusForbidden, types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
		}
		s.tokenConsumed = effectiveQuota
		reserved, err := model.TryReserveUserQuota(s.relayInfo.UserId, effectiveQuota)
		if err != nil || !reserved {
			if !s.relayInfo.IsPlayground {
				if rollbackErr := model.IncreaseTokenQuota(s.relayInfo.TokenId, s.relayInfo.TokenKey, s.tokenConsumed); rollbackErr != nil {
					common.SysLog("error rolling back token quota: " + rollbackErr.Error())
				}
			}
			s.tokenConsumed = 0
			if err == nil {
				userQuota, quotaErr := model.GetUserQuota(s.relayInfo.UserId, false)
				if quotaErr != nil {
					userQuota = 0
				}
				return types.NewErrorWithStatusCode(
					errors.New(i18n.T(c, i18n.MsgQuotaUserInsufficient, map[string]any{"Remaining": logger.FormatQuota(userQuota)})),
					types.ErrorCodeInsufficientUserQuota, http.StatusForbidden,
					types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
			}
			return types.NewError(err, types.ErrorCodeUpdateDataError, types.ErrOptionWithSkipRetry())
		}
		s.walletConsumed = effectiveQuota
	}
	s.preConsumedQuota = effectiveQuota
	s.syncRelayInfo()
	return nil
}

func (s *BillingSession) reserveToken(delta int) error {
	if delta <= 0 || s.relayInfo.IsPlayground {
		return nil
	}
	if err := PreConsumeTokenQuota(s.relayInfo, delta); err != nil {
		return types.NewErrorWithStatusCode(err, types.ErrorCodePreConsumeTokenQuotaFailed, http.StatusForbidden, types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
	}
	return nil
}

// ReserveBestEffort raises the reservation toward targetQuota without ever
// failing the request: the whole difference when wallet and token cover it,
// otherwise what is still available. Each target is attempted once.
func (s *BillingSession) ReserveBestEffort(targetQuota int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settled || s.refunded || s.trusted || targetQuota <= s.preConsumedQuota || targetQuota <= s.bestEffortTarget {
		return
	}
	s.bestEffortTarget = targetQuota
	reserved := s.reserveUpTo(targetQuota-s.preConsumedQuota, 0, true)
	if reserved <= 0 {
		return
	}
	s.walletConsumed += reserved
	s.preConsumedQuota += reserved
	s.tokenConsumed += reserved
	s.syncRelayInfo()
}

// reserveUpTo reserves desired on token and wallet, or, when they cannot
// cover it, the largest amount above floor they can. It returns the amount
// reserved; 0 means nothing is held. Every reservation goes through the
// floor-checked primitives, so concurrent sessions never hold more than the
// wallet or the token has: the balance read here only picks the amount to try.
func (s *BillingSession) reserveUpTo(desired int, floor int, walletCoversDesired bool) int {
	// A wallet already known to be short skips the attempt that would hold
	// desired on the token only to give it back.
	if walletCoversDesired && s.tryReserve(desired) {
		return desired
	}
	for range 2 {
		available, ok := s.availableQuota()
		if !ok || available <= floor {
			return 0
		}
		if available > desired {
			available = desired
		}
		if s.tryReserve(available) {
			return available
		}
	}
	return 0
}

// tryReserve reserves amount on token and wallet, or nothing.
func (s *BillingSession) tryReserve(amount int) bool {
	if amount <= 0 {
		return false
	}
	if err := PreConsumeTokenQuota(s.relayInfo, amount); err != nil {
		return false
	}
	reserved, err := model.TryReserveUserQuota(s.relayInfo.UserId, amount)
	if err != nil || !reserved {
		if !s.relayInfo.IsPlayground {
			if rollbackErr := model.IncreaseTokenQuota(s.relayInfo.TokenId, s.relayInfo.TokenKey, amount); rollbackErr != nil {
				common.SysLog("error rolling back token quota: " + rollbackErr.Error())
			}
		}
		return false
	}
	return true
}

// availableQuota returns what the wallet, and the token when it is limited,
// can currently cover.
func (s *BillingSession) availableQuota() (int, bool) {
	available, err := model.GetUserQuota(s.relayInfo.UserId, false)
	if err != nil {
		return 0, false
	}
	if !s.relayInfo.IsPlayground && !s.relayInfo.TokenUnlimited {
		token, err := model.GetTokenByKey(s.relayInfo.TokenKey, false)
		if err != nil || token == nil {
			return 0, false
		}
		if token.RemainQuota < available {
			available = token.RemainQuota
		}
	}
	return available, true
}

func (s *BillingSession) shouldTrust(c *gin.Context) bool {
	if s.relayInfo.ForcePreConsume {
		return false
	}
	trustQuota := common.GetTrustQuota()
	if trustQuota <= 0 {
		return false
	}
	tokenTrusted := s.relayInfo.TokenUnlimited
	if !tokenTrusted {
		tokenTrusted = c.GetInt("token_quota") > trustQuota
	}
	return tokenTrusted && s.relayInfo.UserQuota > trustQuota
}

func (s *BillingSession) syncRelayInfo() {
	s.relayInfo.FinalPreConsumedQuota = s.preConsumedQuota
}

func NewBillingSession(c *gin.Context, relayInfo *relaycommon.RelayInfo, preConsumedQuota int) (*BillingSession, *types.NewAPIError) {
	return NewBillingSessionWithFloor(c, relayInfo, preConsumedQuota, preConsumedQuota)
}

// NewBillingSessionWithFloor is NewBillingSession for an amount that carries an
// estimate above floorQuota, the amount the request needs to be accepted; see
// preConsume.
func NewBillingSessionWithFloor(c *gin.Context, relayInfo *relaycommon.RelayInfo, preConsumedQuota int, floorQuota int) (*BillingSession, *types.NewAPIError) {
	if relayInfo == nil {
		return nil, types.NewError(fmt.Errorf("relayInfo is nil"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}
	if floorQuota > preConsumedQuota || floorQuota < 0 {
		floorQuota = preConsumedQuota
	}
	userQuota, err := model.GetUserQuota(relayInfo.UserId, false)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeQueryDataError, types.ErrOptionWithSkipRetry())
	}
	if userQuota <= 0 || userQuota < floorQuota {
		return nil, types.NewErrorWithStatusCode(
			errors.New(i18n.T(c, i18n.MsgQuotaPreConsumeInsufficient, map[string]any{"Remaining": logger.FormatQuota(userQuota), "Required": logger.FormatQuota(floorQuota)})),
			types.ErrorCodeInsufficientUserQuota, http.StatusForbidden,
			types.ErrOptionWithSkipRetry(), types.ErrOptionWithNoRecordErrorLog())
	}
	relayInfo.UserQuota = userQuota
	session := &BillingSession{relayInfo: relayInfo, lang: i18n.StatedLang(c)}
	if apiErr := session.preConsume(c, preConsumedQuota, floorQuota); apiErr != nil {
		return nil, apiErr
	}
	return session, nil
}

// refundWithRetry retries a failed refund a few times before giving up. A
// refund that still fails is logged with its amounts for manual reconciliation.
func refundWithRetry(refund model.BillingQuotaRefund, reason string) error {
	var err error
	for attempt, wait := range []time.Duration{0, 200 * time.Millisecond, time.Second} {
		if wait > 0 {
			time.Sleep(wait)
		}
		if err = model.RefundBillingQuotaAtomic(refund); err == nil {
			return nil
		}
		common.SysLog(fmt.Sprintf("billing refund attempt %d failed (%s): %s", attempt+1, reason, err.Error()))
	}
	common.SysError(fmt.Sprintf("billing refund abandoned (%s): user_id=%d token_id=%d funding=%d token=%d error=%s",
		reason, refund.UserID, refund.TokenID, refund.FundingAmount, refund.TokenAmount, err.Error()))
	return err
}
