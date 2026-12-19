// Package generator implements protoc-gen-trpc. It reads proto services with protokit.trpc.v1
// annotations and emits a Register<Service>TRPC function per service. The generated code
// registers through protokit/trpc/runtime, so it works with any tRPC library that has a runtime
// adapter.
//
// See trpc/README.md.
package generator

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/panyam/protokit/golang/connectgo"
	"github.com/panyam/protokit/names"
	"github.com/panyam/protokit/trpc/annotations"
	trpcv1 "github.com/panyam/protokit/trpc/protos/gen/protokit/trpc/v1"
)

// Config holds the plugin's options.
type Config struct {
	// GRPC adds Forward<Svc>TRPCToGRPC, which serves each procedure by calling a gRPC client.
	GRPC bool
	// Connect adds Forward<Svc>TRPCToConnect, which calls a connect-go v2 client instead.
	Connect bool
}

// Generate emits file's procedures into <name>.pb.trpc.go, next to its .pb.go. A file with no
// procedures gets no output. It reports a schema the runtime can't serve through gen.Error.
func Generate(gen *protogen.Plugin, file *protogen.File, cfg Config) {
	data, err := collect(file)
	if err != nil {
		gen.Error(fmt.Errorf("%s: %w", file.Desc.Path(), err))
		return
	}
	if len(data.Services) == 0 {
		return
	}
	data.GRPC, data.Connect = cfg.GRPC, cfg.Connect
	imports := []protogen.GoImportPath{"context", "encoding/json", "github.com/panyam/protokit/trpc/runtime"}
	if cfg.GRPC {
		imports = append(imports, "google.golang.org/grpc")
	}
	if cfg.Connect {
		imports = append(imports, connectgo.ImportPath)
	}
	if (cfg.GRPC || cfg.Connect) && data.hasSubscription() {
		imports = append(imports, "errors", "io")
	}
	gf := gen.NewGeneratedFile(file.GeneratedFilenamePrefix+".pb.trpc.go", file.GoImportPath)
	for _, imp := range imports {
		want := path.Base(string(imp)) + ".X"
		if got := gf.QualifiedGoIdent(protogen.GoIdent{GoName: "X", GoImportPath: imp}); got != want {
			gen.Error(fmt.Errorf("%s: import %s came out as %s, want %s", file.Desc.Path(), imp, got, want))
			return
		}
	}
	for i := range data.Services {
		for j := range data.Services[i].Procedures {
			p := &data.Services[i].Procedures[j]
			p.Input = gf.QualifiedGoIdent(p.input.GoIdent)
			p.Output = gf.QualifiedGoIdent(p.output.GoIdent)
			if cfg.Connect {
				p.ConnectSpec = connectgo.Spec(gf, file, p.method)
			}
		}
	}
	if err := fileTpl.Execute(gf, data); err != nil {
		gen.Error(fmt.Errorf("%s: template: %w", file.Desc.Path(), err))
	}
}

type fileData struct {
	Source    string
	GoPackage string
	Services  []serviceData
	GRPC      bool
	Connect   bool
}

func (d fileData) hasSubscription() bool {
	for _, s := range d.Services {
		for _, p := range s.Procedures {
			if p.Subscription() {
				return true
			}
		}
	}
	return false
}

type serviceData struct {
	Name       string
	Procedures []procedureData
}

type procedureData struct {
	GoMethod string // the rpc's Go method name
	FullName string
	Path     string
	Type     string // runtime constant: Query, Mutation or Subscription
	Input    string // qualified Go type, set once the file exists
	Output   string
	// StreamID is the getter for the request field resume_key names, such as "GetSessionId".
	// Empty when the rpc doesn't resume.
	StreamID string
	// ConnectSpec is the Go expression for the rpc's connect.Spec. Set for the connect variant.
	ConnectSpec string
	// InputBody and OutputBody are the proto names of the fields input_body and output_body
	// name. Empty when the procedure sends whole messages.
	InputBody  string
	OutputBody string

	input, output *protogen.Message
	method        *protogen.Method
}

// Decode returns the Go expression that decodes input into in.
func (p procedureData) Decode() string {
	if p.InputBody != "" {
		return "runtime.UnmarshalField(input, &in, " + strconv.Quote(p.InputBody) + ")"
	}
	return "runtime.Unmarshal(input, &in)"
}

// Encode returns the Go expression that encodes the response held in expr.
func (p procedureData) Encode(expr string) string {
	if p.OutputBody != "" {
		return "runtime.MarshalField(" + expr + ", " + strconv.Quote(p.OutputBody) + ")"
	}
	return "runtime.Marshal(" + expr + ")"
}

// Subscription reports whether the procedure is a subscription.
func (p procedureData) Subscription() bool { return p.Type == "Subscription" }

func collect(file *protogen.File) (fileData, error) {
	data := fileData{Source: file.Desc.Path(), GoPackage: string(file.GoPackageName)}
	paths := map[string]string{}
	checked := map[protoreflect.FullName]bool{}
	for _, svc := range file.Services {
		sd := serviceData{Name: svc.GoName}
		svcOpts := annotations.Service(svc.Desc)
		for _, m := range svc.Methods {
			mOpts := annotations.Method(m.Desc)
			if mOpts == nil && svcOpts == nil || mOpts != nil && mOpts.Exclude {
				continue
			}
			p, err := procedure(m, mOpts, svcOpts)
			if err != nil {
				return data, fmt.Errorf("%s: %w", m.Desc.FullName(), err)
			}
			if other, dup := paths[p.Path]; dup {
				return data, fmt.Errorf("%s and %s both have the procedure path %q", other, p.FullName, p.Path)
			}
			paths[p.Path] = p.FullName
			for _, msg := range []*protogen.Message{m.Input, m.Output} {
				if err := checkMessage(msg.Desc, checked); err != nil {
					return data, fmt.Errorf("%s: %w", m.Desc.FullName(), err)
				}
			}
			sd.Procedures = append(sd.Procedures, p)
		}
		if len(sd.Procedures) > 0 {
			data.Services = append(data.Services, sd)
		}
	}
	return data, nil
}

func procedure(m *protogen.Method, mOpts *trpcv1.MethodOptions, svcOpts *trpcv1.ServiceOptions) (procedureData, error) {
	p := procedureData{
		GoMethod: m.GoName,
		FullName: string(m.Desc.FullName()),
		input:    m.Input,
		output:   m.Output,
		method:   m,
	}
	if m.Desc.IsStreamingClient() {
		return p, fmt.Errorf("a client-streaming rpc can't be a tRPC procedure")
	}
	var typ trpcv1.ProcedureType
	if mOpts != nil {
		typ = mOpts.Type
		p.Path = mOpts.Path
	}
	switch {
	case m.Desc.IsStreamingServer():
		if typ != trpcv1.ProcedureType_PROCEDURE_TYPE_UNSPECIFIED && typ != trpcv1.ProcedureType_SUBSCRIPTION {
			return p, fmt.Errorf("a server-streaming rpc is a subscription, not a %s", typ)
		}
		p.Type = "Subscription"
	case typ == trpcv1.ProcedureType_SUBSCRIPTION:
		return p, fmt.Errorf("only a server-streaming rpc can be a subscription")
	case typ == trpcv1.ProcedureType_QUERY:
		p.Type = "Query"
	case typ == trpcv1.ProcedureType_MUTATION:
		p.Type = "Mutation"
	case isQueryName(m.GoName) || noSideEffects(m):
		p.Type = "Query"
	default:
		p.Type = "Mutation"
	}
	if p.Path == "" {
		p.Path = defaultPath(m.GoName, svcOpts)
	}
	if mOpts != nil && mOpts.ResumeKey != "" {
		getter, err := streamIDGetter(m, mOpts.ResumeKey)
		if err != nil {
			return p, err
		}
		p.StreamID = getter
	}
	if mOpts != nil && mOpts.InputBody != "" {
		if err := checkBody(m.Input, mOpts.InputBody, "input_body"); err != nil {
			return p, err
		}
		p.InputBody = mOpts.InputBody
	}
	if mOpts != nil && mOpts.OutputBody != "" {
		if p.Subscription() {
			return p, fmt.Errorf("output_body needs a query or mutation, since a subscription sends messages")
		}
		if err := checkBody(m.Output, mOpts.OutputBody, "output_body"); err != nil {
			return p, err
		}
		p.OutputBody = mOpts.OutputBody
	}
	return p, nil
}

// checkBody checks that field is msg's only field, and that it is repeated or a map. A second
// field would have nowhere to go on the wire.
func checkBody(msg *protogen.Message, field, option string) error {
	fds := msg.Desc.Fields()
	fd := fds.ByName(protoreflect.Name(field))
	switch {
	case fd == nil:
		return fmt.Errorf("%s %q isn't a field of %s", option, field, msg.Desc.Name())
	case fds.Len() != 1:
		return fmt.Errorf("%s %q must be the only field of %s, which has %d", option, field, msg.Desc.Name(), fds.Len())
	case !fd.IsList() && !fd.IsMap():
		return fmt.Errorf("%s %q must name a repeated or map field, not %s", option, field, kindName(fd))
	}
	return nil
}

// streamIDGetter returns the Go getter for the request field resume_key names. The field must
// be a singular string, since its value picks the stream.
func streamIDGetter(m *protogen.Method, key string) (string, error) {
	if !m.Desc.IsStreamingServer() {
		return "", fmt.Errorf("resume_key needs a server-streaming rpc")
	}
	for _, f := range m.Input.Fields {
		if string(f.Desc.Name()) != key {
			continue
		}
		if f.Desc.Kind() != protoreflect.StringKind || f.Desc.IsList() || f.Desc.IsMap() {
			return "", fmt.Errorf("resume_key %q must name a string field, not %s", key, kindName(f.Desc))
		}
		return "Get" + f.GoName, nil
	}
	return "", fmt.Errorf("resume_key %q isn't a field of %s", key, m.Input.Desc.Name())
}

func kindName(fd protoreflect.FieldDescriptor) string {
	switch {
	case fd.IsMap():
		return "a map"
	case fd.IsList():
		return "a repeated " + fd.Kind().String()
	}
	return fd.Kind().String()
}

// isQueryName reports whether a method name starts with the word Get or List.
func isQueryName(name string) bool {
	for _, prefix := range []string{"Get", "List"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok && (rest == "" || rest[0] < 'a' || rest[0] > 'z') {
			return true
		}
	}
	return false
}

func noSideEffects(m *protogen.Method) bool {
	mo, ok := m.Desc.Options().(*descriptorpb.MethodOptions)
	return ok && mo.GetIdempotencyLevel() == descriptorpb.MethodOptions_NO_SIDE_EFFECTS
}

// defaultPath builds a path from a method name with the service's path_prefix and path_case.
func defaultPath(goName string, svcOpts *trpcv1.ServiceOptions) string {
	var prefix string
	var pathCase trpcv1.PathCase
	if svcOpts != nil {
		prefix, pathCase = svcOpts.PathPrefix, svcOpts.PathCase
	}
	return prefix + CasePath(goName, pathCase)
}

// CasePath turns a method name into a path in the given case. Words split as
// names.SnakeCaser splits them, so GetV2Books gives getV2Books, get-v2-books or get_v2_books.
func CasePath(goName string, c trpcv1.PathCase) string {
	snake := names.SnakeCaser{}.ToSnakeCase(goName)
	switch c {
	case trpcv1.PathCase_KEBAB:
		return strings.ReplaceAll(snake, "_", "-")
	case trpcv1.PathCase_SNAKE:
		return snake
	}
	words := strings.Split(snake, "_")
	for i := 1; i < len(words); i++ {
		if words[i] != "" {
			words[i] = strings.ToUpper(words[i][:1]) + words[i][1:]
		}
	}
	return strings.Join(words, "")
}

// checkMessage refuses a flattened oneof the codec can't encode without losing information, in
// md and every message it reaches. A flattened member must be a plain message, and the JSON
// keys a member writes at the parent's level must not collide with the parent's own keys, the
// discriminator, or another flattened oneof's keys.
func checkMessage(md protoreflect.MessageDescriptor, checked map[protoreflect.FullName]bool) error {
	if checked[md.FullName()] {
		return nil
	}
	checked[md.FullName()] = true
	if _, err := topKeys(md, map[protoreflect.FullName]bool{}); err != nil {
		return err
	}
	fds := md.Fields()
	for i := 0; i < fds.Len(); i++ {
		fd := fds.Get(i)
		if fd.IsMap() {
			fd = fd.MapValue()
		}
		if fd.Message() != nil {
			if err := checkMessage(fd.Message(), checked); err != nil {
				return err
			}
		}
	}
	return nil
}

// topKeys returns the JSON keys md can write at its own level, flattened members' keys
// included, or an error naming the first collision. stack guards against a flattened member
// that contains its own parent.
func topKeys(md protoreflect.MessageDescriptor, stack map[protoreflect.FullName]bool) (map[string]bool, error) {
	if stack[md.FullName()] {
		return nil, fmt.Errorf("%s flattens into itself", md.FullName())
	}
	stack[md.FullName()] = true
	defer delete(stack, md.FullName())

	keys := map[string]bool{}
	var flat []protoreflect.OneofDescriptor
	fds := md.Fields()
	for i := 0; i < fds.Len(); i++ {
		fd := fds.Get(i)
		if o := fd.ContainingOneof(); o != nil && !o.IsSynthetic() {
			if _, ok := annotations.Flatten(o); ok {
				if o.Fields().Get(0) == fd {
					flat = append(flat, o)
				}
				continue
			}
		}
		keys[fd.JSONName()] = true
	}
	for _, o := range flat {
		disc, _ := annotations.Flatten(o)
		where := fmt.Sprintf("%s.%s", md.FullName(), o.Name())
		if disc == "" {
			return nil, fmt.Errorf("%s: flatten needs a discriminator", where)
		}
		if keys[disc] {
			return nil, fmt.Errorf("%s: discriminator %q is already a JSON key of %s", where, disc, md.Name())
		}
		mine := map[string]bool{disc: true}
		variants := map[string]string{}
		for i := 0; i < o.Fields().Len(); i++ {
			member := o.Fields().Get(i)
			mmd := member.Message()
			if mmd == nil || member.IsMap() || strings.HasPrefix(string(mmd.FullName()), "google.protobuf.") {
				return nil, fmt.Errorf("%s: member %s must be a message of your own to flatten", where, member.Name())
			}
			v := annotations.Variant(member)
			if other, dup := variants[v]; dup {
				return nil, fmt.Errorf("%s: members %s and %s both have the variant %q", where, other, member.Name(), v)
			}
			variants[v] = string(member.Name())
			memberKeys, err := topKeys(mmd, stack)
			if err != nil {
				return nil, err
			}
			for _, k := range sortedKeys(memberKeys) {
				if keys[k] || k == disc {
					return nil, fmt.Errorf("%s: member %s writes the key %q, which %s already has", where, member.Name(), k, md.Name())
				}
				mine[k] = true
			}
		}
		for k := range mine {
			keys[k] = true
		}
	}
	return keys, nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
