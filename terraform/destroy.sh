#!/usr/bin/env bash
# Destroys everything this configuration created, part by part, in an order that ECS accepts:
# the service first, then the cluster, the database and the network.
set -euo pipefail
cd "$(dirname "$0")"

echo "This deletes the staging environment: the service, the cluster, the load balancer,"
echo "CloudFront, the network and the database (without a final snapshot)."
read -r -p 'Type "staging" to continue: ' answer
if [ "$answer" != "staging" ]; then
  echo "Cancelled."
  exit 1
fi

echo "1. Destroying the service..."
terraform destroy -target=module.staging.module.service -auto-approve

echo "2. Destroying the cluster..."
terraform destroy -target=module.staging.module.cluster -auto-approve

echo "3. Destroying the database..."
terraform destroy -target=module.staging.module.database -auto-approve

echo "4. Destroying the network..."
terraform destroy -target=module.staging.module.network -auto-approve

echo "5. Destroying everything that is left..."
terraform destroy -auto-approve

echo "Done: all resources are destroyed."
