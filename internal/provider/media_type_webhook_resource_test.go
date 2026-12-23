package provider_test

import (
	"fmt"
	"testing"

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

func testAccProviderOnlyConfig(cfg *testhelper.Config) string {
	return fmt.Sprintf(`
provider "zabbix" {
  zabbix_url = %[1]q
  api_token  = %[2]q
}
`, cfg.URL, cfg.Token)
}
