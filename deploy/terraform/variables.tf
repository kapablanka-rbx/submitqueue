variable "environment" {
  description = "Deployment environment name (dev, staging, prod)"
  type        = string

  validation {
    condition     = contains(["dev", "staging", "prod"], var.environment)
    error_message = "Environment must be one of: dev, staging, prod."
  }
}

variable "aws_region" {
  description = "AWS region for resource deployment"
  type        = string
  default     = "us-east-1"
}

variable "project_name" {
  description = "Project identifier used in resource naming"
  type        = string
  default     = "submitqueue"
}

variable "vpc_cidr" {
  description = "CIDR block for the VPC"
  type        = string
  default     = "10.0.0.0/16"
}

variable "ecs_cpu" {
  description = "CPU units for the ECS task (1024 = 1 vCPU)"
  type        = number
  default     = 512
}

variable "ecs_memory" {
  description = "Memory in MiB for the ECS task"
  type        = number
  default     = 1024
}

variable "desired_count" {
  description = "Desired number of ECS tasks"
  type        = number
  default     = 2
}

variable "db_instance_class" {
  description = "RDS instance class (use db.serverless for Aurora Serverless v2)"
  type        = string
  default     = "db.serverless"
}

variable "redis_node_type" {
  description = "ElastiCache node type for Redis"
  type        = string
  default     = "cache.t4g.micro"
}

variable "domain_name" {
  description = "Domain name for the ALB (e.g., submitqueue.example.com)"
  type        = string
}

variable "certificate_arn" {
  description = "ARN of the ACM certificate for HTTPS"
  type        = string
}

variable "github_webhook_secret_arn" {
  description = "ARN of the Secrets Manager secret containing the GitHub webhook secret"
  type        = string
}

variable "teamcity_token_arn" {
  description = "ARN of the Secrets Manager secret containing the TeamCity API token"
  type        = string
}

variable "database_password_arn" {
  description = "ARN of the Secrets Manager secret containing the database master password"
  type        = string
}
