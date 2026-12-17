// Command protoc-gen-request writes the CodeGeneratorRequest it gets from buf to one file, as
// protojson. The golden test replays it into protoc-gen-mcp, so `go test` regenerates the
// fixtures without buf, from the same descriptors and the same plugin options.
//
// The option out=<file> names the file. Every other option goes into the saved request as
// protoc-gen-mcp's parameter. Run it with strategy: all, so one request holds every file.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/panyam/protokit/mcp/tests/internal/request"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/pluginpb"
)

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "protoc-gen-request:", err)
		os.Exit(1)
	}
}

func run(r io.Reader, w io.Writer) error {
	in, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	req := &pluginpb.CodeGeneratorRequest{}
	if err := proto.Unmarshal(in, req); err != nil {
		return err
	}
	var out string
	var params []string
	for _, p := range strings.Split(req.GetParameter(), ",") {
		switch {
		case strings.HasPrefix(p, "out="):
			out = strings.TrimPrefix(p, "out=")
		case p != "":
			params = append(params, p)
		}
	}
	if out == "" {
		return fmt.Errorf("no out=<file> option")
	}
	req.Parameter = proto.String(strings.Join(params, ","))
	// protogen reads only comments from source info, so locations without one go.
	for _, f := range req.ProtoFile {
		if info := f.GetSourceCodeInfo(); info != nil {
			kept := info.Location[:0]
			for _, loc := range info.Location {
				if loc.LeadingComments != nil || loc.TrailingComments != nil || len(loc.LeadingDetachedComments) > 0 {
					kept = append(kept, loc)
				}
			}
			info.Location = kept
		}
	}
	// source_file_descriptors repeat the files to generate, with source-only options.
	// protogen never reads them.
	req.SourceFileDescriptors = nil
	// The compiler version changes with each buf release and protoc-gen-mcp never reads it.
	req.CompilerVersion = nil
	data, err := request.Encode(req)
	if err != nil {
		return err
	}
	resp := &pluginpb.CodeGeneratorResponse{
		SupportedFeatures: proto.Uint64(uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)),
		File:              []*pluginpb.CodeGeneratorResponse_File{{Name: &out, Content: proto.String(string(data) + "\n")}},
	}
	b, err := proto.Marshal(resp)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}
