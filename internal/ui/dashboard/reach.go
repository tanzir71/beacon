package dashboard

import (
	"context"
	"net/http"

	"github.com/tanzir71/beacon/internal/links/reach"
)

type reachSnapshot func(context.Context) (reach.Snapshot, error)

func (dashboard *handler) serveReach(response http.ResponseWriter, request *http.Request) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		response.Header().Set("Allow", "GET, HEAD")
		http.Error(response, localizedMessage(request, "uiMethodNotAllowed"), http.StatusMethodNotAllowed)
		return
	}
	if dashboard.networkReach == nil {
		http.Error(response, localizedMessage(request, "paths.reachUnavailable"), http.StatusServiceUnavailable)
		return
	}
	snapshot, err := dashboard.networkReach(request.Context())
	if err != nil {
		http.Error(response, localizedMessage(request, "paths.reachUnavailable"), http.StatusServiceUnavailable)
		return
	}
	dashboard.serveJSON(response, request, snapshot)
}
