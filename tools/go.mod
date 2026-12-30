module github.com/nightah/encore/tools

go 1.27.0

require (
	github.com/getkin/kin-openapi v0.154.0
	github.com/oapi-codegen/oapi-codegen/v2 v2.9.0
	github.com/oapi-codegen/runtime v1.11.0
	go.yaml.in/yaml/v4 v4.0.0
)

require (
	actionlint.kjanat.dev v1.17.1 // indirect
	dario.cat/mergo v1.0.2 // indirect
	github.com/air-verse/air v1.69.0 // indirect
	github.com/andybalholm/brotli v1.3.0 // indirect
	github.com/apapsch/go-jsonmerge/v2 v2.0.0 // indirect
	github.com/bmatcuk/doublestar/v4 v4.10.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/dlclark/regexp2 v1.12.0 // indirect
	github.com/editorconfig-checker/editorconfig-checker/v4 v4.1.0 // indirect
	github.com/editorconfig/editorconfig-core-go/v2 v2.6.5 // indirect
	github.com/fatih/color v1.19.0 // indirect
	github.com/fsnotify/fsnotify v1.10.1 // indirect
	github.com/gabriel-vasile/mimetype v1.4.16 // indirect
	github.com/gkampitakis/ciinfo v0.3.5 // indirect
	github.com/go-openapi/jsonpointer v1.0.2 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/joho/godotenv v1.5.1 // indirect
	github.com/mattn/go-colorable v0.1.15 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/mattn/go-runewidth v0.0.28 // indirect
	github.com/mattn/go-shellwords v1.0.14 // indirect
	github.com/oasdiff/yaml v0.1.3 // indirect
	github.com/oasdiff/yaml3 v0.0.16 // indirect
	github.com/pelletier/go-toml v1.9.5 // indirect
	github.com/robfig/cron/v3 v3.0.1 // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3 // indirect
	github.com/theory/jsonpath v0.12.3 // indirect
	github.com/wlynxg/chardet v1.0.5 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/telemetry v0.0.0-20261209163622-71384a4e5764 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	golang.org/x/vuln v1.11.0 // indirect
	gopkg.in/ini.v1 v1.68.0 // indirect
)

tool (
	actionlint.kjanat.dev/cmd/actionlint
	github.com/air-verse/air
	github.com/editorconfig-checker/editorconfig-checker/v4/cmd/editorconfig-checker
	golang.org/x/vuln/cmd/govulncheck
)
