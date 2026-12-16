// Package csvexport writes modelsrv resources as CSV.
//
// ExportAll dumps every resource with the landscape columns the file sensor
// already reads (resourcetype, uuid, displayname, description, annotations).
// An injector that needs a different shape projects resources into its own
// table and passes that to Export. Serving a particular export over HTTP
// belongs to the injector, not to this server.
package csvexport

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"

	"github.com/google/uuid"
	"go.emeland.io/modelsrv/pkg/events"
	"go.emeland.io/modelsrv/pkg/model"
	"go.emeland.io/modelsrv/pkg/model/annotations"
)

// DefaultColumns returns the landscape CSV header. The file sensor maps these
// names back onto documents, so a dump from ExportAll round-trips.
func DefaultColumns() []string {
	return []string{"resourcetype", "uuid", "displayname", "description", "annotations"}
}

// Table is a caller-built CSV. Columns is the header; every row has the same
// number of fields. Injectors fill this from whatever DTO they project out of
// the model.
type Table struct {
	Columns []string
	Rows    [][]string
}

// Export writes table. The whole table is validated before the first write, so
// a row whose length differs from the header is an error and writes nothing.
// An I/O error from w can still leave partial output.
func Export(w io.Writer, table Table) error {
	if w == nil {
		return fmt.Errorf("csvexport: nil writer")
	}
	if len(table.Columns) == 0 {
		return fmt.Errorf("csvexport: no columns")
	}
	for i, row := range table.Rows {
		if len(row) != len(table.Columns) {
			return fmt.Errorf("csvexport: row %d has %d fields, want %d", i, len(row), len(table.Columns))
		}
	}
	cw := csv.NewWriter(w)
	if err := cw.Write(table.Columns); err != nil {
		return err
	}
	for _, row := range table.Rows {
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ExportAll writes every resource in m using DefaultColumns. Rows are ordered
// by resource type, then by id. An empty model writes the header only.
func ExportAll(w io.Writer, m model.Model) error {
	if m == nil {
		return fmt.Errorf("csvexport: nil model")
	}
	var rows [][]string
	lists := []struct {
		kind events.ResourceType
		load func() ([]resource, error)
	}{
		{events.NodeResource, list(m.GetNodes)},
		{events.NodeTypeResource, list(m.GetNodeTypes)},
		{events.ContextResource, list(m.GetContexts)},
		{events.ContextTypeResource, list(m.GetContextTypes)},
		{events.SystemResource, list(m.GetSystems)},
		{events.SystemInstanceResource, list(m.GetSystemInstances)},
		{events.APIResource, list(m.GetApis)},
		{events.APIInstanceResource, list(m.GetApiInstances)},
		{events.ComponentResource, list(m.GetComponents)},
		{events.ComponentInstanceResource, list(m.GetComponentInstances)},
		{events.FindingResource, list(m.GetFindings)},
		{events.FindingTypeResource, list(m.GetFindingTypes)},
		{events.ArtifactResource, list(m.GetArtifacts)},
		{events.ArtifactInstanceResource, list(m.GetArtifactInstances)},
		{events.OrgUnitResource, list(m.GetOrgUnits)},
		{events.GroupResource, list(m.GetGroups)},
		{events.IdentityResource, list(m.GetIdentities)},
		{events.PermissionSpecResource, list(m.GetPermissionSpecs)},
		{events.RoleSpecResource, list(m.GetRoleSpecs)},
		{events.PermissionResource, list(m.GetPermissions)},
		{events.RoleResource, list(m.GetRoles)},
		{events.BindingResource, list(m.GetBindings)},
		{events.ProductResource, list(m.GetProducts)},
		{events.FilterRuleResource, list(m.GetFilterRules)},
		{events.MergeRuleResource, list(m.GetMergeRules)},
		{events.CapabilityResource, list(m.GetCapabilities)},
		{events.ParameterResource, list(m.GetParameters)},
		{events.ValidValueResource, list(m.GetValidValues)},
		{events.CapabilityVersionResource, list(m.GetCapabilityVersions)},
		{events.VariantResource, list(m.GetVariants)},
		{events.DependencyResource, list(m.GetDependencies)},
		{events.OrderResource, list(m.GetOrders)},
		{events.OrderItemResource, list(m.GetOrderItems)},
		{events.BoundValueResource, list(m.GetBoundValues)},
		{events.CapacityResourceTypeResource, list(m.GetCapacityResourceTypes)},
		{events.CapacityResource, list(m.GetCapacities)},
		{events.MetricResource, list(m.GetMetrics)},
		{events.ThresholdResource, list(m.GetThresholds)},
		{events.MetricInstanceResource, list(m.GetMetricInstances)},
		{events.MetricValueResource, list(m.GetMetricValues)},
	}
	for _, src := range lists {
		items, err := src.load()
		if err != nil {
			return fmt.Errorf("csvexport: list %s: %w", src.kind, err)
		}
		for _, item := range items {
			row, err := rowFor(src.kind, item)
			if err != nil {
				return err
			}
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i][0] != rows[j][0] {
			return rows[i][0] < rows[j][0]
		}
		return rows[i][1] < rows[j][1]
	})
	return Export(w, Table{Columns: DefaultColumns(), Rows: rows})
}

type resource interface {
	GetResourceId() uuid.UUID
	GetResourceName() string
}

func list[T resource](fn func() ([]T, error)) func() ([]resource, error) {
	return func() ([]resource, error) {
		items, err := fn()
		if err != nil {
			return nil, err
		}
		out := make([]resource, 0, len(items))
		for _, item := range items {
			if any(item) == nil {
				continue
			}
			out = append(out, item)
		}
		return out, nil
	}
}

func rowFor(kind events.ResourceType, r resource) ([]string, error) {
	desc := ""
	if d, ok := r.(interface{ GetDescription() string }); ok {
		desc = d.GetDescription()
	}
	var annSrc annotations.Annotations
	if a, ok := r.(interface {
		GetAnnotations() annotations.Annotations
	}); ok {
		annSrc = a.GetAnnotations()
	}
	ann, err := annotationsJSON(annSrc)
	if err != nil {
		return nil, fmt.Errorf("csvexport: annotations for %s %s: %w", kind, r.GetResourceId(), err)
	}
	return []string{kind.String(), r.GetResourceId().String(), r.GetResourceName(), desc, ann}, nil
}

func annotationsJSON(a annotations.Annotations) (string, error) {
	if a == nil {
		return "", nil
	}
	rec := map[string]string{}
	for k := range a.GetKeys() {
		rec[k] = a.GetValue(k)
	}
	if len(rec) == 0 {
		return "", nil
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
