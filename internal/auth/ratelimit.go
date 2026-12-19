package auth

import (
	"sync"
	"time"
)

const (
	maxFailures    = 5
	blockWindow    = 15 * time.Minute
	maxTrackedKeys = 10000
)

type entry struct {
	n     int
	until time.Time
}

// RateLimiter limite les tentatives de connexion avec réservation synchrone (anti-TOCTOU) et mémoire bornée.
type RateLimiter struct {
	mu    sync.Mutex
	fails map[string]*entry
	now   func() time.Time
}

func NewRateLimiter() *RateLimiter {
	return &RateLimiter{
		fails: make(map[string]*entry),
		now:   time.Now,
	}
}

// Reserve réserve une tentative avant le calcul Argon2id. Retourne false si la clé est déjà bloquée.
func (rl *RateLimiter) Reserve(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	t := rl.now()
	e, ok := rl.fails[key]
	if ok && t.Before(e.until) && e.n >= maxFailures {
		return false
	}
	if !ok || !t.Before(e.until) {
		if !ok && len(rl.fails) >= maxTrackedKeys {
			for k, v := range rl.fails {
				if !t.Before(v.until) {
					delete(rl.fails, k)
				}
			}
			for k := range rl.fails {
				if len(rl.fails) < maxTrackedKeys {
					break
				}
				delete(rl.fails, k)
			}
		}
		e = &entry{until: t.Add(blockWindow)}
		rl.fails[key] = e
	}
	e.n++
	return true
}

// Release rend une tentative réservée lors d'un succès (ou d'une requête non vérifiée).
func (rl *RateLimiter) Release(key string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if e, ok := rl.fails[key]; ok {
		if e.n > 0 {
			e.n--
		}
		if e.n == 0 {
			delete(rl.fails, key)
		}
	}
}

// Clear efface l'historique d'échecs après une authentification réussie.
func (rl *RateLimiter) Clear(key string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.fails, key)
}
