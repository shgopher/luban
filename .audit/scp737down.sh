#!/usr/bin/expect -f
set timeout 600
set src [lindex $argv 0]
set dst [lindex $argv 1]
log_user 1
spawn scp -o StrictHostKeyChecking=no -o ConnectTimeout=20 root@189.24.91.75:$src $dst
expect {
  -re "(?i)password:" { send "$env(REMOTE_PASS)\r"; exp_continue }
  eof
}
puts "EXIT=[lindex $result 3]"
