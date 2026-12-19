package handlers

import (
	"regexp"
	"strings"
)

// Strip Telegram decorations from editable website copy, never from the stored source.
const telegramIcon = `[\x{1F300}-\x{1FAFF}\x{1F1E6}-\x{1F1FF}\x{2600}-\x{26FF}\x{2700}-\x{27BF}\x{25AA}\x{25AB}\x{25FB}-\x{25FE}]`

var telegramDecorations = regexp.MustCompile(`(?:` + telegramIcon + `[\x{FE0E}\x{FE0F}]?(?:\x{200D}` + telegramIcon + `[\x{FE0E}\x{FE0F}]?)*|[0-9#*]\x{FE0F}?\x{20E3})`)
var telegramSpaceBeforePunctuation = regexp.MustCompile(`[ \t]+([.,:;!?])`)
var telegramExtraSpace = regexp.MustCompile(`[ \t]{2,}`)

func telegramSiteText(s string) string {
	if !telegramDecorations.MatchString(s) {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if !telegramDecorations.MatchString(line) {
			continue
		}
		line = telegramDecorations.ReplaceAllString(line, "")
		line = telegramSpaceBeforePunctuation.ReplaceAllString(line, "$1")
		lines[i] = strings.TrimSpace(telegramExtraSpace.ReplaceAllString(line, " "))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func cleanTelegramVacancyCopy(v *vacancyWrite) {
	v.Title = telegramSiteText(v.Title)
	v.Company = telegramSiteText(v.Company)
	v.Description = telegramSiteText(v.Description)
	for _, list := range []*[]string{&v.Responsibilities, &v.Requirements, &v.Conditions} {
		if *list == nil {
			continue
		}
		kept := (*list)[:0]
		for _, line := range *list {
			if clean := telegramSiteText(line); strings.TrimSpace(clean) != "" {
				kept = append(kept, clean)
			}
		}
		*list = kept
	}
}
