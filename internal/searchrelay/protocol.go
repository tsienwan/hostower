package searchrelay

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

type object = map[string]any

// JSON-RPC 不接受批量消息。同一个对象内同名键（含转义写法）一律拒绝，
// 不让两端解析器分别取到不同的方法、工具名或检索词。
func decode(data []byte) object {
	if !utf8.Valid(data) {
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	raw, ok := readValue(d, 0)
	if !ok {
		return nil
	}
	if _, err := d.Token(); err != io.EOF {
		return nil
	}
	out, _ := raw.(object)
	return out
}

func readValue(d *json.Decoder, depth int) (any, bool) {
	if depth > 16 {
		return nil, false
	}
	t, err := d.Token()
	if err != nil {
		return nil, false
	}
	switch t {
	case json.Delim('{'):
		m := object{}
		for d.More() {
			k, err := d.Token()
			name, ok := k.(string)
			if _, dup := m[name]; err != nil || !ok || dup {
				return nil, false
			}
			value, ok := readValue(d, depth+1)
			if !ok {
				return nil, false
			}
			m[name] = value
		}
		end, err := d.Token()
		return m, err == nil && end == json.Delim('}')
	case json.Delim('['):
		var a []any
		for d.More() {
			v, ok := readValue(d, depth+1)
			if !ok {
				return nil, false
			}
			a = append(a, v)
		}
		end, err := d.Token()
		return a, err == nil && end == json.Delim(']')
	default:
		return t, true
	}
}

type request struct {
	id     any
	method string
	params object
}

func parseRequest(data []byte) (request, bool) {
	in := decode(data)
	var call request
	if in["jsonrpc"] != "2.0" {
		return call, false
	}
	call.method, _ = in["method"].(string)
	for k := range in {
		switch k {
		case "jsonrpc", "method", "params", "id":
		default:
			return call, false
		}
	}
	call.id = in["id"]
	if call.method == "notifications/initialized" {
		if _, present := in["id"]; present {
			return call, false
		}
	} else {
		switch id := call.id.(type) {
		case string:
			if len(id) > 256 {
				return call, false
			}
		case json.Number:
			if _, err := id.Int64(); err != nil {
				return call, false
			}
		default:
			return call, false
		}
	}
	params, ok := in["params"].(object)
	if _, present := in["params"]; present && !ok {
		return call, false
	}
	// 不让客户端传递任何会话、身份和进度信息。
	delete(params, "_meta")
	call.params = object{}
	switch call.method {
	case "initialize":
		for k := range params {
			switch k {
			case "protocolVersion", "capabilities", "clientInfo":
			default:
				return call, false
			}
		}
		call.params = object{"protocolVersion": "2025-06-18", "capabilities": object{}, "clientInfo": object{"name": "hostower", "version": "1"}}
	case "notifications/initialized", "ping", "tools/list":
		if len(params) != 0 {
			return call, false
		}
	case "tools/call":
		args, _ := params["arguments"].(object)
		query, _ := args["query"].(string)
		query = strings.TrimSpace(query)
		if len(params) != 2 || params["name"] != "find_resources" || len(args) != 1 || query == "" ||
			strings.ContainsAny(query, "\x00\r\n") || strings.Contains(query, "://") || strings.HasPrefix(strings.ToLower(query), "magnet:") {
			return call, false
		}
		call.params = object{"name": "find_resources", "arguments": object{"query": query}}
	default:
		return call, false
	}
	return call, true
}

var grantID = regexp.MustCompile(`^[0-9a-f]{16}$`)

// 只返回已识别的协议字段，不透传错误、附加元数据、结构化链接或其他工具。
func parseResult(data []byte, method, id string) (object, bool) {
	reply := decode(data)
	result, ok := reply["result"].(object)
	if len(reply) != 3 || reply["jsonrpc"] != "2.0" || reply["id"] != json.Number("1") || !ok {
		return nil, false
	}
	switch method {
	case "initialize":
		server, _ := result["serverInfo"].(object)
		caps, _ := result["capabilities"].(object)
		_, tools := caps["tools"].(object)
		if server["name"] != "aleph-resources" || result["protocolVersion"] != "2025-06-18" || !tools {
			return nil, false
		}
		return object{
			"protocolVersion": "2025-06-18", "capabilities": object{"tools": object{}},
			"serverInfo": object{"name": "aleph-resources", "version": "1"},
		}, true
	case "ping":
		return object{}, len(result) == 0
	case "tools/list":
		meta, _ := result["_meta"].(object)
		aleph, _ := meta["aleph"].(object)
		upID, _ := aleph["id"].(string)
		n, _ := aleph["limit"].(json.Number)
		limit, err := n.Int64()
		tools, _ := result["tools"].([]any)
		if len(tools) != 1 || len(result) != 2 || aleph["mode"] != "search" || !grantID.MatchString(upID) || err != nil || limit < 1 || limit > 10 {
			return nil, false
		}
		tool, _ := tools[0].(object)
		annotations, _ := tool["annotations"].(object)
		schema, _ := tool["inputSchema"].(object)
		properties, _ := schema["properties"].(object)
		query, _ := properties["query"].(object)
		required, _ := schema["required"].([]any)
		if tool["name"] != "find_resources" || annotations["readOnlyHint"] != true || schema["type"] != "object" ||
			len(properties) != 1 || query["type"] != "string" || len(required) != 1 || required[0] != "query" {
			return nil, false
		}
		return object{
			"_meta": object{"aleph": object{"id": id, "mode": "search", "limit": limit}},
			"tools": []object{{
				"name": "find_resources", "description": "按名称搜索可用资源，只读。只接受名称，不接受链接。",
				"annotations": object{"readOnlyHint": true},
				"inputSchema": object{"type": "object", "properties": object{"query": object{"type": "string"}}, "required": []string{"query"}},
			}},
		}, true
	case "tools/call":
		content, _ := result["content"].([]any)
		if len(content) != 1 {
			return nil, false
		}
		item, _ := content[0].(object)
		text, ok := item["text"].(string)
		if item["type"] != "text" || !ok {
			return nil, false
		}
		// 资源名称也可能嵌入链接，不能把链接或原始错误回显给助手。
		if strings.Contains(text, "://") || strings.Contains(strings.ToLower(text), "magnet:") || strings.Contains(text, "aleph_res_") {
			return object{"isError": true, "content": []object{{"type": "text", "text": "搜索返回了不适合直接显示的内容，已隐藏。请换个关键词重试。"}}}, true
		}
		out := object{"content": []object{{"type": "text", "text": text}}}
		if isErr, ok := result["isError"].(bool); ok && isErr {
			out["isError"] = true
		}
		return out, true
	}
	return nil, false
}
