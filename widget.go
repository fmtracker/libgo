package fmtracker

// Widget is how a profile shows what its user is playing.
type Widget struct {
	// Color is "cover" for that of the cover, "accent" for that of the profile, or a color such as
	// "#ffb454".
	Color      string           `json:"color"`
	Visualizer Visualizer       `json:"visualizer"`
	Background WidgetBackground `json:"background"`
	Cover      bool             `json:"cover"`  // whether the cover shows
	Client     bool             `json:"client"` // whether the name of the player shows
}

// AccountWidget is a [Widget] as its owner sees it.
type AccountWidget struct {
	Widget
	Visibility WidgetVisibility `json:"visibility"`
}

// WidgetChanges are the parts of a [Widget] that [Client.UpdateMe] changes. Nil fields stay as they
// are.
type WidgetChanges struct {
	Color      *string           `json:"color,omitempty"` // as in [Widget]; black and white are refused
	Visualizer *Visualizer       `json:"visualizer,omitempty"`
	Background *WidgetBackground `json:"background,omitempty"`
	Cover      *bool             `json:"cover,omitempty"`
	Client     *bool             `json:"client,omitempty"`
	Visibility *WidgetVisibility `json:"visibility,omitempty"`
}

// Visualizer is the animation of a [Widget].
type Visualizer string

// Visualizers.
const (
	VisualizerBars   Visualizer = "bars"
	VisualizerMirror Visualizer = "mirror"
	VisualizerBlocks Visualizer = "blocks"
	VisualizerDots   Visualizer = "dots"
	VisualizerWave   Visualizer = "wave"
	VisualizerRings  Visualizer = "rings"
	VisualizerNone   Visualizer = "none"
)

// WidgetBackground is what is behind a [Widget].
type WidgetBackground string

// Backgrounds of a widget.
const (
	BackgroundMoving WidgetBackground = "moving"
	BackgroundStill  WidgetBackground = "still"
	BackgroundNone   WidgetBackground = "none"
)

// WidgetVisibility tells who can read what a user is playing. A finished play is in the history as
// always.
type WidgetVisibility string

// Who can read what a user is playing.
const (
	VisibleToEveryone WidgetVisibility = "everyone"
	VisibleToMe       WidgetVisibility = "me"
)
