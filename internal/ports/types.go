package ports

// RenderedOutput holds one rendered template artifact ready to write.
type RenderedOutput struct {
	TargetFile   string
	TemplateUsed string
	Content      string
}
