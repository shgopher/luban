package main

import (
	"fmt"
	"regexp"
)

func main() {
	ordRe := regexp.MustCompile(`-(\d+)$`)
	posRe := regexp.MustCompile(`MASTER_LOG_FILE='([^']+)', MASTER_LOG_POS=(\d+)`)
	for _, host := range []string{"mysql-0", "mysql-1", "mysql-2"} {
		ord := ordRe.FindStringSubmatch(host)[1]
		role, cnf := "slave", "slave.cnf"
		if ord == "0" {
			role, cnf = "master", "master.cnf"
		}
		fmt.Printf("HOST=%s ORDINAL=%s ROLE=%s SERVER_ID=%d CONFIG=%s PVC=data-%s DNS=%s.mysql\n",
			host, ord, role, 100+int(ord[0]-'0'), cnf, host, host)
	}
	line := "-- CHANGE MASTER TO MASTER_LOG_FILE='mysql-bin.000003', MASTER_LOG_POS=857;"
	m := posRe.FindStringSubmatch(line)
	fmt.Printf("DUMP_LINE=%s\n", line)
	fmt.Printf("SQL=CHANGE MASTER TO MASTER_HOST='mysql-0.mysql', MASTER_USER='repl', MASTER_PASSWORD='replpass', MASTER_LOG_FILE='%s', MASTER_LOG_POS=%s; START REPLICA;\n", m[1], m[2])
	fmt.Println("SKIP_GATE=exist:/var/lib/mysql/mysql -> clone skipped")
	fmt.Println("REPLAY_GATE=marker:.replicated exists -> init skipped")
}
