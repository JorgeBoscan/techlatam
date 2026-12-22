package main

import (
	"bytes"
	_ "embed" // the fixed test set is part of the binary
	"errors"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/JorgeBoscan/techlatam/internal/parse"
)

const unknownValue = "unknown"

// jobsYAML is the fixed test set: invented jobs with the answer a careful reader would give.
//
//go:embed testdata/jobs.yaml
var jobsYAML []byte

// job is one invented job: what a source could send, and what is true about it.
type job struct {
	Lang         string   `yaml:"lang"`
	Title        string   `yaml:"title"`
	Text         string   `yaml:"text"`
	Locations    []string `yaml:"locations"`
	CountryCodes []string `yaml:"country_codes"`
	WorkMode     string   `yaml:"work_mode"`
	// Department is the source's own department or category; role-family rules read it before the title.
	Department string       `yaml:"department"`
	Salary     *salaryInput `yaml:"salary"`
	Expect     expectation  `yaml:"expect"`
}

type salaryInput struct {
	Min      *float64 `yaml:"min"`
	Max      *float64 `yaml:"max"`
	Currency string   `yaml:"currency"`
	Interval string   `yaml:"interval"`
}

// expectation is the label. A salary that is not set means unknown; so does a value left out of it.
type expectation struct {
	WorkMode  string       `yaml:"work_mode"`
	Seniority string       `yaml:"seniority"`
	Salary    *salaryLabel `yaml:"salary"`
	RedFlags  []string     `yaml:"red_flags"`
	Countries []string     `yaml:"countries"`
	Regions   []string     `yaml:"regions"`
	// Except leaves these countries out of the expanded regions, so a label like "LATAM except Brazil" follows
	// the region's members in the data under test instead of listing them.
	Except []string `yaml:"except"`
	// What the posting states about its skills, languages, hiring and requirements. A part left out means the
	// posting states nothing: unknown, or an empty list.
	Skills         skillsLabel     `yaml:"skills"`
	Languages      []languageLabel `yaml:"languages"`
	HiringModel    hiringLabel     `yaml:"hiring_model"`
	EmploymentType string          `yaml:"employment_type"`
	RoleFamily     string          `yaml:"role_family"`
	TZWindow       *tzLabel        `yaml:"tz_window"`
	Authorization  []string        `yaml:"authorization"`
}

type skillsLabel struct {
	Required   []string `yaml:"required"`
	NiceToHave []string `yaml:"nice_to_have"`
	// Years are the years of experience the posting asks for, by skill. Skills not named ask for none.
	Years map[string]int `yaml:"years"`
}

// languageLabel: a level that is not given is none; required is true unless it says false.
type languageLabel struct {
	Lang     string `yaml:"lang"`
	Level    string `yaml:"level"`
	Required *bool  `yaml:"required"`
}

// hiringLabel: a part that is not given is unknown (engagement, pay currency) or false (eor).
type hiringLabel struct {
	Engagement  string `yaml:"engagement"`
	EOR         bool   `yaml:"eor"`
	PayCurrency string `yaml:"pay_currency"`
}

type tzLabel struct {
	Min float64 `yaml:"min_utc_offset"`
	Max float64 `yaml:"max_utc_offset"`
}

type salaryLabel struct {
	Min      *float64 `yaml:"min"`
	Max      *float64 `yaml:"max"`
	Currency string   `yaml:"currency"`
	Period   string   `yaml:"period"`
	Basis    string   `yaml:"basis"`
}

// loadJobs reads the embedded test set. A problem names the job's number, never its content.
func loadJobs() ([]job, error) {
	dec := yaml.NewDecoder(bytes.NewReader(jobsYAML))
	dec.KnownFields(true)
	var jobs []job
	if err := dec.Decode(&jobs); err != nil {
		return nil, errors.New("test set: invalid YAML or unknown field")
	}
	if len(jobs) == 0 {
		return nil, errors.New("test set: no jobs")
	}
	for i, j := range jobs {
		if err := j.check(); err != nil {
			return nil, fmt.Errorf("test set: job %d: %w", i+1, err)
		}
	}
	return jobs, nil
}

func (j job) check() error {
	switch {
	case !slices.Contains([]string{"en", "es", "pt"}, j.Lang):
		return errors.New("lang must be en, es or pt")
	case j.Title == "":
		return errors.New("no title")
	case j.Expect.WorkMode == "" || j.Expect.Seniority == "":
		return errors.New("expect needs work_mode and seniority")
	}
	return nil
}

// parseInput is what the parser is given, built the way ingestion builds it.
func (j job) parseInput() parse.Input {
	in := parse.Input{
		Title: j.Title, Text: j.Text, WorkMode: j.WorkMode, Locations: j.Locations, Department: j.Department,
	}
	if s := j.Salary; s != nil {
		in.Salary = &parse.SalaryFact{Min: s.Min, Max: s.Max, Currency: s.Currency, Interval: s.Interval}
	}
	return in
}

// salary is the label in the parser's own shape: a part that is not given is unknown.
func (e expectation) salary() parse.Salary {
	out := parse.Salary{Currency: unknownValue, Period: unknownValue, Basis: unknownValue}
	l := e.Salary
	if l == nil {
		return out
	}
	out.Min, out.Max = l.Min, l.Max
	setIfGiven(&out.Currency, l.Currency)
	setIfGiven(&out.Period, l.Period)
	setIfGiven(&out.Basis, l.Basis)
	return out
}

func setIfGiven(to *string, from string) {
	if from != "" {
		*to = from
	}
}
