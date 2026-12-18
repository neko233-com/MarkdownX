package mdxb

import "unicode/utf8"

func utf8Decode(s string) (rune, int) { return utf8.DecodeRuneInString(s) }
