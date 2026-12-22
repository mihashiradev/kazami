package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/swaggest/jsonschema-go"
	"github.com/swaggest/openapi-go"
	"github.com/swaggest/openapi-go/openapi31"
)

// OpenAPI describes the API in the OpenAPI 3.1 format.
func OpenAPI() ([]byte, error) {
	r := openapi31.NewReflector()
	r.Spec.Info.WithTitle("Kazami").WithVersion("v1").
		WithDescription("API of the Kazami hub. Generated from the Go code, do not edit.")
	r.Spec.WithServers(openapi31.Server{URL: apiPrefix})
	r.Spec.SetHTTPBearerTokenSecurity("token", "kz_api_…", "API token from Settings → API")
	r.Spec.SetAPIKeySecurity("session", cookieSession, openapi.InCookie,
		"Session of a person. Requests that change something also need the "+headerCSRF+" header from GET /me")
	r.DefaultOptions = append(r.DefaultOptions,
		jsonschema.InterceptDefName(func(t reflect.Type, name string) string { return schemaName(t, name) }),
		jsonschema.InterceptProp(tidyProp))

	for _, rt := range (&api{}).routes() {
		oc, err := r.NewOperationContext(rt.method, rt.path)
		if err != nil {
			return nil, err
		}
		oc.SetTags(rt.tag)
		oc.SetSummary(rt.summary)
		switch rt.access {
		case personal, personalMFA, inOrgPerson, hubOwner:
			oc.AddSecurity("session")
		case inOrg, inProject:
			oc.AddSecurity("session")
			oc.AddSecurity("token")
		case tokenOrg:
			oc.AddSecurity("token")
		}
		if rt.access == hubOwner {
			oc.SetDescription("Only for owners of the first organization of the hub")
		}
		if rt.area != "" {
			oc.SetDescription("Permission: " + string(rt.area) + ":" + rt.level.String())
		}
		oc.AddReqStructure(rt.endpoint.in)
		switch _, noBody := rt.endpoint.out.(empty); {
		case noBody:
			oc.AddRespStructure(nil, openapi.WithHTTPStatus(http.StatusNoContent))
		case rt.endpoint.stream:
			oc.AddRespStructure(rt.endpoint.out, openapi.WithHTTPStatus(http.StatusOK), openapi.WithContentType("text/event-stream"))
		case rt.endpoint.file != "":
			oc.AddRespStructure(rt.endpoint.out, openapi.WithHTTPStatus(http.StatusOK), openapi.WithContentType(rt.endpoint.file))
		default:
			oc.AddRespStructure(rt.endpoint.out, openapi.WithHTTPStatus(http.StatusOK))
		}
		oc.AddRespStructure(errorBody{}, func(cu *openapi.ContentUnit) { cu.IsDefault = true })
		if err := r.AddOperation(oc); err != nil {
			return nil, err
		}
	}
	raw, err := json.MarshalIndent(r.Spec, "", "  ")
	return append(raw, '\n'), err
}

// schemaName turns Go names like "HttpapiLoginOut" into "Login".
func schemaName(t reflect.Type, name string) string {
	if i := strings.IndexByte(t.Name(), '['); i > 0 { // list[...account.SessionInfo] → SessionInfoList
		item := t.Name()[strings.LastIndexByte(t.Name(), '.')+1:]
		return strings.TrimSuffix(item, "]") + "List"
	}
	short := t.Name()
	if short == "" {
		return name
	}
	short = strings.ToUpper(short[:1]) + short[1:]
	return strings.TrimSuffix(short, "Out")
}

// tidyProp brings a field closer to the real JSON: fields without "omitempty" are always there,
// lists and maps are never null, and enums of numbers hold numbers.
func tidyProp(p jsonschema.InterceptPropParams) error {
	if !p.Processed || p.ParentSchema == nil {
		return nil
	}
	tag, ok := p.Field.Tag.Lookup("json")
	if ok && !strings.Contains(tag, ",omitempty") && !slices.Contains(p.ParentSchema.Required, p.Name) {
		p.ParentSchema.Required = append(p.ParentSchema.Required, p.Name)
	}
	if kind := p.Field.Type.Kind(); kind == reflect.Slice || kind == reflect.Map {
		p.PropertySchema.RemoveType(jsonschema.Null)
	}
	if p.PropertySchema.HasType(jsonschema.Integer) {
		for i, v := range p.PropertySchema.Enum {
			n, err := strconv.Atoi(fmt.Sprint(v))
			if err != nil {
				return err
			}
			p.PropertySchema.Enum[i] = n
		}
	}
	return nil
}
