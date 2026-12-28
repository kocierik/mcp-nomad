package types

// Volume is a host or CSI volume as returned by Nomad, plus a "Type" key ("host" or "csi").
// The two kinds have different fields, so they are passed through instead of being mapped.
type Volume map[string]any
