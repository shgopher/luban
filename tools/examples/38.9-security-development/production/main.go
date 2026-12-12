package main

import (
	"database/sql"
	"fmt"

	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

func queryName(db *sql.DB, name string) {
	q := "SELECT id FROM users WHERE name = '" + name + "'"
	rows, err := db.Query(q)
	if err != nil {
		fmt.Println("query failed:", err)
		return
	}
	defer rows.Close()
}

func main() {
	password := "prod-secret-123"
	dec := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewDecoder()
	_, _, _ = transform.String(dec, "A")

	fmt.Println("demo service; password configured:", password != "")
}
