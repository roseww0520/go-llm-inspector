package report

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"unicode"
)

func safe(v string) string {
	x := strings.TrimLeftFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) || r == '\ufeff' })
	if x != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(x)[0]) {
		return "'" + v
	}
	return v
}
func value[T int | int64 | float64](p *T) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(float64(*p), 'f', -1, 64)
}

// CSV 按断言输出，execution_id 用于回查。只在每个模型的首行输出一次汇总指标。
func CSV(w io.Writer, r Report) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	if err := c.Write([]string{"任务编号", "任务名", "任务状态", "模型ID", "服务", "模型编码", "execution_id", "用例", "状态", "原因码", "说明", "兼容性(%)", "覆盖率(%)", "平均首字(ms)", "P95(ms)", "已知Token", "用量不完整"}); err != nil {
		return err
	}
	for _, m := range r.Models {
		first := true
		for _, v := range r.Results {
			if v.ModelID != m.ModelID {
				continue
			}
			row := []string{r.No, r.Name, r.Status, strconv.FormatUint(m.ModelID, 10), m.ProviderName, m.ModelCode, v.ExecutionID, v.Name, v.Status, v.Reason, v.Actual}
			if first {
				row = append(row, value(m.Score), value(m.Coverage), value(m.AvgTTFT), value(m.P95), value(m.Tokens), strconv.FormatBool(m.Incomplete))
				first = false
			} else {
				row = append(row, "", "", "", "", "", "")
			}
			for i := range row {
				row[i] = safe(row[i])
			}
			if err := c.Write(row); err != nil {
				return err
			}
		}
	}
	c.Flush()
	return c.Error()
}
