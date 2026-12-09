package markdown

type Kind uint8

const (
	KindText Kind = iota
	KindHeadingMarker
	KindEmphasisMarker
	KindCode
	KindCodeMarker
	KindFence
	KindFenceInfo
	KindCodeBlock
	KindCodeKeyword
	KindCodeString
	KindCodeNumber
	KindCodeComment
	KindCodeFunction
	KindCodeType
	KindCodeOperator
	KindCodePunctuation
	KindCodeName
	KindCodeConstant
	KindCodeBuiltin
	KindCodeTag
	KindCodeAttribute
	KindCodeProperty
	KindCodeEscape
	KindCodeRegex
	KindCodeInserted
	KindCodeDeleted
	KindCodeHeading
	KindQuoteMarker
	KindCalloutMarker
	KindListMarker
	KindTaskUnchecked
	KindTaskChecked
	KindTablePipe
	KindTableDelim
	KindRule
	KindLinkMarker
	KindLinkURL
	KindLinkTitle
	KindLinkRef
	KindAutolink
	KindImageAlt
	KindWikiMarker
	KindWikiTarget
	KindWikiHeading
	KindWikiAlias
	KindTag
	KindFootnote
	KindHTMLTag
	KindHTMLComment
	KindEntity
	KindFrontMatterMarker
	KindYAMLKey
	KindYAMLValue
	KindYAMLPunct
	KindYAMLComment
	KindMath
	KindMathMarker
	KindEscape
	KindHardBreak

	kindCount
)

var kindNames = [kindCount]string{
	"Text", "HeadingMarker", "EmphasisMarker", "Code", "CodeMarker", "Fence",
	"FenceInfo", "CodeBlock", "CodeKeyword", "CodeString", "CodeNumber",
	"CodeComment", "CodeFunction", "CodeType", "CodeOperator",
	"CodePunctuation", "CodeName", "CodeConstant", "CodeBuiltin", "CodeTag",
	"CodeAttribute", "CodeProperty", "CodeEscape", "CodeRegex", "CodeInserted",
	"CodeDeleted", "CodeHeading", "QuoteMarker", "CalloutMarker",
	"ListMarker", "TaskUnchecked", "TaskChecked", "TablePipe", "TableDelim",
	"Rule", "LinkMarker", "LinkURL", "LinkTitle", "LinkRef", "Autolink",
	"ImageAlt", "WikiMarker", "WikiTarget", "WikiHeading", "WikiAlias", "Tag",
	"Footnote", "HTMLTag", "HTMLComment", "Entity", "FrontMatterMarker",
	"YAMLKey", "YAMLValue", "YAMLPunct", "YAMLComment", "Math", "MathMarker",
	"Escape", "HardBreak",
}

func (k Kind) String() string {
	if k < kindCount {
		return kindNames[k]
	}
	return "Kind?"
}

func (k Kind) IsMarker() bool {
	switch k {
	case KindHeadingMarker, KindEmphasisMarker, KindCodeMarker, KindFence,
		KindQuoteMarker, KindListMarker, KindTablePipe, KindTableDelim,
		KindLinkMarker, KindWikiMarker, KindFrontMatterMarker, KindYAMLPunct,
		KindMathMarker, KindHardBreak:
		return true
	}
	return false
}

func (k Kind) IsCode() bool {
	return k == KindCode || (k >= KindCodeBlock && k <= KindCodeHeading)
}

type Flags uint16

const (
	FlagBold Flags = 1 << iota
	FlagItalic
	FlagStrike
	FlagHighlight
	FlagLink
	FlagQuote
	FlagDone
	FlagTableHeader
	FlagCalloutTitle

	headingShift = 13
)

func (f Flags) HeadingLevel() int { return int(f >> headingShift) }

func (f Flags) Has(g Flags) bool { return f&g == g }

func headingFlag(level int) Flags { return Flags(level) << headingShift }

type Span struct {
	Start, End int
	Kind       Kind
	Flags      Flags
}

type Mode uint8

const (
	ModeNormal Mode = iota
	ModeFrontMatter
	ModeFence
	ModeComment
	ModeMath
	ModeHTML
	ModeCode
)

type State struct {
	mode        Mode
	started     bool
	para        bool
	list        bool
	pipe        bool
	table       uint8
	fenceChar   byte
	fenceLen    uint8
	fenceIndent uint8
	fenceBase   uint8
	quote       uint8
	lang        string
}

func (s State) Mode() Mode { return s.mode }

func (s State) Lang() string { return s.lang }

func (s State) InFence() bool { return s.mode == ModeFence }

type Block uint8

const (
	BlockParagraph Block = iota
	BlockBlank
	BlockHeading
	BlockSetextUnderline
	BlockRule
	BlockFence
	BlockCode
	BlockFrontMatter
	BlockList
	BlockTable
	BlockHTML
	BlockMath
	BlockDefinition
)

type Info struct {
	Block Block

	Level uint8

	Quote uint8
}

type Source interface {
	Len() int
	Line(i int) string
}

type Lines []string

func (l Lines) Len() int          { return len(l) }
func (l Lines) Line(i int) string { return l[i] }

type Edit struct {
	First, Last int
	Lines       []string
}
