module github.com/ozyshield/ozyshield-agent

go 1.26.0

require (
	github.com/ozyshield/ozyshield-shared v0.0.0
	github.com/pquerna/otp v1.5.0
	golang.org/x/oauth2 v0.38.0
)

require (
	cloud.google.com/go/compute/metadata v0.3.0 // indirect
	github.com/boombuler/barcode v1.0.1-0.20190219062509-6c824513bacc // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/ozyshield/ozyshield-shared => ../shared
