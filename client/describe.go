package client

// DescribeData is the payload of `neru describe`: every word a binding, mode
// command or config.toml can carry, with the platforms it works on.
//
// Platforms lists where a word works, Here says if it works on this host, and
// Note says why the list is short (empty when it works everywhere). Values
// lists only values whose platforms differ from the word's.
//
// Prose fields (Usage, Description, Value, Note) may be reworded in any
// release. Names, lists and booleans are stable within a protocol.
type DescribeData struct {
	Version   string             `json:"version"`
	Protocol  int                `json:"protocol"`
	Platform  string             `json:"platform"`
	Modes     []string           `json:"modes"`
	ModeFlags []DescribeModeFlag `json:"mode_flags"` //nolint:tagliatelle // snake_case like the other describe keys.
	Actions   []DescribeAction   `json:"actions"`
	Options   []DescribeOption   `json:"options"`
	Events    []DescribeEvent    `json:"events"`
	Variables []DescribeVariable `json:"variables"`
}

// DescribeModeFlag is one mode command flag. Shape is "presence" (bare flag),
// "value" (takes a value), or "list" (repeats add up).
type DescribeModeFlag struct {
	Name      string          `json:"name"`
	Short     string          `json:"short"`
	Shape     string          `json:"shape"`
	Modes     []string        `json:"modes"`
	Usage     string          `json:"usage"`
	Platforms []string        `json:"platforms"`
	Here      bool            `json:"here"`
	Note      string          `json:"note"`
	Values    []DescribeValue `json:"values"`
}

// DescribeAction is one action name. Modes lists the modes whose --action can
// run it on a selection. Empty means it runs only standalone.
type DescribeAction struct {
	Name      string   `json:"name"`
	Modes     []string `json:"modes"`
	Platforms []string `json:"platforms"`
	Here      bool     `json:"here"`
	Note      string   `json:"note"`
}

// DescribeOption is one config.toml key as its full TOML path. Type and
// default are in `neru schema config`.
type DescribeOption struct {
	Name      string          `json:"name"`
	Platforms []string        `json:"platforms"`
	Here      bool            `json:"here"`
	Note      string          `json:"note"`
	Values    []DescribeValue `json:"values"`
}

// DescribeValue is a flag or option value that works on fewer platforms than
// the word itself.
type DescribeValue struct {
	Value     string   `json:"value"`
	Platforms []string `json:"platforms"`
	Here      bool     `json:"here"`
	Note      string   `json:"note"`
}

// DescribeEvent is one `watch` event, with its [hooks] key and the variables
// its exec steps see.
type DescribeEvent struct {
	Name        string   `json:"name"`
	Hook        string   `json:"hook"`
	Description string   `json:"description"`
	Variables   []string `json:"variables"`
	Platforms   []string `json:"platforms"`
	Here        bool     `json:"here"`
	Note        string   `json:"note"`
}

// DescribeVariable is an environment variable a hook's exec steps see.
type DescribeVariable struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
