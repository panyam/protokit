// Package annotations reads the protokit.trpc.v1 options off descriptors. It decodes the raw
// extension bytes with protokit/wire, so it works whether or not the extensions were resolved
// when the options were parsed. protoc-gen-trpc reads method and service options with it, and
// the runtime reads flatten and variant.
package annotations

import (
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/reflect/protoreflect"

	trpcv1 "github.com/panyam/protokit/trpc/protos/gen/protokit/trpc/v1"
	"github.com/panyam/protokit/wire"
)

// Extension field numbers from protokit/trpc/v1/annotations.proto.
const (
	FieldMethod  protowire.Number = 52001
	FieldService protowire.Number = 52002
	FieldFlatten protowire.Number = 52003
	FieldVariant protowire.Number = 52004
)

// Method returns an rpc's (protokit.trpc.v1.method), or nil when the rpc doesn't set it.
func Method(m protoreflect.MethodDescriptor) *trpcv1.MethodOptions {
	raw := wire.ExtractExtension(m.Options(), FieldMethod)
	if raw == nil {
		return nil
	}
	return &trpcv1.MethodOptions{
		Path:       wire.DecodeString(raw, 1),
		Type:       trpcv1.ProcedureType(wire.DecodeInt32(raw, 2)),
		Exclude:    wire.DecodeBool(raw, 3),
		ResumeKey:  wire.DecodeString(raw, 4),
		InputBody:  wire.DecodeString(raw, 5),
		OutputBody: wire.DecodeString(raw, 6),
	}
}

// Service returns a service's (protokit.trpc.v1.service), or nil when the service doesn't set
// it.
func Service(s protoreflect.ServiceDescriptor) *trpcv1.ServiceOptions {
	raw := wire.ExtractExtension(s.Options(), FieldService)
	if raw == nil {
		return nil
	}
	return &trpcv1.ServiceOptions{
		PathPrefix: wire.DecodeString(raw, 1),
		PathCase:   trpcv1.PathCase(wire.DecodeInt32(raw, 2)),
	}
}

// Flatten returns the discriminator of a oneof with (protokit.trpc.v1.flatten). ok is false when
// the oneof isn't flattened. A flatten with no discriminator gives "" and true, and the
// generator refuses it.
func Flatten(o protoreflect.OneofDescriptor) (discriminator string, ok bool) {
	raw := wire.ExtractExtension(o.Options(), FieldFlatten)
	if raw == nil {
		return "", false
	}
	return wire.DecodeString(raw, 1), true
}

// Variant returns the discriminator value of one member of a flattened oneof: its
// (protokit.trpc.v1.variant), or its json_name when that is unset.
func Variant(fd protoreflect.FieldDescriptor) string {
	if raw := wire.ExtractExtension(fd.Options(), FieldVariant); len(raw) > 0 {
		return string(raw)
	}
	return fd.JSONName()
}
