locals {
  # Name of the service, its task definition family and its log group, such as "staging-goals-hub".
  fullname = "${var.cluster_name}-${var.name}"
}
