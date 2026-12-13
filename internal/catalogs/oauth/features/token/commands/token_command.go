package commands

import (
	"context"
	"strings"

	error2 "github.com/KolYanCHiKK/dl_integration_service/internal/catalogs/oauth/error"
	"github.com/KolYanCHiKK/dl_integration_service/internal/catalogs/oauth/repository/postgres"
	oauthTypes "github.com/KolYanCHiKK/dl_integration_service/internal/shared/types/oauth"
	userTypes "github.com/KolYanCHiKK/dl_integration_service/internal/shared/types/user"
	"github.com/KolYanCHiKK/dl_integration_service/pkg/library/custom"
	"github.com/KolYanCHiKK/dl_integration_service/pkg/logger"
	"github.com/KolYanCHiKK/dl_integration_service/pkg/uow"
	"github.com/google/uuid"
	"github.com/ory/fosite"
	"github.com/ory/fosite/handler/openid"
	"github.com/ory/fosite/token/jwt"
	"gorm.io/gorm"
)

type AuthorizeUtils interface {
	LoadRequester(ctx context.Context, requestID oauthTypes.AuthRequestId, session fosite.Session) (*fosite.Request, error)
}

type UserRBACRepository interface {
	GetUserRoles(ctx context.Context, userId userTypes.UserId, clientId oauthTypes.ClientId) ([]string, error)
	GetUserPermissionsForClient(ctx context.Context, userId userTypes.UserId, clientId oauthTypes.ClientId) ([]string, error)
}

type TokenCommand struct {
	Postgres       *postgres.Postgres
	AuthorizeUtils AuthorizeUtils
	RBACRepo       UserRBACRepository
}

func NewTokenCommand(postgres *postgres.Postgres, utilCommand AuthorizeUtils, rbacRepo UserRBACRepository) *TokenCommand {
	return &TokenCommand{
		Postgres:       postgres,
		AuthorizeUtils: utilCommand,
		RBACRepo:       rbacRepo,
	}
}

func (c *TokenCommand) CreateAccessTokenSession(ctx context.Context, signature string, req fosite.Requester) error {
	session := req.GetSession().(*custom.Session)

	expiresAt := session.GetExpiresAt(fosite.AccessToken)
	if expiresAt.IsZero() {
		err := fosite.ErrServerError.WithDebug("access token expiry is not set")
		logger.CreateErrLog(err.Error(), "Access Token имеет нулевой срок жизни")
		return err
	}

	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		requestID, isFind, err := c.Postgres.GetOauthRequestIDByFositeID(tx, ctx, req.GetID())
		if err != nil {
			return err
		}
		if !isFind {
			return error2.OauthRequestNotFound
		}

		// Заполняем первичный ключ из значение, которое лежит в JTI
		tokenID, err := uuid.Parse(session.JWTClaims.JTI)
		if err != nil {
			return err
		}

		err = c.Postgres.CreateAccessToken(tx, ctx, tokenID, requestID, signature, expiresAt)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return error2.MapTokenError(err)
	}

	return nil
}

func (c *TokenCommand) GetAccessTokenSession(ctx context.Context, signature string, session fosite.Session) (fosite.Requester, error) {
	sessionAfterRevokeCorrect := custom.SessionOrEmpty(session)

	if signature == "" {
		return nil, error2.MapTokenError(error2.AccessTokenNotFound)
	}

	token, err := c.Postgres.GetAccessToken(ctx, signature)
	if err != nil {
		return nil, error2.MapTokenError(err)
	}

	sessionAfterRevokeCorrect.SetExpiresAt(fosite.AccessToken, token.ExpiresAt)

	req, err := c.AuthorizeUtils.LoadRequester(ctx, token.RequestID, sessionAfterRevokeCorrect)
	if err != nil {
		return nil, error2.MapTokenError(err)
	}
	if !token.Active {
		return req, fosite.ErrInactiveToken
	}

	return req, nil
}

func (c *TokenCommand) DeleteAccessTokenSession(ctx context.Context, signature string) error {
	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		err := c.Postgres.DeactivateAccessToken(tx, ctx, signature)
		if err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return error2.MapTokenError(err)
	}
	return nil
}

func (c *TokenCommand) CreateRefreshTokenSession(ctx context.Context, signature string, accessSignature string, req fosite.Requester) error {
	expiresAt := req.GetSession().GetExpiresAt(fosite.RefreshToken)
	if expiresAt.IsZero() {
		err := fosite.ErrServerError.WithDebug("refresh token expiry is not set")
		logger.CreateErrLog(err.Error(), "Refresh Token имеет нулевой срок жизни")
		return err
	}

	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		requestID, isFind, err := c.Postgres.GetOauthRequestIDByFositeID(tx, ctx, req.GetID())
		if err != nil {
			return err
		}
		if !isFind {
			return error2.OauthRequestNotFound
		}

		err = c.Postgres.CreateRefreshToken(tx, ctx, requestID, signature, accessSignature, expiresAt)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return error2.MapTokenError(err)
	}

	return nil
}

func (c *TokenCommand) GetRefreshTokenSession(ctx context.Context, signature string, session fosite.Session) (fosite.Requester, error) {
	sessionAfterRevokeCorrect := custom.SessionOrEmpty(session)

	if signature == "" {
		return nil, error2.MapTokenError(error2.RefreshTokenNotFound)
	}

	token, err := c.Postgres.GetRefreshToken(ctx, signature)
	if err != nil {
		return nil, error2.MapTokenError(err)
	}

	sessionAfterRevokeCorrect.SetExpiresAt(fosite.RefreshToken, token.ExpiresAt)

	req, err := c.AuthorizeUtils.LoadRequester(ctx, token.RequestID, sessionAfterRevokeCorrect)
	if err != nil {
		return nil, error2.MapTokenError(err)
	}
	if !token.Active {
		return req, fosite.ErrInactiveToken
	}

	return req, nil
}

func (c *TokenCommand) DeleteRefreshTokenSession(ctx context.Context, signature string) error {
	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		err := c.Postgres.DeactivateRefreshToken(tx, ctx, signature)
		if err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return error2.MapTokenError(err)
	}

	return nil
}

func (c *TokenCommand) RotateRefreshToken(ctx context.Context, requestID string, refreshTokenSignature string) error {
	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		err := c.Postgres.RotateRefreshToken(tx, ctx, requestID, refreshTokenSignature)
		if err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		return error2.MapTokenError(err)
	}

	return nil
}

func (c *TokenCommand) RevokeAccessToken(ctx context.Context, requestID string) error {
	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		err := c.Postgres.RevokeAccessTokensByRequest(tx, ctx, requestID)
		if err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return error2.MapTokenError(err)
	}
	return nil
}

func (c *TokenCommand) RevokeRefreshToken(ctx context.Context, requestID string) error {
	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		err := c.Postgres.RevokeRefreshTokensByRequest(tx, ctx, requestID)
		if err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return error2.MapTokenError(err)
	}
	return nil
}

func (c *TokenCommand) GetOpenIDConnectSession(ctx context.Context, code string, tokenReq fosite.Requester) (fosite.Requester, error) {
	session := tokenReq.GetSession().(*custom.Session)

	session.OIDC = &openid.DefaultSession{
		Headers: &jwt.Headers{
			Extra: map[string]any{"typ": "JWT"},
		},
	}

	if !tokenReq.GetGrantedScopes().Has("openid") {
		return nil, error2.MapTokenError(openid.ErrNoSessionFound)
	}
	if code == "" {
		return nil, error2.MapTokenError(fosite.ErrServerError)
	}

	var requestID oauthTypes.AuthRequestId
	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		txRequestID, found, txErr := c.Postgres.GetOauthRequestIDByFositeID(tx, ctx, tokenReq.GetID())
		if txErr != nil {
			return txErr
		}
		if !found {
			return error2.OauthRequestNotFound // Маппим через TokenErr, поэтому распознается как server_error
		}
		requestID = txRequestID

		oidc, err := c.Postgres.GetOIDCSession(tx, ctx, txRequestID)
		if err != nil {
			return err
		}

		session.OIDC.Claims = &jwt.IDTokenClaims{
			Subject:     oidc.Subject,
			Nonce:       oidc.Nonce,
			RequestedAt: oidc.CreatedAt,
			AuthTime:    *oidc.AuthTime,
		}
		session.Subject = oidc.Subject

		return nil
	})

	if err != nil {
		return nil, error2.MapTokenError(err)
	}

	requester, err := c.AuthorizeUtils.LoadRequester(ctx, requestID, session)
	if err != nil {
		return nil, error2.MapTokenError(err)
	}

	return requester, nil
}

func (c *TokenCommand) DeleteOpenIDConnectSession(ctx context.Context, code string) error {
	err := uow.ExecuteTransaction(ctx, c.Postgres, func(tx *gorm.DB) error {
		codeFragments := strings.Split(code, ".")

		err := c.Postgres.DeleteOIDCSession(tx, ctx, codeFragments[len(codeFragments)-1])
		if err != nil {
			return err
		}
		return nil
	})

	if err != nil {
		return error2.MapTokenError(err)
	}
	return nil
}

// Метод для валидации пользовательской сессии
func (c *TokenCommand) CheckLoginSessionActiveByRequest(ctx context.Context, fositeRequestId string) (bool, error) {
	isValid, err := c.Postgres.IsLoginSessionActiveByRequest(ctx, fositeRequestId)
	if err != nil {
		return false, error2.MapTokenError(err)
	}

	return isValid, nil
}

// Методы для добавления параметров в токен

func (c *TokenCommand) GetUserRoles(ctx context.Context, userId userTypes.UserId, clientId oauthTypes.ClientId) ([]string, error) {
	roles, err := c.RBACRepo.GetUserRoles(ctx, userId, clientId)
	if err != nil {
		return nil, error2.MapTokenError(err)
	}

	return roles, nil
}

func (c *TokenCommand) GetUserPermission(ctx context.Context, userId userTypes.UserId, clientId oauthTypes.ClientId) ([]string, error) {
	permission, err := c.RBACRepo.GetUserPermissionsForClient(ctx, userId, clientId)
	if err != nil {
		return nil, error2.MapTokenError(err)
	}

	return permission, nil
}
