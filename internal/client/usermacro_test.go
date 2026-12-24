package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gringolito/terraform-provider-zabbix/internal/client"
)

// newCapturingClient returns a client whose server answers method with result
// and decodes that request's params into params.
func newCapturingClient(t *testing.T, method string, result any, params *map[string]any) client.Client {
	t.Helper()
	var ch captureHandler
	ch.inner = func(w http.ResponseWriter, _ *http.Request) {
		var req struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(ch.body, &req)
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "apiinfo.version":
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": "7.0.0", "id": 1})
		case method:
			if err := json.Unmarshal(req.Params, params); err != nil {
				t.Errorf("decode params: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "result": result, "id": 1})
		default:
			http.Error(w, "unexpected method: "+req.Method, http.StatusBadRequest)
		}
	}
	srv := rpcServer(t, ch.ServeHTTP)
	c, err := client.New(context.Background(), srv.URL, "tok")
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

func strPtr(s string) *string { return &s }

// ---- GlobalMacroCreate ----

func TestGlobalMacroCreate_Success(t *testing.T) {
	t.Parallel()
	var params map[string]any
	c := newCapturingClient(t, "usermacro.createglobal", map[string]any{"globalmacroids": []string{"12"}}, &params)
	id, err := client.GlobalMacroCreate(t.Context(), c, client.GlobalMacro{
		Macro:       "{$SNMP_COMMUNITY}",
		Value:       strPtr("s3cret"),
		Type:        client.MacroTypeSecret,
		Description: "community",
	})
	if err != nil {
		t.Fatalf("GlobalMacroCreate: %v", err)
	}
	if id != "12" {
		t.Errorf("id = %q, want %q", id, "12")
	}
	want := map[string]any{"macro": "{$SNMP_COMMUNITY}", "value": "s3cret", "type": float64(1), "description": "community"}
	for k, v := range want {
		if params[k] != v {
			t.Errorf("params[%q] = %#v, want %#v", k, params[k], v)
		}
	}
	if _, ok := params["globalmacroid"]; ok {
		t.Error("create must not send globalmacroid")
	}
}

func TestGlobalMacroCreate_EmptyIDs(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, map[string]http.HandlerFunc{
		"usermacro.createglobal": rpcOK(t, map[string]any{"globalmacroids": []string{}}),
	})
	if _, err := client.GlobalMacroCreate(t.Context(), c, client.GlobalMacro{Macro: "{$A}", Value: strPtr("")}); err == nil {
		t.Fatal("expected error for empty globalmacroids, got nil")
	}
}

func TestGlobalMacroCreate_ErrorEnvelope(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, map[string]http.HandlerFunc{
		"usermacro.createglobal": rpcErr(t, client.ErrCodeInvalidParams, "Macro already exists."),
	})
	if _, err := client.GlobalMacroCreate(t.Context(), c, client.GlobalMacro{Macro: "{$A}", Value: strPtr("")}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---- GlobalMacroGet ----

func TestGlobalMacroGet_Text(t *testing.T) {
	t.Parallel()
	var params map[string]any
	c := newCapturingClient(t, "usermacro.get", []map[string]any{
		{"globalmacroid": "3", "macro": "{$A}", "value": "v", "description": "d", "type": "0"},
	}, &params)
	m, err := client.GlobalMacroGet(t.Context(), c, "3")
	if err != nil {
		t.Fatalf("GlobalMacroGet: %v", err)
	}
	if m == nil || m.ID != "3" || m.Macro != "{$A}" || m.Value == nil || *m.Value != "v" || m.Type != client.MacroTypeText || m.Description != "d" {
		t.Errorf("unexpected macro: %+v", m)
	}
	if params["globalmacro"] != true {
		t.Errorf("params[globalmacro] = %#v, want true", params["globalmacro"])
	}
}

func TestGlobalMacroGet_SecretHasNilValue(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, map[string]http.HandlerFunc{
		"usermacro.get": rpcOK(t, []map[string]any{
			{"globalmacroid": "3", "macro": "{$A}", "description": "", "type": "1"},
		}),
	})
	m, err := client.GlobalMacroGet(t.Context(), c, "3")
	if err != nil {
		t.Fatalf("GlobalMacroGet: %v", err)
	}
	if m == nil || m.Type != client.MacroTypeSecret || m.Value != nil {
		t.Errorf("unexpected macro: %+v", m)
	}
}

func TestGlobalMacroGet_NotFound(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, map[string]http.HandlerFunc{
		"usermacro.get": rpcOK(t, []map[string]any{}),
	})
	m, err := client.GlobalMacroGet(t.Context(), c, "999")
	if err != nil {
		t.Fatalf("GlobalMacroGet: %v", err)
	}
	if m != nil {
		t.Errorf("expected nil, got %+v", m)
	}
}

// ---- GlobalMacroGetByMacro ----

func TestGlobalMacroGetByMacro_FiltersExactly(t *testing.T) {
	t.Parallel()
	var params map[string]any
	c := newCapturingClient(t, "usermacro.get", []map[string]any{
		{"globalmacroid": "4", "macro": "{$A:ctx}", "value": "x", "description": "", "type": "0"},
	}, &params)
	ms, err := client.GlobalMacroGetByMacro(t.Context(), c, "{$A:ctx}")
	if err != nil {
		t.Fatalf("GlobalMacroGetByMacro: %v", err)
	}
	if len(ms) != 1 || ms[0].ID != "4" {
		t.Errorf("unexpected macros: %+v", ms)
	}
	filter, _ := params["filter"].(map[string]any)
	names, _ := filter["macro"].([]any)
	if len(names) != 1 || names[0] != "{$A:ctx}" {
		t.Errorf("filter = %#v, want macro [{$A:ctx}]", params["filter"])
	}
	if params["globalmacro"] != true {
		t.Errorf("params[globalmacro] = %#v, want true", params["globalmacro"])
	}
}

// ---- GlobalMacroUpdate ----

func TestGlobalMacroUpdate_SendsEveryField(t *testing.T) {
	t.Parallel()
	var params map[string]any
	c := newCapturingClient(t, "usermacro.updateglobal", map[string]any{"globalmacroids": []string{"3"}}, &params)
	err := client.GlobalMacroUpdate(t.Context(), c, client.GlobalMacro{
		ID:          "3",
		Macro:       "{$A}",
		Value:       strPtr("new"),
		Type:        client.MacroTypeText,
		Description: "",
	})
	if err != nil {
		t.Fatalf("GlobalMacroUpdate: %v", err)
	}
	want := map[string]any{"globalmacroid": "3", "macro": "{$A}", "value": "new", "type": float64(0), "description": ""}
	for k, v := range want {
		if params[k] != v {
			t.Errorf("params[%q] = %#v, want %#v", k, params[k], v)
		}
	}
}

func TestGlobalMacroUpdate_ErrorEnvelope(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, map[string]http.HandlerFunc{
		"usermacro.updateglobal": rpcErr(t, client.ErrCodeInvalidParams, "Invalid params."),
	})
	if err := client.GlobalMacroUpdate(t.Context(), c, client.GlobalMacro{ID: "3", Macro: "{$A}", Value: strPtr("")}); err == nil {
		t.Fatal("expected error, got nil")
	}
}

// ---- GlobalMacroDelete ----

func TestGlobalMacroDelete_Success(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, map[string]http.HandlerFunc{
		"usermacro.deleteglobal": rpcOK(t, map[string]any{"globalmacroids": []string{"3"}}),
	})
	if err := client.GlobalMacroDelete(t.Context(), c, "3"); err != nil {
		t.Fatalf("GlobalMacroDelete: %v", err)
	}
}

func TestGlobalMacroDelete_ErrorEnvelope(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, map[string]http.HandlerFunc{
		"usermacro.deleteglobal": rpcErr(t, client.ErrCodeApplicationError, "No permissions to referred object or it does not exist!"),
	})
	if err := client.GlobalMacroDelete(t.Context(), c, "3"); err == nil {
		t.Fatal("expected error, got nil")
	}
}
