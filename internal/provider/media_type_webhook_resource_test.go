package provider_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/gringolito/terraform-provider-zabbix/internal/client"
	"github.com/gringolito/terraform-provider-zabbix/internal/testhelper"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func TestAccMediaTypeWebhookResource_CRUD(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	initial := cfg.NamePrefix + "-mt-wh"
	updated := cfg.NamePrefix + "-mt-wh-upd"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccWebhookMediaTypeResourceConfig(cfg, initial, "return 'OK';"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("name"), knownvalue.StringExact(initial)),
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("id"), knownvalue.NotNull()),
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("script"), knownvalue.StringExact("return 'OK';")),
				},
			},
			{
				Config: testAccWebhookMediaTypeResourceConfig(cfg, updated, "return 'OK';"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("name"), knownvalue.StringExact(updated)),
				},
			},
		},
	})
}

func TestAccMediaTypeWebhookResource_Import(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	name := cfg.NamePrefix + "-mt-wh-imp"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccWebhookMediaTypeResourceConfig(cfg, name, "return 'OK';"),
			},
			{
				ResourceName:            "zabbix_media_type_webhook.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"parameters"},
			},
		},
	})
}

// Changing a parameter value must send the new value (issue #81).
func TestAccMediaTypeWebhookResource_UpdateParameterValue(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	name := cfg.NamePrefix + "-mt-wh-param"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccWebhookMediaTypeResourceConfigWithParam(cfg, name, "first"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("parameters").AtSliceIndex(0).AtMapKey("value"), knownvalue.StringExact("first")),
				},
			},
			{
				Config: testAccWebhookMediaTypeResourceConfigWithParam(cfg, name, "second"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("parameters").AtSliceIndex(0).AtMapKey("value"), knownvalue.StringExact("second")),
				},
				Check: testAccCheckWebhookParameterInZabbix(cfg, "endpoint", "second"),
			},
		},
	})
}

// An imported media type holds "" for every parameter value in state; the
// first apply after the import must send the configured values (issue #81).
func TestAccMediaTypeWebhookResource_UpdateAfterImport(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	name := cfg.NamePrefix + "-mt-wh-impupd"
	config := testAccWebhookMediaTypeResourceConfigWithParam(cfg, name, "configured")
	var id string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			// Create the media type, then forget it without deleting it, so
			// the next step can import it like any pre-existing object.
			{
				Config: config,
				Check: func(s *terraform.State) error {
					id = s.RootModule().Resources["zabbix_media_type_webhook.test"].Primary.ID
					return nil
				},
			},
			{
				Config: testAccProviderOnlyConfig(cfg) + `
removed {
  from = zabbix_media_type_webhook.test

  lifecycle {
    destroy = false
  }
}
`,
			},
			{
				Config:             config,
				ResourceName:       "zabbix_media_type_webhook.test",
				ImportState:        true,
				ImportStatePersist: true,
				ImportStateIdFunc:  func(*terraform.State) (string, error) { return id, nil },
			},
			{
				Config: config,
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("parameters").AtSliceIndex(0).AtMapKey("value"), knownvalue.StringExact("configured")),
				},
				Check: testAccCheckWebhookParameterInZabbix(cfg, "endpoint", "configured"),
			},
		},
	})
}

// Zabbix returns parameters in its own order, not the config's; a reordered
// config with a changed value must still apply (issue #81).
func TestAccMediaTypeWebhookResource_UpdateReorderedParameters(t *testing.T) {
	t.Parallel()
	cfg := testhelper.Setup(t)
	name := cfg.NamePrefix + "-mt-wh-order"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccWebhookMediaTypeResourceConfigWithParams(cfg, name, [][2]string{{"a", "a1"}, {"b", "b1"}}),
			},
			{
				Config: testAccWebhookMediaTypeResourceConfigWithParams(cfg, name, [][2]string{{"b", "b1"}, {"a", "a2"}}),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("parameters").AtSliceIndex(0).AtMapKey("name"), knownvalue.StringExact("b")),
					statecheck.ExpectKnownValue("zabbix_media_type_webhook.test", tfjsonpath.New("parameters").AtSliceIndex(1).AtMapKey("value"), knownvalue.StringExact("a2")),
				},
				Check: testAccCheckWebhookParameterInZabbix(cfg, "a", "a2"),
			},
		},
	})
}

func testAccWebhookMediaTypeResourceConfig(cfg *testhelper.Config, name, script string) string {
	return fmt.Sprintf(`
provider "zabbix" {
  zabbix_url = %[1]q
  api_token  = %[2]q
}

resource "zabbix_media_type_webhook" "test" {
  name   = %[3]q
  script = %[4]q
}
`, cfg.URL, cfg.Token, name, script)
}

func testAccWebhookMediaTypeResourceConfigWithParam(cfg *testhelper.Config, name, value string) string {
	return fmt.Sprintf(`
provider "zabbix" {
  zabbix_url = %[1]q
  api_token  = %[2]q
}

resource "zabbix_media_type_webhook" "test" {
  name   = %[3]q
  script = "return 'OK';"

  parameters = [
    {
      name  = "endpoint"
      value = %[4]q
    },
  ]
}
`, cfg.URL, cfg.Token, name, value)
}

func testAccWebhookMediaTypeResourceConfigWithParams(cfg *testhelper.Config, name string, params [][2]string) string {
	var list string
	for _, p := range params {
		list += fmt.Sprintf(`
    {
      name  = %q
      value = %q
    },`, p[0], p[1])
	}
	return fmt.Sprintf(`
provider "zabbix" {
  zabbix_url = %[1]q
  api_token  = %[2]q
}

resource "zabbix_media_type_webhook" "test" {
  name   = %[3]q
  script = "return 'OK';"

  parameters = [%[4]s
  ]
}
`, cfg.URL, cfg.Token, name, list)
}

// testAccCheckWebhookParameterInZabbix checks the value Zabbix holds, not the
// one in state, which Update refills from the plan whatever it sent.
func testAccCheckWebhookParameterInZabbix(cfg *testhelper.Config, name, want string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		id := s.RootModule().Resources["zabbix_media_type_webhook.test"].Primary.ID
		c, err := client.New(context.Background(), cfg.URL, cfg.Token)
		if err != nil {
			return err
		}
		mt, err := client.MediaTypeGet(context.Background(), c, id)
		if err != nil {
			return err
		}
		if mt == nil {
			return fmt.Errorf("media type %s not found in Zabbix", id)
		}
		for _, p := range mt.Parameters {
			if p.Name == name {
				if p.Value != want {
					return fmt.Errorf("parameter %q in Zabbix = %q, want %q", name, p.Value, want)
				}
				return nil
			}
		}
		return fmt.Errorf("parameter %q not found in Zabbix", name)
	}
}

func testAccProviderOnlyConfig(cfg *testhelper.Config) string {
	return fmt.Sprintf(`
provider "zabbix" {
  zabbix_url = %[1]q
  api_token  = %[2]q
}
`, cfg.URL, cfg.Token)
}
