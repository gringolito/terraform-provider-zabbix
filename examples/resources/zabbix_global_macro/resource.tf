# A plain text macro, used as the fallback threshold for every host.
resource "zabbix_global_macro" "cpu_util_crit" {
  macro       = "{$CPU.UTIL.CRIT}"
  value       = "90"
  description = "CPU utilization critical threshold, in percent."
}

# A macro with context: overrides {$VFS.FS.PUSED.MAX.WARN} for /var only.
resource "zabbix_global_macro" "var_disk_warn" {
  macro = "{$VFS.FS.PUSED.MAX.WARN:\"/var\"}"
  value = "70"
}

# A secret macro. Zabbix never returns its value, so drift on it isn't detected.
variable "snmp_community" {
  type      = string
  sensitive = true
}

resource "zabbix_global_macro" "snmp_community" {
  macro = "{$SNMP_COMMUNITY}"
  value = var.snmp_community
  type  = "secret"
}

# A vault macro. The value is the secret's path and key in the configured vault.
resource "zabbix_global_macro" "vmware_password" {
  macro = "{$VMWARE.PASSWORD}"
  value = "secret/zabbix/vmware:password"
  type  = "vault"
}
