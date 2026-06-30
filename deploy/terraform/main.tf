terraform {
  required_version = ">= 1.5.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
  }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Project     = var.project_name
      Environment = var.environment
      ManagedBy   = "terraform"
    }
  }
}

locals {
  name_prefix = "${var.project_name}-${var.environment}"
}

module "networking" {
  source = "./modules/networking"

  name_prefix = local.name_prefix
  vpc_cidr    = var.vpc_cidr
  aws_region  = var.aws_region
}

module "queue" {
  source = "./modules/queue"

  name_prefix = local.name_prefix
}

module "storage" {
  source = "./modules/storage"

  name_prefix = local.name_prefix
  environment = var.environment
}

module "database" {
  source = "./modules/database"

  name_prefix            = local.name_prefix
  private_subnet_ids     = module.networking.private_subnet_ids
  vpc_id                 = module.networking.vpc_id
  database_sg_id         = module.networking.database_sg_id
  db_instance_class      = var.db_instance_class
  database_password_arn  = var.database_password_arn
}

module "cache" {
  source = "./modules/cache"

  name_prefix        = local.name_prefix
  private_subnet_ids = module.networking.private_subnet_ids
  redis_sg_id        = module.networking.redis_sg_id
  redis_node_type    = var.redis_node_type
}

module "ingress" {
  source = "./modules/ingress"

  name_prefix       = local.name_prefix
  vpc_id            = module.networking.vpc_id
  public_subnet_ids = module.networking.public_subnet_ids
  alb_sg_id         = module.networking.alb_sg_id
  certificate_arn   = var.certificate_arn
  domain_name       = var.domain_name
}

module "compute" {
  source = "./modules/compute"

  name_prefix             = local.name_prefix
  aws_region              = var.aws_region
  vpc_id                  = module.networking.vpc_id
  private_subnet_ids      = module.networking.private_subnet_ids
  ecs_sg_id               = module.networking.ecs_sg_id
  target_group_arn        = module.ingress.target_group_arn
  ecs_cpu                 = var.ecs_cpu
  ecs_memory              = var.ecs_memory
  desired_count           = var.desired_count
  sqs_queue_arn           = module.queue.queue_arn
  sqs_queue_name          = module.queue.queue_name
  s3_bucket_arn           = module.storage.bucket_arn
  database_endpoint       = module.database.endpoint
  redis_endpoint          = module.cache.endpoint
  github_webhook_secret_arn = var.github_webhook_secret_arn
  teamcity_token_arn      = var.teamcity_token_arn
  database_password_arn   = var.database_password_arn
}

module "monitoring" {
  source = "./modules/monitoring"

  name_prefix      = local.name_prefix
  ecs_cluster_name = module.compute.cluster_name
  ecs_service_name = module.compute.service_name
  sqs_queue_name   = module.queue.queue_name
}
