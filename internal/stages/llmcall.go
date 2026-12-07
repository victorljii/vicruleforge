package stages

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/victorljii/vicruleforge/internal/llm"
)

const systemPrompt = "You write ast-grep rules. Follow the instructions exactly and reply with " +
	"a single JSON object."

// callJSON 调用模型，把输出严格解码到 out 再用 validate 检查。
// 不合格时把错误告诉模型重新请求一次，第二次仍不合格就返回错误。
func callJSON(
	ctx context.Context, c llm.Client, req llm.Request, out any, validate func() error,
) error {
	for attempt := 0; ; attempt++ {
		resp, err := c.Complete(ctx, req)
		if err != nil {
			return fmt.Errorf("%s 阶段调用模型失败：%w", req.Stage, err)
		}
		perr := decodeStrict(resp.Content, out)
		if perr == nil && validate != nil {
			perr = validate()
		}
		if perr == nil {
			return nil
		}
		if attempt == 1 {
			return fmt.Errorf("%s 阶段模型输出不合格：%w", req.Stage, perr)
		}
		retry := "The output above is invalid: " + perr.Error() +
			". Reply again with one JSON object that matches the schema and nothing else."
		req.Messages = append(req.Messages,
			llm.Message{Role: "assistant", Content: resp.Content},
			llm.Message{Role: "user", Content: retry},
		)
	}
}

func decodeStrict(s string, out any) error {
	reflect.ValueOf(out).Elem().SetZero()
	dec := json.NewDecoder(strings.NewReader(s))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("JSON 解析失败：%w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("JSON 后面有多余内容")
	}
	return nil
}
