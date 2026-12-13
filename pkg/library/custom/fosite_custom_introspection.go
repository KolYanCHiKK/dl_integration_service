package custom

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"time"

	"github.com/go-jose/go-jose/v3"
	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
	"github.com/ory/fosite/handler/oauth2"
	fositejwt "github.com/ory/fosite/token/jwt"
	"gorm.io/datatypes"
)

type introspectionStrategy struct {
	oauth2.CoreStrategy
	getPublicKeysFunc func(context.Context) ([]datatypes.JSON, error)
	issuer            string
}

func (s *introspectionStrategy) ValidateAccessToken(ctx context.Context, _ fosite.Requester, rawToken string) error {
	token, err := fositejwt.ParseWithClaims(
		rawToken,
		fositejwt.MapClaims{},

		func(token *fositejwt.Token) (any, error) {
			kid, ok := token.Header["kid"].(string)
			if !ok || kid == "" || token.Method != jose.ES256 {
				return nil, fosite.ErrTokenSignatureMismatch
			}

			keys, err := s.getPublicKeysFunc(ctx)
			if err != nil {
				return nil, err
			}

			for _, rawKey := range keys {
				var jwk jose.JSONWebKey
				if err := json.Unmarshal(rawKey, &jwk); err != nil {
					return nil, err
				}
				if jwk.KeyID != kid {
					continue
				}

				key, ok := jwk.Key.(*ecdsa.PublicKey)
				if !ok {
					return nil, fosite.ErrTokenSignatureMismatch
				}
				return key, nil
			}

			return nil, fosite.ErrTokenSignatureMismatch
		},
	)

	if err != nil {
		return err
	}

	if !token.Claims.VerifyIssuer(s.issuer, true) ||
		!token.Claims.VerifyExpiresAt(time.Now().Unix(), true) {
		return fosite.ErrTokenClaim
	}

	return nil
}

func IntrospectionFactory(getPublicKeysFunc func(context.Context) ([]datatypes.JSON, error), issuer string) compose.Factory {
	return func(cfg fosite.Configurator, storage, strategy any) any {
		return compose.OAuth2TokenIntrospectionFactory(
			cfg, storage, &introspectionStrategy{
				CoreStrategy:      strategy.(oauth2.CoreStrategy),
				getPublicKeysFunc: getPublicKeysFunc,
				issuer:            issuer,
			},
		)
	}
}
