terraform {
  required_providers {
    local = {
      source  = "hashicorp/local"
      version = "2.5.2"
    }
  }
}

provider "local" {}

# 模拟 IaC 管住的一份文本配置：内容由 Terraform 声明，不能手改。
resource "local_file" "gateway" {
  filename = "/work/state/gateway.conf"
  content  = "timeout=3s\n"
}
