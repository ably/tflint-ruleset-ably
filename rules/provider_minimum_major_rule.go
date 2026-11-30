package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
	"github.com/zclconf/go-cty/cty"
)

// ProviderMinimumMajorRule checks that provider version constraints admit no
// release older than a configured major. One root cannot mix provider majors,
// so a single module that admits an older major lets a stack fall back to it.
type ProviderMinimumMajorRule struct {
	tflint.DefaultRule
}

type providerMinimumMajorConfig struct {
	// Keyed by provider source in namespace/type form, such as hashicorp/aws.
	MinimumMajor map[string]int `hclext:"minimum_major,optional"`
}

var constraintPart = regexp.MustCompile(`^(~>|>=|<=|!=|=|>|<)?\s*v?(\d+)`)

func NewProviderMinimumMajorRule() *ProviderMinimumMajorRule {
	return &ProviderMinimumMajorRule{}
}

func (r *ProviderMinimumMajorRule) Name() string {
	return "provider_minimum_major"
}

func (r *ProviderMinimumMajorRule) Enabled() bool {
	return false
}

func (r *ProviderMinimumMajorRule) Severity() tflint.Severity {
	return tflint.ERROR
}

func (r *ProviderMinimumMajorRule) Link() string {
	return ""
}

func (r *ProviderMinimumMajorRule) Check(runner tflint.Runner) error {
	config := providerMinimumMajorConfig{}
	if err := runner.DecodeRuleConfig(r.Name(), &config); err != nil {
		return err
	}
	if len(config.MinimumMajor) == 0 {
		return nil
	}

	files, err := runner.GetFiles()
	if err != nil {
		return err
	}

	for _, file := range files {
		for _, req := range providerRequirements(file.Body) {
			minimum, ok := config.MinimumMajor[req.source]
			if !ok || req.version == "" || !admitsMajorBelow(req.version, minimum) {
				continue
			}
			message := fmt.Sprintf("Provider %s version constraint must not admit a release older than %d.0.0, got: %s", req.name, minimum, req.version)
			if err := runner.EmitIssue(r, message, req.rng); err != nil {
				return err
			}
		}
	}

	return nil
}

type providerRequirement struct {
	name    string
	source  string
	version string
	rng     hcl.Range
}

// providerRequirements reads the required_providers entries of a file, in
// either syntax and in either the object form or the legacy version-only
// string form. configuration_aliases holds references that cannot be
// evaluated, so an object's items are read one at a time.
func providerRequirements(body hcl.Body) []providerRequirement {
	var found []providerRequirement

	content, _, _ := body.PartialContent(&hcl.BodySchema{
		Blocks: []hcl.BlockHeaderSchema{{Type: "terraform"}},
	})
	for _, terraform := range content.Blocks {
		inner, _, _ := terraform.Body.PartialContent(&hcl.BodySchema{
			Blocks: []hcl.BlockHeaderSchema{{Type: "required_providers"}},
		})
		for _, providers := range inner.Blocks {
			attrs, _ := providers.Body.JustAttributes()
			for name, attr := range attrs {
				req := providerRequirement{name: name, rng: attr.Expr.Range()}

				if value, diags := attr.Expr.Value(nil); !diags.HasErrors() && value.Type() == cty.String {
					req.version = stringValue(value)
				} else if pairs, diags := hcl.ExprMap(attr.Expr); !diags.HasErrors() {
					for _, pair := range pairs {
						value, diags := pair.Value.Value(nil)
						if diags.HasErrors() || value.Type() != cty.String {
							continue
						}
						switch objectKey(pair.Key) {
						case "source":
							req.source = stringValue(value)
						case "version":
							req.version = stringValue(value)
							req.rng = pair.Value.Range()
						}
					}
				}

				req.source = normaliseSource(req.source, name)
				found = append(found, req)
			}
		}
	}

	return found
}

func objectKey(expr hcl.Expression) string {
	if key := hcl.ExprAsKeyword(expr); key != "" {
		return key
	}
	if value, diags := expr.Value(nil); !diags.HasErrors() && value.Type() == cty.String {
		return stringValue(value)
	}
	return ""
}

func stringValue(value cty.Value) string {
	if value.IsNull() || !value.IsKnown() {
		return ""
	}
	return value.AsString()
}

// normaliseSource reduces a source address to namespace/type. A source without
// a namespace, or no source at all, names a provider in the hashicorp
// namespace, as Terraform resolves it.
func normaliseSource(source, name string) string {
	if source == "" {
		source = name
	}
	parts := strings.Split(strings.ToLower(source), "/")
	switch len(parts) {
	case 1:
		return "hashicorp/" + parts[0]
	case 2:
		return parts[0] + "/" + parts[1]
	default:
		return parts[len(parts)-2] + "/" + parts[len(parts)-1]
	}
}

// admitsMajorBelow reports whether a constraint allows a release older than
// major, which it does unless one of its parts sets a lower bound at major or
// above. Upper bounds and exclusions never raise the lower bound.
func admitsMajorBelow(constraint string, major int) bool {
	for part := range strings.SplitSeq(constraint, ",") {
		m := constraintPart.FindStringSubmatch(strings.TrimSpace(part))
		if m == nil {
			continue
		}

		partMajor, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}

		switch m[1] {
		case "", "=", ">=", ">", "~>":
			if partMajor >= major {
				return false
			}
		}
	}

	return true
}
