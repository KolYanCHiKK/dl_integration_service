package postgres

import (
	"context"
	"errors"
	"time"

	error2 "github.com/KolYanCHiKK/dl_integration_service/internal/catalogs/oauth/error"
	"github.com/KolYanCHiKK/dl_integration_service/internal/catalogs/oauth/mappings"
	"github.com/KolYanCHiKK/dl_integration_service/internal/catalogs/oauth/models"
	models2 "github.com/KolYanCHiKK/dl_integration_service/internal/catalogs/user/models"
	oauth2 "github.com/KolYanCHiKK/dl_integration_service/internal/shared/constants/oauth"
	"github.com/KolYanCHiKK/dl_integration_service/internal/shared/types/oauth"
	"github.com/KolYanCHiKK/dl_integration_service/internal/shared/types/user"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

func (p *Postgres) GetClient(ctx context.Context, clientId oauth.ClientId) (*models.Client, error) {
	var client models.Client
	result := p.
		WithContext(ctx).
		Where("id = ? AND status <> ? AND is_deleted = false", clientId, oauth2.ClientStatusBlocked).
		First(&client)

	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		return nil, error2.ClientNotFound
	}
	if result.Error != nil {
		return nil, result.Error
	}

	return &client, nil
}

func (p *Postgres) GetClientGrantType(ctx context.Context, clientId oauth.ClientId) ([]string, error) {
	var clientGrantType []string
	err := p.
		WithContext(ctx).
		Model(&models.ClientGrantType{}).
		Where("client_id = ?", clientId).
		Pluck("grant_type", &clientGrantType).Error

	if err != nil {
		return nil, err
	}
	if len(clientGrantType) == 0 {
		return nil, error2.GrantTypeNotFound
	}

	return clientGrantType, nil
}

func (p *Postgres) GetClientResponseTypes(ctx context.Context, clientId oauth.ClientId) ([]string, error) {
	var out []string
	err := p.WithContext(ctx).
		Model(&models.ClientResponseType{}).
		Where("client_id = ? AND is_deleted = false", clientId).
		Pluck("response_type", &out).Error

	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, error2.ResponseTypeNotFound
	}
	return out, nil
}

func (p *Postgres) GetClientRedirectURIs(ctx context.Context, clientId oauth.ClientId) ([]string, error) {
	var out []string
	err := p.WithContext(ctx).
		Model(&models.ClientRedirectURI{}).
		Where("client_id = ? AND is_deleted = false", clientId).
		Pluck("uri", &out).Error
	return out, err
}

func (p *Postgres) GetClientScopes(ctx context.Context, clientId oauth.ClientId) ([]string, error) {
	var out []string
	err := p.WithContext(ctx).
		Table("edp.client_scope AS cs").
		Joins("JOIN edp.oauth_scope s ON s.id = cs.scope_id").
		Where("cs.client_id = ? AND s.is_deleted = false", clientId).
		Pluck("s.name", &out).Error

	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, error2.ScopeNotFound
	}

	return out, nil
}

func (p *Postgres) GetClientAudience(ctx context.Context, clientId oauth.ClientId) ([]string, error) {
	var out []string
	err := p.WithContext(ctx).
		Table("edp.client_resource AS cr").
		Joins("JOIN edp.oauth_resource r ON r.id = cr.resource_id").
		Where("cr.client_id = ? AND cr.is_deleted = false AND r.is_deleted = false", clientId).
		Pluck("r.name", &out).Error

	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, error2.ResourceNotFound
	}

	return out, nil
}

func (p *Postgres) GetClientRotatedSecrets(ctx context.Context, clientId oauth.ClientId) ([][]byte, error) {
	var hashes []string
	err := p.WithContext(ctx).
		Model(&models.ClientSecretRotation{}).
		Where("client_id = ? AND is_deleted = false AND expires_at > now()", clientId).
		Pluck("secret_hash", &hashes).Error
	if err != nil {
		return nil, err
	}
	out := make([][]byte, 0, len(hashes))
	for _, h := range hashes {
		out = append(out, []byte(h))
	}
	return out, nil
}

func (p *Postgres) GetOauthRequestIDByFositeID(tx *gorm.DB, ctx context.Context, fositeId string) (oauth.AuthRequestId, bool, error) {
	var req models.Request
	err := tx.WithContext(ctx).
		Select("id").
		Where("fosite_request_id = ?", fositeId).
		First(&req).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return oauth.AuthRequestId{}, false, nil // не нашли: это не ошибка
	}
	if err != nil {
		return oauth.AuthRequestId{}, false, err
	}
	return req.ID, true, nil
}

func (p *Postgres) CreateOauthRequest(tx *gorm.DB, ctx context.Context, fositeRequestId string, clientId string, subject string, loginSessionId *user.LoginSessionId, requestedAt time.Time, form datatypes.JSON, session []byte) (*oauth.AuthRequestId, error) {
	request := models.Request{
		FositeRequestID: fositeRequestId,
		ClientID:        clientId,
		Subject:         subject,
		LoginSessionID:  loginSessionId,
		RequestedAt:     requestedAt,
		Form:            form,
		Session:         session,
	}
	err := tx.WithContext(ctx).Create(&request).Error
	if err != nil {
		return nil, err
	}

	return &request.ID, nil
}

func (p *Postgres) CreateRequestResources(tx *gorm.DB, ctx context.Context, requestId oauth.AuthRequestId, kind oauth.RequestResourceKind, resources []string) error {
	if len(resources) == 0 {
		return nil // нечего вставлять, пустой срез
	}

	var resourceIds []oauth.ResourceId
	err := tx.WithContext(ctx).Model(&models.Resource{}).Where("name in ?", resources).
		Pluck("id", &resourceIds).Error

	if err != nil {
		return err
	}

	rows := make([]models.RequestResource, 0, len(resources))
	for _, r := range resourceIds {
		rows = append(rows, models.RequestResource{
			RequestID:  requestId,
			Kind:       kind,
			ResourceId: r,
		})
	}
	err = tx.WithContext(ctx).Create(&rows).Error
	if err != nil {
		return err
	}

	return nil
}

func (p *Postgres) CreateRequestScopes(tx *gorm.DB, ctx context.Context, requestId oauth.AuthRequestId, kind oauth.RequestScopeKind, scopes []string) error {
	if len(scopes) == 0 {
		return nil // нечего вставлять, пустой срез
	}

	var scopeIds []oauth.ScopeId
	err := tx.WithContext(ctx).Model(&models.Scope{}).Where("name in ?", scopes).
		Pluck("id", &scopeIds).Error

	if err != nil {
		return err
	}

	rows := make([]models.RequestScope, 0, len(scopes))
	for _, s := range scopeIds {
		rows = append(rows, models.RequestScope{
			RequestID: requestId,
			Kind:      kind,
			ScopeID:   s,
		})
	}

	err = tx.WithContext(ctx).Create(&rows).Error
	if err != nil {
		return err
	}

	return nil
}

func (p *Postgres) CreatePKCERequest(tx *gorm.DB, ctx context.Context, requestId oauth.AuthRequestId, codeChallenge string, challengeMethod string, expiresAt time.Time) error {
	pkceRequest := models.PKCERequest{
		RequestID:       requestId,
		CodeChallenge:   codeChallenge,
		ChallengeMethod: challengeMethod,
		ExpiresAt:       expiresAt,
	}

	err := tx.WithContext(ctx).Create(&pkceRequest).Error
	if err != nil {
		return err
	}

	return nil
}

func (p *Postgres) CreateAuthorizeCode(tx *gorm.DB, ctx context.Context, requestId oauth.AuthRequestId, signature string, expiresAt time.Time) error {
	code := models.AuthorizeCode{
		Signature: signature,
		RequestID: requestId,
		ExpiresAt: expiresAt,
		Active:    true,
	}

	err := tx.WithContext(ctx).Create(&code).Error
	if err != nil {
		return err
	}

	return nil
}

func (p *Postgres) GetAuthorizeCode(ctx context.Context, signature string) (*models.AuthorizeCode, error) {
	var code models.AuthorizeCode

	err := p.WithContext(ctx).Where("signature = ?", signature).First(&code).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, error2.AuthorizeCodeNotFound
	}
	if err != nil {
		return nil, err
	}

	return &code, nil
}

func (p *Postgres) GetPKCERequest(ctx context.Context, signature string) (*models.PKCERequest, error) {
	var pkce models.PKCERequest

	sub := p.WithContext(ctx).Where("signature = ?", signature).
		Model(&models.AuthorizeCode{}).Select("request_id")
	err := p.WithContext(ctx).Where("request_id = (?) AND is_deleted = false", sub).First(&pkce).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, error2.PKCERequestNotFound
	}
	if err != nil {
		return nil, err
	}

	return &pkce, nil
}

func (p *Postgres) GetOauthRequest(ctx context.Context, id oauth.AuthRequestId) (*models.Request, error) {
	var request models.Request

	err := p.
		WithContext(ctx).Where("id = ? AND is_deleted = false", id).First(&request).
		Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, error2.OauthRequestNotFound
	}
	if err != nil {
		return nil, err
	}

	return &request, nil
}

func (p *Postgres) GetRequestScopes(ctx context.Context, requestId oauth.AuthRequestId, kind oauth.RequestScopeKind) ([]string, error) {
	var scopes []models.Scope

	err := p.WithContext(ctx).Select("os.*").
		Table("edp.oauth_scope AS os").Joins("JOIN edp.request_scope AS rs ON os.id = rs.scope_id").
		Where("rs.request_id = ? AND rs.kind = ? AND rs.is_deleted = false", requestId, kind).
		Find(&scopes).Error

	if err != nil {
		return nil, err
	}

	var scopeNames []string
	for _, value := range scopes {
		scopeNames = append(scopeNames, value.Name)
	}

	return scopeNames, nil // Отсуствие скоупов не ошибка по спецификации Oauth, но в хендлере проверяем
}

func (p *Postgres) GetRequestResources(ctx context.Context, requestId oauth.AuthRequestId, kind oauth.RequestResourceKind) ([]string, error) {
	var resources []models.Resource

	err := p.WithContext(ctx).Select("r.*").
		Table("edp.oauth_resource AS r").Joins("JOIN edp.request_resource AS rr ON r.id = rr.resource_id ").
		Where("rr.request_id = ? AND rr.kind = ? AND rr.is_deleted = false", requestId, kind).
		Find(&resources).Error

	if err != nil {
		return nil, err
	}

	var resourceNames []string
	for _, value := range resources {
		resourceNames = append(resourceNames, value.Name)
	}

	return resourceNames, nil // Отсуствие ресурсов не ошибка по спецификации Oauth, но в хендлере проверяем
}

func (p *Postgres) DeactivateAuthorizeCode(tx *gorm.DB, ctx context.Context, signature string) error {
	res := tx.WithContext(ctx).
		Model(&models.AuthorizeCode{}).
		Where("signature = ? AND active = true", signature).
		Update("active", false)

	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return error2.AuthorizeCodeNotFound // такого кода нет или он не активен
	}

	return nil
}

func (p *Postgres) DeletePKCERequest(tx *gorm.DB, ctx context.Context, signature string) error {
	sub := tx.WithContext(ctx).Where("signature = ?", signature).
		Model(&models.AuthorizeCode{}).Select("request_id")
	res := tx.WithContext(ctx).Where("request_id IN (?)", sub).Delete(&models.PKCERequest{})

	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return error2.PKCERequestNotFound
	}

	return nil
}

// Создания запроса на авторизацию пользователем

func (p *Postgres) CreateLoginRequest(tx *gorm.DB, ctx context.Context, redirectLoginURI string, expiresAt time.Time) (*user.LoginRequestId, error) {
	var loginRequest = models2.LoginRequest{
		RedirectURL: redirectLoginURI,
		ExpiresAt:   expiresAt,
	}
	err := tx.WithContext(ctx).Create(&loginRequest).Error
	if err != nil {
		return nil, err
	}

	return &loginRequest.ID, nil
}

func (p *Postgres) GetDefaultSessionParameters(ctx context.Context, sessionId user.LoginSessionId) (*mappings.DefaultSessionParameters, error) {
	var params mappings.DefaultSessionParameters

	err := p.WithContext(ctx).Select("u.login, u.id, ls.id AS session_id, ls.auth_time AS auth_time").
		Table(`"edp"."login_session" AS ls`).Joins(`JOIN "edp"."user" AS u ON u.id = ls.user_id`).
		Where(`ls.id = ? AND ls.expires_at > now() AND ls.revoked_at IS NULL AND ls.is_deleted = false AND u.is_deleted = false`, sessionId).
		Take(&params).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, error2.LoginSessionNotFound
	}
	if err != nil {
		return nil, err
	}

	return &params, nil
}

func (p *Postgres) CreateOIDCSession(tx *gorm.DB, ctx context.Context, requestID oauth.AuthRequestId, subject string, nonce string, authTime *time.Time) error {
	oidcSession := models.OIDCSession{
		RequestID: requestID,
		Subject:   subject,
		Nonce:     nonce,
		AuthTime:  authTime,
	}

	err := tx.WithContext(ctx).Create(&oidcSession).Error
	if err != nil {
		return err
	}

	return nil
}
