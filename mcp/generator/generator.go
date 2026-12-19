// Package generator implements protoc-gen-mcp. It reads proto service
// definitions with mcp_tool, mcp_resource and mcp_prompt annotations, and
// emits Go registration functions. The generated code registers through
// protokit/mcp/runtime, so it works with any MCP library that has a runtime
// adapter.
//
// The generator always emits in-process registration. [Config.Variants] adds
// forwarders to a gRPC or ConnectRPC client. Templates are loaded from
// embedded .tmpl files via go:embed.
//
// Tool annotations support custom names, descriptions, timeouts,
// structured output with result summary templates, and namespace prefixing.
// Resource annotations support both static URIs and RFC 6570 URI templates.
// Prompt arguments are auto-derived from request message fields.
//
// See mcp/README.md.
package generator

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"
	"time"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/panyam/protokit/core"
	"github.com/panyam/protokit/filter"
	"github.com/panyam/protokit/golang/connectgo"
	"github.com/panyam/protokit/mcp/annotations"
	mcpv1 "github.com/panyam/protokit/mcp/protos/gen/mcp/v1"
	"github.com/panyam/protokit/mcp/schema"
	"github.com/panyam/protokit/names"
)

// Config holds generation options.
type Config struct {
	// PackageSuffix is appended to the Go package name. Default: "mcp".
	PackageSuffix string

	// Variants picks the forwarders to generate: "grpc" adds Forward<Svc>ToGRPC and "connect"
	// adds Forward<Svc>ToConnect. In-process registration (Register<Svc>MCP) always comes out.
	// "inprocess" selects no forwarder, so a set holding only "inprocess" turns off the default.
	// Default (nil or empty): [DefaultVariants].
	Variants map[string]bool

	// SnakeWords lists words to keep whole when a tool or prompt name comes from its method
	// name, such as "OAuth2": with it, OAuth2Token becomes oauth2_token, not o_auth2_token.
	// Generate adds the words the file's proto package declares in protokit.core.v1.file.
	// See names.SnakeCaser for how a word matches. Default empty. A word added later renames
	// every tool whose method name contains it.
	SnakeWords []string

	// Filter picks the services and methods to generate, through protokit's filter package:
	// a set of service names, and method globs matched against the method's short name.
	// Generation skips an excluded method as if it had no annotation. Nil generates everything.
	Filter *filter.Criteria
}

// DefaultVariants are the forwarders emitted when Config.Variants is empty.
var DefaultVariants = map[string]bool{"grpc": true}

// HasVariant reports whether a variant should be generated.
func (c Config) HasVariant(name string) bool {
	if len(c.Variants) == 0 {
		return DefaultVariants[name]
	}
	return c.Variants[name]
}

// snakeWords merges the plugin's snake_word options with the snake_words file's proto package
// declares in protokit.core.v1.file. Each word comes once. A word from the proto must pass the
// same check as snake_word, and the error names it.
func snakeWords(gen *protogen.Plugin, file *protogen.File, fromPlugin []string) ([]string, error) {
	words := names.Words(append([]string(nil), fromPlugin...))
	seen := map[string]bool{}
	for _, w := range words {
		seen[w] = true
	}
	for _, w := range core.SnakeWords(gen, file) {
		if seen[w] {
			continue
		}
		if err := words.Set(w); err != nil {
			return nil, fmt.Errorf("protokit.core.v1.file snake_words in package %s: %w", file.Desc.Package(), err)
		}
		seen[w] = true
	}
	return words, nil
}

// Generate processes a proto file and emits MCP registration code.
func Generate(gen *protogen.Plugin, file *protogen.File, cfg Config) {
	if len(file.Services) == 0 {
		return
	}

	suffix := cfg.PackageSuffix

	importPath := file.GoImportPath
	if suffix != "" {
		importPath += protogen.GoImportPath("/" + suffix)
	}

	gf := gen.NewGeneratedFile(
		file.GeneratedFilenamePrefix+".pb.mcp.go",
		importPath,
	)

	if err := registerImports(gf, cfg); err != nil {
		gen.Error(fmt.Errorf("%s: %w", file.Desc.Path(), err))
		return
	}

	words, err := snakeWords(gen, file, cfg.SnakeWords)
	if err != nil {
		gen.Error(fmt.Errorf("annotation error in %s: %w", file.Desc.Path(), err))
		return
	}
	cfg.SnakeWords = words

	data, err := collectFileData(file, gf, cfg)
	if err != nil {
		gen.Error(fmt.Errorf("annotation error in %s: %w", file.Desc.Path(), err))
		return
	}
	if len(data.Services) == 0 {
		// protogen fails the whole run on a created file with nothing in it.
		gf.Skip()
		return
	}

	if err := fileTpl.Execute(gf, data); err != nil {
		gen.Error(fmt.Errorf("template execution failed for %s: %w", file.Desc.Path(), err))
	}
}

// registerImports adds the packages the template names to gf's imports, before any message
// type, so they get the names the template writes. protogen then writes one import block,
// sorted as gofmt sorts it (#57). A message package with a clashing name gets a numbered name
// instead, through QualifiedGoIdent.
func registerImports(gf *protogen.GeneratedFile, cfg Config) error {
	imports := []protogen.GoImportPath{"context", "encoding/json", "fmt", "time", "github.com/panyam/protokit/mcp/runtime"}
	if cfg.HasVariant("grpc") {
		imports = append(imports, "google.golang.org/grpc")
	}
	if cfg.HasVariant("connect") {
		imports = append(imports, connectgo.ImportPath)
	}
	for _, imp := range imports {
		want := path.Base(string(imp)) + ".X"
		if got := gf.QualifiedGoIdent(protogen.GoIdent{GoName: "X", GoImportPath: imp}); got != want {
			return fmt.Errorf("import %s came out as %s, want %s", imp, got, want)
		}
	}
	return nil
}

// fileData holds all data needed to render the template for one file.
type fileData struct {
	SourcePath    string
	GoPackage     string
	PackageSuffix string
	GRPC          bool // emit gRPC forwarding variants
	Connect       bool // emit ConnectRPC forwarding variants
	Services      []serviceData
	Timestamp     string
}

// serviceData holds data for one proto service.
type serviceData struct {
	Name         string // Go name (e.g. "UserService")
	Namespace    string // from mcp_service annotation
	Tools        []toolData
	Resources    []resourceData
	Prompts      []promptData
	Completions  []completionData
	Elicitations []elicitData
	Samplings    []samplingData
}

// HasContent reports whether the service has any tools, resources, or prompts to generate.
func (sd serviceData) HasContent() bool {
	return len(sd.Tools) > 0 || len(sd.Resources) > 0 || len(sd.Prompts) > 0
}

// CompleterMethods returns the deduplicated set of methods for the Completer
// interface, derived from all completion registrations.
func (sd serviceData) CompleterMethods() []completerMethod {
	seen := map[string]bool{}
	var methods []completerMethod
	for _, c := range sd.Completions {
		for _, f := range c.Fields {
			if !seen[f.GoMethod] {
				seen[f.GoMethod] = true
				methods = append(methods, completerMethod{GoMethod: f.GoMethod, Field: f.Name})
			}
		}
	}
	return methods
}

// completionData groups completable fields for one (refType, refName) pair.
type completionData struct {
	RefType string            // "ref/prompt" or "ref/resource"
	RefName string            // prompt name or resource URI template
	Method  string            // full name of the rpc behind the prompt or template
	Fields  []completionField // fields that support completion
}

// completionField is a single completable field within a completion registration.
type completionField struct {
	Name     string // argument/param name (e.g. "book_id")
	GoMethod string // Go method name on the Completer interface (e.g. "CompleteBookId")
}

// completerMethod describes a unique method on the Completer interface.
type completerMethod struct {
	GoMethod string // e.g. "CompleteBookId"
	Field    string // e.g. "book_id"
}

// resourceData holds data for one MCP resource generated from a unary RPC.
type resourceData struct {
	MethodName   string // Go method name (e.g. "GetUserProfile")
	FullName     string // proto full name (e.g. "users.v1.UserService.GetUserProfile")
	ConnectSpec  string // Go expression for the rpc's connect.Spec; set for the connect variant
	URI          string // URI or URI template from mcp_resource.uri_template
	Name         string // display name
	MimeType     string // content MIME type (default: "application/json")
	Description  string
	IsTemplate   bool     // true if URI contains template variables
	Params       []string // extracted template variable names
	RequestType  string   // qualified Go ident
	ResponseType string   // qualified Go ident
}

// promptData holds data for one MCP prompt generated from a unary RPC.
type promptData struct {
	MethodName   string // Go method name
	FullName     string // proto full name
	ConnectSpec  string // Go expression for the rpc's connect.Spec; set for the connect variant
	PromptName   string // MCP prompt name (snake_case)
	Description  string
	Arguments    []promptArg // derived from request message fields
	RequestType  string      // qualified Go ident
	ResponseType string      // qualified Go ident
}

// promptArg describes a single prompt argument derived from a proto field.
type promptArg struct {
	Name        string // proto field name (JSON name)
	Description string // from field comment or empty
	Required    bool   // true for non-optional scalar fields
}

// elicitData holds data for one generated elicitation helper.
type elicitData struct {
	ToolMethodName string // parent tool's Go method name (e.g. "ReviewBook")
	Message        string // default prompt message shown to user
	SchemaType     string // qualified Go ident for the schema message (e.g. "ReviewApproval")
	SchemaJSON     string // JSON Schema string derived from the proto message
	GoHelper       string // exported helper name (e.g. "ElicitReviewApproval")
}

// samplingData holds data for one generated sampling helper.
type samplingData struct {
	ToolMethodName       string // parent tool's Go method name
	GoHelper             string // exported helper name (e.g. "SampleForReviewBook")
	SystemPrompt         string
	MaxTokens            int32
	IncludeContext       string
	IntelligencePriority float32
	SpeedPriority        float32
	CostPriority         float32
}

// toolData holds data for one MCP tool generated from a unary RPC.
type toolData struct {
	MethodName    string // Go method name (e.g. "GetUser")
	FullName      string // proto full name, for errors (e.g. "users.v1.UserService.GetUser")
	ConnectSpec   string // Go expression for the rpc's connect.Spec; set for the connect variant
	ToolName      string // MCP tool name (e.g. "get_user")
	Description   string
	Timeout       string // Go duration literal, empty if not set
	Structured    bool   // use StructuredResult instead of TextResult
	ResultSummary string // template for human-readable summary, empty if not set
	RequestType   string // qualified Go ident for the generated file
	ResponseType  string // qualified Go ident
	InputSchema   string // JSON string of the input schema
	OutputSchema  string // JSON string of the response schema; empty unless structured
	Hints         *toolHints
	Needs         []string // runtime.Feature constants the handler needs, e.g. "runtime.FeatureSampling"
}

// toolHints holds a tool's MCP hints. A nil field is unset.
type toolHints struct {
	ReadOnly, Destructive, Idempotent, OpenWorld *bool
}

// Literal returns the hints as a runtime.ToolAnnotations composite literal.
func (h *toolHints) Literal() string {
	var b strings.Builder
	b.WriteString("&runtime.ToolAnnotations{")
	for _, f := range []struct {
		name string
		v    *bool
	}{{"ReadOnlyHint", h.ReadOnly}, {"DestructiveHint", h.Destructive}, {"IdempotentHint", h.Idempotent}, {"OpenWorldHint", h.OpenWorld}} {
		if f.v != nil {
			fmt.Fprintf(&b, "%s: runtime.Bool(%t), ", f.name, *f.v)
		}
	}
	return strings.TrimSuffix(b.String(), ", ") + "}"
}

// collectHints reads the hints from mcp_tool, with read_only and idempotent defaulting from the
// method's idempotency_level. It returns nil when no hint is set.
func collectHints(method *protogen.Method, opts *mcpv1.MCPToolOptions) *toolHints {
	h := &toolHints{}
	yes := true
	if mo, ok := method.Desc.Options().(*descriptorpb.MethodOptions); ok && mo != nil {
		switch mo.GetIdempotencyLevel() {
		case descriptorpb.MethodOptions_NO_SIDE_EFFECTS:
			h.ReadOnly, h.Idempotent = &yes, &yes
		case descriptorpb.MethodOptions_IDEMPOTENT:
			h.Idempotent = &yes
		}
	}
	if opts != nil {
		if opts.ReadOnly != nil {
			h.ReadOnly = opts.ReadOnly
		}
		if opts.Destructive != nil {
			h.Destructive = opts.Destructive
		}
		if opts.Idempotent != nil {
			h.Idempotent = opts.Idempotent
		}
		if opts.OpenWorld != nil {
			h.OpenWorld = opts.OpenWorld
		}
	}
	if h.ReadOnly == nil && h.Destructive == nil && h.Idempotent == nil && h.OpenWorld == nil {
		return nil
	}
	return h
}

func collectFileData(file *protogen.File, gf *protogen.GeneratedFile, cfg Config) (fileData, error) {
	data := fileData{
		SourcePath:    file.Desc.Path(),
		GoPackage:     string(file.GoPackageName),
		PackageSuffix: cfg.PackageSuffix,
		GRPC:          cfg.HasVariant("grpc"),
		Connect:       cfg.HasVariant("connect"),
		Timestamp:     time.Now().UTC().Format(time.RFC3339),
	}

	criteria := cfg.Filter
	if criteria == nil {
		criteria = filter.NewCriteria()
	}
	for _, svc := range file.Services {
		if !filter.Service(svc, criteria, filter.Hooks{}).Include {
			continue
		}
		sd, err := collectServiceDataFiltered(svc, file, gf, names.SnakeCaser{Words: cfg.SnakeWords}, criteria)
		if err != nil {
			return fileData{}, err
		}
		if cfg.HasVariant("connect") {
			addConnectSpecs(&sd, svc, file, gf)
		}
		if sd.HasContent() {
			data.Services = append(data.Services, sd)
		}
	}
	if err := checkUniqueToolNames(data.Services); err != nil {
		return fileData{}, err
	}

	return data, nil
}

// checkUniqueToolNames fails on two tools with one name in a generated file. Registering both
// would make the second replace the first, on any MCP library.
func checkUniqueToolNames(services []serviceData) error {
	seen := map[string]string{}
	for _, sd := range services {
		for _, td := range sd.Tools {
			if first, ok := seen[td.ToolName]; ok {
				return fmt.Errorf("duplicate tool name %q from %s and %s: give each service its own mcp_service.namespace, or set mcp_tool.name",
					td.ToolName, first, td.FullName)
			}
			seen[td.ToolName] = td.FullName
		}
	}
	return nil
}

func collectServiceData(svc *protogen.Service, file *protogen.File, gf *protogen.GeneratedFile, caser names.SnakeCaser) (serviceData, error) {
	return collectServiceDataFiltered(svc, file, gf, caser, filter.NewCriteria())
}

// addConnectSpecs sets each tool's, resource's and prompt's ConnectSpec, for the connect
// forwarders. It runs only for the connect variant, so other output never imports connect.
func addConnectSpecs(sd *serviceData, svc *protogen.Service, file *protogen.File, gf *protogen.GeneratedFile) {
	spec := map[string]string{}
	for _, m := range svc.Methods {
		spec[string(m.Desc.FullName())] = connectgo.Spec(gf, file, m)
	}
	for i := range sd.Tools {
		sd.Tools[i].ConnectSpec = spec[sd.Tools[i].FullName]
	}
	for i := range sd.Resources {
		sd.Resources[i].ConnectSpec = spec[sd.Resources[i].FullName]
	}
	for i := range sd.Prompts {
		sd.Prompts[i].ConnectSpec = spec[sd.Prompts[i].FullName]
	}
}

func collectServiceDataFiltered(svc *protogen.Service, file *protogen.File, gf *protogen.GeneratedFile, caser names.SnakeCaser, criteria *filter.Criteria) (serviceData, error) {
	sd := serviceData{
		Name: svc.GoName,
	}

	// Read mcp_service annotation for namespace and defaults.
	var defaultSampling *mcpv1.MCPSamplingOptions
	var defaultElicit *mcpv1.MCPElicitOptions
	if svcOpts := annotations.GetServiceOptions(svc.Desc.Options()); svcOpts != nil {
		sd.Namespace = svcOpts.Namespace
		defaultSampling = svcOpts.DefaultSampling
		defaultElicit = svcOpts.DefaultElicit
	}

	for _, method := range svc.Methods {
		// Skip streaming methods — MCP tools are request-response.
		if method.Desc.IsStreamingClient() || method.Desc.IsStreamingServer() {
			continue
		}
		if !filter.Method(method, criteria, filter.Hooks{}).Include {
			continue
		}

		// Read annotations — a method has at most one of mcp_tool, mcp_resource, mcp_prompt.
		toolOpts := annotations.GetToolOptions(method.Desc.Options())
		resOpts := annotations.GetResourceOptions(method.Desc.Options())
		promptOpts := annotations.GetPromptOptions(method.Desc.Options())

		annotCount := 0
		if toolOpts != nil {
			annotCount++
		}
		if resOpts != nil {
			annotCount++
		}
		if promptOpts != nil {
			annotCount++
		}
		if annotCount > 1 {
			return sd, fmt.Errorf("method %s: cannot have multiple MCP annotations (tool/resource/prompt)", method.GoName)
		}

		// Read elicit/sampling annotations (only valid on tool methods).
		elicitOpts := annotations.GetElicitOptions(method.Desc.Options())
		samplingOpts := annotations.GetSamplingOptions(method.Desc.Options())
		if (elicitOpts != nil || samplingOpts != nil) && toolOpts == nil {
			return sd, fmt.Errorf("method %s: mcp_elicit/mcp_sampling can only be used on mcp_tool methods", method.GoName)
		}

		// Use qualified Go idents so the template gets proper imports.
		reqType := gf.QualifiedGoIdent(method.Input.GoIdent)
		respType := gf.QualifiedGoIdent(method.Output.GoIdent)

		if resOpts != nil {
			rd, err := collectResource(method, resOpts, reqType, respType)
			if err != nil {
				return sd, err
			}
			sd.Resources = append(sd.Resources, rd)
			// Collect completions for resource template params.
			if len(resOpts.CompletableFields) > 0 {
				cd := completionData{RefType: "ref/resource", RefName: rd.URI, Method: rd.FullName}
				for _, field := range resOpts.CompletableFields {
					cd.Fields = append(cd.Fields, completionField{
						Name:     field,
						GoMethod: completeMethodName(field),
					})
				}
				sd.Completions = append(sd.Completions, cd)
			}
			continue
		}

		if promptOpts != nil {
			pd := collectPrompt(method, promptOpts, sd.Namespace, reqType, respType, caser)
			sd.Prompts = append(sd.Prompts, pd)
			// Collect completions for prompt arguments.
			if len(promptOpts.CompletableFields) > 0 {
				cd := completionData{RefType: "ref/prompt", RefName: pd.PromptName, Method: pd.FullName}
				for _, field := range promptOpts.CompletableFields {
					cd.Fields = append(cd.Fields, completionField{
						Name:     field,
						GoMethod: completeMethodName(field),
					})
				}
				sd.Completions = append(sd.Completions, cd)
			}
			continue
		}

		toolName, err := resolveToolName(sd.Namespace, method, toolOpts, caser)
		if err != nil {
			return sd, fmt.Errorf("method %s: %w", method.Desc.FullName(), err)
		}

		// Description: annotation overrides comment.
		desc := CleanComment(string(method.Comments.Leading))
		if toolOpts != nil && toolOpts.Description != "" {
			desc = toolOpts.Description
		}

		// Structured output. The response message becomes the tool's outputSchema, so a client
		// can validate the structuredContent it gets back.
		structured := false
		if toolOpts != nil {
			structured = toolOpts.StructuredOutput
		}
		var outputSchema string
		if structured {
			out, _ := json.Marshal(schema.FromMessage(method.Output.Desc))
			outputSchema = string(out)
		}

		// Timeout: validate at generation time, emit as nanosecond literal.
		var timeout string
		if toolOpts != nil && toolOpts.Timeout != "" {
			d, err := time.ParseDuration(toolOpts.Timeout)
			if err != nil {
				return sd, fmt.Errorf("method %s: invalid timeout %q: %w", method.GoName, toolOpts.Timeout, err)
			}
			timeout = fmt.Sprintf("time.Duration(%d) /* %s */", int64(d), d)
		}

		inputSchema := schema.FromMessage(method.Input.Desc)
		schemaJSON, _ := json.Marshal(inputSchema)

		// Result summary template (only meaningful with structured output).
		var resultSummary string
		if toolOpts != nil && toolOpts.ResultSummary != "" {
			resultSummary = toolOpts.ResultSummary
		}

		sd.Tools = append(sd.Tools, toolData{
			MethodName:    method.GoName,
			FullName:      string(method.Desc.FullName()),
			ToolName:      toolName,
			Description:   desc,
			Timeout:       timeout,
			Structured:    structured,
			ResultSummary: resultSummary,
			RequestType:   reqType,
			ResponseType:  respType,
			InputSchema:   string(schemaJSON),
			OutputSchema:  outputSchema,
			Hints:         collectHints(method, toolOpts),
		})

		// Collect elicitation helper (method-level overrides service-level).
		effectiveElicit := elicitOpts
		if effectiveElicit == nil {
			effectiveElicit = defaultElicit
		}
		if effectiveElicit != nil && effectiveElicit.SchemaMessage != "" {
			ed, err := collectElicit(method, effectiveElicit, file, gf)
			if err != nil {
				return sd, err
			}
			sd.Elicitations = append(sd.Elicitations, ed)
			tool := &sd.Tools[len(sd.Tools)-1]
			tool.Needs = append(tool.Needs, "runtime.FeatureElicitation")
		}

		// Collect sampling helper (method-level overrides service-level).
		effectiveSampling := samplingOpts
		if effectiveSampling == nil {
			effectiveSampling = defaultSampling
		}
		if effectiveSampling != nil && (effectiveSampling.SystemPrompt != "" || effectiveSampling.MaxTokens > 0) {
			sd.Samplings = append(sd.Samplings, collectSampling(method, effectiveSampling))
			tool := &sd.Tools[len(sd.Tools)-1]
			tool.Needs = append(tool.Needs, "runtime.FeatureSampling")
		}
	}

	return sd, nil
}

// collectElicit builds an elicitData from a method's elicit annotation.
// It resolves schema_message to a proto message in the same file and derives
// JSON Schema from its fields.
func collectElicit(method *protogen.Method, opts *mcpv1.MCPElicitOptions, file *protogen.File, gf *protogen.GeneratedFile) (elicitData, error) {
	// Find the schema message in the same proto file.
	var schemaMsg *protogen.Message
	for _, msg := range file.Messages {
		if string(msg.Desc.Name()) == opts.SchemaMessage {
			schemaMsg = msg
			break
		}
	}
	if schemaMsg == nil {
		return elicitData{}, fmt.Errorf("method %s: mcp_elicit.schema_message %q not found in %s",
			method.GoName, opts.SchemaMessage, file.Desc.Path())
	}

	// Derive JSON Schema from the schema message.
	schemaMap := schema.FromMessage(schemaMsg.Desc)
	schemaJSON, _ := json.Marshal(schemaMap)

	// Helper name: "Elicit" + schema message Go name (e.g. "ElicitReviewApproval").
	helperName := "Elicit" + schemaMsg.GoIdent.GoName

	return elicitData{
		ToolMethodName: method.GoName,
		Message:        opts.Message,
		SchemaType:     gf.QualifiedGoIdent(schemaMsg.GoIdent),
		SchemaJSON:     string(schemaJSON),
		GoHelper:       helperName,
	}, nil
}

// collectSampling builds a samplingData from a method's sampling annotation.
func collectSampling(method *protogen.Method, opts *mcpv1.MCPSamplingOptions) samplingData {
	return samplingData{
		ToolMethodName:       method.GoName,
		GoHelper:             "SampleFor" + method.GoName,
		SystemPrompt:         opts.SystemPrompt,
		MaxTokens:            opts.MaxTokens,
		IncludeContext:       opts.IncludeContext,
		IntelligencePriority: opts.IntelligencePriority,
		SpeedPriority:        opts.SpeedPriority,
		CostPriority:         opts.CostPriority,
	}
}

func collectPrompt(method *protogen.Method, opts *mcpv1.MCPPromptOptions, namespace, reqType, respType string, caser names.SnakeCaser) promptData {
	name := caser.ToSnakeCase(method.GoName)
	if opts.Name != "" {
		name = opts.Name
	}
	name = PrefixWithNamespace(namespace, name)

	desc := CleanComment(string(method.Comments.Leading))
	if opts.Description != "" {
		desc = opts.Description
	}

	// Derive prompt arguments from request message fields.
	var args []promptArg
	fields := method.Input.Desc.Fields()
	for i := 0; i < fields.Len(); i++ {
		fd := fields.Get(i)
		required := !fd.HasOptionalKeyword() && fd.IsList() == false && fd.IsMap() == false
		args = append(args, promptArg{
			Name:        string(fd.Name()),
			Description: CleanComment(string(method.Input.Fields[i].Comments.Leading)),
			Required:    required,
		})
	}

	return promptData{
		FullName:     string(method.Desc.FullName()),
		MethodName:   method.GoName,
		PromptName:   name,
		Description:  desc,
		Arguments:    args,
		RequestType:  reqType,
		ResponseType: respType,
	}
}

func collectResource(method *protogen.Method, opts *mcpv1.MCPResourceOptions, reqType, respType string) (resourceData, error) {
	if opts.UriTemplate == "" {
		return resourceData{}, fmt.Errorf("method %s: mcp_resource.uri_template is required", method.GoName)
	}

	desc := CleanComment(string(method.Comments.Leading))
	if opts.Description != "" {
		desc = opts.Description
	}

	mimeType := opts.MimeType
	if mimeType == "" {
		mimeType = "application/json"
	}

	params := uriTemplateVars(opts.UriTemplate)

	return resourceData{
		FullName:     string(method.Desc.FullName()),
		MethodName:   method.GoName,
		URI:          opts.UriTemplate,
		Name:         opts.Name,
		MimeType:     mimeType,
		Description:  desc,
		IsTemplate:   len(params) > 0,
		Params:       params,
		RequestType:  reqType,
		ResponseType: respType,
	}, nil
}

func resolveToolName(namespace string, method *protogen.Method, opts *mcpv1.MCPToolOptions, caser names.SnakeCaser) (string, error) {
	var name string
	if opts != nil && opts.Name != "" {
		if err := ValidateToolName(opts.Name); err != nil {
			return "", fmt.Errorf("invalid mcp_tool.name: %w", err)
		}
		name = opts.Name
	} else {
		name = caser.ToSnakeCase(method.GoName)
	}
	// Check the name the tool registers under. A derived name never had a check, and the
	// namespace prefix can break a valid one, for example by passing 64 characters.
	final := PrefixWithNamespace(namespace, name)
	if err := ValidateAutoName(final); err != nil {
		return "", fmt.Errorf("tool name: %w", err)
	}
	return final, nil
}

// completeMethodName converts a proto field name to a Go Completer method name.
// "book_id" → "CompleteBookId"
func completeMethodName(field string) string {
	parts := strings.Split(field, "_")
	var b strings.Builder
	b.WriteString("Complete")
	for _, p := range parts {
		if len(p) > 0 {
			b.WriteString(strings.ToUpper(p[:1]) + p[1:])
		}
	}
	return b.String()
}
