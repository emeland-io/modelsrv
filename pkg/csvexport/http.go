package csvexport

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"

	"go.emeland.io/modelsrv/pkg/authz"
	"go.emeland.io/modelsrv/pkg/model"
)

// Path is the HTTP route that serves ExportAll.
const Path = "/export-model"

// HandlerOptions configures the model CSV handler.
type HandlerOptions struct {
	// Authz, when non-nil, requires an auditor principal. The server only
	// supplies this when --trust-auth-headers is set; nil means open access
	// (dev/test, matching the rest of the API).
	Authz *authz.Evaluator
}

// NewHandler serves the whole model as CSV via ExportAll.
func NewHandler(m model.Model, opts HandlerOptions) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if opts.Authz != nil {
			p := authz.Principal{
				Subject:       r.Header.Get(authz.HeaderAuthSubject),
				Groups:        authz.ParseGroups(r.Header.Get(authz.HeaderAuthGroups)),
				AuditorHeader: strings.EqualFold(r.Header.Get(authz.HeaderAuthAuditor), "true"),
			}
			if !opts.Authz.IsAuditor(p) {
				http.Error(w, "forbidden: auditor required for model export", http.StatusForbidden)
				return
			}
		}

		var buf bytes.Buffer
		if err := ExportAll(&buf, m); err != nil {
			http.Error(w, fmt.Sprintf("failed to export model: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="model.csv"`)
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write(buf.Bytes())
	})
}
