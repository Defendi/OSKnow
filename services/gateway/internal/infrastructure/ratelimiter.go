package infrastructure

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/osknow/osknow/services/gateway/internal/domain"
)

const (
	DefaultWorkspaceRPM    = 120
	DefaultWorkspaceBurst  = 30
	DefaultCredentialRPM   = 60
	DefaultCredentialBurst = 20
	DefaultBucketIdleTTL   = 15 * time.Minute
	DefaultMaxEntries      = 50000
	defaultSweepInterval   = 1 * time.Minute
)

// RateLimitConfig define os limites independentes por workspace e por credencial/sessão.
type RateLimitConfig struct {
	WorkspaceRPM    int
	WorkspaceBurst  int
	CredentialRPM   int
	CredentialBurst int
	IdleTTL         time.Duration
	MaxEntries      int
	Now             func() time.Time
}

type tokenBucket struct {
	mu           sync.Mutex
	tokens       float64
	lastRefill   time.Time
	lastSeenNano atomic.Int64
}

// TokenBucketLimiter aplica rate limiting in-memory thread-safe com baldes isolados por chave.
type TokenBucketLimiter struct {
	cfg           RateLimitConfig
	nowFn         func() time.Time
	idleTTL       time.Duration
	maxEntries    int
	sweepInterval time.Duration
	mu            sync.RWMutex
	lastSweep     time.Time
	buckets       map[string]*tokenBucket
}

// NewTokenBucketLimiter instancia o rate limiter com defaults saudáveis para valores ausentes.
func NewTokenBucketLimiter(cfg RateLimitConfig) *TokenBucketLimiter {
	if cfg.WorkspaceRPM <= 0 {
		cfg.WorkspaceRPM = DefaultWorkspaceRPM
	}
	if cfg.WorkspaceBurst <= 0 {
		cfg.WorkspaceBurst = DefaultWorkspaceBurst
	}
	if cfg.CredentialRPM <= 0 {
		cfg.CredentialRPM = DefaultCredentialRPM
	}
	if cfg.CredentialBurst <= 0 {
		cfg.CredentialBurst = DefaultCredentialBurst
	}
	if cfg.IdleTTL <= 0 {
		cfg.IdleTTL = DefaultBucketIdleTTL
	}
	if cfg.MaxEntries <= 0 {
		cfg.MaxEntries = DefaultMaxEntries
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	sweepInterval := defaultSweepInterval
	if cfg.IdleTTL < sweepInterval {
		sweepInterval = cfg.IdleTTL
	}
	return &TokenBucketLimiter{
		cfg:           cfg,
		nowFn:         nowFn,
		idleTTL:       cfg.IdleTTL,
		maxEntries:    cfg.MaxEntries,
		sweepInterval: sweepInterval,
		lastSweep:     nowFn(),
		buckets:       make(map[string]*tokenBucket),
	}
}

// Len retorna a quantidade atual de baldes ativos em memória.
func (l *TokenBucketLimiter) Len() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return len(l.buckets)
}

// Check avalia sequencialmente o balde da credencial e o balde do workspace de forma isolada.
// Se a credencial exceder seu limite, o balde do workspace não é consumido.
func (l *TokenBucketLimiter) Check(workspaceID, credentialKey string) domain.RateLimitDecision {
	var credDecision *domain.RateLimitDecision
	if credentialKey != "" {
		d := l.allow("cred:"+credentialKey, l.cfg.CredentialRPM, l.cfg.CredentialBurst, "credential")
		if !d.Allowed {
			return d
		}
		credDecision = &d
	}

	var wsDecision *domain.RateLimitDecision
	if workspaceID != "" {
		d := l.allow("workspace:"+workspaceID, l.cfg.WorkspaceRPM, l.cfg.WorkspaceBurst, "workspace")
		if !d.Allowed {
			return d
		}
		wsDecision = &d
	}

	if credDecision != nil && wsDecision != nil {
		if credDecision.Remaining <= wsDecision.Remaining {
			return *credDecision
		}
		return *wsDecision
	}
	if wsDecision != nil {
		return *wsDecision
	}
	if credDecision != nil {
		return *credDecision
	}
	return domain.RateLimitDecision{
		Allowed:   true,
		Limit:     l.cfg.WorkspaceBurst,
		Remaining: l.cfg.WorkspaceBurst,
	}
}

func (l *TokenBucketLimiter) allow(key string, rpm, burst int, scope string) domain.RateLimitDecision {
	if rpm <= 0 || burst <= 0 {
		return domain.RateLimitDecision{Allowed: true, Limit: burst, Remaining: burst, Scope: scope}
	}

	now := l.nowFn()
	b := l.getOrCreateBucket(key, burst, now)

	b.mu.Lock()
	defer b.mu.Unlock()

	ratePerSec := float64(rpm) / 60.0
	if elapsed := now.Sub(b.lastRefill).Seconds(); elapsed > 0 {
		b.tokens = math.Min(float64(burst), b.tokens+elapsed*ratePerSec)
		b.lastRefill = now
	}

	if b.tokens >= 1.0 {
		b.tokens -= 1.0
		remaining := int(math.Floor(b.tokens))
		if remaining < 0 {
			remaining = 0
		}
		return domain.RateLimitDecision{
			Allowed:   true,
			Limit:     burst,
			Remaining: remaining,
			Scope:     scope,
		}
	}

	missing := 1.0 - b.tokens
	retrySec := int(math.Ceil(missing / ratePerSec))
	if retrySec < 1 {
		retrySec = 1
	}
	return domain.RateLimitDecision{
		Allowed:           false,
		Limit:             burst,
		Remaining:         0,
		RetryAfterSeconds: retrySec,
		Scope:             scope,
	}
}

func (l *TokenBucketLimiter) getOrCreateBucket(key string, burst int, now time.Time) *tokenBucket {
	nowNano := now.UnixNano()

	l.mu.RLock()
	b, ok := l.buckets[key]
	if ok {
		b.lastSeenNano.Store(nowNano)
		l.mu.RUnlock()
		return b
	}
	l.mu.RUnlock()

	l.mu.Lock()
	defer l.mu.Unlock()
	if b, ok = l.buckets[key]; ok {
		b.lastSeenNano.Store(nowNano)
		return b
	}

	if now.Sub(l.lastSweep) >= l.sweepInterval || len(l.buckets) >= l.maxEntries {
		l.evictExpiredLocked(nowNano)
		l.lastSweep = now
	}
	if len(l.buckets) >= l.maxEntries {
		l.evictOldestLocked()
	}

	b = &tokenBucket{
		tokens:     float64(burst),
		lastRefill: now,
	}
	b.lastSeenNano.Store(nowNano)
	l.buckets[key] = b
	return b
}

func (l *TokenBucketLimiter) evictExpiredLocked(nowNano int64) {
	ttlNano := l.idleTTL.Nanoseconds()
	for k, b := range l.buckets {
		if nowNano-b.lastSeenNano.Load() >= ttlNano {
			delete(l.buckets, k)
		}
	}
}

func (l *TokenBucketLimiter) evictOldestLocked() {
	if len(l.buckets) < l.maxEntries {
		return
	}
	// Remove o lote mais antigo (até 10% do teto, mínimo 1) para amortizar remoções sob alta cardinalidade.
	toEvict := l.maxEntries / 10
	if toEvict < 1 {
		toEvict = 1
	}
	excess := len(l.buckets) - l.maxEntries + 1
	if excess > toEvict {
		toEvict = excess
	}
	for i := 0; i < toEvict && len(l.buckets) > 0; i++ {
		var (
			oldestKey  string
			oldestSeen int64
			first      = true
		)
		for k, b := range l.buckets {
			seen := b.lastSeenNano.Load()
			if first || seen < oldestSeen {
				oldestKey = k
				oldestSeen = seen
				first = false
			}
		}
		if !first {
			delete(l.buckets, oldestKey)
		}
	}
}
