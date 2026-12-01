package main

import (
	"bytes"
	_ "embed"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/template"
)

//go:embed handler.tmpl
var handlerTemplate string

//go:embed type.tmpl
var typeTemplate string

//go:embed client.tmpl
var clientTemplate string

//go:embed client_test.tmpl
var clientTestTemplate string

//go:embed model_store_test.tmpl
var modelStoreTestTemplate string

//go:embed replication_decode.tmpl
var replicationDecodeTemplate string

//go:embed replication_encode.tmpl
var replicationEncodeTemplate string

//go:embed server_handler.tmpl
var serverHandlerTemplate string

//go:embed convert_from.tmpl
var convertFromTemplate string

//go:embed convert_to.tmpl
var convertToTemplate string

type convertGenData struct {
	Imports []string
	Specs   []convertGenSpec
}

type convertGenSpec struct {
	TypeSpec
	HasDisplayName      bool
	HasSummary          bool
	HasDescription      bool
	HasHash             bool
	HasAnnotations      bool
	IamStyleDescription bool
	// ExtraScalarFields are scalar fields (string/int/bool) beyond the well-known
	// DisplayName/Summary/Description/Hash set. The convert generator emits
	// FromDto/ToDto code for each, honoring Optional (pointer DTO) fields.
	ExtraScalarFields []scalarField
	// SliceScalarFields are slice-of-scalar fields (e.g. []string). The wire DTO carries
	// a *[]T for optional slices; FromDto/ToDto copy the slice nil-safely.
	SliceScalarFields []sliceScalarField
	// RefField, when non-nil, is the single type-reference field (e.g. Node.nodeType ->
	// TypeRef). The convert generator emits the SetTypeRef(&Ref{...}) call with a nil-safe
	// model lookup on FromDto and the id read-back on ToDto.
	RefField *refConvertField
	// OptionalRefFields are optional single-object references (wire uuid pointer -> domain
	// *Ref), e.g. OrgUnit.parent or Identity.orgUnit. Only same-package refs whose uuid
	// field is declared in model_defs.go are included.
	OptionalRefFields []optionalRefConvertField
}

// optionalRefConvertField describes an optional reference field: the wire DTO carries a
// *uuid, the domain a *Ref. FromDto sets the ref (resolving the object when the model has
// it); ToDto emits the effective id when it is not uuid.Nil.
type optionalRefConvertField struct {
	WireField        string // DTO field name (e.g. "Parent")
	RefGoType        string // qualified ref type (e.g. "iam.OrgUnitRef")
	RefIDField       string // id field on the ref struct (e.g. "OrgUnitId")
	EmbedField       string // resolved-object field on the ref struct (e.g. "OrgUnit")
	EmbedGoType      string // qualified resolved-object type (e.g. "iam.OrgUnit")
	SetRefMethod     string // domain setter taking the *Ref (e.g. "SetParent")
	ModelLookup      string // model.Model lookup by id (e.g. "GetOrgUnitById")
	DomainIDGetter   string // when set, domain getter returning the effective id (e.g. "GetParentId")
	GetRefMethod     string // otherwise, domain getter returning the *Ref (e.g. "GetOrgUnit")
	ResourceIDGetter string // id getter on the resolved object (e.g. "GetOrgUnitId")
}

// scalarField describes a plain scalar field for the convert templates.
type scalarField struct {
	Name     string // domain accessor name (e.g. "Owner" -> GetOwner/SetOwner); also the DTO field name
	GoType   string // domain accessor type (e.g. "string", "int", "bool")
	Optional bool   // when true, the wire DTO field is a pointer and needs nil-safe handling
}

// sliceScalarField describes a []scalar field (e.g. []string) for the convert templates.
type sliceScalarField struct {
	Name     string // domain accessor name; also the DTO field name
	ElemType string // element type (e.g. "string")
	Optional bool   // when true, the wire DTO field is *[]T and needs nil-safe handling
}

// refConvertField describes a single type-reference field (wire uuid property that maps to
// a domain *Ref). It carries everything the convert templates need to emit the
// SetTypeRef(&Ref{IDField: id, Embed: lookup}) call and the id read-back.
type refConvertField struct {
	WireField      string // DTO field name carrying the uuid (e.g. "NodeType")
	RefGoType      string // qualified domain ref type (e.g. "node.NodeTypeRef")
	RefIDField     string // id field on the ref struct (e.g. "NodeTypeId")
	EmbedField     string // resolved-object field on the ref struct (e.g. "NodeType")
	EmbedGoType    string // qualified type of the resolved object (e.g. "node.NodeType")
	SetRefMethod   string // domain setter for the ref (e.g. "SetTypeRef")
	ModelLookup    string // model.Model method resolving the id (e.g. "GetNodeTypeById")
	DomainIDGetter string // domain getter for the id (e.g. "GetNodeTypeId")
}

// Zero returns the Go zero-value literal for the field's type, used by the ToDto
// template to decide whether an optional field should be emitted.
func (s scalarField) Zero() string {
	switch s.GoType {
	case "string":
		return `""`
	case "bool":
		return "false"
	default:
		// numeric types
		return "0"
	}
}

func main() {
	mode := flag.String("mode", "code", "generation mode: \"code\" (Go domain/DTO/convert code, default) or \"spec\" (regenerate the OpenAPI spec's migrated schema blocks in place, run before oapi-codegen)")
	flag.Parse()

	if *mode == "spec" {
		if err := runSpecMerge(); err != nil {
			fmt.Fprintf(os.Stderr, "spec merge: %v\n", err)
			os.Exit(1)
		}
		return
	}

	funcMap := buildTemplateFuncMap()

	tmpl := template.Must(template.New("type").Funcs(funcMap).Parse(typeTemplate))
	handlerTmpl := template.Must(template.New("handler").Funcs(funcMap).Parse(handlerTemplate))
	clientTmpl := template.Must(template.New("client").Funcs(funcMap).Parse(clientTemplate))
	clientTestTmpl := template.Must(template.New("client_test").Funcs(funcMap).Parse(clientTestTemplate))
	modelStoreTestTmpl := template.Must(template.New("model_store_test").Funcs(funcMap).Parse(modelStoreTestTemplate))

	_, genFile, _, ok := runtime.Caller(0)
	if !ok {
		fmt.Fprintln(os.Stderr, "runtime.Caller failed")
		os.Exit(1)
	}
	baseDir := filepath.Clean(filepath.Join(filepath.Dir(genFile), "../../pkg/model"))

	for _, spec := range allTypes {
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, spec); err != nil {
			fmt.Fprintf(os.Stderr, "Error executing template for %s: %v\n", spec.Name, err)
			os.Exit(1)
		}

		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting code for %s: %v\n", spec.Name, err)
			os.Exit(1)
		}

		outDir := filepath.Join(baseDir, spec.Dir)
		if err := os.MkdirAll(outDir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "mkdir %s: %v\n", outDir, err)
			os.Exit(1)
		}
		filename := filepath.Join(outDir, fmt.Sprintf("%s_gen.go", strings.ToLower(spec.Name)))
		if err := os.WriteFile(filename, formatted, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing file %s: %v\n", filename, err)
			os.Exit(1)
		}

		fmt.Printf("Generated %s\n", filename)
	}

	for _, spec := range allTypes {
		if !spec.HasHandler {
			continue
		}

		var buf bytes.Buffer
		if err := handlerTmpl.Execute(&buf, spec); err != nil {
			fmt.Fprintf(os.Stderr, "Error executing handler template for %s: %v\n", spec.Name, err)
			os.Exit(1)
		}

		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting handler code for %s: %v\n", spec.Name, err)
			os.Exit(1)
		}

		filename := filepath.Join(baseDir, fmt.Sprintf("handlers_%s_gen.go", strings.ToLower(spec.Name)))
		if err := os.WriteFile(filename, formatted, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing handler file %s: %v\n", filename, err)
			os.Exit(1)
		}

		fmt.Printf("Generated %s\n", filename)
	}

	// --- Generate client wrapper methods ---
	clientDir := filepath.Clean(filepath.Join(filepath.Dir(genFile), "../../pkg/client"))
	{
		var buf bytes.Buffer
		if err := clientTmpl.Execute(&buf, allTypes); err != nil {
			fmt.Fprintf(os.Stderr, "Error executing client template: %v\n", err)
			os.Exit(1)
		}
		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting client code: %v\n%s\n", err, buf.String())
			os.Exit(1)
		}
		filename := filepath.Join(clientDir, "client_gen.go")
		if err := os.WriteFile(filename, formatted, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", filename, err)
			os.Exit(1)
		}
		fmt.Printf("Generated %s\n", filename)
	}

	// --- Generate client integration test ---
	{
		var buf bytes.Buffer
		if err := clientTestTmpl.Execute(&buf, allTypes); err != nil {
			fmt.Fprintf(os.Stderr, "Error executing client_test template: %v\n", err)
			os.Exit(1)
		}
		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting client_test code: %v\n%s\n", err, buf.String())
			os.Exit(1)
		}
		filename := filepath.Join(clientDir, "client_gen_test.go")
		if err := os.WriteFile(filename, formatted, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", filename, err)
			os.Exit(1)
		}
		fmt.Printf("Generated %s\n", filename)
	}

	// --- Generate model store integration tests ---
	{
		var buf bytes.Buffer
		if err := modelStoreTestTmpl.Execute(&buf, allTypes); err != nil {
			fmt.Fprintf(os.Stderr, "Error executing model_store_test template: %v\n", err)
			os.Exit(1)
		}
		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting model_store_test code: %v\n%s\n", err, buf.String())
			os.Exit(1)
		}
		filename := filepath.Join(baseDir, "model_store_gen_test.go")
		if err := os.WriteFile(filename, formatted, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", filename, err)
			os.Exit(1)
		}
		fmt.Printf("Generated %s\n", filename)
	}

	oapiDir := filepath.Clean(filepath.Join(filepath.Dir(genFile), "../../internal/oapi"))
	replicationTmpl := template.Must(template.New("replication_decode").Parse(replicationDecodeTemplate))
	replicationEncodeTmpl := template.Must(template.New("replication_encode").Parse(replicationEncodeTemplate))
	serverHandlerTmpl := template.Must(template.New("server_handler").Parse(serverHandlerTemplate))
	convertFromTmpl := template.Must(template.New("convert_from").Parse(convertFromTemplate))
	convertToTmpl := template.Must(template.New("convert_to").Parse(convertToTemplate))

	writeOapi := func(name string, tmpl *template.Template, data any) {
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, data); err != nil {
			fmt.Fprintf(os.Stderr, "Error executing %s template: %v\n", name, err)
			os.Exit(1)
		}
		formatted, err := format.Source(buf.Bytes())
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error formatting %s: %v\n%s\n", name, err, buf.String())
			os.Exit(1)
		}
		filename := filepath.Join(oapiDir, name)
		if err := os.WriteFile(filename, formatted, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", filename, err)
			os.Exit(1)
		}
		fmt.Printf("Generated %s\n", filename)
	}

	writeOapi("replication_decode_gen.go", replicationTmpl, allTypes)
	writeOapi("replication_encode_gen.go", replicationEncodeTmpl, buildReplicationEncodeGenData())
	writeOapi("server_handlers_gen.go", serverHandlerTmpl, allTypes)
	writeOapi("convert_from_wire_gen.go", convertFromTmpl, buildConvertFromGenData())
	writeOapi("convert_dto_encode_gen.go", convertToTmpl, buildConvertToGenData())

	// Generate the wire DTO structs that oapi-codegen does not emit (replication-only
	// resources like Node and Finding). Driven by the same annotated structs via their
	// OpenAPI-schema view, so adding a field to model_defs.go updates the DTO too.
	{
		defsDir, err := modelDefsPath()
		if err != nil {
			fmt.Fprintf(os.Stderr, "wire DTO: %v\n", err)
			os.Exit(1)
		}
		schemas, err := loadResourceSchemas(defsDir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "wire DTO: loading schemas: %v\n", err)
			os.Exit(1)
		}
		src := emitWireDTOFile(buildWireDTOs(schemas))
		formatted, err := format.Source([]byte(src))
		if err != nil {
			fmt.Fprintf(os.Stderr, "wire DTO: formatting: %v\n%s\n", err, src)
			os.Exit(1)
		}
		filename := filepath.Join(oapiDir, "wire_dto_gen.go")
		if err := os.WriteFile(filename, formatted, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing %s: %v\n", filename, err)
			os.Exit(1)
		}
		fmt.Printf("Generated %s\n", filename)
	}
}

type replicationEncodeGenData struct {
	Imports []string
	Specs   []TypeSpec
}

// buildReplicationEncodeGenData collects the types that flow through replication
// (i.e. have an events.ResourceType and a domain package) for replication_encode.tmpl.
func buildReplicationEncodeGenData() replicationEncodeGenData {
	var specs []TypeSpec
	base := map[string]string{}
	for _, spec := range allTypes {
		if spec.EventsResource == "" || spec.DomainPkgImport == "" {
			continue
		}
		specs = append(specs, spec)
		base[spec.DomainPkgImport] = spec.DomainPkgAlias
	}
	return replicationEncodeGenData{
		Imports: formatImportLines(base, nil),
		Specs:   specs,
	}
}

func buildConvertFromGenData() convertGenData {
	data := buildConvertSpecs()
	data.Imports = formatImportLines(map[string]string{
		"fmt":                              "",
		"github.com/google/uuid":           "uuid",
		"go.emeland.io/modelsrv/pkg/model": "model",
	}, data.Specs)
	return data
}

func buildConvertToGenData() convertGenData {
	data := buildConvertSpecs()
	base := map[string]string{}
	for _, spec := range data.Specs {
		base[spec.DomainPkgImport] = spec.DomainPkgAlias
		if spec.RefField != nil || len(spec.OptionalRefFields) > 0 {
			// Ref read-back compares the id against uuid.Nil.
			base["github.com/google/uuid"] = "uuid"
		}
	}
	data.Imports = formatImportLines(base, data.Specs)
	return data
}

func buildConvertSpecs() convertGenData {
	var specs []convertGenSpec
	for _, spec := range allTypes {
		if spec.SkipConvert || spec.DomainPkgImport == "" {
			continue
		}
		cgs := convertGenSpec{TypeSpec: spec}
		handledStringFields := map[string]bool{
			"DisplayName": true,
			"Summary":     true,
			"Description": true,
			"Hash":        true,
		}
		for _, f := range spec.Fields {
			switch f.Name {
			case "DisplayName":
				cgs.HasDisplayName = true
			case "Summary":
				cgs.HasSummary = true
			case "Description":
				cgs.HasDescription = true
			case "Hash":
				cgs.HasHash = true
			case "Annotations":
				cgs.HasAnnotations = true
			default:
				switch {
				case isScalarConvertType(f.Type) && !handledStringFields[f.Name]:
					cgs.ExtraScalarFields = append(cgs.ExtraScalarFields, scalarField{
						Name:     f.Name,
						GoType:   f.Type,
						Optional: f.Optional,
					})
				case isSliceScalarConvertType(f.Type):
					cgs.SliceScalarFields = append(cgs.SliceScalarFields, sliceScalarField{
						Name:     f.Name,
						ElemType: f.Type[len("[]"):],
						Optional: f.Optional,
					})
				}
			}
		}
		// A single type-reference link (wire uuid -> domain *Ref) is generatable; build the
		// ref convert descriptor from the TypeRefLink wiring. Types with other relational
		// shapes (ParentLink, RefByRefs, slice-of-ref) remain SkipConvert and are not reached
		// here because SkipConvert is checked above.
		if trl := spec.TypeRefLink; trl != nil {
			cgs.RefField = &refConvertField{
				WireField:      trl.EmbedFieldName,
				RefGoType:      spec.DomainPkgAlias + "." + trl.RefTypeName,
				RefIDField:     trl.RefIDFieldName,
				EmbedField:     trl.EmbedFieldName,
				EmbedGoType:    spec.DomainPkgAlias + "." + trl.ResourceTypeName,
				SetRefMethod:   "Set" + trl.FieldName,
				ModelLookup:    trl.ModelLookupByID,
				DomainIDGetter: trl.ResourceIDGetter,
			}
		}
		cgs.OptionalRefFields = buildOptionalRefFields(spec)
		if spec.Dir == "iam" {
			cgs.IamStyleDescription = true
		}
		specs = append(specs, cgs)
	}
	return convertGenData{Specs: specs}
}

// isScalarConvertType reports whether a domain field type is a plain scalar that the
// convert generator can map to/from a wire DTO field automatically. Ref types, slices,
// maps, pointers and named struct types are excluded (they need hand-written converters
// or a SkipConvert type).
// isSliceScalarConvertType reports whether a domain field type is a slice of a plain scalar
// (e.g. []string, []int) that the convert generator can copy automatically. Slices of refs,
// uuids, or named structs are excluded (they need hand-written converters).
func isSliceScalarConvertType(goType string) bool {
	if len(goType) < 2 || goType[0] != '[' || goType[1] != ']' {
		return false
	}
	return isScalarConvertType(goType[2:])
}

func isScalarConvertType(goType string) bool {
	switch goType {
	case "string",
		"bool",
		"int", "int32", "int64",
		"uint", "uint32", "uint64",
		"float32", "float64":
		return true
	default:
		return false
	}
}

func formatImportLines(base map[string]string, specs []convertGenSpec) []string {
	aliasByImport := make(map[string]string, len(base)+len(specs))
	for path, alias := range base {
		aliasByImport[path] = alias
	}
	for _, spec := range specs {
		aliasByImport[spec.DomainPkgImport] = spec.DomainPkgAlias
	}
	imports := make([]string, 0, len(aliasByImport))
	for path, alias := range aliasByImport {
		if alias == "" {
			imports = append(imports, `"`+path+`"`)
		} else {
			imports = append(imports, alias+` "`+path+`"`)
		}
	}
	for i := 0; i < len(imports); i++ {
		for j := i + 1; j < len(imports); j++ {
			if imports[j] < imports[i] {
				imports[i], imports[j] = imports[j], imports[i]
			}
		}
	}
	return imports
}

// buildOptionalRefFields derives the optional single-object reference fields of a type:
// domain fields of a same-package *XRef type whose uuid counterpart is declared in
// model_defs.go. A ParentLink supplies its explicit names; other fields follow the
// XRef{X, XId} / GetXId / GetXById convention.
func buildOptionalRefFields(spec TypeSpec) []optionalRefConvertField {
	var out []optionalRefConvertField
	for _, f := range spec.Fields {
		if !spec.WireUUIDFields[f.Name] || !strings.HasPrefix(f.Type, "*") || !strings.HasSuffix(f.Type, "Ref") {
			continue
		}
		refType := strings.TrimPrefix(f.Type, "*")
		if strings.Contains(refType, ".") {
			continue // cross-package refs need hand-written converters
		}
		if pl := spec.ParentLink; pl != nil && pl.FieldName == f.Name {
			out = append(out, optionalRefConvertField{
				WireField:        f.Name,
				RefGoType:        spec.DomainPkgAlias + "." + pl.RefTypeName,
				RefIDField:       pl.RefIDFieldName,
				EmbedField:       pl.EmbedFieldName,
				EmbedGoType:      spec.DomainPkgAlias + "." + pl.ResourceTypeName,
				SetRefMethod:     "Set" + f.Name,
				ModelLookup:      pl.ModelLookupByID,
				DomainIDGetter:   "Get" + f.Name + "Id",
				ResourceIDGetter: pl.ResourceIDGetter,
			})
			continue
		}
		if f.SkipAccessor {
			continue // no Get/Set accessor to map through
		}
		target := strings.TrimSuffix(refType, "Ref")
		out = append(out, optionalRefConvertField{
			WireField:        f.Name,
			RefGoType:        spec.DomainPkgAlias + "." + refType,
			RefIDField:       target + "Id",
			EmbedField:       target,
			EmbedGoType:      spec.DomainPkgAlias + "." + target,
			SetRefMethod:     "Set" + f.Name,
			ModelLookup:      "Get" + target + "ById",
			GetRefMethod:     "Get" + f.Name,
			ResourceIDGetter: "Get" + target + "Id",
		})
	}
	return out
}
