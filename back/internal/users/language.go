package users

import "golang.org/x/text/language"

// Language is a language the emails to a user are written in.
type Language string

const (
	English Language = "en"
	French  Language = "fr"
)

// languages are the Languages; English comes first, so the matcher picks it
// when nothing matches better.
var languages = []Language{English, French}

var matcher = language.NewMatcher(func() []language.Tag {
	tags := make([]language.Tag, len(languages))
	for i, l := range languages {
		tags[i] = language.Make(string(l))
	}
	return tags
}())

// LanguageOf returns the Language that best matches acceptLanguage, the value
// of an Accept-Language header, or English when the header is empty or
// unreadable.
func LanguageOf(acceptLanguage string) Language {
	tags, _, err := language.ParseAcceptLanguage(acceptLanguage)
	if err != nil || len(tags) == 0 {
		return English
	}
	_, index, confidence := matcher.Match(tags...)
	if confidence == language.No {
		return English
	}
	return languages[index]
}
