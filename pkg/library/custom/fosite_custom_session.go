package custom

import (
	"github.com/KolYanCHiKK/dl_integration_service/internal/shared/types/oauth"
	"github.com/KolYanCHiKK/dl_integration_service/pkg/utils"
	"github.com/ory/fosite"
	"github.com/ory/fosite/handler/oauth2"
	"github.com/ory/fosite/handler/openid"
	"github.com/ory/fosite/token/jwt"
)

type Session struct {
	*oauth2.JWTSession
	OIDC *openid.DefaultSession `json:"-"`

	Roles       []string       `json:"-"`
	Permissions []string       `json:"-"`
	ClientId    oauth.ClientId `json:"-"`
}

func NewEmptySession() *Session {
	return &Session{}
}

func (s *Session) GetJWTClaims() jwt.JWTClaimsContainer {
	claims, ok := s.JWTSession.GetJWTClaims().(*jwt.JWTClaims)
	if !ok {
		return s.JWTSession.GetJWTClaims()
	}

	if claims.Extra == nil {
		claims.Extra = map[string]interface{}{}
	}
	claims.Extra["roles"] = utils.NonNil(s.Roles)
	claims.Extra["permissions"] = utils.NonNil(s.Permissions)
	claims.Extra["client_id"] = s.ClientId

	return claims
}

func (s *Session) IDTokenClaims() *jwt.IDTokenClaims {
	return s.OIDC.IDTokenClaims()
}

func (s *Session) IDTokenHeaders() *jwt.Headers {
	return s.OIDC.IDTokenHeaders()
}

func (s *Session) Clone() fosite.Session {
	if s == nil {
		return nil
	}

	var inner *oauth2.JWTSession
	if s.JWTSession != nil {
		inner, _ = s.JWTSession.Clone().(*oauth2.JWTSession)
	}

	var oidc *openid.DefaultSession
	if s.OIDC != nil {
		oidc = s.OIDC.Clone().(*openid.DefaultSession)
	}

	return &Session{
		JWTSession:  inner,
		OIDC:        oidc,
		Roles:       append([]string(nil), s.Roles...),
		Permissions: append([]string(nil), s.Permissions...),
	}
}

/*
fosite передаёт nil при отзыве токена (/revoke) - сессия там не нужна, но так как LoadRequester
должен куда-то распаковать данные, то будем создавать пустую создадим пустую
*/
func SessionOrEmpty(s fosite.Session) fosite.Session {
	if s == nil {
		return NewEmptySession()
	}
	return s
}
