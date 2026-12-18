module github.com/panyam/protokit/trpc/tests

go 1.26.0

require (
	github.com/panyam/protokit/trpc v0.6.0
	google.golang.org/protobuf v1.36.11
)

replace (
	github.com/panyam/protokit => ../..
	github.com/panyam/protokit/trpc => ..
)
