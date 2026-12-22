package screenshot

// Result is a captured foreground window image.
type Result struct {
	PNG         []byte
	Width       int
	Height      int
	WindowTitle string
}
