package provider

import (
	"context"
	"fmt"

	"github.com/gringolito/terraform-provider-zabbix/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ datasource.DataSource = &GlobalMacroDataSource{}

func NewGlobalMacroDataSource() datasource.DataSource {
	return &GlobalMacroDataSource{}
}

type GlobalMacroDataSource struct {
	client client.Client
}

type GlobalMacroDataSourceModel struct {
	ID          types.String `tfsdk:"id"`
	Macro       types.String `tfsdk:"macro"`
	Value       types.String `tfsdk:"value"`
	Type        types.String `tfsdk:"type"`
	Description types.String `tfsdk:"description"`
}

func (d *GlobalMacroDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_global_macro"
}

func (d *GlobalMacroDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Fetches a Zabbix global user macro by ID or macro name. Exactly one of `id` or `macro` must be provided.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Unique identifier of the global macro. One of `id` or `macro` must be set.",
			},
			"macro": schema.StringAttribute{
				Optional:            true,
				Computed:            true,
				MarkdownDescription: "Macro name, for example `{$SNMP_COMMUNITY}`. Matched exactly, context included. One of `id` or `macro` must be set.",
			},
			"value": schema.StringAttribute{
				Computed:            true,
				Sensitive:           true,
				MarkdownDescription: "Macro value. Null for `secret` macros, whose value Zabbix never returns.",
			},
			"type": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Macro type: `text`, `secret` or `vault`.",
			},
			"description": schema.StringAttribute{
				Computed:            true,
				MarkdownDescription: "Description of the macro.",
			},
		},
	}
}

func (d *GlobalMacroDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	c, ok := req.ProviderData.(client.Client)
	if !ok {
		resp.Diagnostics.AddError(
			"Unexpected Data Source Configure Type",
			fmt.Sprintf("Expected client.Client, got: %T. Please report this issue to the provider developers.", req.ProviderData),
		)
		return
	}
	d.client = c
}

func (d *GlobalMacroDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data GlobalMacroDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if data.ID.IsNull() && data.Macro.IsNull() {
		resp.Diagnostics.AddError("Missing lookup key", "Exactly one of `id` or `macro` must be set.")
		return
	}

	var macro *client.GlobalMacro
	if !data.ID.IsNull() {
		m, err := client.GlobalMacroGet(ctx, d.client, data.ID.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error reading global macro", err.Error())
			return
		}
		if m == nil {
			resp.Diagnostics.AddError("Global macro not found", fmt.Sprintf("No global macro found with id %q.", data.ID.ValueString()))
			return
		}
		macro = m
	} else {
		macros, err := client.GlobalMacroGetByMacro(ctx, d.client, data.Macro.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Error reading global macro", err.Error())
			return
		}
		switch len(macros) {
		case 0:
			resp.Diagnostics.AddError("Global macro not found", fmt.Sprintf("No global macro found with macro %q.", data.Macro.ValueString()))
			return
		case 1:
			macro = &macros[0]
		default:
			resp.Diagnostics.AddError("Multiple global macros found", fmt.Sprintf("Found %d global macros with macro %q; use `id` to disambiguate.", len(macros), data.Macro.ValueString()))
			return
		}
	}

	typ, ok := macroTypeReverseMap[macro.Type]
	if !ok {
		resp.Diagnostics.AddError("Error reading global macro", fmt.Sprintf("Unknown macro type %d.", macro.Type))
		return
	}
	data.ID = types.StringValue(macro.ID)
	data.Macro = types.StringValue(macro.Macro)
	data.Type = types.StringValue(typ)
	data.Description = types.StringValue(macro.Description)
	data.Value = types.StringPointerValue(macro.Value)

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
