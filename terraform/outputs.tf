output "url" {
  description = "Public address of the staging site."
  value       = "https://${module.staging.distribution_domain}"
}

output "google_redirect_url" {
  description = "Add this to the OAuth client's authorized redirect URIs in the Google Cloud console."
  value       = "https://${module.staging.distribution_domain}/auth/google/callback"
}

output "ecr_repository_url" {
  description = "Registry address that CI pushes the image to."
  value       = aws_ecr_repository.goals_hub.repository_url
}

output "cluster_name" {
  description = "ECS cluster name, for scripts/deploy.sh (ECS_CLUSTER_NAME)."
  value       = module.staging.cluster_name
}

output "service_name" {
  description = "ECS service name, for scripts/deploy.sh (ECS_SERVICE_NAME)."
  value       = module.staging.service_name
}

output "container_name" {
  description = "Container name in the task definition, for scripts/deploy.sh (ECS_CONTAINER_NAME)."
  value       = module.staging.container_name
}

output "database_address" {
  description = "Host name of the PostgreSQL database, for the POSTGRES_URL secret."
  value       = module.staging.database_address
}

output "database_password_parameter" {
  description = "SSM parameter that holds the database master password."
  value       = module.staging.database_password_parameter
}
