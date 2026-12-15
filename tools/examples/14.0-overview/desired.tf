terraform {
  required_providers {
    local = {
      source  = "hashicorp/local"
      version = "2.5.2"
    }
  }
}

resource "local_file" "app_config" {
  # 远程实测路径；在本目录复跑时把 filename 改成你的绝对路径。
  filename = "/root/luban-14.0-prod-b/runtime/app.env"
  content  = "LOG_LEVEL=info\nDB_POOL=20\nIMAGE=v1.2.0\n"
}
