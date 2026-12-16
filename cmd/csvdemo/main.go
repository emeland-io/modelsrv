package main

import (
	"fmt"
	"os"

	"github.com/google/uuid"
	"go.emeland.io/modelsrv/pkg/csvexport"
	"go.emeland.io/modelsrv/pkg/events"
	"go.emeland.io/modelsrv/pkg/model"
	mdlctx "go.emeland.io/modelsrv/pkg/model/context"
	"go.emeland.io/modelsrv/pkg/model/iam"
)

func main() {
	m, err := model.NewModel(events.NewListSink())
	if err != nil {
		panic(err)
	}
	ident := iam.NewIdentity(uuid.MustParse("11111111-1111-1111-1111-111111111111"))
	ident.SetDisplayName("alice")
	ident.SetDescription("person")
	ident.GetAnnotations().Add("owner", "ops")
	if err := m.AddIdentity(ident); err != nil {
		panic(err)
	}
	ctx := mdlctx.NewContext(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	ctx.SetDisplayName("prod")
	if err := m.AddContext(ctx); err != nil {
		panic(err)
	}

	fmt.Println("--- ExportAll ---")
	if err := csvexport.ExportAll(os.Stdout, m); err != nil {
		panic(err)
	}
	fmt.Println("--- Export (eigene Tabelle) ---")
	if err := csvexport.Export(os.Stdout, csvexport.Table{
		Columns: []string{"clustername", "name", "podIP"},
		Rows:    [][]string{{"c1", "pod-a", "10.0.0.1"}},
	}); err != nil {
		panic(err)
	}
}
