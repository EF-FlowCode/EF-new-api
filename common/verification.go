package common

import (
	"context"
	"crypto/subtle"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
)

type verificationValue struct {
	code    string
	time    time.Time
	pending int
}

const (
	EmailVerificationPurpose = "v"
	PasswordResetPurpose     = "r"
	// emailBindPurposePrefix eflow: 已登录用户绑定邮箱的验证码按用户隔离，不能被其他账号使用。
	emailBindPurposePrefix = "bind:"
)

var verificationMutex sync.Mutex
var verificationMap map[string]verificationValue
var verificationMapMaxSize = 10000
var VerificationValidMinutes = 10

var ErrVerificationStoreUnavailable = errors.New("verification store unavailable; please retry later")

const verificationStoreTimeout = 2 * time.Second

// VerificationStoreReady checks the shared dependency before any account
// lookup. The result cannot vary by email address or reveal existing codes.
func VerificationStoreReady() bool {
	if !RedisEnabled {
		return true
	}
	if RDB == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), verificationStoreTimeout)
	defer cancel()
	return RDB.Ping(ctx).Err() == nil
}

func verificationRedisKey(key, purpose string) string {
	return "verification:" + purpose + ":" + key
}

var reuseVerificationCode = redis.NewScript(`
local code = redis.call('GET', KEYS[1])
if code then return code end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
return ARGV[1]
`)

var consumeVerificationCode = redis.NewScript(`
if redis.call('GET', KEYS[1]) ~= ARGV[1] then return 0 end
redis.call('DEL', KEYS[1])
return 1
`)

// A missing pending counter on a live code means at least one delivery
// succeeded (or the code predates tracking). Resends never extend its TTL.
var beginRegistrationMail = redis.NewScript(`
local code = redis.call('GET', KEYS[1])
if code then
  if redis.call('EXISTS', KEYS[2]) == 1 then redis.call('INCR', KEYS[2]) end
  return code
end
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
redis.call('SET', KEYS[2], 1, 'PX', ARGV[2])
return ARGV[1]
`)

var finishRegistrationMail = redis.NewScript(`
if redis.call('GET', KEYS[1]) ~= ARGV[1] then return 0 end
if ARGV[2] == '1' then
  redis.call('DEL', KEYS[2])
elseif redis.call('EXISTS', KEYS[2]) == 1 and redis.call('DECR', KEYS[2]) == 0 then
  redis.call('DEL', KEYS[1], KEYS[2])
end
return 1
`)

// DeliverRegistrationCode reuses a live code across requests and instances.
// Only revoke it when all overlapping deliveries failed. SMTP runs outside locks.
func DeliverRegistrationCode(email string, send func(string) error) (err error) {
	ttl := time.Duration(VerificationValidMinutes) * time.Minute
	code := GenerateVerificationCode(6)
	delivered := false
	if RedisEnabled {
		rdb := RDB
		if rdb == nil {
			return ErrVerificationStoreUnavailable
		}
		keys := []string{verificationRedisKey(email, EmailVerificationPurpose), "verification-pending:v:" + email}
		ctx, cancel := context.WithTimeout(context.Background(), verificationStoreTimeout)
		code, err = beginRegistrationMail.Run(ctx, rdb, keys, code, ttl.Milliseconds()).Text()
		cancel()
		if err != nil {
			return ErrVerificationStoreUnavailable
		}
		defer func() {
			ctx, cancel := context.WithTimeout(context.Background(), verificationStoreTimeout)
			defer cancel()
			if finishRegistrationMail.Run(ctx, rdb, keys, code, delivered).Err() != nil {
				err = ErrVerificationStoreUnavailable
			}
		}()
	} else {
		key := EmailVerificationPurpose + email
		verificationMutex.Lock()
		now := time.Now()
		current, found := verificationMap[key]
		if !found || now.Sub(current.time) >= ttl {
			storeVerificationCodeLocked(key, code, now)
			current = verificationMap[key]
			current.pending = 1
		} else {
			code = current.code
			if current.pending > 0 {
				current.pending++
			}
		}
		verificationMap[key] = current
		verificationMutex.Unlock()
		defer func() {
			verificationMutex.Lock()
			defer verificationMutex.Unlock()
			value := verificationMap[key]
			if value.code != code || value.pending == 0 {
				return
			}
			value.pending--
			if delivered {
				value.pending = 0
			} else if value.pending == 0 {
				delete(verificationMap, key)
				return
			}
			verificationMap[key] = value
		}()
	}
	err = send(code)
	delivered = err == nil
	return err
}

func GenerateVerificationCode(length int) string {
	code := uuid.New().String()
	code = strings.Replace(code, "-", "", -1)
	if length == 0 {
		return code
	}
	return code[:length]
}

func RegisterVerificationCodeWithKey(key string, code string, purpose string) error {
	if RedisEnabled {
		if RDB == nil {
			return ErrVerificationStoreUnavailable
		}
		ctx, cancel := context.WithTimeout(context.Background(), verificationStoreTimeout)
		defer cancel()
		if err := RDB.Set(ctx, verificationRedisKey(key, purpose), code, time.Duration(VerificationValidMinutes)*time.Minute).Err(); err != nil {
			return ErrVerificationStoreUnavailable
		}
		return nil
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	storeVerificationCodeLocked(purpose+key, code, time.Now())
	return nil
}

func GetOrCreateVerificationCodeWithKey(key string, purpose string, length int) (string, error) {
	if RedisEnabled {
		if RDB == nil {
			return "", ErrVerificationStoreUnavailable
		}
		ctx, cancel := context.WithTimeout(context.Background(), verificationStoreTimeout)
		defer cancel()
		code, err := reuseVerificationCode.Run(ctx, RDB, []string{verificationRedisKey(key, purpose)}, GenerateVerificationCode(length), (time.Duration(VerificationValidMinutes) * time.Minute).Milliseconds()).Text()
		if err != nil {
			return "", ErrVerificationStoreUnavailable
		}
		return code, nil
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	mapKey := purpose + key
	now := time.Now()
	if value, ok := verificationMap[mapKey]; ok && int(now.Sub(value.time).Seconds()) < VerificationValidMinutes*60 {
		return value.code, nil
	}
	code := GenerateVerificationCode(length)
	storeVerificationCodeLocked(mapKey, code, now)
	return code, nil
}

func storeVerificationCodeLocked(key string, code string, now time.Time) {
	verificationMap[key] = verificationValue{
		code: code,
		time: now,
	}
	if len(verificationMap) > verificationMapMaxSize {
		removeExpiredPairs()
		removeOldestPairs(verificationMapMaxSize)
	}
}

func VerifyCodeWithKey(key string, code string, purpose string) (bool, error) {
	return verifyCodeWithKey(key, code, purpose, false)
}

// ConsumeVerificationCodeWithKey prevents two instances from reusing a reset token.
func ConsumeVerificationCodeWithKey(key string, code string, purpose string) (bool, error) {
	return verifyCodeWithKey(key, code, purpose, true)
}

func verifyCodeWithKey(key, code, purpose string, consume bool) (bool, error) {
	if RedisEnabled {
		if RDB == nil {
			return false, ErrVerificationStoreUnavailable
		}
		ctx, cancel := context.WithTimeout(context.Background(), verificationStoreTimeout)
		defer cancel()
		if consume {
			result, err := consumeVerificationCode.Run(ctx, RDB, []string{verificationRedisKey(key, purpose)}, code).Int()
			if err != nil {
				return false, ErrVerificationStoreUnavailable
			}
			return result == 1, nil
		}
		value, err := RDB.Get(ctx, verificationRedisKey(key, purpose)).Result()
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		if err != nil {
			return false, ErrVerificationStoreUnavailable
		}
		return verificationCodeEqual(code, value), nil
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	value, okay := verificationMap[purpose+key]
	now := time.Now()
	if !okay || int(now.Sub(value.time).Seconds()) >= VerificationValidMinutes*60 {
		return false, nil
	}
	valid := verificationCodeEqual(code, value.code)
	if valid && consume {
		delete(verificationMap, purpose+key)
	}
	return valid, nil
}

func verificationCodeEqual(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func DeleteKey(key string, purpose string) error {
	if RedisEnabled {
		if RDB == nil {
			return ErrVerificationStoreUnavailable
		}
		ctx, cancel := context.WithTimeout(context.Background(), verificationStoreTimeout)
		defer cancel()
		if err := RDB.Del(ctx, verificationRedisKey(key, purpose)).Err(); err != nil {
			return ErrVerificationStoreUnavailable
		}
		return nil
	}
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	delete(verificationMap, purpose+key)
	return nil
}

// no lock inside, so the caller must lock the verificationMap before calling!
func removeExpiredPairs() {
	now := time.Now()
	for key := range verificationMap {
		if int(now.Sub(verificationMap[key].time).Seconds()) >= VerificationValidMinutes*60 {
			delete(verificationMap, key)
		}
	}
}

func removeOldestPairs(maxSize int) {
	for len(verificationMap) > maxSize {
		var oldestKey string
		var oldestTime time.Time
		for key, value := range verificationMap {
			if oldestKey == "" || value.time.Before(oldestTime) {
				oldestKey = key
				oldestTime = value.time
			}
		}
		if oldestKey == "" {
			return
		}
		delete(verificationMap, oldestKey)
	}
}

func init() {
	verificationMutex.Lock()
	defer verificationMutex.Unlock()
	verificationMap = make(map[string]verificationValue)
}

// EmailBindVerificationPurpose 返回指定用户绑定邮箱时使用的验证码用途。
// EmailBindOldAddressPurpose scopes the code sent to a user's current address
// when they replace it (eflow: replacing an email confirms both addresses).
func EmailBindOldAddressPurpose(userID int) string {
	return "eo" + strconv.Itoa(userID) + ":"
}

func EmailBindVerificationPurpose(userID int) string {
	return emailBindPurposePrefix + strconv.Itoa(userID)
}
