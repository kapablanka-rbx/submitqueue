output "log_group_name" {
  description = "Name of the CloudWatch log group"
  value       = aws_cloudwatch_log_group.application.name
}

output "log_group_arn" {
  description = "ARN of the CloudWatch log group"
  value       = aws_cloudwatch_log_group.application.arn
}

output "sqs_alarm_arn" {
  description = "ARN of the SQS queue depth alarm"
  value       = aws_cloudwatch_metric_alarm.sqs_queue_depth.arn
}

output "cpu_alarm_arn" {
  description = "ARN of the ECS CPU alarm"
  value       = aws_cloudwatch_metric_alarm.ecs_cpu_high.arn
}

output "epoch_stalled_alarm_arn" {
  description = "ARN of the epoch loop stalled alarm"
  value       = aws_cloudwatch_metric_alarm.epoch_loop_stalled.arn
}
