package v1

import (
	"github.com/KolYanCHiKK/dl_integration_service/configs"
	commands2 "github.com/KolYanCHiKK/dl_integration_service/internal/catalogs/oauth/features/token/commands"
	"github.com/go-chi/chi/v5"
	"github.com/ory/fosite"
)

type IntrospectHandler struct {
	Mux        *chi.Mux
	Dependents *IntrospectHandlerDeps
}

type IntrospectHandlerDeps struct {
	Command     *commands2.TokenCommand
	OAuth       fosite.OAuth2Provider
	OauthConfig *configs.FositeAuthConfig
}

func NewIntrospectHandler(mux *chi.Mux, deps *IntrospectHandlerDeps) {
	handler := &IntrospectHandler{
		Mux:        mux,
		Dependents: deps,
	}

	NewIntrospectEndpoint(handler).MapEndpoint()
}
