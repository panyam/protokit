// Copyright 2026 Sri Panyam
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package names

import (
	"fmt"
	"strings"
	"unicode"
)

// SnakeCaser converts PascalCase and camelCase names to snake_case, keeping known words whole.
//
// Its rule differs from [ToSnakeCase] after a digit. A capital that follows a digit and comes
// before a lowercase letter starts a new word, so "GetV2Books" becomes "get_v2_books" and a
// GoName such as "Line2Name" turns back into its proto field name "line2_name". ToSnakeCase
// gives "get_v2books" and "line2name". With no words, SnakeCaser matches GORM's column naming,
// so dal's column names and mcp's tool and prompt names use it. dal's default SQL table names
// still use ToSnakeCase, since changing it would rename tables.
//
// The zero value has no known words.
type SnakeCaser struct {
	// Words lists names to keep as one word, such as "OAuth2" or "gRPC". With "OAuth2" listed,
	// "OAuth2Token" becomes "oauth2_token" rather than "o_auth2_token".
	//
	// A word matches case-sensitively, so "OAuth2" never matches inside "GoAuth2". It matches
	// at the start of the name, after an underscore, or at a capital. It must end at the end
	// of the name or before a character that isn't a lowercase letter, so "OAuth" doesn't
	// match in "OAuthor". When several words match at one place, the longest wins. A word
	// followed by a capital ends there: with "gRPC", "gRPCID" becomes "grpc_id".
	Words []string
}

// ToSnakeCase converts name to snake_case. See [SnakeCaser] for the rule.
func (c SnakeCaser) ToSnakeCase(name string) string {
	rs := []rune(name)
	var b strings.Builder
	afterWord := false
	for i := 0; i < len(rs); {
		if w := c.match(rs, i); w > 0 {
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "_") {
				b.WriteByte('_')
			}
			b.WriteString(strings.ToLower(string(rs[i : i+w])))
			i += w
			afterWord = true
			continue
		}
		r := rs[i]
		if unicode.IsUpper(r) {
			if i > 0 && (afterWord || unicode.IsLower(rs[i-1]) || (i+1 < len(rs) && unicode.IsLower(rs[i+1]))) {
				b.WriteByte('_')
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
		afterWord = false
		i++
	}
	return b.String()
}

// match returns the length in runes of the longest word that matches at rs[i], or 0.
func (c SnakeCaser) match(rs []rune, i int) int {
	if i > 0 && rs[i-1] != '_' && !unicode.IsUpper(rs[i]) {
		return 0
	}
	best := 0
	for _, w := range c.Words {
		wr := []rune(w)
		n := len(wr)
		if n <= best || i+n > len(rs) || string(rs[i:i+n]) != w {
			continue
		}
		if i+n < len(rs) && unicode.IsLower(rs[i+n]) {
			continue
		}
		best = n
	}
	return best
}

// Words is a [flag.Value] that collects known words for [SnakeCaser.Words], one per Set. A
// protoc plugin registers it as a repeatable option, since protoc splits plugin options on
// commas and one option can't hold a list:
//
//	var words names.Words
//	flags.Var(&words, "snake_word", "a word to keep whole in snake_case names")
//	...
//	caser := names.SnakeCaser{Words: words}
//
// Set rejects a word that is empty, doesn't start with a letter, or holds anything other than
// letters and digits.
type Words []string

// String returns the words joined with commas.
func (w *Words) String() string { return strings.Join(*w, ",") }

// Set adds one word.
func (w *Words) Set(word string) error {
	if word == "" {
		return fmt.Errorf("empty word")
	}
	for i, r := range word {
		if !unicode.IsLetter(r) && (i == 0 || !unicode.IsDigit(r)) {
			return fmt.Errorf("word %q: want letters and digits, starting with a letter", word)
		}
	}
	*w = append(*w, word)
	return nil
}
