output "alb_dns_name" {
  description = "DNS name of the Application Load Balancer"
  value       = module.ingress.alb_dns_name
}

output "ecs_cluster_arn" {
  description = "ARN of the ECS cluster"
  value       = module.compute.cluster_arn
}

output "database_endpoint" {
  description = "Aurora PostgreSQL cluster endpoint"
  value       = module.database.endpoint
}

output "redis_endpoint" {
  description = "ElastiCache Redis endpoint"
  value       = module.cache.endpoint
}

output "sqs_queue_url" {
  description = "URL of the SQS events queue"
  value       = module.queue.queue_url
}

output "s3_bucket_name" {
  description = "Name of the S3 storage bucket"
  value       = module.storage.bucket_name
}
