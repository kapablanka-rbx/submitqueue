terraform {
  required_version = ">= 1.5.0"

  backend "s3" {
    bucket         = "submitqueue-terraform-state"
    key            = "dev/terraform.tfstate"
    region         = "us-east-1"
    dynamodb_table = "submitqueue-terraform-locks"
    encrypt        = true
  }
}

module "submitqueue" {
  source = "../../"

  environment   = "dev"
  aws_region    = "us-east-1"
  project_name  = "submitqueue"
  vpc_cidr      = "10.0.0.0/16"
  desired_count = 1
  ecs_cpu       = 256
  ecs_memory    = 512

  db_instance_class = "db.serverless"
  redis_node_type   = "cache.t4g.micro"

  domain_name     = "submitqueue-dev.internal.example.com"
  certificate_arn = var.certificate_arn

  github_webhook_secret_arn = var.github_webhook_secret_arn
  teamcity_token_arn        = var.teamcity_token_arn
  database_password_arn     = var.database_password_arn
}

variable "certificate_arn" {
  description = "ARN of the ACM certificate for HTTPS"
  type        = string
}

variable "github_webhook_secret_arn" {
  description = "ARN of the Secrets Manager secret for GitHub webhook"
  type        = string
}

variable "teamcity_token_arn" {
  description = "ARN of the Secrets Manager secret for TeamCity token"
  type        = string
}

variable "database_password_arn" {
  description = "ARN of the Secrets Manager secret for database password"
  type        = string
}

output "alb_dns_name" {
  description = "DNS name of the dev ALB"
  value       = module.submitqueue.alb_dns_name
}

output "ecs_cluster_arn" {
  description = "ARN of the dev ECS cluster"
  value       = module.submitqueue.ecs_cluster_arn
}

output "database_endpoint" {
  description = "Dev Aurora endpoint"
  value       = module.submitqueue.database_endpoint
}

output "redis_endpoint" {
  description = "Dev Redis endpoint"
  value       = module.submitqueue.redis_endpoint
}

output "sqs_queue_url" {
  description = "Dev SQS queue URL"
  value       = module.submitqueue.sqs_queue_url
}

output "s3_bucket_name" {
  description = "Dev S3 bucket name"
  value       = module.submitqueue.s3_bucket_name
}
