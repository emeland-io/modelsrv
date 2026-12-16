package csvexport_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.emeland.io/modelsrv/pkg/csvexport"
	"go.emeland.io/modelsrv/pkg/events"
	"go.emeland.io/modelsrv/pkg/ingress"
	"go.emeland.io/modelsrv/pkg/model"
	mdlctx "go.emeland.io/modelsrv/pkg/model/context"
	"go.emeland.io/modelsrv/pkg/model/iam"
)

func TestExportAllRoundTripsLandscapeColumns(t *testing.T) {
	m := newModel(t)
	id := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	ident := iam.NewIdentity(id)
	ident.SetDisplayName("alice")
	ident.SetDescription("person")
	ident.GetAnnotations().Add("owner", "ops")
	require.NoError(t, m.AddIdentity(ident))

	ctxID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	ctx := mdlctx.NewContext(ctxID)
	ctx.SetDisplayName("prod")
	require.NoError(t, m.AddContext(ctx))

	var buf bytes.Buffer
	require.NoError(t, csvexport.ExportAll(&buf, m))

	docs, err := ingress.DecodeCSVDocuments(buf.Bytes(), ingress.ParseOptions{})
	require.NoError(t, err)
	require.Len(t, docs, 2)

	byKind := map[events.ResourceType]ingress.Document{}
	for _, doc := range docs {
		byKind[events.ResourceType(doc.Kind)] = doc
	}

	gotID := byKind[events.IdentityResource]
	require.Equal(t, "alice", gotID.Spec["displayName"])
	require.Equal(t, "person", gotID.Spec["description"])
	require.Equal(t, id.String(), gotID.Spec["identityId"])
	require.Equal(t, map[string]any{"owner": "ops"}, gotID.Spec["annotations"])

	gotCtx := byKind[events.ContextResource]
	require.Equal(t, "prod", gotCtx.Spec["displayName"])
	require.Equal(t, ctxID.String(), gotCtx.Spec["contextId"])
	_, hasDesc := gotCtx.Spec["description"]
	require.False(t, hasDesc)
}

func TestExportAllEmptyModelWritesHeaderOnly(t *testing.T) {
	var buf bytes.Buffer
	require.NoError(t, csvexport.ExportAll(&buf, newModel(t)))
	require.Equal(t, "resourcetype,uuid,displayname,description,annotations\n", buf.String())
}

func TestExportWritesCallerTable(t *testing.T) {
	var buf bytes.Buffer
	err := csvexport.Export(&buf, csvexport.Table{
		Columns: []string{"clustername", "name", "podIP"},
		Rows:    [][]string{{"c1", "pod-a", "10.0.0.1"}},
	})
	require.NoError(t, err)
	require.Equal(t, "clustername,name,podIP\nc1,pod-a,10.0.0.1\n", buf.String())
}

func TestExportRejectsShortRowWithoutWriting(t *testing.T) {
	var buf bytes.Buffer
	err := csvexport.Export(&buf, csvexport.Table{
		Columns: []string{"a", "b"},
		Rows:    [][]string{{"only-one"}},
	})
	require.Error(t, err)
	require.Empty(t, buf.String())
}

func TestExportRejectsShortRowAfterLargeOutput(t *testing.T) {
	rows := make([][]string, 0, 1001)
	for range 1000 {
		rows = append(rows, []string{"aaaaaaaa", "bbbbbbbb"})
	}
	rows = append(rows, []string{"only-one"})

	var buf bytes.Buffer
	err := csvexport.Export(&buf, csvexport.Table{
		Columns: []string{"a", "b"},
		Rows:    rows,
	})

	require.Error(t, err)
	require.Zero(t, buf.Len(), "Export wrote %d bytes before failing", buf.Len())
}

func TestExportAllNilModel(t *testing.T) {
	err := csvexport.ExportAll(&bytes.Buffer{}, nil)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "nil model"))
}

func newModel(t *testing.T) model.Model {
	t.Helper()
	m, err := model.NewModel(events.NewListSink())
	require.NoError(t, err)
	return m
}
