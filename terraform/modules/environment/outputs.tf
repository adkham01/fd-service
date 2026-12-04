output "distribution_domain" {
  description = "Domain name of the CloudFront distribution that serves the site."
  value       = module.cluster.distribution_domain
}

output "cluster_name" {
  description = "Name of the ECS cluster."
  value       = module.cluster.cluster_name
}

output "service_name" {
  description = "Name of the ECS service. The task definition family has the same name."
  value       = module.service.service_name
}

output "container_name" {
  description = "Name of the application container in the task definition."
  value       = local.container_name
}

output "database_address" {
  description = "Host name of the PostgreSQL database."
  value       = module.database.address
}

output "database_password_parameter" {
  description = "SSM parameter that holds the database master password."
  value       = module.database.password_parameter
}
