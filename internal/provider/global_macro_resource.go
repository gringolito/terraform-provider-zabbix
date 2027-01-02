package provider

import (
	"context"
	"fmt"
	"regexp"

	"github.com/gringolito/terraform-provider-zabbix/internal/client"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ resource.Resource = &GlobalMacroResource{}
var _ resource.ResourceWithImportState = &GlobalMacroResource{}

// macroNameRegexp matches a user macro name: {$NAME} or {$NAME:context}.
var macroNameRegexp = regexp.MustCompile(`^\{\$[A-Z0-9_.]+(:.*)?\}$`)

var (
	macroTypeMap = map[string]client.MacroType{
		"text":   client.MacroTypeText,
		"secret": client.MacroTypeSecret,
		"vault":  client.MacroTypeVault,
	}
	macroTypeReverseMap = map[client.MacroType]string{
		client.MacroTypeText:   "text",
		client.MacroTypeSecret: "secret",
		client.MacroTypeVault:  "vault",
	}
)

func NewGlobalMacroResource() resource.Resource {
	return &GlobalMacroResource{}
}

type GlobalMacroResource struct {
	client client.Client
}

type GlobalMacroResourceModel struct {
	ID          types.String `tfsdk:"id"`
	Macro       types.String `tfsdk:"macro"`
	Value       types.String `tfsdk:"value"`
	Type        types.String `tfsdk:"type"`
	Description types.String `tfsdk:"description"`
}

func (r *GlobalMacroResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_global_macro"
}

func (r *GlobalMacroResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Manages a Zabbix global user macro. Global macros are the fallback value for every host and template.\n\n" +
			"Zabbix never returns the value of a `secret` macro, so the provider keeps the value from state and cannot detect drift on it. " +
			"Drift on `macro`, `type` and `description` is still detected. The value is stored in state, marked sensitive. " +
			"An import can't recover a secret value either, so the first apply after importing a `secret` macro writes the configured value.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Unique identifier of the global macro.",
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"macro": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "Macro name, in the form `{$NAME}` or `{$NAME:context}`. `NAME` may contain only `A-Z`, `0-9`, `_` and `.`. Must be unique within Zabbix.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(macroNameRegexp, "must be in the form {$NAME} or {$NAME:context}, where NAME contains only A-Z, 0-9, _ and ."),
				},
			},
			"value": schema.StringAttribute{
				Required:            true,
				Sensitive:           true,
				MarkdownDescription: "Macro value. For `vault` macros, the secret reference: `path:key` for HashiCorp Vault, or `query:key` for CyberArk.",
			},
			"type": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString("text"),
				MarkdownDescription: "Macro type. One of `text`, `secret` or `vault`. Defaults to `text`.",
				Validators: []validator.String{
					stringvalidator.OneOf("text", "secret", "vault"),
				},
			},
			"description": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				Default:             stringdefault.StaticString(""),
				MarkdownDescription: "Description of the macro.",
			},
		},
	}
}

func (r *GlobalMacroResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Resource Configure Type",
			fmt.Sprintf("Expected client.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	r.client = c
}

func globalMacroFromModel(m GlobalMacroResourceModel) client.GlobalMacro {
	value := m.Value.ValueString()
	return client.GlobalMacro{
		ID:          m.ID.ValueString(),
		Macro:       m.Macro.ValueString(),
		Value:       &value,
		Type:        macroTypeMap[m.Type.ValueString()],
		Description: m.Description.ValueString(),
	}
}

func (r *GlobalMacroResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data GlobalMacroResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	id, err := client.GlobalMacroCreate(ctx, r.client, globalMacroFromModel(data))
	if err != nil {
		resp.Diagnostics.AddError("Error creating global macro", err.Error())
		return
	}
	data.ID = types.StringValue(id)
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *GlobalMacroResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data GlobalMacroResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	macro, err := client.GlobalMacroGet(ctx, r.client, data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error reading global macro", err.Error())
		return
	}
	if macro == nil {
		resp.State.RemoveResource(ctx)
		return
	}

	typ, ok := macroTypeReverseMap[macro.Type]
	if !ok {
		resp.Diagnostics.AddError("Error reading global macro", fmt.Sprintf("Unknown macro type %d.", macro.Type))
		return
	}
	data.Macro = types.StringValue(macro.Macro)
	data.Type = types.StringValue(typ)
	data.Description = types.StringValue(macro.Description)
	// Zabbix withholds secret values; keep the value already in state.
	if macro.Value != nil {
		data.Value = types.StringValue(*macro.Value)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *GlobalMacroResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data GlobalMacroResourceModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Always send the value: Zabbix clears it when the type changes from secret without one.
	if err := client.GlobalMacroUpdate(ctx, r.client, globalMacroFromModel(data)); err != nil {
		resp.Diagnostics.AddError("Error updating global macro", err.Error())
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func (r *GlobalMacroResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data GlobalMacroResourceModel
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if err := client.GlobalMacroDelete(ctx, r.client, data.ID.ValueString()); err != nil {
		resp.Diagnostics.AddError("Error deleting global macro", err.Error())
		return
	}
}

func (r *GlobalMacroResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}
