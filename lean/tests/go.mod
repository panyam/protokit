module github.com/panyam/protokit/lean/tests

go 1.24.6

require (
	github.com/panyam/protokit v0.8.0
	github.com/panyam/protokit/rt v0.8.0
	google.golang.org/protobuf v1.36.11
)

replace (
	github.com/panyam/protokit => ../..
	github.com/panyam/protokit/rt => ../../rt
)
