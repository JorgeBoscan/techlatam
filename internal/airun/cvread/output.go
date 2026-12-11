package cvread

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/JorgeBoscan/techlatam/internal/profile"
	"github.com/JorgeBoscan/techlatam/internal/schema"
)

// errInvalidOutput means the model's answer did not fit the three schemas. It never holds the answer.
var errInvalidOutput = errors.New("cvread: invalid model output")

// The cv_content.v1 shape. Decoding the model's answer into these types drops every field the schema does not have.
type (
	role struct {
		Title          string   `json:"title,omitempty"`
		Company        string   `json:"company,omitempty"`
		Industry       string   `json:"industry,omitempty"`
		CompanySize    string   `json:"company_size,omitempty"`
		StartYear      *int     `json:"start_year,omitempty"`
		DurationMonths *int     `json:"duration_months,omitempty"`
		Bullets        []string `json:"bullets,omitempty"`
	}
	education struct {
		Degree string `json:"degree,omitempty"`
		Field  string `json:"field,omitempty"`
		Year   *int   `json:"year,omitempty"`
	}
	certification struct {
		Name string `json:"name,omitempty"`
		Year *int   `json:"year,omitempty"`
	}
	content struct {
		Schema         string          `json:"schema"`
		Summary        string          `json:"summary,omitempty"`
		Roles          []role          `json:"roles,omitempty"`
		Education      []education     `json:"education,omitempty"`
		Certifications []certification `json:"certifications,omitempty"`
	}
	// contact is the contact.v1 shape: it goes into the HTTP response and nowhere else.
	contact struct {
		Name  string   `json:"name,omitempty"`
		Email string   `json:"email,omitempty"`
		Phone string   `json:"phone,omitempty"`
		City  string   `json:"city,omitempty"`
		Links []string `json:"links,omitempty"`
	}
)

// answer is the model's output as the schema asks for it.
type answer struct {
	Contact       contact         `json:"contact"`
	ProfileCVPart profile.CV      `json:"profile_cv_part"`
	CVContent     json.RawMessage `json:"cv_content"`
}

// result is a validated, scrubbed answer, ready to save.
type result struct {
	contact   contact
	profile   json.RawMessage // profile.v1 with the CV part only
	cvContent json.RawMessage // cv_content.v1
}

// parse decodes the model's JSON, scrubs every free-text field, and validates the three parts. The error holds no
// value from the answer, only that it did not fit.
func parse(raw []byte, v *schema.Validator) (result, error) {
	var a answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return result{}, errInvalidOutput
	}

	var c content
	if err := json.Unmarshal(a.CVContent, &c); err != nil {
		return result{}, errInvalidOutput
	}

	c.Schema = "cv_content.v1"
	// A leadership object whose values are all null (the provider's strict form) is an absent one.
	if l := a.ProfileCVPart.Leadership; l != nil && l.PeopleManaged == nil && l.Years == nil {
		a.ProfileCVPart.Leadership = nil
	}

	a.ProfileCVPart.Schema = profile.SchemaVersion

	cvContent, err := scrubValidate(c, a.Contact.Name, "cv_content.v1", v)
	if err != nil {
		return result{}, err
	}

	prof, err := scrubValidate(a.ProfileCVPart, a.Contact.Name, "profile.v1", v, "skills", "domains")
	if err != nil {
		return result{}, err
	}

	a.Contact.trim()

	rawContact, err := json.Marshal(a.Contact)
	if err != nil {
		return result{}, errInvalidOutput
	}

	if err = validate(rawContact, "contact.v1", v); err != nil {
		return result{}, err
	}

	return result{contact: a.Contact, profile: prof, cvContent: cvContent}, nil
}

// scrubValidate marshals one part, scrubs it and checks it against its schema.
func scrubValidate(part any, name, schemaName string, v *schema.Validator, tags ...string) (json.RawMessage, error) {
	raw, err := json.Marshal(part)
	if err != nil {
		return nil, errInvalidOutput
	}

	if raw, err = scrubJSON(raw, name, tags...); err != nil {
		return nil, errInvalidOutput
	}

	return raw, validate(raw, schemaName, v)
}

// validate checks a JSON document against a named schema. The error names the schema, never a value.
func validate(raw []byte, schemaName string, v *schema.Validator) error {
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return errInvalidOutput
	}

	if err := v.Validate(schemaName, tree); err != nil {
		return fmt.Errorf("%w: %s", errInvalidOutput, schemaName)
	}

	return nil
}

func (c *contact) trim() {
	c.Name, c.Email = strings.TrimSpace(c.Name), strings.TrimSpace(c.Email)
	c.Phone, c.City = strings.TrimSpace(c.Phone), strings.TrimSpace(c.City)
}
