// Command browser runs the local converter in a dedicated Web Worker. The
// browser build has no dependency on the panel, database or HTTP service.
package main

import (
	"encoding/json"
	"syscall/js"

	"nodehub/internal/catalog"
)

func convert(_ js.Value, args []js.Value) (result any) {
	const failed = "{\"error\":\"无法处理输入，请检查文件格式\"}"
	defer func() {
		if recover() != nil {
			result = failed
		}
	}()
	var in catalog.ConversionInput
	if len(args) != 2 || json.Unmarshal([]byte(args[0].String()), &in) != nil {
		return failed
	}
	report, _, err := catalog.Convert(in, nil, catalog.DefaultPolicies(), args[1].Bool())
	if err != nil {
		msg, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(msg)
	}
	encoded, err := json.Marshal(report)
	if err != nil {
		return failed
	}
	return string(encoded)
}

func main() {
	policies, _ := json.Marshal(catalog.DefaultPolicies())
	js.Global().Set("convertNodeHub", js.FuncOf(convert))
	js.Global().Set("nodeHubPolicies", string(policies))
	select {}
}
