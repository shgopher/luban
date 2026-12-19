#!/usr/bin/expect -f
set timeout 1800
set cmd [lindex $argv 0]
log_user 1
spawn ssh -o StrictHostKeyChecking=no -o ConnectTimeout=20 root@189.24.91.75 $cmd
expect {
  -re "(?i)password:" { send "$env(REMOTE_PASS)\r"; exp_continue }
  eof
}
set result [wait]
puts "EXIT=[lindex $result 3]"
