// Package lcid maps the language identifiers of Windows (LCID), which the
// binary Office formats give their text, to BCP 47 tags and back.
package lcid

import "strings"

// lcids maps the language identifiers of Windows (LCID) that Office files
// carry the most to BCP 47 tags.
var lcids = map[uint16]string{
	0x0401: "ar-SA", 0x0402: "bg-BG", 0x0403: "ca-ES", 0x0404: "zh-TW", 0x0405: "cs-CZ", 0x0406: "da-DK",
	0x0407: "de-DE", 0x0408: "el-GR", 0x0409: "en-US", 0x040A: "es-ES", 0x040B: "fi-FI", 0x040C: "fr-FR",
	0x040D: "he-IL", 0x040E: "hu-HU", 0x040F: "is-IS", 0x0410: "it-IT", 0x0411: "ja-JP", 0x0412: "ko-KR",
	0x0413: "nl-NL", 0x0414: "nb-NO", 0x0415: "pl-PL", 0x0416: "pt-BR", 0x0417: "rm-CH", 0x0418: "ro-RO",
	0x0419: "ru-RU", 0x041A: "hr-HR", 0x041B: "sk-SK", 0x041C: "sq-AL", 0x041D: "sv-SE", 0x041E: "th-TH",
	0x041F: "tr-TR", 0x0420: "ur-PK", 0x0421: "id-ID", 0x0422: "uk-UA", 0x0423: "be-BY", 0x0424: "sl-SI",
	0x0425: "et-EE", 0x0426: "lv-LV", 0x0427: "lt-LT", 0x0429: "fa-IR", 0x042A: "vi-VN", 0x042B: "hy-AM",
	0x042C: "az-Latn-AZ", 0x042D: "eu-ES", 0x042F: "mk-MK", 0x0436: "af-ZA", 0x0437: "ka-GE", 0x0438: "fo-FO",
	0x0439: "hi-IN", 0x043A: "mt-MT", 0x043E: "ms-MY", 0x043F: "kk-KZ", 0x0441: "sw-KE", 0x0443: "uz-Latn-UZ",
	0x0445: "bn-IN", 0x0446: "pa-IN", 0x0447: "gu-IN", 0x0449: "ta-IN", 0x044A: "te-IN", 0x044B: "kn-IN",
	0x044C: "ml-IN", 0x044E: "mr-IN", 0x0452: "cy-GB", 0x0456: "gl-ES", 0x0462: "fy-NL", 0x0464: "fil-PH",
	0x046E: "lb-LU", 0x0481: "mi-NZ",

	0x0801: "ar-IQ", 0x0804: "zh-CN", 0x0807: "de-CH", 0x0809: "en-GB", 0x080A: "es-MX", 0x080C: "fr-BE",
	0x0810: "it-CH", 0x0813: "nl-BE", 0x0814: "nn-NO", 0x0816: "pt-PT", 0x0818: "ro-MD", 0x0819: "ru-MD",
	0x081A: "sr-Latn-CS", 0x081D: "sv-FI", 0x0C01: "ar-EG", 0x0C04: "zh-HK", 0x0C07: "de-AT", 0x0C09: "en-AU",
	0x0C0A: "es-ES", 0x0C0C: "fr-CA", 0x0C1A: "sr-Cyrl-CS", 0x1004: "zh-SG", 0x1007: "de-LU", 0x1009: "en-CA",
	0x100A: "es-GT", 0x100C: "fr-CH", 0x101A: "hr-BA", 0x1401: "ar-DZ", 0x1404: "zh-MO", 0x1407: "de-LI",
	0x1409: "en-NZ", 0x140C: "fr-LU", 0x141A: "bs-Latn-BA", 0x1801: "ar-MA", 0x1809: "en-IE", 0x180C: "fr-MC",
	0x1C01: "ar-TN", 0x1C09: "en-ZA", 0x2009: "en-JM", 0x200A: "es-VE", 0x240A: "es-CO", 0x241A: "sr-Latn-RS",
	0x2809: "en-BZ", 0x280A: "es-PE", 0x281A: "sr-Cyrl-RS", 0x2C09: "en-TT", 0x2C0A: "es-AR", 0x3009: "en-ZW",
	0x3409: "en-PH", 0x340A: "es-CL", 0x3801: "ar-AE", 0x4009: "en-IN", 0x4409: "en-MY", 0x4809: "en-SG",
	0x500A: "es-PR", 0x540A: "es-US",
}

// languages maps the primary language of an LCID, its low 10 bits, to
// the language alone.
var languages = func() map[uint16]string {
	out := make(map[uint16]string, len(lcids))
	for id, tag := range lcids {
		lang := tag
		for i, c := range tag {
			if c == '-' {
				lang = tag[:i]
				break
			}
		}
		if p := id & 0x3FF; out[p] == "" || id>>10 == 1 {
			out[p] = lang
		}
	}
	return out
}()

// Tag returns the BCP 47 tag of an LCID: the language and its region when
// kells knows them both, else the language alone, else "".
func Tag(id uint16) string {
	if tag, ok := lcids[id]; ok {
		return tag
	}
	return languages[id&0x3FF]
}

// ids maps the tags of lcids, in lower case, to their LCID, and
// languageIDs their languages to that of their main region: the lowest
// LCID of those that share one, so that ID always gives the same.
var ids, languageIDs = func() (map[string]uint16, map[string]uint16) {
	tags, langs := make(map[string]uint16, len(lcids)), make(map[string]uint16, len(lcids))
	for id, tag := range lcids {
		tag = strings.ToLower(tag)
		if old, ok := tags[tag]; !ok || id < old {
			tags[tag] = id
		}
		lang, _, _ := strings.Cut(tag, "-")
		old, ok := langs[lang]
		if !ok || id>>10 == 1 || old>>10 != 1 && id < old {
			langs[lang] = id
		}
	}
	return tags, langs
}()

// ID returns the LCID of a BCP 47 tag, whatever its case, 0 when kells
// knows none: that of the tag, else that of its language in its main
// region.
func ID(tag string) uint16 {
	tag = strings.ToLower(tag)
	if id, ok := ids[tag]; ok {
		return id
	}
	lang, _, _ := strings.Cut(tag, "-")
	return languageIDs[lang]
}
