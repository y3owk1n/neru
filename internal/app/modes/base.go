package modes

// baseMode holds the handler state every mode runs against. Each mode type
// writes its own Activate, HandleKey and Exit.
type baseMode struct {
	handler *handlerState
}

// newBaseMode returns a baseMode for handler. It panics on nil.
func newBaseMode(handler *handlerState, modeName string) baseMode {
	if handler == nil {
		panic(modeName + ": handler cannot be nil")
	}

	return baseMode{
		handler: handler,
	}
}
