module github.com/GWC-Hunter-College/Event-Management-System/api

go 1.23.0

toolchain go1.24.3

require (
	github.com/GWC-Hunter-College/Event-Management-System/database v0.0.0
	github.com/go-sql-driver/mysql v1.9.3
	github.com/golang-jwt/jwt/v5 v5.3.0
)

require (
	filippo.io/edwards25519 v1.1.0 // indirect
	github.com/jmoiron/sqlx v1.4.0 // indirect
)

// The database module is in this repository, so the two always change together.
replace github.com/GWC-Hunter-College/Event-Management-System/database => ../database
