package service

import (
	"net/http/httptest"
	"sync"
	"testing"

	"eflow.local/new-api/common"
	"eflow.local/new-api/pkg/billingexpr"
	relaycommon "eflow.local/new-api/relay/common"
	"eflow.local/new-api/setting/billing_setting"
	"eflow.local/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

// The tests below reserve a desired amount of 600 that carries an estimate
// above the 100 the request needs to be accepted (the floor).
const (
	floorTestDesired = 600
	floorTestFloor   = 100
	floorTestUser    = 95
	floorTestToken   = 95
	floorTestKey     = "pre-consume-floor"
)

func floorTestRelayInfo() *relaycommon.RelayInfo {
	return &relaycommon.RelayInfo{UserId: floorTestUser, TokenId: floorTestToken, TokenKey: floorTestKey}
}

func TestBillingSessionWithFloorReservesDesiredWhenCovered(t *testing.T) {
	truncate(t)
	seedUser(t, floorTestUser, 1000)
	seedToken(t, floorTestToken, floorTestUser, floorTestKey, 5000)

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	relayInfo := floorTestRelayInfo()
	session, apiErr := NewBillingSessionWithFloor(ctx, relayInfo, floorTestDesired, floorTestFloor)
	require.Nil(t, apiErr)
	require.Equal(t, 600, session.GetPreConsumedQuota())
	require.Equal(t, 600, relayInfo.FinalPreConsumedQuota)
	require.Equal(t, 400, getUserQuota(t, floorTestUser))
	require.Equal(t, 4400, getTokenRemainQuota(t, floorTestToken))

	// Settlement charges the actual usage and returns the rest of the estimate.
	require.NoError(t, session.Settle(150))
	require.Equal(t, 850, getUserQuota(t, floorTestUser))
	require.Equal(t, 4850, getTokenRemainQuota(t, floorTestToken))
}

func TestBillingSessionWithFloorReservesAvailableBetweenFloorAndDesired(t *testing.T) {
	tests := []struct {
		name         string
		userQuota    int
		tokenQuota   int
		unlimited    bool
		playground   bool
		wantReserved int
		wantToken    int // token remain quota while reserved
	}{
		{name: "wallet between floor and desired", userQuota: 350, tokenQuota: 5000, wantReserved: 350, wantToken: 4650},
		{name: "wallet exactly at the floor", userQuota: 100, tokenQuota: 5000, wantReserved: 100, wantToken: 4900},
		{name: "wallet one above the floor", userQuota: 101, tokenQuota: 5000, wantReserved: 101, wantToken: 4899},
		{name: "wallet one below desired", userQuota: 599, tokenQuota: 5000, wantReserved: 599, wantToken: 4401},
		{name: "token between floor and desired", userQuota: 1000, tokenQuota: 250, wantReserved: 250, wantToken: 0},
		{name: "token exactly at the floor", userQuota: 1000, tokenQuota: 100, wantReserved: 100, wantToken: 0},
		{name: "wallet and token both short", userQuota: 300, tokenQuota: 200, wantReserved: 200, wantToken: 0},
		{name: "unlimited token follows the wallet", userQuota: 350, tokenQuota: 0, unlimited: true, wantReserved: 350, wantToken: -350},
		{name: "playground leaves the token alone", userQuota: 350, tokenQuota: 50, playground: true, wantReserved: 350, wantToken: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncate(t)
			seedUser(t, floorTestUser, tt.userQuota)
			seedToken(t, floorTestToken, floorTestUser, floorTestKey, tt.tokenQuota)

			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			relayInfo := floorTestRelayInfo()
			relayInfo.TokenUnlimited = tt.unlimited
			relayInfo.IsPlayground = tt.playground
			session, apiErr := NewBillingSessionWithFloor(ctx, relayInfo, floorTestDesired, floorTestFloor)
			require.Nil(t, apiErr, "a balance at or above the floor must be accepted")
			require.Equal(t, tt.wantReserved, session.GetPreConsumedQuota())
			require.Equal(t, tt.wantReserved, relayInfo.FinalPreConsumedQuota)
			require.Equal(t, tt.userQuota-tt.wantReserved, getUserQuota(t, floorTestUser))
			require.Equal(t, tt.wantToken, getTokenRemainQuota(t, floorTestToken))

			// A failed request gets back exactly what was reserved.
			require.True(t, session.NeedsRefund())
			session.Refund(ctx)
			require.Equal(t, tt.userQuota, getUserQuota(t, floorTestUser))
			require.Equal(t, tt.tokenQuota, getTokenRemainQuota(t, floorTestToken))
			require.Zero(t, getTokenUsedQuota(t, floorTestToken))
			require.False(t, session.NeedsRefund())
		})
	}
}

// Below the floor the request is rejected exactly like a request that asks for
// the floor alone, and nothing stays reserved.
func TestBillingSessionWithFloorRejectsBelowFloor(t *testing.T) {
	tests := []struct {
		name       string
		userQuota  int
		tokenQuota int
		wantCode   types.ErrorCode
	}{
		{name: "wallet below the floor", userQuota: 99, tokenQuota: 5000, wantCode: types.ErrorCodeInsufficientUserQuota},
		{name: "empty wallet", userQuota: 0, tokenQuota: 5000, wantCode: types.ErrorCodeInsufficientUserQuota},
		{name: "token below the floor", userQuota: 1000, tokenQuota: 99, wantCode: types.ErrorCodePreConsumeTokenQuotaFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			truncate(t)
			seedUser(t, floorTestUser, tt.userQuota)
			seedToken(t, floorTestToken, floorTestUser, floorTestKey, tt.tokenQuota)
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())

			_, withoutEstimate := NewBillingSession(ctx, floorTestRelayInfo(), floorTestFloor)
			require.NotNil(t, withoutEstimate)
			require.Equal(t, tt.wantCode, withoutEstimate.GetErrorCode())

			session, apiErr := NewBillingSessionWithFloor(ctx, floorTestRelayInfo(), floorTestDesired, floorTestFloor)
			require.Nil(t, session)
			require.NotNil(t, apiErr)
			require.Equal(t, tt.wantCode, apiErr.GetErrorCode())
			require.Equal(t, withoutEstimate.StatusCode, apiErr.StatusCode)
			require.Equal(t, withoutEstimate.Error(), apiErr.Error(), "same rejection as before the estimate existed")

			require.Equal(t, tt.userQuota, getUserQuota(t, floorTestUser))
			require.Equal(t, tt.tokenQuota, getTokenRemainQuota(t, floorTestToken))
			require.Zero(t, getTokenUsedQuota(t, floorTestToken))
		})
	}
}

func TestBillingSessionWithFloorSettlesFromTheReducedReservation(t *testing.T) {
	truncate(t)
	seedUser(t, floorTestUser, 350)
	seedToken(t, floorTestToken, floorTestUser, floorTestKey, 5000)

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	relayInfo := floorTestRelayInfo()
	require.Nil(t, PreConsumeBillingWithFloor(ctx, floorTestDesired, floorTestFloor, relayInfo))
	require.Equal(t, 350, relayInfo.Billing.GetPreConsumedQuota())
	require.Zero(t, getUserQuota(t, floorTestUser))

	// Actual usage 120: the user ends at 350 - 120, the token at 5000 - 120.
	// Settle on the session directly: SettleBilling also starts the
	// asynchronous quota notification, which would outlive this test's database.
	require.NoError(t, relayInfo.Billing.Settle(120))
	require.Equal(t, 230, getUserQuota(t, floorTestUser))
	require.Equal(t, 4880, getTokenRemainQuota(t, floorTestToken))
	require.Equal(t, 120, getTokenUsedQuota(t, floorTestToken))
}

// The trust path is untouched: a user and token above the trust quota reserve
// nothing, estimate or not.
func TestBillingSessionWithFloorKeepsTrustBypass(t *testing.T) {
	truncate(t)
	userQuota := common.GetTrustQuota() + 1000
	seedUser(t, floorTestUser, userQuota)
	seedToken(t, floorTestToken, floorTestUser, floorTestKey, 0)

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	relayInfo := floorTestRelayInfo()
	relayInfo.TokenUnlimited = true
	session, apiErr := NewBillingSessionWithFloor(ctx, relayInfo, floorTestDesired, floorTestFloor)
	require.Nil(t, apiErr)
	require.Zero(t, session.GetPreConsumedQuota())
	require.Equal(t, userQuota, getUserQuota(t, floorTestUser))
	require.Zero(t, getTokenUsedQuota(t, floorTestToken))

	session.ReserveBestEffort(floorTestDesired * 2)
	require.Zero(t, session.GetPreConsumedQuota())
	require.Equal(t, userQuota, getUserQuota(t, floorTestUser))
}

// Twenty sessions race for a wallet of 1000, each wanting 300 with a floor of
// 50. Three get the full 300; the remaining 100 is above the floor and goes to
// one more; nothing is left for the other sixteen. Reserving only the floor,
// as before, would have admitted all twenty.
func TestBillingSessionWithFloorConcurrentReservationsStayWithinWallet(t *testing.T) {
	truncate(t)
	const (
		wallet   = 1000
		desired  = 300
		floor    = 50
		sessions = 20
	)
	seedUser(t, floorTestUser, wallet)
	seedToken(t, floorTestToken, floorTestUser, floorTestKey, 100_000)

	var (
		mu       sync.Mutex
		accepted []*BillingSession
		rejected []*types.NewAPIError
		wg       sync.WaitGroup
	)
	start := make(chan struct{})
	for range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			<-start
			session, apiErr := NewBillingSessionWithFloor(ctx, floorTestRelayInfo(), desired, floor)
			mu.Lock()
			defer mu.Unlock()
			if apiErr != nil {
				rejected = append(rejected, apiErr)
				return
			}
			accepted = append(accepted, session)
		}()
	}
	close(start)
	wg.Wait()

	require.Len(t, accepted, 4, "1000 covers three reservations of 300 and one of the remaining 100")
	require.Len(t, rejected, sessions-4)
	for _, apiErr := range rejected {
		require.Equal(t, types.ErrorCodeInsufficientUserQuota, apiErr.GetErrorCode())
	}
	total, full := 0, 0
	for _, session := range accepted {
		reserved := session.GetPreConsumedQuota()
		require.GreaterOrEqual(t, reserved, floor)
		require.LessOrEqual(t, reserved, desired)
		if reserved == desired {
			full++
		}
		total += reserved
	}
	require.Equal(t, 3, full)
	require.Equal(t, wallet, total, "reservations add up to the wallet, never more")
	require.Zero(t, getUserQuota(t, floorTestUser))
	require.Equal(t, 100_000-wallet, getTokenRemainQuota(t, floorTestToken), "rejected attempts returned their token holds")

	ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
	for _, session := range accepted {
		session.Refund(ctx)
	}
	require.Equal(t, wallet, getUserQuota(t, floorTestUser))
	require.Equal(t, 100_000, getTokenRemainQuota(t, floorTestToken))
}

func floorTestTieredInfo(groupRatio float64) *relaycommon.RelayInfo {
	// Estimate 100 per unit of group ratio; 600 with the default output tokens.
	info := &relaycommon.RelayInfo{
		UserId:       floorTestUser,
		IsPlayground: true,
		TieredBillingSnapshot: &billingexpr.BillingSnapshot{
			BillingMode:               billing_setting.BillingModeTieredExpr,
			GroupRatio:                groupRatio,
			EstimatedQuotaBeforeGroup: 100,
			EstimatedQuotaAfterGroup:  int(100 * groupRatio),
			ReserveQuotaBeforeGroup:   600,
			ReserveQuotaAfterGroup:    int(600 * groupRatio),
		},
	}
	info.PriceData.GroupRatioInfo.GroupRatio = groupRatio
	return info
}

// A retry that moves to another group requires the estimate of that group, as
// before; the larger target is only reserved as far as the wallet allows.
func TestPrepareTieredBillingForSelectedGroupKeepsEstimateAsFloor(t *testing.T) {
	t.Run("reduced reservation survives the same group and a dearer group it covers", func(t *testing.T) {
		truncate(t)
		seedUser(t, floorTestUser, 350)
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		info := floorTestTieredInfo(1)
		require.Nil(t, PreConsumeBillingWithFloor(ctx, 600, 100, info))
		require.Equal(t, 350, info.FinalPreConsumedQuota)

		// First attempt: same group, nothing more to reserve, no rejection.
		require.Nil(t, PrepareTieredBillingForSelectedGroup(ctx, info))
		require.Equal(t, 350, info.FinalPreConsumedQuota)
		require.Zero(t, getUserQuota(t, floorTestUser))

		// Group ratio 2: the estimate is 200, already covered by the 350 held.
		info.PriceData.GroupRatioInfo.GroupRatio = 2
		require.Nil(t, PrepareTieredBillingForSelectedGroup(ctx, info))
		require.Equal(t, 200, info.TieredBillingSnapshot.EstimatedQuotaAfterGroup)
		require.Equal(t, 1200, info.TieredBillingSnapshot.ReserveQuotaAfterGroup)
		require.Equal(t, 350, info.FinalPreConsumedQuota)
		require.Zero(t, getUserQuota(t, floorTestUser))

		// Group ratio 5: the estimate is 500 and the wallet (350 in total)
		// cannot cover it. That was a rejection before this feature too.
		info.PriceData.GroupRatioInfo.GroupRatio = 5
		apiErr := PrepareTieredBillingForSelectedGroup(ctx, info)
		require.NotNil(t, apiErr)
		require.Equal(t, types.ErrorCodeInsufficientUserQuota, apiErr.GetErrorCode())
		require.Equal(t, 350, info.Billing.GetPreConsumedQuota())

		info.Billing.Refund(ctx)
		require.Equal(t, 350, getUserQuota(t, floorTestUser))
	})

	t.Run("dearer group tops the reservation up to what the wallet has", func(t *testing.T) {
		truncate(t)
		seedUser(t, floorTestUser, 1000)
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		info := floorTestTieredInfo(1)
		require.Nil(t, PreConsumeBillingWithFloor(ctx, 600, 100, info))
		require.Equal(t, 600, info.FinalPreConsumedQuota)

		// Group ratio 2 wants 1200; the wallet has 400 left.
		info.PriceData.GroupRatioInfo.GroupRatio = 2
		require.Nil(t, PrepareTieredBillingForSelectedGroup(ctx, info))
		require.Equal(t, 1000, info.FinalPreConsumedQuota)
		require.Equal(t, 1000, info.Billing.GetPreConsumedQuota())
		require.Zero(t, getUserQuota(t, floorTestUser))

		info.Billing.Refund(ctx)
		require.Equal(t, 1000, getUserQuota(t, floorTestUser))
	})

	t.Run("dearer group reserves its full target when covered", func(t *testing.T) {
		truncate(t)
		seedUser(t, floorTestUser, 5000)
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		info := floorTestTieredInfo(1)
		require.Nil(t, PreConsumeBillingWithFloor(ctx, 600, 100, info))

		info.PriceData.GroupRatioInfo.GroupRatio = 2
		require.Nil(t, PrepareTieredBillingForSelectedGroup(ctx, info))
		require.Equal(t, 1200, info.FinalPreConsumedQuota)
		require.Equal(t, 3800, getUserQuota(t, floorTestUser))

		// A further attempt in the same group reserves nothing more.
		require.Nil(t, PrepareTieredBillingForSelectedGroup(ctx, info))
		require.Equal(t, 1200, info.FinalPreConsumedQuota)
		require.Equal(t, 3800, getUserQuota(t, floorTestUser))
	})

	t.Run("free first group then a paid group", func(t *testing.T) {
		for _, tc := range []struct {
			userQuota    int
			wantReserved int
			wantRejected bool
		}{
			{userQuota: 5000, wantReserved: 600},
			{userQuota: 350, wantReserved: 350},
			{userQuota: 100, wantReserved: 100},
			{userQuota: 99, wantRejected: true},
		} {
			truncate(t)
			seedUser(t, floorTestUser, tc.userQuota)
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			info := floorTestTieredInfo(0)
			info.PriceData.FreeModel = true
			require.Nil(t, PrepareTieredBillingForSelectedGroup(ctx, info), "a free group reserves nothing")
			require.Nil(t, info.Billing)

			info.PriceData.GroupRatioInfo.GroupRatio = 1
			apiErr := PrepareTieredBillingForSelectedGroup(ctx, info)
			if tc.wantRejected {
				require.NotNil(t, apiErr, "wallet %d", tc.userQuota)
				require.Equal(t, types.ErrorCodeInsufficientUserQuota, apiErr.GetErrorCode())
				require.Equal(t, tc.userQuota, getUserQuota(t, floorTestUser))
				continue
			}
			require.Nil(t, apiErr, "wallet %d", tc.userQuota)
			require.False(t, info.PriceData.FreeModel)
			require.Equal(t, tc.wantReserved, info.FinalPreConsumedQuota, "wallet %d", tc.userQuota)
			require.Equal(t, tc.userQuota-tc.wantReserved, getUserQuota(t, floorTestUser))
		}
	})

	t.Run("snapshot without a target behaves as before", func(t *testing.T) {
		truncate(t)
		seedUser(t, floorTestUser, 1000)
		ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
		info := floorTestTieredInfo(1)
		info.TieredBillingSnapshot.ReserveQuotaBeforeGroup = 0
		info.TieredBillingSnapshot.ReserveQuotaAfterGroup = 0
		require.Nil(t, PreConsumeBilling(ctx, 100, info))

		info.PriceData.GroupRatioInfo.GroupRatio = 2
		require.Nil(t, PrepareTieredBillingForSelectedGroup(ctx, info))
		require.Equal(t, 200, info.FinalPreConsumedQuota)
		require.Equal(t, 800, getUserQuota(t, floorTestUser))
	})
}

// When the expression cannot be evaluated at settlement the charge falls back
// to what was reserved. With the default output estimate that is at least the
// amount charged before; a trusted request (nothing reserved) still falls back
// to the unchanged snapshot estimate.
func TestTryTieredSettleFallbackNotBelowFloor(t *testing.T) {
	broken := func(finalPreConsumed int) *relaycommon.RelayInfo {
		return &relaycommon.RelayInfo{
			FinalPreConsumedQuota: finalPreConsumed,
			TieredBillingSnapshot: &billingexpr.BillingSnapshot{
				BillingMode:              billing_setting.BillingModeTieredExpr,
				ExprString:               `invalid expr!!!`,
				ExprHash:                 billingexpr.ExprHashString(`invalid expr!!!`),
				GroupRatio:               1,
				EstimatedQuotaAfterGroup: 100,
				ReserveQuotaBeforeGroup:  600,
				ReserveQuotaAfterGroup:   600,
			},
		}
	}
	for _, tc := range []struct {
		name             string
		finalPreConsumed int
		want             int
	}{
		{name: "full target reserved", finalPreConsumed: 600, want: 600},
		{name: "reduced reservation", finalPreConsumed: 350, want: 350},
		{name: "only the estimate reserved", finalPreConsumed: 100, want: 100},
		{name: "trusted, nothing reserved", finalPreConsumed: 0, want: 100},
	} {
		ok, quota, result := TryTieredSettle(broken(tc.finalPreConsumed), billingexpr.TokenParams{P: 100})
		require.True(t, ok, tc.name)
		require.Nil(t, result, tc.name)
		require.Equal(t, tc.want, quota, tc.name)
		require.GreaterOrEqual(t, quota, 100, tc.name)
	}
}
