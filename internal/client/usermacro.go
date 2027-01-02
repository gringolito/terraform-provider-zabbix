package client

import (
	"context"
	"encoding/json"
	"fmt"
)

// MacroType is the Zabbix user macro type.
type MacroType int

const (
	MacroTypeText   MacroType = 0
	MacroTypeSecret MacroType = 1
	MacroTypeVault  MacroType = 2
)

// GlobalMacro represents a Zabbix global user macro.
type GlobalMacro struct {
	ID    string `json:"globalmacroid"`
	Macro string `json:"macro"`
	// Value is nil when Zabbix withholds it, which it does for secret macros.
	Value       *string   `json:"value"`
	Type        MacroType `json:"type,string"`
	Description string    `json:"description"`
}

// globalMacroParams builds the writable fields of a global macro.
func globalMacroParams(m GlobalMacro) map[string]any {
	params := map[string]any{
		"macro":       m.Macro,
		"type":        m.Type,
		"description": m.Description,
	}
	if m.Value != nil {
		params["value"] = *m.Value
	}
	return params
}

// GlobalMacroCreate creates a global macro and returns its ID.
func GlobalMacroCreate(ctx context.Context, c Client, m GlobalMacro) (string, error) {
	result, err := c.Call(ctx, "usermacro.createglobal", globalMacroParams(m))
	if err != nil {
		return "", err
	}
	var out struct {
		IDs []string `json:"globalmacroids"`
	}
	if err := json.Unmarshal(result, &out); err != nil {
		return "", fmt.Errorf("usermacro.createglobal: unexpected response: %w", err)
	}
	if len(out.IDs) == 0 {
		return "", fmt.Errorf("usermacro.createglobal: empty globalmacroids in response")
	}
	return out.IDs[0], nil
}

// GlobalMacroGet fetches a global macro by ID. Returns nil if not found.
func GlobalMacroGet(ctx context.Context, c Client, id string) (*GlobalMacro, error) {
	macros, err := globalMacroGet(ctx, c, map[string]any{
		"globalmacro":    true,
		"globalmacroids": []string{id},
		"output":         "extend",
	})
	if err != nil {
		return nil, err
	}
	if len(macros) == 0 {
		return nil, nil
	}
	return &macros[0], nil
}

// GlobalMacroGetByMacro fetches the global macros whose name exactly matches macro.
func GlobalMacroGetByMacro(ctx context.Context, c Client, macro string) ([]GlobalMacro, error) {
	return globalMacroGet(ctx, c, map[string]any{
		"globalmacro": true,
		"filter":      map[string]any{"macro": []string{macro}},
		"output":      "extend",
	})
}

func globalMacroGet(ctx context.Context, c Client, params map[string]any) ([]GlobalMacro, error) {
	result, err := c.Call(ctx, "usermacro.get", params)
	if err != nil {
		return nil, err
	}
	var macros []GlobalMacro
	if err := json.Unmarshal(result, &macros); err != nil {
		return nil, fmt.Errorf("usermacro.get: unexpected response: %w", err)
	}
	return macros, nil
}

// GlobalMacroUpdate updates every writable field of an existing global macro.
func GlobalMacroUpdate(ctx context.Context, c Client, m GlobalMacro) error {
	params := globalMacroParams(m)
	params["globalmacroid"] = m.ID
	_, err := c.Call(ctx, "usermacro.updateglobal", params)
	return err
}

// GlobalMacroDelete deletes a global macro by ID.
func GlobalMacroDelete(ctx context.Context, c Client, id string) error {
	_, err := c.Call(ctx, "usermacro.deleteglobal", []string{id})
	return err
}
