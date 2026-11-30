package main

import (
	"github.com/ably/tflint-ruleset-ably/rules"
	"github.com/terraform-linters/tflint-plugin-sdk/plugin"
	"github.com/terraform-linters/tflint-plugin-sdk/tflint"
)

func main() {
	plugin.Serve(&plugin.ServeOpts{
		RuleSet: &tflint.BuiltinRuleSet{
			Name:    "ably",
			Version: "0.3.0",
			Rules: []tflint.Rule{
				rules.NewRightmostOperatorRule(),
				rules.NewProviderMinimumMajorRule(),
			},
		},
	})
}
