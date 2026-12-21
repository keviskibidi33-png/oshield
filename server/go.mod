module github.com/ozyshield/ozyshield-server

go 1.26.0

require (
	github.com/golang-jwt/jwt/v5 v5.4.0
	github.com/jackc/pgx/v5 v5.13.0
	github.com/ozyshield/ozyshield-shared v0.0.0
	github.com/pquerna/otp v1.5.0
	github.com/pressly/goose/v3 v3.30.2
	golang.org/x/crypto v0.62.0
	golang.org/x/oauth2 v0.38.0
)

replace github.com/ozyshield/ozyshield-shared => ../shared

require (
	cloud.google.com/go/compute/metadata v0.3.0 // indirect
	github.com/boombuler/barcode v1.0.1-0.20190219062509-6c824513bacc // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/mfridman/interpolate v0.2.0 // indirect
	github.com/rogpeppe/go-internal v1.16.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)
