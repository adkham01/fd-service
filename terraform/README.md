# Infrastructure

Terraform for running Goals Hub on AWS. One `staging` environment is defined in
[`main.tf`](main.tf); a second environment would be another `module` block.

## What it creates

| Part | Resources |
| --- | --- |
| Network | A VPC (`10.0.0.0/16`) across three Availability Zones with public, private, and database subnets, one NAT gateway, and a bastion host that only the addresses in `bastion_ingress` can reach |
| Database | PostgreSQL 17 on RDS (`db.t4g.micro`, 50 GB, encrypted, not public). The generated master password is kept in SSM Parameter Store |
| Cluster | An ECS cluster on EC2 Spot instances (`t3a.medium`, Amazon Linux 2023) in an Auto Scaling group, an internal Application Load Balancer, and a CloudFront distribution that reaches the load balancer through a VPC origin and serves the site over HTTPS on a `*.cloudfront.net` address |
| Service | The ECS task definition and service for the application (port 8080, health check on `/healthz`), its secrets in SSM Parameter Store, a CloudWatch log group, and least-privilege IAM roles |
| Registry | An ECR repository, `goals-hub`, that CI pushes images to |

CloudFront never caches pages or form posts and passes the session cookie through. It caches
only `/static/*`.

## Costs

A NAT gateway, an RDS instance, an EC2 instance, and a load balancer cost money for every hour
they exist, whether or not anyone uses the site. Create the environment when you need it and run
`./destroy.sh` when you are done.

## Before the first apply

1. Install Terraform 1.10 or later and the AWS CLI, and sign in to AWS with permission to create
   the resources above.
2. Create the S3 bucket that holds the state. Use your own bucket name and tell Terraform about it with
   `terraform init -backend-config="bucket=<name>"`, or change `bucket` in [`backend.tf`](backend.tf).

   ```sh
   BUCKET=<your-bucket-name>
   aws s3api create-bucket --bucket "$BUCKET" --region us-east-1
   aws s3api put-bucket-versioning --bucket "$BUCKET" --versioning-configuration Status=Enabled
   aws s3api put-bucket-encryption --bucket "$BUCKET" \
     --server-side-encryption-configuration '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"}}]}'
   aws s3api put-public-access-block --bucket "$BUCKET" \
     --public-access-block-configuration BlockPublicAcls=true,IgnorePublicAcls=true,BlockPublicPolicy=true,RestrictPublicBuckets=true
   ```

   The state holds secrets, such as the database password and the SSH keys, so the bucket must stay private.
3. Copy `terraform.tfvars.example` to `terraform.tfvars` and set `bastion_ingress` to your public IP
   address. `terraform.tfvars` is git-ignored.

## Create the environment

```sh
terraform init
terraform plan
terraform apply
```

The first apply creates the empty ECR repository, so the service can't start yet. It needs an
image tagged `staging` and its secrets.

## Set the secrets

Terraform creates one SSM parameter for each secret, filled with the placeholder `example`, and
never overwrites what you put there afterwards. Set the real values once:

| Parameter | Value |
| --- | --- |
| `/staging/service/google-client-id` | The OAuth client ID. Add the URL from `terraform output -raw google_redirect_url` to the client's authorized redirect URIs |
| `/staging/service/google-client-secret` | The OAuth client secret |
| `/staging/service/postgres-url` | `postgres://staging:<password>@<database_address>:5432/postgres?sslmode=require` |
| `/staging/service/session-secret` | A random string of at least 32 characters: `openssl rand -base64 48` |

```sh
aws ssm put-parameter --overwrite --type SecureString \
  --name /staging/service/session-secret --value "$(openssl rand -base64 48)"

# The database host and password for the postgres-url value:
terraform output -raw database_address
aws ssm get-parameter --with-decryption --name /staging/database/password --query Parameter.Value --output text
```

## Deploy

CI builds the image, pushes it to the ECR repository (`terraform output -raw ecr_repository_url`)
and tags the tested image `staging`. Then [`scripts/deploy.sh`](../scripts/deploy.sh) runs the
database migrations as a one-off ECS task and starts a new deployment:

```sh
export ECS_CLUSTER_NAME=$(terraform output -raw cluster_name)
export ECS_SERVICE_NAME=$(terraform output -raw service_name)
export ECS_CONTAINER_NAME=$(terraform output -raw container_name)
../scripts/deploy.sh
```

The site is at `terraform output -raw url`.

## Checks without AWS access

None of these needs credentials, and CI runs them on every change to this directory:

```sh
terraform fmt -check -recursive
terraform init -backend=false
terraform validate
terraform test     # plans everything against a mocked AWS provider
tflint --init && tflint --recursive
```

## CI

[`terraform.yaml`](../.github/workflows/terraform.yaml) always runs the checks above. Planning
and applying are opt-in, so a push can't change AWS by accident:

- Set the repository variable `TERRAFORM_ENABLED` to `true`, and the secrets `AWS_ACCESS_KEY_ID`
  and `AWS_SECRET_ACCESS_KEY`, to get a `terraform plan` on every run. The plan is printed in the
  log and not uploaded: it contains secrets, and anyone can download the artifacts of a public
  repository. `BASTION_INGRESS`, a JSON list such as `["203.0.113.7/32"]`, sets the bastion's allowed addresses.
- To apply, run the workflow manually on `main` with **apply** ticked. The job waits for approval
  in the `production` environment, so add required reviewers to it under **Settings > Environments**.

## Tear down

```sh
./destroy.sh
```

It asks you to type the environment name, then destroys the service, the cluster, the database
and the network, in that order. The database has no final snapshot.
