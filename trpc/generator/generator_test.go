package generator

import (
	"go/format"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/panyam/protokit/testutil"
	trpcv1 "github.com/panyam/protokit/trpc/protos/gen/protokit/trpc/v1"
)

const pkg = "chat.v1"

func methodOpts(o *trpcv1.MethodOptions) *descriptorpb.MethodOptions {
	opts := &descriptorpb.MethodOptions{}
	proto.SetExtension(opts, trpcv1.E_Method, o)
	return opts
}

func serviceOpts(o *trpcv1.ServiceOptions) *descriptorpb.ServiceOptions {
	opts := &descriptorpb.ServiceOptions{}
	proto.SetExtension(opts, trpcv1.E_Service, o)
	return opts
}

func flatten(disc string) map[string]*descriptorpb.OneofOptions {
	opts := &descriptorpb.OneofOptions{}
	proto.SetExtension(opts, trpcv1.E_Flatten, &trpcv1.FlattenOptions{Discriminator: disc})
	return map[string]*descriptorpb.OneofOptions{"body": opts}
}

func variant(v string) *descriptorpb.FieldOptions {
	opts := &descriptorpb.FieldOptions{}
	proto.SetExtension(opts, trpcv1.E_Variant, v)
	return opts
}

// plugin builds a file with Req and Resp messages, plus extra messages, and one service.
func plugin(t *testing.T, svc testutil.TestService, extra ...testutil.TestMessage) *protogen.Plugin {
	t.Helper()
	msgs := append([]testutil.TestMessage{
		{Name: "Req", Fields: []testutil.TestField{
			{Name: "id", Number: 1, TypeName: "string"},
			{Name: "n", Number: 2, TypeName: "int32"},
			{Name: "tags", Number: 3, TypeName: "string", Repeated: true},
		}},
		{Name: "Resp", Fields: []testutil.TestField{{Name: "id", Number: 1, TypeName: "string"}}},
	}, extra...)
	return testutil.CreateTestPlugin(t, &testutil.TestProtoSet{Files: []testutil.TestFile{{
		Name: "chat/v1/chat.proto", Pkg: pkg, Messages: msgs, Services: []testutil.TestService{svc},
	}}})
}

func method(name string, opts *descriptorpb.MethodOptions) testutil.TestMethod {
	return testutil.TestMethod{Name: name, InputType: pkg + ".Req", OutputType: pkg + ".Resp", Options: opts}
}

func collectOne(t *testing.T, p *protogen.Plugin) (fileData, error) {
	t.Helper()
	return collect(p.Files[len(p.Files)-1])
}

func TestCasePath(t *testing.T) {
	for in, want := range map[string][3]string{
		"GetSession": {"getSession", "get-session", "get_session"},
		"GetV2Books": {"getV2Books", "get-v2-books", "get_v2_books"},
		"HTTPGet":    {"httpGet", "http-get", "http_get"},
		"Events":     {"events", "events", "events"},
	} {
		for i, c := range []trpcv1.PathCase{trpcv1.PathCase_LOWER_CAMEL, trpcv1.PathCase_KEBAB, trpcv1.PathCase_SNAKE} {
			if got := CasePath(in, c); got != want[i] {
				t.Errorf("CasePath(%s, %s) = %q, want %q", in, c, got, want[i])
			}
		}
	}
}

func TestProcedures(t *testing.T) {
	noSideEffects := &descriptorpb.MethodOptions{IdempotencyLevel: descriptorpb.MethodOptions_NO_SIDE_EFFECTS.Enum()}
	stream := method("Watch", nil)
	stream.ServerStreaming = true
	resumable := method("Follow", methodOpts(&trpcv1.MethodOptions{ResumeKey: "id"}))
	resumable.ServerStreaming = true
	p := plugin(t, testutil.TestService{
		Name:    "ChatService",
		Options: serviceOpts(&trpcv1.ServiceOptions{PathPrefix: "chat.", PathCase: trpcv1.PathCase_KEBAB}),
		Methods: []testutil.TestMethod{
			method("GetSession", nil),
			method("ListSessions", nil),
			method("Getaway", nil),
			method("Lookup", noSideEffects),
			method("Rename", methodOpts(&trpcv1.MethodOptions{Path: "session.rename"})),
			method("Count", methodOpts(&trpcv1.MethodOptions{Type: trpcv1.ProcedureType_QUERY})),
			method("GetOrCreate", methodOpts(&trpcv1.MethodOptions{Type: trpcv1.ProcedureType_MUTATION})),
			method("Hidden", methodOpts(&trpcv1.MethodOptions{Exclude: true})),
			stream,
			resumable,
		},
	})
	data, err := collectOne(t, p)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, proc := range data.Services[0].Procedures {
		got = append(got, strings.TrimSpace(proc.GoMethod+" "+proc.Path+" "+proc.Type+" "+proc.StreamID))
	}
	want := []string{
		"GetSession chat.get-session Query",
		"ListSessions chat.list-sessions Query",
		"Getaway chat.getaway Mutation",
		"Lookup chat.lookup Query",
		"Rename session.rename Mutation",
		"Count chat.count Query",
		"GetOrCreate chat.get-or-create Mutation",
		"Watch chat.watch Subscription",
		"Follow chat.follow Subscription GetId",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("procedures\n got %q\nwant %q", got, want)
	}
}

// TestOnlyAnnotated checks that without a service option only annotated rpcs become procedures,
// and that a service with none gets no output.
func TestOnlyAnnotated(t *testing.T) {
	data, err := collectOne(t, plugin(t, testutil.TestService{Name: "S", Methods: []testutil.TestMethod{
		method("GetA", nil),
		method("GetB", methodOpts(&trpcv1.MethodOptions{})),
	}}))
	if err != nil || len(data.Services) != 1 || len(data.Services[0].Procedures) != 1 || data.Services[0].Procedures[0].Path != "getB" {
		t.Fatalf("collect = %+v, %v", data, err)
	}

	data, err = collectOne(t, plugin(t, testutil.TestService{Name: "S", Methods: []testutil.TestMethod{method("GetA", nil)}}))
	if err != nil || len(data.Services) != 0 {
		t.Fatalf("unannotated service: %+v, %v", data, err)
	}
}

func TestProcedureErrors(t *testing.T) {
	all := serviceOpts(&trpcv1.ServiceOptions{})
	clientStream := method("Upload", nil)
	clientStream.ClientStreaming = true
	queryStream := method("Watch", methodOpts(&trpcv1.MethodOptions{Type: trpcv1.ProcedureType_QUERY}))
	queryStream.ServerStreaming = true
	resumeOn := func(key string) testutil.TestMethod {
		m := method("Follow", methodOpts(&trpcv1.MethodOptions{ResumeKey: key}))
		m.ServerStreaming = true
		return m
	}
	cases := map[string][]testutil.TestMethod{
		"a client-streaming rpc can't":                                      {clientStream},
		"a server-streaming rpc is a subscription":                          {queryStream},
		"only a server-streaming rpc can be":                                {method("Get", methodOpts(&trpcv1.MethodOptions{Type: trpcv1.ProcedureType_SUBSCRIPTION}))},
		`both have the procedure path "getA"`:                               {method("GetA", nil), method("Other", methodOpts(&trpcv1.MethodOptions{Path: "getA"}))},
		"resume_key needs a server-streaming rpc":                           {method("Get", methodOpts(&trpcv1.MethodOptions{ResumeKey: "id"}))},
		`resume_key "nope" isn't a field of Req`:                            {resumeOn("nope")},
		`resume_key "n" must name a string field, not int32`:                {resumeOn("n")},
		`resume_key "tags" must name a string field, not a repeated string`: {resumeOn("tags")},
	}
	for want, methods := range cases {
		_, err := collectOne(t, plugin(t, testutil.TestService{Name: "S", Options: all, Methods: methods}))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("collect = %v, want %q", err, want)
		}
	}
}

func TestFlattenChecks(t *testing.T) {
	member := func(name string, num int32, typ string, opts *descriptorpb.FieldOptions) testutil.TestField {
		return testutil.TestField{Name: name, Number: num, TypeName: typ, OneofIndex: 0, Options: opts}
	}
	plain := func(name string, num int32) testutil.TestField {
		return testutil.TestField{Name: name, Number: num, TypeName: "string", OneofIndex: -1}
	}
	a := testutil.TestMessage{Name: "A", Fields: []testutil.TestField{{Name: "a_id", Number: 1, TypeName: "string"}}}
	b := testutil.TestMessage{Name: "B", Fields: []testutil.TestField{{Name: "b_id", Number: 1, TypeName: "string"}}}
	clash := testutil.TestMessage{Name: "Clash", Fields: []testutil.TestField{{Name: "session_id", Number: 1, TypeName: "string"}}}
	event := func(disc string, fields ...testutil.TestField) testutil.TestMessage {
		return testutil.TestMessage{Name: "Event", Oneofs: []string{"body"}, OneofOptions: flatten(disc),
			Fields: append([]testutil.TestField{plain("session_id", 1)}, fields...)}
	}
	cases := map[string]testutil.TestMessage{
		"":                              event("kind", member("a", 2, pkg+".A", variant("x")), member("b", 3, pkg+".B", nil)),
		"flatten needs a discriminator": event("", member("a", 2, pkg+".A", nil)),
		`discriminator "sessionId" is already a JSON key`: event("sessionId", member("a", 2, pkg+".A", nil)),
		"member s must be a message of your own":          event("kind", member("s", 2, "string", nil)),
		`member clash writes the key "sessionId"`:         event("kind", member("clash", 2, pkg+".Clash", nil)),
		`members a and b both have the variant "x"`:       event("kind", member("a", 2, pkg+".A", variant("x")), member("b", 3, pkg+".B", variant("x"))),
	}
	for want, ev := range cases {
		svc := testutil.TestService{Name: "S", Methods: []testutil.TestMethod{{
			Name: "Send", InputType: pkg + ".Event", OutputType: pkg + ".Resp",
			Options: methodOpts(&trpcv1.MethodOptions{}),
		}}}
		_, err := collectOne(t, plugin(t, svc, a, b, clash, ev))
		if want == "" {
			if err != nil {
				t.Errorf("valid flatten: %v", err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("collect = %v, want %q", err, want)
		}
	}
}

// TestGeneratedParses renders a file and checks the output is Go that gofmt leaves alone.
func TestGeneratedParses(t *testing.T) {
	stream := method("Watch", methodOpts(&trpcv1.MethodOptions{ResumeKey: "id"}))
	stream.ServerStreaming = true
	p := plugin(t, testutil.TestService{
		Name:    "ChatService",
		Options: serviceOpts(&trpcv1.ServiceOptions{}),
		Methods: []testutil.TestMethod{method("GetSession", nil), stream},
	})
	for _, f := range p.Files {
		if f.Generate {
			Generate(p, f, Config{})
		}
	}
	resp := p.Response()
	if resp.Error != nil {
		t.Fatal(*resp.Error)
	}
	if len(resp.File) != 1 || !strings.HasSuffix(resp.File[0].GetName(), "chat/v1/chat.pb.trpc.go") {
		t.Fatalf("files = %v", resp.File)
	}
	src := resp.File[0].GetContent()
	if _, err := parser.ParseFile(token.NewFileSet(), "chat.pb.trpc.go", src, 0); err != nil {
		t.Fatalf("generated code doesn't parse: %v\n%s", err, src)
	}
	if formatted, err := format.Source([]byte(src)); err != nil || string(formatted) != src {
		t.Errorf("gofmt would change the generated code: %v", err)
	}
	for _, want := range []string{
		"GetSession(ctx context.Context, req *Req) (*Resp, error)",
		"Watch(req *Req, stream runtime.Stream[Resp]) error",
		`Path:   "getSession",`,
		"Type:   runtime.Subscription,",
		"return in.GetId()",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q:\n%s", want, src)
		}
	}
}

// TestForwarders renders both forwarders for a unary rpc and a subscription.
func TestForwarders(t *testing.T) {
	stream := method("Watch", nil)
	stream.ServerStreaming = true
	src := render(t, Config{GRPC: true, Connect: true}, testutil.TestService{
		Name:    "ChatService",
		Options: serviceOpts(&trpcv1.ServiceOptions{}),
		Methods: []testutil.TestMethod{method("GetSession", nil), stream},
	})
	for _, want := range []string{
		`"google.golang.org/grpc"`,
		`"connectrpc.com/connect"`,
		`"io"`,
		"GetSession(ctx context.Context, in *Req, opts ...grpc.CallOption) (*Resp, error)",
		"Watch(ctx context.Context, in *Req, opts ...grpc.CallOption) (grpc.ServerStreamingClient[Resp], error)",
		"func ForwardChatServiceTRPCToGRPC(srv runtime.Server, client ChatServiceTRPCGRPCClient) error",
		"func ForwardChatServiceTRPCToConnect(srv runtime.Server, client *connect.Client) error",
		`client.CallUnary(ctx, connect.Spec{StreamType: connect.StreamTypeUnary, Schema: File_chat_v1_chat_proto.Services().ByName("ChatService").Methods().ByName("GetSession"), Procedure: "/chat.v1.ChatService/GetSession"}, &in, &resp)`,
		`client.CallServerStream(ctx, connect.Spec{StreamType: connect.StreamTypeServer, Schema: File_chat_v1_chat_proto.Services().ByName("ChatService").Methods().ByName("Watch"), Procedure: "/chat.v1.ChatService/Watch"}, &in)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}

	// Without a subscription no forwarder needs io, and without options no forwarder comes
	// out.
	src = render(t, Config{GRPC: true}, testutil.TestService{
		Name: "ChatService", Options: serviceOpts(&trpcv1.ServiceOptions{}), Methods: []testutil.TestMethod{method("GetSession", nil)},
	})
	if strings.Contains(src, `"io"`) || strings.Contains(src, "connectrpc") {
		t.Errorf("unary-only gRPC forwarder imports io or names connect:\n%s", src)
	}
	src = render(t, Config{Connect: true}, testutil.TestService{
		Name: "ChatService", Options: serviceOpts(&trpcv1.ServiceOptions{}), Methods: []testutil.TestMethod{method("GetSession", nil)},
	})
	if strings.Contains(src, `"io"`) || strings.Contains(src, "grpc") {
		t.Errorf("unary-only Connect forwarder imports io or names grpc:\n%s", src)
	}
	src = render(t, Config{}, testutil.TestService{
		Name: "ChatService", Options: serviceOpts(&trpcv1.ServiceOptions{}), Methods: []testutil.TestMethod{method("GetSession", nil)},
	})
	if strings.Contains(src, "Forward") || strings.Contains(src, "grpc") {
		t.Errorf("no variants, but a forwarder came out:\n%s", src)
	}
}

// render generates the service's file with cfg and checks it parses and is gofmt clean.
func render(t *testing.T, cfg Config, svc testutil.TestService, extra ...testutil.TestMessage) string {
	t.Helper()
	p := plugin(t, svc, extra...)
	for _, f := range p.Files {
		if f.Generate {
			Generate(p, f, cfg)
		}
	}
	resp := p.Response()
	if resp.Error != nil {
		t.Fatal(*resp.Error)
	}
	src := resp.File[0].GetContent()
	if _, err := parser.ParseFile(token.NewFileSet(), "chat.pb.trpc.go", src, 0); err != nil {
		t.Fatalf("generated code doesn't parse: %v\n%s", err, src)
	}
	if formatted, err := format.Source([]byte(src)); err != nil || string(formatted) != src {
		t.Errorf("gofmt would change the generated code: %v", err)
	}
	return src
}

// bodyMsgs are a message with one repeated field, one with one map field, and one with two
// fields.
var bodyMsgs = []testutil.TestMessage{
	{Name: "List", Fields: []testutil.TestField{{Name: "items", Number: 1, TypeName: pkg + ".Resp", Repeated: true}}},
	{Name: "ByID", Fields: []testutil.TestField{{Name: "by_id", Number: 1, TypeName: pkg + ".Resp", IsMap: true, MapKeyType: "string"}}},
	{Name: "Two", Fields: []testutil.TestField{
		{Name: "items", Number: 1, TypeName: "string", Repeated: true},
		{Name: "next", Number: 2, TypeName: "string"},
	}},
}

func bodyMethod(name, in, out string, o *trpcv1.MethodOptions) testutil.TestMethod {
	return testutil.TestMethod{Name: name, InputType: pkg + "." + in, OutputType: pkg + "." + out, Options: methodOpts(o)}
}

func TestBody(t *testing.T) {
	svc := testutil.TestService{
		Name:    "ChatService",
		Options: serviceOpts(&trpcv1.ServiceOptions{}),
		Methods: []testutil.TestMethod{
			bodyMethod("GetMany", "List", "ByID", &trpcv1.MethodOptions{InputBody: "items", OutputBody: "by_id"}),
			bodyMethod("Save", "ByID", "List", &trpcv1.MethodOptions{InputBody: "by_id"}),
		},
	}
	data, err := collectOne(t, plugin(t, svc, bodyMsgs...))
	if err != nil {
		t.Fatal(err)
	}
	procs := data.Services[0].Procedures
	if procs[0].InputBody != "items" || procs[0].OutputBody != "by_id" || procs[1].InputBody != "by_id" || procs[1].OutputBody != "" {
		t.Fatalf("procedures = %+v", procs)
	}

	src := render(t, Config{GRPC: true, Connect: true}, svc, bodyMsgs...)
	for _, want := range []string{
		`runtime.UnmarshalField(input, &in, "items")`,
		`return runtime.MarshalField(out, "by_id")`,
		`return runtime.MarshalField(&resp, "by_id")`,
		`runtime.UnmarshalField(input, &in, "by_id")`,
		"return runtime.Marshal(out)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
	if n := strings.Count(src, `runtime.UnmarshalField(input, &in, "items")`); n != 3 {
		t.Errorf("GetMany decodes its body in %d places, want 3: in-process, gRPC and Connect", n)
	}
}

func TestBodyErrors(t *testing.T) {
	stream := bodyMethod("Watch", "Req", "List", &trpcv1.MethodOptions{OutputBody: "items"})
	stream.ServerStreaming = true
	for want, m := range map[string]testutil.TestMethod{
		`input_body "nope" isn't a field of List`:                        bodyMethod("A", "List", "Resp", &trpcv1.MethodOptions{InputBody: "nope"}),
		`output_body "items" must be the only field of Two, which has 2`: bodyMethod("A", "Req", "Two", &trpcv1.MethodOptions{OutputBody: "items"}),
		`input_body "id" must name a repeated or map field, not string`:  bodyMethod("A", "Resp", "Resp", &trpcv1.MethodOptions{InputBody: "id"}),
		"output_body needs a query or mutation":                          stream,
	} {
		_, err := collectOne(t, plugin(t, testutil.TestService{Name: "S", Options: serviceOpts(&trpcv1.ServiceOptions{}), Methods: []testutil.TestMethod{m}}, bodyMsgs...))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("collect = %v, want %q", err, want)
		}
	}
}
