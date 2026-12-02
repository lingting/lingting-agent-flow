module github.com/lingting/agentflow

go 1.25.7

require (
	github.com/gofrs/flock v0.13.1
	github.com/pkg/sftp v1.13.9
	github.com/pressly/goose/v3 v3.27.2
	github.com/spf13/cobra v1.10.2
	golang.org/x/crypto v0.52.0
	// golang.org/x/tools 只用于生成期的 go/packages 类型加载（cmd/agentflow-gen 与
	// internal/apigen）：不进入产品运行路径。准入记录见 .steps/V5-final.md §2.2。
	golang.org/x/tools v0.45.0
	gopkg.in/yaml.v3 v3.0.1
	modernc.org/sqlite v1.53.0
)

require (
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.21 // indirect
	github.com/mfridman/interpolate v0.0.2 // indirect
	github.com/ncruces/go-strftime v1.0.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/sethvargo/go-retry v0.3.0 // indirect
	go.uber.org/multierr v1.11.0 // indirect
	golang.org/x/sync v0.21.0 // indirect
	modernc.org/libc v1.73.4 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.11.0 // indirect
)

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/kr/fs v0.1.0 // indirect
	github.com/spf13/pflag v1.0.9 // indirect
	golang.org/x/mod v0.36.0 // indirect
	golang.org/x/sys v0.47.0 // indirect
)
