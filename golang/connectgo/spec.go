// Package connectgo builds the Go code generators write to call connect-go v2's low-level
// client. A forwarder calls (*connect.Client).CallUnary or CallServerStream, and both take a
// connect.Spec for the rpc.
//
// The package writes code as strings and doesn't import connect.
package connectgo

import (
	"strconv"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/descriptorpb"
)

// ImportPath is the path generated code names connect-go by. protogen would name the package
// of connectrpc.com/connect/v2 "v2", so code uses this path, and a plugin passes [RewriteImport]
// as protogen.Options.ImportRewriteFunc to write the v2 path out. protoc-gen-connect-go v2 does
// the same (golang/protobuf#1205).
const ImportPath protogen.GoImportPath = "connectrpc.com/connect"

// V2ImportPath is connect-go v2's real import path.
const V2ImportPath protogen.GoImportPath = "connectrpc.com/connect/v2"

// RewriteImport turns [ImportPath] into [V2ImportPath] and leaves any other path alone.
func RewriteImport(path protogen.GoImportPath) protogen.GoImportPath {
	if path == ImportPath {
		return V2ImportPath
	}
	return path
}

// Spec returns a Go expression for method's connect.Spec, as protoc-gen-connect-go v2 writes it:
// the stream type, the method descriptor from file's protoc-gen-go descriptor var, the
// "/package.Service/Method" procedure, and the idempotency level when the rpc sets one. gf
// imports connect and file's package as needed.
func Spec(gf *protogen.GeneratedFile, file *protogen.File, method *protogen.Method) string {
	ident := func(name string) string {
		return gf.QualifiedGoIdent(ImportPath.Ident(name))
	}
	stream := "StreamTypeUnary"
	switch {
	case method.Desc.IsStreamingClient() && method.Desc.IsStreamingServer():
		stream = "StreamTypeBidi"
	case method.Desc.IsStreamingClient():
		stream = "StreamTypeClient"
	case method.Desc.IsStreamingServer():
		stream = "StreamTypeServer"
	}
	svc := method.Parent.Desc
	expr := ident("Spec") + "{StreamType: " + ident(stream) +
		", Schema: " + gf.QualifiedGoIdent(file.GoDescriptorIdent) +
		".Services().ByName(" + strconv.Quote(string(svc.Name())) +
		").Methods().ByName(" + strconv.Quote(string(method.Desc.Name())) + ")" +
		", Procedure: " + strconv.Quote("/"+string(svc.FullName())+"/"+string(method.Desc.Name()))
	if opts, ok := method.Desc.Options().(*descriptorpb.MethodOptions); ok {
		switch opts.GetIdempotencyLevel() {
		case descriptorpb.MethodOptions_NO_SIDE_EFFECTS:
			expr += ", IdempotencyLevel: " + ident("IdempotencyNoSideEffects")
		case descriptorpb.MethodOptions_IDEMPOTENT:
			expr += ", IdempotencyLevel: " + ident("IdempotencyIdempotent")
		}
	}
	return expr + "}"
}
