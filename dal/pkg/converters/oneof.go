// Copyright 2025 Sri Panyam
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package converters

import (
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// OneofToJSON encodes a oneof for a column named after it. msg is a fresh source message
// holding only that oneof, so the result names the set member, e.g. {"moveUnit":{...}}. The
// member's JSON name tells members apart even when two share a message type, and scalar
// members encode too.
func OneofToJSON(msg proto.Message) ([]byte, error) {
	return protojson.Marshal(msg)
}

// OneofFromJSON decodes a oneof column into msg, a fresh source message. The caller then copies
// msg's oneof field and ignores the rest. Empty data leaves msg empty, so the oneof stays
// unset. Fields msg doesn't know are skipped, so data written by an older or newer schema still
// decodes, and so does a column holding the whole source message.
func OneofFromJSON(data []byte, msg proto.Message) error {
	if len(data) == 0 {
		return nil
	}
	return protojson.UnmarshalOptions{DiscardUnknown: true}.Unmarshal(data, msg)
}
