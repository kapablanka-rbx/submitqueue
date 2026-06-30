variable "name_prefix" {
  description = "Prefix for resource names"
  type        = string
}

variable "private_subnet_ids" {
  description = "Private subnet IDs for the DB subnet group"
  type        = list(string)
}

variable "vpc_id" {
  description = "VPC ID for the database"
  type        = string
}

variable "database_sg_id" {
  description = "Security group ID for the database"
  type        = string
}

variable "db_instance_class" {
  description = "Instance class for Aurora instances"
  type        = string
}

variable "database_password_arn" {
  description = "ARN of the Secrets Manager secret containing the master password"
  type        = string
}
