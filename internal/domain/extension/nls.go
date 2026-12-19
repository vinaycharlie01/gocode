package extension

// Messages is a package.nls.json bundle: key to a string or to
// {message, comment} (extensionNls.ts ITranslations).
type Messages map[string]any

// LocalizedString is action.ts ILocalizedString, which a command's title or
// category becomes when the translation differs from the original.
type LocalizedString struct {
	Value    string `json:"value"`
	Original string `json:"original"`
}

// Localize is extensionNls.ts localizeManifest: every string value of the
// form %key% is replaced, in place, by messages[key], falling back to
// original[key]. A command's title and category become a LocalizedString
// when the original differs. It returns the keys found in neither bundle,
// which upstream logs as a warning; such a value stays as it is.
func Localize(m Manifest, messages, original Messages) []string {
	var missing []string
	var process func(get func() any, set func(any), key string, command bool)
	process = func(get func() any, set func(any), key string, command bool) {
		switch v := get().(type) {
		case string:
			if len(v) <= 1 || v[0] != '%' || v[len(v)-1] != '%' {
				return
			}
			k := v[1 : len(v)-1]
			translated, ok := messages[k]
			if !ok && original != nil {
				translated = original[k]
			}
			message := messageOf(translated)
			originalMessage := messageOf(original[k])
			if message == "" {
				if originalMessage == "" {
					missing = append(missing, k)
				}
				return
			}
			if command && (key == "title" || key == "category") && originalMessage != "" && originalMessage != message {
				set(LocalizedString{Value: message, Original: originalMessage})
				return
			}
			set(message)
		case map[string]any:
			for k := range v {
				get := func() any { return v[k] }
				set := func(x any) { v[k] = x }
				process(get, set, k, k == "commands" || command)
			}
		case []any:
			for i := range v {
				get := func() any { return v[i] }
				set := func(x any) { v[i] = x }
				process(get, set, "", command)
			}
		}
	}
	for k := range m {
		process(func() any { return m[k] }, func(x any) { m[k] = x }, k, false)
	}
	return missing
}

// messageOf is the message of a bundle entry: the string itself, or the
// message field of {message, comment}.
func messageOf(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case map[string]any:
		s, _ := t["message"].(string)
		return s
	}
	return ""
}
