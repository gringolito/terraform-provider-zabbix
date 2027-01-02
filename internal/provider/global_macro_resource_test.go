package provider_test

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gringolito/terraform-provider-zabbix/internal/client"
	"github.com/gringolito/terraform-provider-zabbix/internal/clienttest"
	"github.com/gringolito/terraform-provider-zabbix/internal/provider"
	"github.com/gringolito/terraform-provider-zabbix/internal/testhelper"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// ---- Acceptance tests ----

func TestAccGlobalMacroResource_CRUD(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "CRUD")
	renamed := testAccMacroName(cfg, "CRUD_RENAMED")

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			// Create with defaults
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "first", "", ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("macro"), knownvalue.StringExact(macro)),
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("value"), knownvalue.StringExact("first")),
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("type"), knownvalue.StringExact("text")),
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("description"), knownvalue.StringExact("")),
				},
				Check: testAccCheckGlobalMacroInZabbix(cfg, macro, client.MacroTypeText, "first", ""),
			},
			// Update value and description
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "second", "", "updated"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("value"), knownvalue.StringExact("second")),
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("description"), knownvalue.StringExact("updated")),
				},
				Check: testAccCheckGlobalMacroInZabbix(cfg, macro, client.MacroTypeText, "second", "updated"),
			},
			// Rename in place
			{
				Config: testAccGlobalMacroResourceConfig(cfg, renamed, "second", "", "updated"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("macro"), knownvalue.StringExact(renamed)),
				},
				Check: testAccCheckGlobalMacroInZabbix(cfg, renamed, client.MacroTypeText, "second", "updated"),
			},
			// Delete is exercised automatically by TestCase
		},
	})
}

func TestAccGlobalMacroResource_Context(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := strings.TrimSuffix(testAccMacroName(cfg, "CTX"), "}") + `:"/var"}`

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "70", "", ""),
				Check:  testAccCheckGlobalMacroInZabbix(cfg, macro, client.MacroTypeText, "70", ""),
			},
		},
	})
}

func TestAccGlobalMacroResource_Secret(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "SECRET")

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			// Create. The post-apply plan must be empty although Zabbix withholds the value.
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "first", "secret", ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("value"), knownvalue.StringExact("first")),
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("type"), knownvalue.StringExact("secret")),
				},
				Check: tfresource.ComposeAggregateTestCheckFunc(
					testAccCheckGlobalMacroInZabbix(cfg, macro, client.MacroTypeSecret, "", ""),
					testAccCheckSecretMacroInZabbix(t, cfg, macro, "first"),
				),
			},
			// Change the secret value
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "second", "secret", ""),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("value"), knownvalue.StringExact("second")),
				},
				Check: testAccCheckSecretMacroInZabbix(t, cfg, macro, "second"),
			},
			// Switch to text: Zabbix must now hold the configured value, which it
			// would clear if the update left the value out.
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "second", "text", ""),
				Check:  testAccCheckGlobalMacroInZabbix(cfg, macro, client.MacroTypeText, "second", ""),
			},
		},
	})
}

func TestAccGlobalMacroResource_Vault(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "VAULT")

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "secret/zabbix:password", "vault", ""),
				Check:  testAccCheckGlobalMacroInZabbix(cfg, macro, client.MacroTypeVault, "secret/zabbix:password", ""),
			},
		},
	})
}

func TestAccGlobalMacroResource_Import(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "IMP")

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "value", "", "imported"),
			},
			{
				ResourceName:      "zabbix_global_macro.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccGlobalMacroResource_ImportSecret(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "IMP_SECRET")

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "value", "secret", ""),
			},
			{
				ResourceName:      "zabbix_global_macro.test",
				ImportState:       true,
				ImportStateVerify: true,
				// Zabbix never returns a secret value, so an import can't recover it.
				ImportStateVerifyIgnore: []string{"value"},
			},
		},
	})
}

func TestAccGlobalMacroResource_Drift(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "DRIFT")

	var capturedID string

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "value", "secret", "managed"),
				Check:  testAccCaptureID("zabbix_global_macro.test", &capturedID),
			},
			// Change the description out-of-band, then verify apply reconciles it.
			{
				PreConfig: func() {
					c := testAccClient(t, cfg)
					m, err := client.GlobalMacroGet(context.Background(), c, capturedID)
					if err != nil || m == nil {
						t.Fatalf("drift PreConfig: read macro: %v", err)
					}
					m.Description = "changed out-of-band"
					m.Value = nil
					if err := client.GlobalMacroUpdate(context.Background(), c, *m); err != nil {
						t.Fatalf("drift PreConfig: update out-of-band: %v", err)
					}
				},
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "value", "secret", "managed"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_global_macro.test", tfjsonpath.New("description"), knownvalue.StringExact("managed")),
				},
				Check: testAccCheckGlobalMacroInZabbix(cfg, macro, client.MacroTypeSecret, "", "managed"),
			},
		},
	})
}

func TestAccGlobalMacroResource_RecreateAfterOutOfBandDelete(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "GONE")

	var capturedID string

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			{
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "value", "", ""),
				Check:  testAccCaptureID("zabbix_global_macro.test", &capturedID),
			},
			{
				PreConfig: func() {
					if err := client.GlobalMacroDelete(context.Background(), testAccClient(t, cfg), capturedID); err != nil {
						t.Fatalf("PreConfig: delete out-of-band: %v", err)
					}
				},
				Config: testAccGlobalMacroResourceConfig(cfg, macro, "value", "", ""),
				Check:  testAccCheckGlobalMacroInZabbix(cfg, macro, client.MacroTypeText, "value", ""),
			},
		},
	})
}

func TestAccGlobalMacroResource_InvalidInput(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)

	tfresource.Test(t, tfresource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []tfresource.TestStep{
			{
				Config:      testAccGlobalMacroResourceConfig(cfg, "{$lower_case}", "value", "", ""),
				ExpectError: regexp.MustCompile(`must be in the form`),
				PlanOnly:    true,
			},
			{
				Config:      testAccGlobalMacroResourceConfig(cfg, "{$VALID}", "value", "plain", ""),
				ExpectError: regexp.MustCompile(`value must be one of`),
				PlanOnly:    true,
			},
		},
	})
}

// ---- Unit tests ----

// TestGlobalMacroResource_UpdateSendsSecretValue verifies that Update sends the
// planned value of a secret macro, including on the first apply after an import,
// when the prior state has no value because Zabbix never returns it.
func TestGlobalMacroResource_UpdateSendsSecretValue(t *testing.T) {
	t.Parallel()

	for name, prior := range map[string]any{
		"prior value":  "old",
		"after import": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := &clienttest.TestClient{Response: map[string]any{"globalmacroids": []string{"3"}}}

			r := provider.NewGlobalMacroResource()
			cfgResp := &resource.ConfigureResponse{}
			rc, ok := r.(resource.ResourceWithConfigure)
			if !ok {
				t.Fatal("resource does not implement ResourceWithConfigure")
			}
			rc.Configure(context.Background(), resource.ConfigureRequest{ProviderData: fake}, cfgResp)
			if cfgResp.Diagnostics.HasError() {
				t.Fatalf("Configure: %s", cfgResp.Diagnostics)
			}

			schemaResp := &resource.SchemaResponse{}
			r.Schema(context.Background(), resource.SchemaRequest{}, schemaResp)
			objType := tftypes.Object{AttributeTypes: map[string]tftypes.Type{
				"id": tftypes.String, "macro": tftypes.String, "value": tftypes.String, "type": tftypes.String, "description": tftypes.String,
			}}
			raw := func(value any) tftypes.Value {
				return tftypes.NewValue(objType, map[string]tftypes.Value{
					"id":          tftypes.NewValue(tftypes.String, "3"),
					"macro":       tftypes.NewValue(tftypes.String, "{$A}"),
					"value":       tftypes.NewValue(tftypes.String, value),
					"type":        tftypes.NewValue(tftypes.String, "secret"),
					"description": tftypes.NewValue(tftypes.String, ""),
				})
			}

			req := resource.UpdateRequest{
				Plan:  tfsdk.Plan{Raw: raw("new"), Schema: schemaResp.Schema},
				State: tfsdk.State{Raw: raw(prior), Schema: schemaResp.Schema},
			}
			resp := &resource.UpdateResponse{State: tfsdk.State{Raw: raw(prior), Schema: schemaResp.Schema}}
			r.Update(context.Background(), req, resp)
			if resp.Diagnostics.HasError() {
				t.Fatalf("Update: %s", resp.Diagnostics)
			}

			if fake.LastMethod != "usermacro.updateglobal" {
				t.Fatalf("method = %q, want usermacro.updateglobal", fake.LastMethod)
			}
			params, ok := fake.LastParams.(map[string]any)
			if !ok {
				t.Fatalf("params type = %T, want map[string]any", fake.LastParams)
			}
			if params["value"] != "new" || params["type"] != client.MacroTypeSecret || params["globalmacroid"] != "3" {
				t.Errorf("unexpected params: %#v", params)
			}
		})
	}
}

// ---- helpers ----

// testAccMacroName builds a unique global macro name from the test's name
// prefix. Macro names allow only A-Z, 0-9, _ and . and global macros share one
// namespace, so parallel tests must not collide.
func testAccMacroName(cfg *testhelper.Config, suffix string) string {
	name := strings.ToUpper(strings.ReplaceAll(cfg.NamePrefix, "-", "_"))
	return "{$" + name + "_" + suffix + "}"
}

func testAccClient(t *testing.T, cfg *testhelper.Config) client.Client {
	t.Helper()
	c, err := client.New(context.Background(), cfg.URL, cfg.Token)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	return c
}

func testAccCaptureID(name string, id *string) tfresource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources[name]
		if rs == nil {
			return fmt.Errorf("resource %s not found in state", name)
		}
		*id = rs.Primary.ID
		return nil
	}
}

// testAccCheckGlobalMacroInZabbix verifies zabbix_global_macro.test as Zabbix holds it. For
// secret macros Zabbix withholds the value, so value is not compared.
func testAccCheckGlobalMacroInZabbix(cfg *testhelper.Config, macro string, typ client.MacroType, value, description string) tfresource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources["zabbix_global_macro.test"]
		if rs == nil {
			return fmt.Errorf("zabbix_global_macro.test not found in state")
		}
		c, err := client.New(context.Background(), cfg.URL, cfg.Token)
		if err != nil {
			return err
		}
		m, err := client.GlobalMacroGet(context.Background(), c, rs.Primary.ID)
		if err != nil {
			return err
		}
		if m == nil {
			return fmt.Errorf("global macro %s not found in Zabbix", rs.Primary.ID)
		}
		if m.Macro != macro {
			return fmt.Errorf("macro in Zabbix = %q, want %q", m.Macro, macro)
		}
		if m.Type != typ {
			return fmt.Errorf("type in Zabbix = %d, want %d", m.Type, typ)
		}
		if m.Description != description {
			return fmt.Errorf("description in Zabbix = %q, want %q", m.Description, description)
		}
		if typ == client.MacroTypeSecret {
			if m.Value != nil {
				return fmt.Errorf("zabbix returned a value for a secret macro")
			}
			return nil
		}
		if m.Value == nil {
			return fmt.Errorf("zabbix returned no value, want %q", value)
		}
		if *m.Value != value {
			return fmt.Errorf("value in Zabbix = %q, want %q", *m.Value, value)
		}
		return nil
	}
}

// testAccCheckSecretMacroInZabbix verifies the value Zabbix holds for a secret
// macro. usermacro.get withholds it, but Zabbix resolves secret macros in webhook
// script parameters, so a temporary script returns it. It retries because the
// server only sees a new value after its configuration cache refreshes.
func testAccCheckSecretMacroInZabbix(t *testing.T, cfg *testhelper.Config, macro, want string) tfresource.TestCheckFunc {
	return func(_ *terraform.State) error {
		ctx := context.Background()
		c := testAccClient(t, cfg)

		var hosts []struct {
			ID string `json:"hostid"`
		}
		if err := testAccCall(ctx, c, "host.get", map[string]any{"output": []string{"hostid"}, "filter": map[string]any{"host": "Zabbix server"}}, &hosts); err != nil {
			return err
		}
		if len(hosts) == 0 {
			return fmt.Errorf("host \"Zabbix server\" not found")
		}

		var script struct {
			IDs []string `json:"scriptids"`
		}
		if err := testAccCall(ctx, c, "script.create", map[string]any{
			"name":       cfg.NamePrefix + "-read-secret",
			"type":       5, // webhook
			"scope":      2, // manual host action
			"command":    "return JSON.parse(value).v;",
			"parameters": []map[string]any{{"name": "v", "value": macro}},
		}, &script); err != nil {
			return err
		}
		defer func() { _, _ = c.Call(ctx, "script.delete", script.IDs) }()

		var got string
		var err error
		for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
			var out struct {
				Value string `json:"value"`
			}
			err = testAccCall(ctx, c, "script.execute", map[string]any{"scriptid": script.IDs[0], "hostid": hosts[0].ID}, &out)
			if got = out.Value; err == nil && got == want {
				return nil
			}
		}
		return fmt.Errorf("secret value in Zabbix = %q, want %q (last error: %v)", got, want, err)
	}
}

func testAccCall(ctx context.Context, c client.Client, method string, params, out any) error {
	raw, err := c.Call(ctx, method, params)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// testAccGlobalMacroResourceConfig renders a zabbix_global_macro. An empty typ
// or description leaves the attribute unset, so its default applies.
func testAccGlobalMacroResourceConfig(cfg *testhelper.Config, macro, value, typ, description string) string {
	var extra strings.Builder
	if typ != "" {
		fmt.Fprintf(&extra, "  type        = %q\n", typ)
	}
	if description != "" {
		fmt.Fprintf(&extra, "  description = %q\n", description)
	}
	return fmt.Sprintf(`
provider "zabbix" {
  zabbix_url = %[1]q
  api_token  = %[2]q
}

resource "zabbix_global_macro" "test" {
  macro = %[3]q
  value = %[4]q
%[5]s}
`, cfg.URL, cfg.Token, macro, value, extra.String())
}
