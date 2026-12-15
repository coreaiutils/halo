package desktop

import s "github.com/egoist/mygo/style"

// Strict design token system for the Halo desktop UI.
// All views in internal/desktop MUST reference only these tokens—no raw pixel
// spacing/type values, no s.Palette.* lookups, and zero gradients.

// Spacing scale (5 values).
const (
	SpaceXS float32 = 4
	SpaceSM float32 = 8
	SpaceMD float32 = 12
	SpaceLG float32 = 16
	SpaceXL float32 = 24
)

// Corner radii derived from the spacing scale.
const (
	RadiusSM   float32 = 4
	RadiusMD   float32 = 8
	RadiusPill float32 = 999
)

// Type scale (4 sizes).
const (
	TypeXS float32 = 12 // metadata, mono paths, pills, key labels
	TypeSM float32 = 14 // body, list rows, inputs, buttons, editor
	TypeMD float32 = 16 // section/card headings, brand wordmark
	TypeLG float32 = 20 // page titles, repo detail title, dialog title
)

// Responsive breakpoints and structural widths.
const (
	BreakpointCompact    float32 = 768
	ContentMaxWidth      float32 = 920
	SidebarWidthDefault  float32 = 240
	SidebarWidthMin      float32 = 220
	SidebarWidthMax      float32 = 300
	RepoListWidthDefault float32 = 280
	RepoListWidthMin     float32 = 240
	RepoListWidthMax     float32 = 360
	RepoDetailWidthMin   float32 = 400
	DialogWidthWide      float32 = 480
	DialogWidthCompact   float32 = 358
	KeyLabelWidth        float32 = 96
	ProjectionKeyWidth   float32 = 144
	BorderThin           float32 = 1
	BorderFocus          float32 = 2
	OpacityMuted         float32 = 0.62
	OpacityHover         float32 = 0.90
	OpacityPressed       float32 = 0.80
)

// Color tokens (strictly 5 tokens total via s.LightDark, zero gradients).
var (
	// ColorBg is the app canvas / window background.
	ColorBg = s.LightDark(s.Hex("#F7F8FA"), s.Hex("#111318"))

	// ColorSurface is the elevated surface (sidebar, cards, modal) and also
	// serves as high-contrast foreground text on ColorAccent controls.
	ColorSurface = s.LightDark(s.Hex("#FFFFFF"), s.Hex("#1A1D24"))

	// ColorBorder is used for dividers, borders, and inactive status dots.
	ColorBorder = s.LightDark(s.Hex("#E2E5EB"), s.Hex("#2B303B"))

	// ColorText is the primary foreground text color. Muted/secondary text
	// uses ColorText paired with s.Opacity(OpacityMuted).
	ColorText = s.LightDark(s.Hex("#111318"), s.Hex("#F3F4F6"))

	// ColorAccent is reserved for primary CTAs, active selection indicators,
	// active status dots, brand mark, and focus rings.
	ColorAccent = s.LightDark(s.Hex("#2563EB"), s.Hex("#60A5FA"))
)

// Shared style bundles composed strictly from the tokens above.
var (
	cardStyle = s.Of(
		s.Padding(SpaceLG),
		s.Gap(SpaceMD),
		s.Radius(RadiusMD),
		s.Background(ColorSurface),
		s.BorderWidth(BorderThin),
		s.BorderColor(ColorBorder),
	)
	pageTitleStyle = s.Of(
		s.FontSize(TypeLG),
		s.FontWeight(s.Bold),
		s.TextColor(ColorText),
	)
	sectionTitleStyle = s.Of(
		s.FontSize(TypeMD),
		s.FontWeight(s.Semibold),
		s.TextColor(ColorText),
	)
	bodyTextStyle = s.Of(
		s.FontSize(TypeSM),
		s.FontWeight(s.Regular),
		s.TextColor(ColorText),
	)
	rowTitleStyle = s.Of(
		s.FontSize(TypeSM),
		s.FontWeight(s.Medium),
		s.TextColor(ColorText),
	)
	rowTitleStrongStyle = s.Of(
		s.FontSize(TypeSM),
		s.FontWeight(s.Semibold),
		s.TextColor(ColorText),
	)
	mutedTextStyle = s.Of(
		s.FontSize(TypeXS),
		s.FontWeight(s.Regular),
		s.TextColor(ColorText),
		s.Opacity(OpacityMuted),
	)
	keyLabelStyle = s.Of(
		s.FontSize(TypeXS),
		s.FontWeight(s.Medium),
		s.TextColor(ColorText),
		s.Opacity(OpacityMuted),
	)
	monoTextStyle = s.Of(
		s.Font("monospace"),
		s.FontSize(TypeXS),
		s.TextColor(ColorText),
	)
	monoMutedStyle = s.Of(
		s.Font("monospace"),
		s.FontSize(TypeXS),
		s.TextColor(ColorText),
		s.Opacity(OpacityMuted),
	)
	primaryButtonStyle = s.Of(
		s.Background(ColorAccent),
		s.BorderWidth(0),
		s.Radius(RadiusSM),
		s.TextColor(ColorSurface),
		s.FontSize(TypeSM),
		s.FontWeight(s.Medium),
		s.Hover(s.Opacity(OpacityHover)),
		s.Pressed(s.Opacity(OpacityPressed)),
	)
	secondaryButtonStyle = s.Of(
		s.Background(ColorSurface),
		s.BorderWidth(BorderThin),
		s.BorderColor(ColorBorder),
		s.Radius(RadiusSM),
		s.TextColor(ColorText),
		s.FontSize(TypeSM),
		s.FontWeight(s.Medium),
		s.Hover(s.Background(ColorBg)),
		s.Pressed(s.Opacity(OpacityPressed)),
	)
	textInputFocusStyle = s.Focused(
		s.BorderWidth(BorderFocus),
		s.BorderColor(ColorAccent),
	)
	dividerStyle = s.Background(ColorBorder)
)
