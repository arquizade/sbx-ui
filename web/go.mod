// Stub module boundary, not a buildable package.
//
// Some npm packages ship Go sources (flatted, a Vite+ dependency, includes a
// Go port under node_modules). Without a module boundary here, `go build ./...`
// and `go test ./...` at the repository root descend into node_modules and treat
// those files as part of sbx-ui. The real module is the one in the parent
// directory.
module sbx-ui/web

go 1.22
