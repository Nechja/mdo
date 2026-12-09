package markdown

import "mdoffice/internal/core/theme"

type CodeClass struct {
	Kind  Kind
	Role  theme.Role
	Class string
}

var codeClasses = []CodeClass{
	{KindCodeBlock, theme.CodePlain, ""},
	{KindCodeKeyword, theme.CodeKeyword, "k"},
	{KindCodeString, theme.CodeString, "s"},
	{KindCodeNumber, theme.CodeNumber, "n"},
	{KindCodeComment, theme.CodeComment, "c"},
	{KindCodeFunction, theme.CodeFunction, "f"},
	{KindCodeType, theme.CodeType, "t"},
	{KindCodeOperator, theme.CodeOperator, "o"},
	{KindCodePunctuation, theme.CodePunctuation, "p"},
	{KindCodeName, theme.CodeVariable, "v"},
	{KindCodeConstant, theme.CodeConstant, "cn"},
	{KindCodeBuiltin, theme.CodeBuiltin, "b"},
	{KindCodeTag, theme.CodeTag, "tg"},
	{KindCodeAttribute, theme.CodeAttribute, "at"},
	{KindCodeProperty, theme.CodeProperty, "pr"},
	{KindCodeEscape, theme.CodeEscape, "e"},
	{KindCodeRegex, theme.CodeRegex, "re"},
	{KindCodeInserted, theme.CodeInserted, "gi"},
	{KindCodeDeleted, theme.CodeDeleted, "gd"},
	{KindCodeHeading, theme.CodeHeading, "gh"},
}

func CodeClasses() []CodeClass { return append([]CodeClass(nil), codeClasses...) }

func CodeRole(k Kind) (theme.Role, bool) {
	for _, c := range codeClasses {
		if c.Kind == k {
			return c.Role, true
		}
	}
	return 0, false
}

func CodeClassOf(k Kind) string {
	for _, c := range codeClasses {
		if c.Kind == k {
			return c.Class
		}
	}
	return ""
}
