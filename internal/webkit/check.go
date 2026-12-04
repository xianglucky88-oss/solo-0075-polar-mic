package webkit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
)

type Check func(Probe) error

type Probe struct{ handler http.Handler }

func runCheck(handler http.Handler, groups []map[string]Check, name string) error {
	names := make([]string, 0)
	merged := map[string]Check{}
	for _, checks := range groups {
		for key, check := range checks {
			if _, dup := merged[key]; dup {
				return fmt.Errorf("检查名冲突：%q", key)
			}
			merged[key] = check
			names = append(names, key)
		}
	}
	slices.Sort(names)
	if name == "all" {
		for _, key := range names {
			if err := runCheck(handler, groups, key); err != nil {
				return err
			}
		}
		return nil
	}
	check, ok := merged[name]
	if !ok {
		return fmt.Errorf("未知检查 %q，可用：%v", name, names)
	}
	if err := check(Probe{handler}); err != nil {
		return fmt.Errorf("%s：%w", name, err)
	}
	fmt.Println("通过", name)
	return nil
}

func (p Probe) Call(method, path string, value, target any, status int) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	result := httptest.NewRecorder()
	p.handler.ServeHTTP(result, request)
	if result.Code != status {
		return fmt.Errorf("%s %s：状态 %d，预期 %d，响应 %s", method, path, result.Code, status, result.Body.String())
	}
	if target != nil {
		return json.Unmarshal(result.Body.Bytes(), target)
	}
	return nil
}
