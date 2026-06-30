resource "aws_sqs_queue" "deadletter" {
  name                      = "${var.name_prefix}-events-dlq"
  message_retention_seconds = 1209600 # 14 days

  tags = {
    Name = "${var.name_prefix}-events-dlq"
  }
}

resource "aws_sqs_queue" "main" {
  name                       = "${var.name_prefix}-events"
  visibility_timeout_seconds = 60
  message_retention_seconds  = 1209600 # 14 days
  receive_wait_time_seconds  = 20      # long polling

  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.deadletter.arn
    maxReceiveCount     = 3
  })

  tags = {
    Name = "${var.name_prefix}-events"
  }
}

resource "aws_sqs_queue_policy" "deadletter" {
  queue_url = aws_sqs_queue.deadletter.id

  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid       = "AllowRedriveFromMainQueue"
        Effect    = "Allow"
        Principal = { Service = "sqs.amazonaws.com" }
        Action    = "sqs:SendMessage"
        Resource  = aws_sqs_queue.deadletter.arn
        Condition = {
          ArnEquals = {
            "aws:SourceArn" = aws_sqs_queue.main.arn
          }
        }
      }
    ]
  })
}
