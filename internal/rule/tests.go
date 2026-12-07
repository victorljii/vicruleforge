package rule

// TestFile 对应 ast-grep 的 rule-tests/<id>-test.yml。
type TestFile struct {
	ID      string   `yaml:"id"`
	Valid   []string `yaml:"valid"`
	Invalid []string `yaml:"invalid"`
}

func MarshalTests(tf TestFile) (string, error) { return encode(tf) }
