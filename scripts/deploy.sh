#!/usr/bin/env bash
# Deploys the image that is tagged for the environment (for staging: goals-hub:staging):
#   1. runs the database migrations as a one-off ECS task, with the same image and secrets as the service;
#   2. starts a new deployment of the service and waits until it is stable.
#
# It needs the AWS CLI with credentials and these variables. `terraform output` prints the values:
#   ECS_CLUSTER_NAME    the ECS cluster, such as staging
#   ECS_SERVICE_NAME    the ECS service and task definition family, such as staging-goals-hub
#   ECS_CONTAINER_NAME  the container in the task definition (default: goals-hub)
set -euo pipefail

: "${ECS_CLUSTER_NAME:?Set ECS_CLUSTER_NAME, for example: export ECS_CLUSTER_NAME=\$(terraform -chdir=terraform output -raw cluster_name)}"
: "${ECS_SERVICE_NAME:?Set ECS_SERVICE_NAME, for example: export ECS_SERVICE_NAME=\$(terraform -chdir=terraform output -raw service_name)}"
ECS_CONTAINER_NAME="${ECS_CONTAINER_NAME:-goals-hub}"

overrides="$(mktemp)"
trap 'rm -f "$overrides"' EXIT
# The image's entrypoint is the goals-hub binary, so this command runs "goals-hub migrate".
printf '{"containerOverrides":[{"name":"%s","command":["migrate"]}]}\n' "$ECS_CONTAINER_NAME" >"$overrides"

echo "Running the database migrations on cluster ${ECS_CLUSTER_NAME}..."
task_arn="$(aws ecs run-task \
  --cluster "$ECS_CLUSTER_NAME" \
  --launch-type EC2 \
  --task-definition "$ECS_SERVICE_NAME" \
  --overrides "file://${overrides}" \
  --query 'tasks[0].taskArn' --output text)"
if [ -z "$task_arn" ] || [ "$task_arn" = "None" ]; then
  echo "ECS could not start the migration task. Is an instance registered with the cluster?" >&2
  exit 1
fi
echo "Migration task: ${task_arn}"
aws ecs wait tasks-stopped --cluster "$ECS_CLUSTER_NAME" --tasks "$task_arn"

exit_code="$(aws ecs describe-tasks \
  --cluster "$ECS_CLUSTER_NAME" \
  --tasks "$task_arn" \
  --query 'tasks[0].containers[0].exitCode' --output text)"
if [ "$exit_code" != "0" ]; then
  echo "The migration task failed (exit code ${exit_code}). Its output is in the CloudWatch log group ${ECS_SERVICE_NAME}." >&2
  exit 1
fi
echo "Migrations finished."

echo "Starting a new deployment of ${ECS_SERVICE_NAME}..."
aws ecs update-service \
  --cluster "$ECS_CLUSTER_NAME" \
  --service "$ECS_SERVICE_NAME" \
  --force-new-deployment \
  --query 'service.serviceName' --output text >/dev/null

echo "Waiting for the service to become stable..."
aws ecs wait services-stable --cluster "$ECS_CLUSTER_NAME" --services "$ECS_SERVICE_NAME"
echo "The service is stable."
