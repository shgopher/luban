terraform {
  required_version = "= 1.9.8"
  required_providers {
    local = {
      source  = "hashicorp/local"
      version = "= 2.5.2"
    }
  }
}

provider "local" {}

variable "env" {
  type    = string
  default = "prod"
}

variable "replicas" {
  type    = number
  default = 2
}

variable "multi_az" {
  type    = bool
  default = false
}

# 期望态写成一个真实文件，让「漂移」看得见、摸得着。
resource "local_file" "app_config" {
  filename = "${path.module}/out-${var.env}.json"
  content  = jsonencode({
    service  = "orders"
    replicas = var.replicas
    image    = "orders:v1.2.0"
  })
}

# terraform_data 是 Terraform 1.4+ 内置资源，不需要任何 provider，且支持 import。
# input 字段可原地更新（~ update）；triggers_replace 变化则强制重建（-/+ replace），
# 等价于 aws_db_instance 的 multi_az 这种 ForceNew 字段。
resource "terraform_data" "db_instance" {
  input = {
    engine   = "postgres"
    replicas = 2
    multi_az = var.multi_az
  }

  triggers_replace = {
    multi_az = var.multi_az # 只有这个字段动才强制重建
  }
}
