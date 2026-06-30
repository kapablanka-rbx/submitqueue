variable "name_prefix" {
  description = "Prefix for resource names"
  type        = string
}

variable "aws_region" {
  description = "AWS region for ECR and log configuration"
  type        = string
}

variable "vpc_id" {
  description = "VPC ID for service discovery"
  type        = string
}

variable "private_subnet_ids" {
  description = "Private subnet IDs for ECS tasks"
  type        = list(string)
}

variable "ecs_sg_id" {
  description = "Security group ID for ECS tasks"
  type        = string
}

variable "target_group_arn" {
  description = "ARN of the ALB target group"
  type        = string
}

variable "ecs_cpu" {
  description = "CPU units for the ECS task"
  type        = number
}

variable "ecs_memory" {
  description = "Memory in MiB for the ECS task"
  type        = number
}

variable "desired_count" {
  description = "Desired number of ECS tasks"
  type        = number
}

variable "sqs_queue_arn" {
  description = "ARN of the SQS queue for task role permissions"
  type        = string
}

variable "sqs_queue_name" {
  description = "Name of the SQS queue for autoscaling metric"
  type        = string
}

variable "s3_bucket_arn" {
  description = "ARN of the S3 bucket for task role permissions"
  type        = string
}

variable "database_endpoint" {
  description = "Aurora database endpoint for container environment"
  type        = string
}

variable "redis_endpoint" {
  description = "Redis endpoint for container environment"
  type        = string
}

variable "github_webhook_secret_arn" {
  description = "ARN of the GitHub webhook secret in Secrets Manager"
  type        = string
}

variable "teamcity_token_arn" {
  description = "ARN of the TeamCity token in Secrets Manager"
  type        = string
}

variable "database_password_arn" {
  description = "ARN of the database password in Secrets Manager"
  type        = string
}
