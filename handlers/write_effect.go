package handlers

// Effect says when and where a write takes effect.
type Effect string

const (
	// EffectStaged: the change is saved as pending and acts on the network at the next provision.
	EffectStaged Effect = "staged"
	// EffectInternal: the change is applied at once inside Alkira, with no provision step.
	EffectInternal Effect = "internal"
	// EffectLive: the change acts in an external system at once.
	EffectLive Effect = "live"
	// EffectRead: the tool changes nothing.
	EffectRead Effect = "read"
)

// Effects gives the effect of each write verb of a family.
type Effects struct{ Create, Update, Delete Effect }

// AllInternal is the Effects of a family whose writes stay inside Alkira.
var AllInternal = Effects{EffectInternal, EffectInternal, EffectInternal}

// AllLive is the Effects of a family whose writes act in an external system.
var AllLive = Effects{EffectLive, EffectLive, EffectLive}

// Of returns the effect of verb (create, update or delete), or "" for another verb.
func (e Effects) Of(verb string) Effect {
	switch verb {
	case "create":
		return e.Create
	case "update":
		return e.Update
	case "delete":
		return e.Delete
	}
	return ""
}

// IsZero reports whether no verb has an effect declared.
func (e Effects) IsZero() bool { return e == Effects{} }
