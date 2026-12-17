package stages

import (
	"context"
	"encoding/json"
	"io"
	"reflect"
	"strings"

	"github.com/victorljii/vicruleforge/internal/i18n"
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
			return i18n.Wrap(err, "stages.model_call", i18n.Data{"Stage": req.Stage})
		}
		perr := decodeStrict(resp.Content, out)
		if perr == nil && validate != nil {
			perr = validate()
		}
		if perr == nil {
			return nil
		}
		if attempt == 1 {
			return i18n.Wrap(perr, "stages.model_output", i18n.Data{"Stage": req.Stage})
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
		return i18n.Wrap(err, "stages.json_parse")
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return i18n.NewError("stages.json_trailing")
	}
	return nil
}
