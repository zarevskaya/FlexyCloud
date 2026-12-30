package auth

import (
	"context"
	"errors"

	"cloud/internal/db"
)

var ErrInvalidCredentials = errors.New("identifiant ou mot de passe incorrect")

// Provider abstrait la méthode d'authentification (local en V1, OIDC branchable ensuite).
type Provider interface {
	Name() string
	Authenticate(ctx context.Context, username, password string) (db.User, error)
}

// LocalProvider vérifie les comptes locaux via SQLite + Argon2id.
type LocalProvider struct {
	repo db.Repository
}

func NewLocalProvider(repo db.Repository) *LocalProvider {
	return &LocalProvider{repo: repo}
}

func (p *LocalProvider) Name() string { return "local" }

func (p *LocalProvider) Authenticate(ctx context.Context, username, password string) (db.User, error) {
	u, err := p.repo.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, db.ErrNotFound) {
			_, busy := VerifyPasswordWithStatus(password, getDummyHash())
			if busy {
				return db.User{}, ErrAuthBusy
			}
			return db.User{}, ErrInvalidCredentials
		}
		return db.User{}, err
	}
	if u.AuthProvider != "local" {
		// Exécute tout de même un hachage factice pour éviter l'énumération temporelle des comptes OIDC.
		_, busy := VerifyPasswordWithStatus(password, getDummyHash())
		if busy {
			return db.User{}, ErrAuthBusy
		}
		return db.User{}, ErrInvalidCredentials
	}
	ok, busy := VerifyPasswordWithStatus(password, u.PasswordHash)
	if busy {
		return db.User{}, ErrAuthBusy
	}
	if !ok {
		return db.User{}, ErrInvalidCredentials
	}
	return u, nil
}
