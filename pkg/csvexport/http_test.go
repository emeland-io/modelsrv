package csvexport_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"go.emeland.io/modelsrv/pkg/authz"
	"go.emeland.io/modelsrv/pkg/csvexport"
)

func TestHTTP_ExportModel(t *testing.T) {
	h := csvexport.NewHandler(newModel(t), csvexport.HandlerOptions{})
	req := httptest.NewRequest(http.MethodGet, csvexport.Path, nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "text/csv; charset=utf-8", rr.Header().Get("Content-Type"))
	require.Contains(t, rr.Header().Get("Content-Disposition"), `filename="model.csv"`)
	require.Equal(t, "resourcetype,uuid,displayname,description,annotations\n", rr.Body.String())
}

func TestHTTP_HeadHasNoBody(t *testing.T) {
	h := csvexport.NewHandler(newModel(t), csvexport.HandlerOptions{})
	req := httptest.NewRequest(http.MethodHead, csvexport.Path, nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	require.Equal(t, http.StatusOK, rr.Code)
	require.Empty(t, rr.Body.String())
}

func TestHTTP_PostNotAllowed(t *testing.T) {
	h := csvexport.NewHandler(newModel(t), csvexport.HandlerOptions{})
	req := httptest.NewRequest(http.MethodPost, csvexport.Path, nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	require.Equal(t, http.StatusMethodNotAllowed, rr.Code)
	require.Equal(t, "GET, HEAD", rr.Header().Get("Allow"))
}

func TestHTTP_AuditorRequired(t *testing.T) {
	eval := authz.NewEvaluator(authz.Config{AuditorIdentity: "auditor"})
	h := csvexport.NewHandler(newModel(t), csvexport.HandlerOptions{Authz: eval})

	req := httptest.NewRequest(http.MethodGet, csvexport.Path, nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusForbidden, rr.Code)

	req = httptest.NewRequest(http.MethodGet, csvexport.Path, nil)
	req.Header.Set(authz.HeaderAuthSubject, "auditor")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	require.Equal(t, http.StatusOK, rr.Code)
}
