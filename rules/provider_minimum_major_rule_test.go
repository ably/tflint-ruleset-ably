package rules

import (
	"testing"

	"github.com/terraform-linters/tflint-plugin-sdk/helper"
)

const providerMinimumMajorTestConfig = `
rule "provider_minimum_major" {
  enabled = true
  minimum_major = {
    "hashicorp/aws" = 6
  }
}`

func Test_ProviderMinimumMajorRule(t *testing.T) {
	cases := []struct {
		Name     string
		File     string
		Content  string
		Config   string
		Expected []string
	}{
		{
			Name: "pessimistic constraint on an older major",
			Content: `
terraform {
  required_providers {
    aws = {
      source                = "hashicorp/aws"
      version               = "~> 5.0"
      configuration_aliases = [aws.ddb]
    }
  }
}`,
			Expected: []string{"Provider aws version constraint must not admit a release older than 6.0.0, got: ~> 5.0"},
		},
		{
			Name: "constraint on the minimum major, other providers ignored",
			Content: `
terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.0"
    }
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "~> 5.0"
    }
  }
}`,
		},
		{
			Name: "range spanning the minimum major",
			Content: `
terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 5.0, < 7.0"
    }
  }
}`,
			Expected: []string{"Provider aws version constraint must not admit a release older than 6.0.0, got: >= 5.0, < 7.0"},
		},
		{
			Name: "range bounded below at the minimum major",
			Content: `
terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 6.0, < 7.0"
    }
  }
}`,
		},
		{
			Name: "legacy string form",
			Content: `
terraform {
  required_providers {
    aws = "~> 5.30"
  }
}`,
			Expected: []string{"Provider aws version constraint must not admit a release older than 6.0.0, got: ~> 5.30"},
		},
		{
			Name: "renamed provider with a registry host",
			Content: `
terraform {
  required_providers {
    amazon = {
      source  = "registry.opentofu.org/hashicorp/aws"
      version = "5.100.0"
    }
  }
}`,
			Expected: []string{"Provider amazon version constraint must not admit a release older than 6.0.0, got: 5.100.0"},
		},
		{
			Name:     "JSON syntax",
			File:     "cdk.tf.json",
			Content:  `{"terraform": {"required_providers": {"aws": {"source": "hashicorp/aws", "version": "5.30.0"}}}}`,
			Expected: []string{"Provider aws version constraint must not admit a release older than 6.0.0, got: 5.30.0"},
		},
		{
			Name: "no configured minimum",
			Content: `
terraform {
  required_providers {
    aws = "~> 4.0"
  }
}`,
			Config: `
rule "provider_minimum_major" {
  enabled = true
}`,
		},
	}

	rule := NewProviderMinimumMajorRule()

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			file := tc.File
			if file == "" {
				file = "versions.tf"
			}
			config := tc.Config
			if config == "" {
				config = providerMinimumMajorTestConfig
			}

			runner := helper.TestRunner(t, map[string]string{file: tc.Content, ".tflint.hcl": config})
			if err := rule.Check(runner); err != nil {
				t.Fatalf("unexpected error: %s", err)
			}

			expected := helper.Issues{}
			for _, message := range tc.Expected {
				expected = append(expected, &helper.Issue{Rule: rule, Message: message})
			}
			helper.AssertIssuesWithoutRange(t, expected, runner.Issues)
		})
	}
}
