package httproutedump

import "testing"

func TestSchemaExpandsStructsAsJSONSchema(t *testing.T) {
	st := &parserState{
		structs: map[string]structDef{
			"Response": {
				Name: "v1.Response",
				Fields: []fieldDef{
					{Name: "errno", Type: "int32", Tag: `json:"errno" form:"errno"`},
					{Name: "data", Type: "Data", Tag: `json:"data" form:"data"`},
				},
			},
			"Data": {
				Name: "v1.Data",
				Fields: []fieldDef{
					{Name: "circle_id", Type: "int64", Comment: "荣誉团 ID", Tag: `json:"circle_id" form:"circle_id"`},
					{Name: "members", Type: "[]Member", Comment: "成员列表", Tag: `json:"members" form:"members"`},
				},
			},
			"Member": {
				Name: "v1.Member",
				Fields: []fieldDef{
					{Name: "nickname", Type: "string", Comment: "昵称", Tag: `json:"nickname" form:"nickname"`},
				},
			},
		},
	}

	schema := st.schema("Response", 0)
	if schema["type"] != "object" {
		t.Fatalf("schema type = %v, want object", schema["type"])
	}

	props := schema["properties"].(map[string]any)
	errno := props["errno"].(map[string]any)
	if errno["type"] != "integer" || errno["format"] != "int32" {
		t.Fatalf("errno schema = %#v", errno)
	}

	data := props["data"].(map[string]any)
	dataProps := data["properties"].(map[string]any)
	circleID := dataProps["circle_id"].(map[string]any)
	if circleID["type"] != "string" || circleID["format"] != "int64" {
		t.Fatalf("circle_id schema = %#v", circleID)
	}
	if circleID["title"] != "荣誉团 ID" {
		t.Fatalf("circle_id title = %q", circleID["title"])
	}

	members := dataProps["members"].(map[string]any)
	if members["type"] != "array" {
		t.Fatalf("members schema = %#v", members)
	}
	item := members["items"].(map[string]any)
	if item["type"] != "object" {
		t.Fatalf("members item schema = %#v", item)
	}
	itemProps := item["properties"].(map[string]any)
	nickname := itemProps["nickname"].(map[string]any)
	if nickname["title"] != "昵称" {
		t.Fatalf("nickname title = %q", nickname["title"])
	}
	if _, ok := item["$$ref"]; ok {
		t.Fatalf("unexpected $$ref in item schema: %#v", item)
	}
}
