package assessimport

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadPlanChecks(t *testing.T) {
	ok := `{"actor":"admin","campaigns":[{"title":"A","departments":["А"],"start":"2026-03-10","end":"2026-03-11"}]}`
	cases := []struct{ name, json, want string }{
		{"valid", ok, ""},
		{"no actor", `{"campaigns":[{"title":"A","departments":["А"],"start":"2026-03-10","end":"2026-03-11"}]}`, "actor"},
		{"published", strings.Replace(ok, `"actor"`, `"status":"published","actor"`, 1), "HR's steps"},
		{"bad date", strings.Replace(ok, "2026-03-10", "10.03.2026", 1), "YYYY-MM-DD"},
		{"ends first", strings.Replace(ok, "2026-03-11", "2026-03-01", 1), "ends before"},
		{"no departments", strings.Replace(ok, `["А"]`, `[]`, 1), "no departments"},
		{"department twice", strings.Replace(ok, `}]}`, `},{"title":"B","departments":["А"],"start":"2026-03-10","end":"2026-03-11"}]}`, 1), "in both"},
		{"title twice", strings.Replace(ok, `}]}`, `}],"heads_only":{"title":"A","start":"2026-03-10","end":"2026-03-11"}}`, 1), "two campaigns"},
		{"bad role", strings.Replace(ok, `"actor"`, `"head_columns":{"Рук":"ASSESSOR"},"actor"`, 1), "not HEAD"},
		{"one-word name", strings.Replace(ok, `"actor"`, `"create":[{"name":"Иванов"}],"actor"`, 1), "surname and a given name"},
	}
	for _, c := range cases {
		path := filepath.Join(t.TempDir(), "plan.json")
		if err := os.WriteFile(path, []byte(c.json), 0o600); err != nil {
			t.Fatal(err)
		}
		p, err := LoadPlan(path)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.want == "" && p.Status != statusAdminReview:
			t.Errorf("%s: default status = %q", c.name, p.Status)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: error = %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestHeadRole(t *testing.T) {
	p := &Plan{HeadColumns: map[string]string{"Рук": "DEPT_HEAD", "Рук Отд": "DEPT_HEAD"}}
	for column, want := range map[string]string{"Рук": "DEPT_HEAD", "Рук Отд": "DEPT_HEAD", "Рук Дпт": "DEPT_HEAD", "Рук ДЧР": "DCR_HEAD", "Куратор": ""} {
		if got, _ := p.headRole(column); got != want {
			t.Errorf("headRole(%q) = %q, want %q", column, got, want)
		}
	}
}
