package runtime

import "fmt"

// Feature is an optional MCP feature that a tool's handler uses through its session.
type Feature string

const (
	// FeatureElicitation means the handler sends elicitation/create, through [Elicit].
	FeatureElicitation Feature = "elicitation"
	// FeatureSampling means the handler sends sampling/createMessage, through [Sample].
	FeatureSampling Feature = "sampling"
)

// FeatureServer is a [Server] that says which session features its library supports.
// Registration checks each tool's [Tool.Needs] against it, so a missing feature fails at
// startup rather than on the first call. A server that doesn't implement FeatureServer
// supports no feature.
//
// Supports covers the adapter and its library. The client may still lack the feature, and
// [Elicit] and [Sample] report that at call time with [ErrUnsupported].
type FeatureServer interface {
	Supports(Feature) bool
}

// missingFeature returns the first feature in t.Needs that srv doesn't support, or "".
func missingFeature(srv Server, t Tool) Feature {
	fs, _ := srv.(FeatureServer)
	for _, f := range t.Needs {
		if fs == nil || !fs.Supports(f) {
			return f
		}
	}
	return ""
}

// unsupportedError reports that a tool needs feature f.
func unsupportedError(f Feature) error {
	return fmt.Errorf("needs %s: %w", f, ErrUnsupported)
}
