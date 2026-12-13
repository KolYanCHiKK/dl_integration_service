package custom

import (
	"context"

	"github.com/google/uuid"
	"github.com/ory/fosite"
	"github.com/ory/fosite/handler/oauth2"
)

type JWTStrategy struct {
	*oauth2.DefaultJWTStrategy
}

func (s *JWTStrategy) GenerateAccessToken(ctx context.Context, requester fosite.Requester) (string, string, error) {
	session, ok := requester.GetSession().(*Session)

	if !ok || session == nil ||
		session.JWTSession == nil || session.JWTClaims == nil {
		return "", "", fosite.ErrServerError.WithDebug("Invalid JWT session")
	}

	session.JWTClaims.JTI = uuid.NewString()

	return s.DefaultJWTStrategy.GenerateAccessToken(ctx, requester)
}
