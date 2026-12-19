package connectgo

import (
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/panyam/protokit/testutil"
)

func TestSpec(t *testing.T) {
	get := &descriptorpb.MethodOptions{IdempotencyLevel: descriptorpb.MethodOptions_NO_SIDE_EFFECTS.Enum()}
	p := testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "chat/v1/chat.proto", Pkg: "chat.v1",
		Messages: []testutil.TestMessage{{Name: "Req"}, {Name: "Resp"}},
		Services: []testutil.TestService{{Name: "ChatService", Methods: []testutil.TestMethod{
			{Name: "GetSession", InputType: "chat.v1.Req", OutputType: "chat.v1.Resp", Options: get},
			{Name: "Watch", InputType: "chat.v1.Req", OutputType: "chat.v1.Resp", ServerStreaming: true},
		}}},
	}}})
	file := p.Files[len(p.Files)-1]
	gf := p.NewGeneratedFile("x.go", file.GoImportPath)
	for i, want := range []string{
		`connect.Spec{StreamType: connect.StreamTypeUnary, Schema: File_chat_v1_chat_proto.Services().ByName("ChatService").Methods().ByName("GetSession"), Procedure: "/chat.v1.ChatService/GetSession", IdempotencyLevel: connect.IdempotencyNoSideEffects}`,
		`connect.Spec{StreamType: connect.StreamTypeServer, Schema: File_chat_v1_chat_proto.Services().ByName("ChatService").Methods().ByName("Watch"), Procedure: "/chat.v1.ChatService/Watch"}`,
	} {
		if got := Spec(gf, file, file.Services[0].Methods[i]); got != want {
			t.Errorf("Spec\n got %s\nwant %s", got, want)
		}
	}
}

func TestRewriteImport(t *testing.T) {
	if got := RewriteImport(ImportPath); got != V2ImportPath {
		t.Errorf("RewriteImport(%s) = %s", ImportPath, got)
	}
	if got := RewriteImport("google.golang.org/grpc"); got != "google.golang.org/grpc" {
		t.Errorf("RewriteImport(grpc) = %s", got)
	}
}
