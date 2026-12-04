output "capacity_provider_names" {
  description = "ECS capacity provider names, keyed like var.capacity_providers."
  value       = { for key, provider in aws_ecs_capacity_provider.this : key => provider.name }
}

output "cluster_arn" {
  value = aws_ecs_cluster.this.arn
}

output "cluster_name" {
  value = aws_ecs_cluster.this.name
}

output "distribution_domain" {
  description = "Domain name of the CloudFront distribution."
  value       = aws_cloudfront_distribution.this.domain_name
}

output "listener_arn" {
  description = "Listener that services attach their routing rules to."
  value       = aws_lb_listener.http.arn
}
