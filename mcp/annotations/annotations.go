// Package annotations reads the mcp.v1 options (mcp_tool, mcp_resource, mcp_prompt, mcp_elicit,
// mcp_sampling, mcp_service) off proto method and service options. It decodes the raw extension
// bytes with protokit/wire, so it works whether or not protoc resolved the extensions.
package annotations

import (
	mcpv1 "github.com/panyam/protokit/mcp/protos/gen/mcp/v1"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/panyam/protokit/wire"
)

// Extension field numbers from mcp/v1/annotations.proto.
const (
	FieldMCPTool     protowire.Number = 51001
	FieldMCPResource protowire.Number = 51002
	FieldMCPPrompt   protowire.Number = 51003
	FieldMCPElicit   protowire.Number = 51004
	FieldMCPSampling protowire.Number = 51005
	FieldMCPService  protowire.Number = 51010
)

// GetToolOptions extracts mcpv1.MCPToolOptions from method options.
func GetToolOptions(opts protoreflect.ProtoMessage) *mcpv1.MCPToolOptions {
	raw := wire.ExtractExtension(opts, FieldMCPTool)
	if raw == nil {
		return nil
	}
	return &mcpv1.MCPToolOptions{
		Name:             wire.DecodeString(raw, 1),
		Description:      wire.DecodeString(raw, 2),
		Timeout:          wire.DecodeString(raw, 3),
		StructuredOutput: wire.DecodeBool(raw, 4),
		ResultSummary:    wire.DecodeString(raw, 5),
		ReadOnly:         optionalBool(raw, 6),
		Destructive:      optionalBool(raw, 7),
		Idempotent:       optionalBool(raw, 8),
		OpenWorld:        optionalBool(raw, 9),
	}
}

// optionalBool returns the last value of varint field n in raw, or nil when raw lacks it. A
// proto3 optional bool needs the nil to tell unset from false.
func optionalBool(raw []byte, n protowire.Number) *bool {
	var out *bool
	for len(raw) > 0 {
		num, typ, l := protowire.ConsumeTag(raw)
		if l < 0 {
			return out
		}
		raw = raw[l:]
		if num == n && typ == protowire.VarintType {
			v, l := protowire.ConsumeVarint(raw)
			if l < 0 {
				return out
			}
			b := v != 0
			out = &b
			raw = raw[l:]
			continue
		}
		l = protowire.ConsumeFieldValue(num, typ, raw)
		if l < 0 {
			return out
		}
		raw = raw[l:]
	}
	return out
}

// GetResourceOptions extracts mcpv1.MCPResourceOptions from method options.
func GetResourceOptions(opts protoreflect.ProtoMessage) *mcpv1.MCPResourceOptions {
	raw := wire.ExtractExtension(opts, FieldMCPResource)
	if raw == nil {
		return nil
	}
	return &mcpv1.MCPResourceOptions{
		UriTemplate:       wire.DecodeString(raw, 1),
		Name:              wire.DecodeString(raw, 2),
		MimeType:          wire.DecodeString(raw, 3),
		Description:       wire.DecodeString(raw, 4),
		CompletableFields: wire.DecodeStringList(raw, 5),
	}
}

// GetPromptOptions extracts mcpv1.MCPPromptOptions from method options.
func GetPromptOptions(opts protoreflect.ProtoMessage) *mcpv1.MCPPromptOptions {
	raw := wire.ExtractExtension(opts, FieldMCPPrompt)
	if raw == nil {
		return nil
	}
	return &mcpv1.MCPPromptOptions{
		Name:              wire.DecodeString(raw, 1),
		Description:       wire.DecodeString(raw, 2),
		CompletableFields: wire.DecodeStringList(raw, 3),
	}
}

// GetElicitOptions extracts mcpv1.MCPElicitOptions from method options.
func GetElicitOptions(opts protoreflect.ProtoMessage) *mcpv1.MCPElicitOptions {
	raw := wire.ExtractExtension(opts, FieldMCPElicit)
	if raw == nil {
		return nil
	}
	return &mcpv1.MCPElicitOptions{
		Message:       wire.DecodeString(raw, 1),
		SchemaMessage: wire.DecodeString(raw, 2),
	}
}

// GetSamplingOptions extracts mcpv1.MCPSamplingOptions from method options.
func GetSamplingOptions(opts protoreflect.ProtoMessage) *mcpv1.MCPSamplingOptions {
	raw := wire.ExtractExtension(opts, FieldMCPSampling)
	if raw == nil {
		return nil
	}
	return &mcpv1.MCPSamplingOptions{
		SystemPrompt:         wire.DecodeString(raw, 1),
		MaxTokens:            wire.DecodeInt32(raw, 2),
		IncludeContext:       wire.DecodeString(raw, 3),
		IntelligencePriority: wire.DecodeFloat(raw, 4),
		SpeedPriority:        wire.DecodeFloat(raw, 5),
		CostPriority:         wire.DecodeFloat(raw, 6),
	}
}

// GetServiceOptions extracts mcpv1.MCPServiceOptions from service options.
func GetServiceOptions(opts protoreflect.ProtoMessage) *mcpv1.MCPServiceOptions {
	raw := wire.ExtractExtension(opts, FieldMCPService)
	if raw == nil {
		return nil
	}
	result := &mcpv1.MCPServiceOptions{
		Namespace: wire.DecodeString(raw, 1),
	}
	if nested := wire.DecodeBytes(raw, 2); nested != nil {
		result.DefaultSampling = decodeSamplingOptions(nested)
	}
	if nested := wire.DecodeBytes(raw, 3); nested != nil {
		result.DefaultElicit = decodeElicitOptions(nested)
	}
	return result
}

func decodeSamplingOptions(raw []byte) *mcpv1.MCPSamplingOptions {
	return &mcpv1.MCPSamplingOptions{
		SystemPrompt:         wire.DecodeString(raw, 1),
		MaxTokens:            wire.DecodeInt32(raw, 2),
		IncludeContext:       wire.DecodeString(raw, 3),
		IntelligencePriority: wire.DecodeFloat(raw, 4),
		SpeedPriority:        wire.DecodeFloat(raw, 5),
		CostPriority:         wire.DecodeFloat(raw, 6),
	}
}

func decodeElicitOptions(raw []byte) *mcpv1.MCPElicitOptions {
	return &mcpv1.MCPElicitOptions{
		Message:       wire.DecodeString(raw, 1),
		SchemaMessage: wire.DecodeString(raw, 2),
	}
}
