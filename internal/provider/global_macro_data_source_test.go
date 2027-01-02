package provider_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/gringolito/terraform-provider-zabbix/internal/clienttest"
	"github.com/gringolito/terraform-provider-zabbix/internal/provider"
	"github.com/gringolito/terraform-provider-zabbix/internal/testhelper"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

// ---- Acceptance tests ----

func TestAccGlobalMacroDataSource_ByID(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "DS_ID")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccGlobalMacroDataSourceConfig(cfg, macro, "text", "id = zabbix_global_macro.seed.id"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.zabbix_global_macro.test", tfjsonpath.New("macro"), knownvalue.StringExact(macro)),
					statecheck.ExpectKnownValue("data.zabbix_global_macro.test", tfjsonpath.New("value"), knownvalue.StringExact("seed-value")),
					statecheck.ExpectKnownValue("data.zabbix_global_macro.test", tfjsonpath.New("type"), knownvalue.StringExact("text")),
					statecheck.ExpectKnownValue("data.zabbix_global_macro.test", tfjsonpath.New("description"), knownvalue.StringExact("seed")),
				},
			},
		},
	})
}

func TestAccGlobalMacroDataSource_ByMacroSecret(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	macro := testAccMacroName(cfg, "DS_MACRO")

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccGlobalMacroDataSourceConfig(cfg, macro, "secret", "macro = zabbix_global_macro.seed.macro"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("data.zabbix_global_macro.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("data.zabbix_global_macro.test", tfjsonpath.New("type"), knownvalue.StringExact("secret")),
					statecheck.ExpectKnownValue("data.zabbix_global_macro.test", tfjsonpath.New("value"), knownvalue.Null()),
				},
			},
		},
	})
}

func TestAccGlobalMacroDataSource_ZeroMatchError(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
provider "zabbix" {
  zabbix_url = %[1]q
  api_token  = %[2]q
}

data "zabbix_global_macro" "test" {
  macro = %[3]q
}
`, cfg.URL, cfg.Token, testAccMacroName(cfg, "NONEXISTENT")),
				ExpectError: regexp.MustCompile(`Global macro not found`),
			},
		},
	})
}

// ---- Unit tests ----

// TestGlobalMacroDataSource_MultipleMatchError verifies the guard against
// multiple results. Zabbix enforces unique macro names, so this path is
// exercised via a fake client.
func TestGlobalMacroDataSource_MultipleMatchError(t *testing.T) {
	t.Parallel()
	fake := &clienttest.TestClient{
		Response: []map[string]any{
			{"globalmacroid": "1", "macro": "{$A}", "value": "x", "description": "", "type": "0"},
			{"globalmacroid": "2", "macro": "{$A}", "value": "y", "description": "", "type": "0"},
		},
	}

	ds := newFakeGlobalMacroDataSource(t, fake)
	resp := &datasource.ReadResponse{}
	ds.Read(context.Background(), datasource.ReadRequest{Config: buildGlobalMacroDataSourceConfig(t, "", "{$A}")}, resp)

	found := false
	for _, d := range resp.Diagnostics {
		if d.Summary() == "Multiple global macros found" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected 'Multiple global macros found' diagnostic, got: %s", resp.Diagnostics)
	}
}

func TestGlobalMacroDataSource_MissingKeyError(t *testing.T) {
	t.Parallel()
	ds := newFakeGlobalMacroDataSource(t, &clienttest.TestClient{})
	resp := &datasource.ReadResponse{}
	ds.Read(context.Background(), datasource.ReadRequest{Config: buildGlobalMacroDataSourceConfig(t, "", "")}, resp)

	if !resp.Diagnostics.HasError() {
		t.Fatal("expected error when neither id nor macro is set")
	}
}

// ---- helpers ----

func newFakeGlobalMacroDataSource(t *testing.T, fake any) datasource.DataSource {
	t.Helper()
	ds := provider.NewGlobalMacroDataSource()
	cfgResp := &datasource.ConfigureResponse{}
	dc, ok := ds.(datasource.DataSourceWithConfigure)
	if !ok {
		t.Fatal("data source does not implement DataSourceWithConfigure")
	}
	dc.Configure(context.Background(), datasource.ConfigureRequest{ProviderData: fake}, cfgResp)
	if cfgResp.Diagnostics.HasError() {
		t.Fatalf("Configure: %s", cfgResp.Diagnostics)
	}
	return ds
}

func globalMacroDataSourceSchema(t *testing.T) datasource.SchemaResponse {
	t.Helper()
	schemaResp := datasource.SchemaResponse{}
	provider.NewGlobalMacroDataSource().Schema(context.Background(), datasource.SchemaRequest{}, &schemaResp)
	return schemaResp
}

func buildGlobalMacroDataSourceConfig(t *testing.T, id, macro string) tfsdk.Config {
	t.Helper()

	toVal := func(s string) tftypes.Value {
		if s == "" {
			return tftypes.NewValue(tftypes.String, nil)
		}
		return tftypes.NewValue(tftypes.String, s)
	}
	null := tftypes.NewValue(tftypes.String, nil)

	return tfsdk.Config{
		Raw: tftypes.NewValue(tftypes.Object{
			AttributeTypes: map[string]tftypes.Type{
				"id":          tftypes.String,
				"macro":       tftypes.String,
				"value":       tftypes.String,
				"type":        tftypes.String,
				"description": tftypes.String,
			},
		}, map[string]tftypes.Value{
			"id":          toVal(id),
			"macro":       toVal(macro),
			"value":       null,
			"type":        null,
			"description": null,
		}),
		Schema: globalMacroDataSourceSchema(t).Schema,
	}
}

// testAccGlobalMacroDataSourceConfig seeds a macro of the given type and looks
// it up with lookup, an HCL attribute line such as `id = ...`.
func testAccGlobalMacroDataSourceConfig(cfg *testhelper.Config, macro, typ, lookup string) string {
	return fmt.Sprintf(`
provider "zabbix" {
  zabbix_url = %[1]q
  api_token  = %[2]q
}

resource "zabbix_global_macro" "seed" {
  macro       = %[3]q
  value       = "seed-value"
  type        = %[4]q
  description = "seed"
}

data "zabbix_global_macro" "test" {
  %[5]s
}
`, cfg.URL, cfg.Token, macro, typ, lookup)
}
