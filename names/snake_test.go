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
	"flag"
	"strings"
	"testing"
)

func TestSnakeCaserNoWords(t *testing.T) {
	tests := []struct{ input, want string }{
		{"GetUser", "get_user"},
		{"ListDecks", "list_decks"},
		{"CreateDeckV2", "create_deck_v2"},
		{"HTMLParser", "html_parser"},
		{"getUser", "get_user"},
		{"Get", "get"},
		{"ID", "id"},
		{"GetUserByID", "get_user_by_id"},
		{"a", "a"},
		{"ABC", "abc"},
		{"", ""},
		{"OAuth2Token", "o_auth2_token"},
		{"GetV2Books", "get_v2_books"},
		{"Line2Name", "line2_name"},
		{"Http2Server", "http2_server"},
	}
	for _, tt := range tests {
		if got := (SnakeCaser{}).ToSnakeCase(tt.input); got != tt.want {
			t.Errorf("SnakeCaser{}.ToSnakeCase(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestSnakeCaserWords(t *testing.T) {
	tests := []struct {
		words       []string
		input, want string
	}{
		{[]string{"OAuth2"}, "OAuth2Token", "oauth2_token"},
		{[]string{"OAuth2"}, "GetOAuth2Token", "get_oauth2_token"},
		{[]string{"OAuth2"}, "getOAuth2", "get_oauth2"},
		{[]string{"OAuth"}, "OAuth2Token", "oauth2_token"},
		{[]string{"OAuth", "OAuth2"}, "RefreshOAuth2", "refresh_oauth2"},
		// Case-sensitive: "oAuth2" isn't "OAuth2".
		{[]string{"OAuth2"}, "GoAuth2Token", "go_auth2_token"},
		// A word must end before a non-lowercase character.
		{[]string{"OAuth"}, "OAuthor", "o_author"},
		// A word followed by a capital ends there.
		{[]string{"gRPC"}, "gRPCID", "grpc_id"},
		{[]string{"gRPC"}, "gRPCStatus", "grpc_status"},
		// A lowercase-led word matches only at the start or after an underscore.
		{[]string{"gRPC"}, "UsegRPC", "useg_rpc"},
		{[]string{"gRPC"}, "use_gRPC", "use_grpc"},
		{[]string{"IPv6"}, "ParseIPv6Addr", "parse_ipv6_addr"},
		{[]string{"OAuth2"}, "GetV2Books", "get_v2_books"},
	}
	for _, tt := range tests {
		c := SnakeCaser{Words: tt.words}
		if got := c.ToSnakeCase(tt.input); got != tt.want {
			t.Errorf("SnakeCaser{%v}.ToSnakeCase(%q) = %q, want %q", tt.words, tt.input, got, tt.want)
		}
	}
}

func TestWordsFlag(t *testing.T) {
	var words Words
	fs := flag.NewFlagSet("plugin", flag.ContinueOnError)
	fs.Var(&words, "snake_word", "")
	for _, w := range []string{"OAuth2", "gRPC"} {
		if err := fs.Set("snake_word", w); err != nil {
			t.Fatalf("Set(%q): %v", w, err)
		}
	}
	if got := words.String(); got != "OAuth2,gRPC" {
		t.Errorf("words = %q, want %q", got, "OAuth2,gRPC")
	}
	if got := (SnakeCaser{Words: words}).ToSnakeCase("GetOAuth2Token"); got != "get_oauth2_token" {
		t.Errorf("ToSnakeCase = %q, want get_oauth2_token", got)
	}
}

func TestWordsRejects(t *testing.T) {
	for _, w := range []string{"", "2FA", "OAuth-2", "o_auth", "OAuth2,gRPC"} {
		var words Words
		err := words.Set(w)
		if err == nil {
			t.Errorf("Set(%q) = nil, want an error", w)
			continue
		}
		if w != "" && !strings.Contains(err.Error(), w) {
			t.Errorf("Set(%q) error %q doesn't name the word", w, err)
		}
		if len(words) != 0 {
			t.Errorf("Set(%q) added %v", w, words)
		}
	}
}
