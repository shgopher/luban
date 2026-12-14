terraform {
  required_providers {
    local = {
      source = "hashicorp/local"
      version = "2.5.2"
    }
  }
}

resource "local_file" "app_config" {
  filename = "/root/luban-14.3/runtime/app.env"
  content  = "LOG_LEVEL=info\nDB_POOL=20\nIMAGE=v1.2.0\n"
}
