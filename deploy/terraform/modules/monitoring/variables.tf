variable "name_prefix" {
  description = "Prefix for resource names"
  type        = string
}

variable "ecs_cluster_name" {
  description = "Name of the ECS cluster for alarm dimensions"
  type        = string
}

variable "ecs_service_name" {
  description = "Name of the ECS service for alarm dimensions"
  type        = string
}

variable "sqs_queue_name" {
  description = "Name of the SQS queue for alarm dimensions"
  type        = string
}
