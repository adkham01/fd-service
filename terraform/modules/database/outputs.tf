output "address" {
  description = "Host name of the database."
  value       = module.this.db_instance_address
}

output "port" {
  description = "Port of the database."
  value       = module.this.db_instance_port
}

output "username" {
  description = "Name of the master user."
  value       = replace(var.name, "-", "_")
}

output "password_parameter" {
  description = "SSM parameter that holds the master password."
  value       = aws_ssm_parameter.password.name
}
