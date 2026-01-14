#!/bin/bash
echo "=== Step-by-Step Destruction ==="

echo "1. Destroying service..."
terraform destroy -target=module.staging.module.service -auto-approve

echo "2. Destroying cluster..."
terraform destroy -target=module.staging.module.cluster -auto-approve

echo "3. Destroying database..."
terraform destroy -target=module.staging.module.database -auto-approve

echo "4. Destroying network..."
terraform destroy -target=module.staging.module.network -auto-approve

echo "5. Final cleanup..."
terraform destroy -auto-approve

echo "✅ All resources destroyed!"
