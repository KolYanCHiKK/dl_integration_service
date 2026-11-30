package v1

import (
	"net/http"

	"github.com/KolYanCHiKK/dl_integration_service/internal/catalogs/connection/interfaces"
	"github.com/KolYanCHiKK/dl_integration_service/pkg/library/custom"
)

type IntrospectEndpoint struct {
	*IntrospectHandler
}

func NewIntrospectEndpoint(params *IntrospectHandler) interfaces.Endpoint {
	return &IntrospectEndpoint{params}
}

func (ep *IntrospectEndpoint) MapEndpoint() {
	ep.Mux.Post("/oauth2/introspect", ep.handle())
}

func (ep *IntrospectEndpoint) handle() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result, err := ep.Dependents.OAuth.NewIntrospectionRequest(r.Context(), r, custom.NewEmptySession())
		if err != nil {
			ep.Dependents.OAuth.WriteIntrospectionError(r.Context(), w, err)
			return
		}

		ep.Dependents.OAuth.WriteIntrospectionResponse(r.Context(), w, result)
	}
}
