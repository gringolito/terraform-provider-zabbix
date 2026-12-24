# Look up by ID
data "zabbix_global_macro" "by_id" {
  id = "3"
}

# Look up by macro name
data "zabbix_global_macro" "by_macro" {
  macro = "{$SNMP_COMMUNITY}"
}
