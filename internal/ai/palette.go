package ai

type Command struct {
	Name        string
	Description string
}

type Palette struct {
	Commands []Command
}

func NewPalette() *Palette {
	return &Palette{Commands: []Command{
		{Name: "schema", Description: "Inject DB schema context"},
		{Name: "query", Description: "Generate SQL from prompt"},
		{Name: "explain", Description: "Explain selected data"},
		{Name: "summarize", Description: "Summarize Firestore doc"},
	}}
}

func (p *Palette) List() []Command { return p.Commands }
