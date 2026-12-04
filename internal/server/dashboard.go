package server

import (
	"net/http"
	"time"

	"github.com/guohai/server-status/internal/store"
)

func (api *API) dashboard(response http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	options := store.DashboardOptions{Environment: query.Get("environment"), Tag: query.Get("tag")}
	ctx, cancel := contextWithTimeout(request, 10*time.Second)
	defer cancel()
	dashboard, err := api.store.GetDashboard(ctx, options)
	if err != nil {
		api.logger.Error("load operations dashboard", "error", err)
		writeError(response, http.StatusInternalServerError, "cannot load operations dashboard")
		return
	}
	writeJSON(response, http.StatusOK, dashboard)
}
