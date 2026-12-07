package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/victorljii/vicruleforge/internal/astgrep"
	"github.com/victorljii/vicruleforge/internal/lang"
	"github.com/victorljii/vicruleforge/internal/lang/golang"
	"github.com/victorljii/vicruleforge/internal/llm"
	"github.com/victorljii/vicruleforge/internal/pipeline"
	"github.com/victorljii/vicruleforge/internal/runlog"
	"github.com/victorljii/vicruleforge/internal/stages"
)

type newOptions struct {
	bad       []string
	good      []string
	id        string
	severity  string
	model     string
	repo      string
	maxRepair int
}

func newNewCmd(stdout, stderr io.Writer) *cobra.Command {
	var o newOptions
	cmd := &cobra.Command{
		Use:   "new <规范>",
		Short: "根据一条自然语言规范生成 ast-grep 规则",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runNew(cmd.Context(), args[0], o, stdout, stderr)
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&o.bad, "bad", nil, "违规示例文件，可多次指定")
	f.StringArrayVar(&o.good, "good", nil, "合规示例文件，可多次指定")
	f.StringVar(&o.id, "id", "", "规则 ID，默认由模型给出")
	f.StringVar(&o.severity, "severity", "", "error / warning / info / hint，默认由模型给出")
	f.IntVar(&o.maxRepair, "max-repair", 3, "修复阶段的最大轮数")
	f.StringVar(&o.model, "model", "", "模型名，默认读环境变量 VICRULEFORGE_MODEL")
	f.StringVar(&o.repo, "repo", ".", "目标仓库目录，运行记录写在其下的 .vicruleforge/runs/")
	return cmd
}

type llmRecord struct {
	Request    llm.Request  `json:"request"`
	Response   llm.Response `json:"response"`
	Error      string       `json:"error,omitempty"`
	DurationMS int64        `json:"duration_ms"`
}

func runNew(ctx context.Context, spec string, o newOptions, stdout, stderr io.Writer) error {
	cfg, err := loadLLMConfig(o.model, os.Getenv)
	if err != nil {
		return err
	}
	bad, err := readFiles(o.bad)
	if err != nil {
		return err
	}
	good, err := readFiles(o.good)
	if err != nil {
		return err
	}
	ag, err := astgrep.Find()
	if err != nil {
		return err
	}
	log, err := runlog.Create(o.repo, time.Now())
	if err != nil {
		return err
	}
	record := func(kind string, v any) { warnRunLogWrite(stderr, log, kind, v) }
	ag.OnExec = func(e astgrep.Exec) { record("astgrep", e) }
	if _, err := ag.CheckVersion(ctx); err != nil {
		return err
	}
	l, err := lang.NewRegistry(golang.New()).Get("go")
	if err != nil {
		return err
	}
	client := llm.Observe(llm.NewOpenAI(cfg.BaseURL, cfg.APIKey, cfg.Model),
		func(req llm.Request, resp llm.Response, err error, d time.Duration) {
			r := llmRecord{Request: req, Response: resp, DurationMS: d.Milliseconds()}
			if err != nil {
				r.Error = err.Error()
			}
			record("llm-"+req.Stage, r)
		})

	fmt.Fprintf(stderr, "运行记录：%s\n", log.Dir())
	if len(bad) == 0 {
		fmt.Fprintln(stderr, "警告：没有提供违规示例（--bad），规则只能靠模型生成的用例验证，可信度更低。")
	}
	if len(good) == 0 {
		fmt.Fprintln(stderr, "提示：没有提供合规示例（--good），无法检查规则会不会误报你关心的写法。")
	}
	p := &pipeline.Pipeline{
		Deps:     &stages.Deps{LLM: client, AstGrep: ag, Lang: l},
		Log:      log,
		Progress: stderr,
	}
	res, err := p.Run(ctx, pipeline.Input{
		Spec: spec, Bad: bad, Good: good,
		Overrides: stages.Overrides{RuleID: o.id, Severity: o.severity},
		MaxRepair: o.maxRepair,
	})
	if err != nil {
		return err
	}
	for _, w := range res.Warnings {
		fmt.Fprintln(stderr, "警告：", w)
	}
	if _, err := fmt.Fprintf(stdout, "# rules/%s.yml\n%s\n", res.RuleID, res.RuleYAML); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "# rule-tests/%s-test.yml\n%s", res.RuleID, res.TestsYAML)
	return err
}

func warnRunLogWrite(stderr io.Writer, log *runlog.Log, kind string, v any) {
	if err := log.Record(kind, v); err != nil {
		fmt.Fprintf(stderr, "警告：写运行记录失败：%s\n", err)
	}
}

func readFiles(paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("读取示例文件失败：%w", err)
		}
		out = append(out, string(b))
	}
	return out, nil
}
