resource "aws_cloudwatch_log_group" "application" {
  name              = "/ecs/submitqueue"
  retention_in_days = 30

  tags = {
    Name = "${var.name_prefix}-app-logs"
  }
}

resource "aws_cloudwatch_metric_alarm" "sqs_queue_depth" {
  alarm_name          = "${var.name_prefix}-sqs-queue-depth-warning"
  alarm_description   = "SQS queue depth exceeds 100 messages"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  metric_name         = "ApproximateNumberOfMessagesVisible"
  namespace           = "AWS/SQS"
  period              = 60
  statistic           = "Average"
  threshold           = 100
  treat_missing_data  = "notBreaching"

  dimensions = {
    QueueName = var.sqs_queue_name
  }

  tags = {
    Name     = "${var.name_prefix}-sqs-depth-alarm"
    Severity = "warning"
  }
}

resource "aws_cloudwatch_metric_alarm" "ecs_cpu_high" {
  alarm_name          = "${var.name_prefix}-ecs-cpu-high-warning"
  alarm_description   = "ECS service CPU utilization exceeds 80%"
  comparison_operator = "GreaterThanThreshold"
  evaluation_periods  = 3
  metric_name         = "CPUUtilization"
  namespace           = "AWS/ECS"
  period              = 60
  statistic           = "Average"
  threshold           = 80
  treat_missing_data  = "notBreaching"

  dimensions = {
    ClusterName = var.ecs_cluster_name
    ServiceName = var.ecs_service_name
  }

  tags = {
    Name     = "${var.name_prefix}-cpu-alarm"
    Severity = "warning"
  }
}

resource "aws_cloudwatch_metric_alarm" "epoch_loop_stalled" {
  alarm_name          = "${var.name_prefix}-epoch-loop-stalled"
  alarm_description   = "No epoch completed in the last 5 minutes - epoch loop may be stalled"
  comparison_operator = "LessThanThreshold"
  evaluation_periods  = 1
  metric_name         = "EpochCompleted"
  namespace           = "SubmitQueue"
  period              = 300
  statistic           = "Sum"
  threshold           = 1
  treat_missing_data  = "breaching"

  dimensions = {
    Service = var.ecs_service_name
  }

  tags = {
    Name     = "${var.name_prefix}-epoch-stalled-alarm"
    Severity = "critical"
  }
}

resource "aws_cloudwatch_log_metric_filter" "epoch_completed" {
  name           = "${var.name_prefix}-epoch-completed"
  pattern        = "{ $.event = \"epoch_completed\" }"
  log_group_name = aws_cloudwatch_log_group.application.name

  metric_transformation {
    name          = "EpochCompleted"
    namespace     = "SubmitQueue"
    value         = "1"
    default_value = "0"

    dimensions = {
      Service = var.ecs_service_name
    }
  }
}
